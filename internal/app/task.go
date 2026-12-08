package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	TaskStatusQueued   = "queued"
	TaskStatusRunning  = "running"
	TaskStatusBlocked  = "blocked"
	TaskStatusFailed   = "failed"
	TaskWorkflowName   = "TaskWorkflow"
	TaskStateQueryName = "task_state"
)

type TaskRequest struct {
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type TaskInput struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
}

type TaskState struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	Description string    `json:"description"`
	Message     string    `json:"message,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TaskExecutionResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func ValidateTaskRequest(req TaskRequest) error {
	req.Type = strings.TrimSpace(req.Type)
	req.Description = strings.TrimSpace(req.Description)
	switch req.Type {
	case "diagnostic", "recommendation", "change":
	default:
		return fmt.Errorf("unsupported task type %q; supported: diagnostic, recommendation, change", req.Type)
	}
	if req.Description == "" {
		return errors.New("description is required")
	}
	if len(req.Description) > 4000 {
		return errors.New("description must be 4000 characters or fewer")
	}
	return nil
}

// TaskWorkflow is the durable lifecycle boundary. Infrastructure actions are
// deliberately not executed in M1; they require separately implemented,
// policy-controlled connectors and an approval workflow.
func TaskWorkflow(ctx workflow.Context, input TaskInput) (TaskState, error) {
	now := input.CreatedAt
	state := TaskState{
		ID: input.ID, Type: input.Type, Status: TaskStatusQueued,
		Description: input.Description, CreatedAt: input.CreatedAt, UpdatedAt: now,
	}
	if err := workflow.SetQueryHandler(ctx, TaskStateQueryName, func() (TaskState, error) {
		return state, nil
	}); err != nil {
		return TaskState{}, err
	}
	state.Status = TaskStatusRunning
	state.UpdatedAt = workflow.Now(ctx)

	var result TaskExecutionResult
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:  time.Second,
			BackoffCoefficient: 2,
			MaximumInterval:  10 * time.Second,
			MaximumAttempts:  3,
		},
	})
	if err := workflow.ExecuteActivity(ctx, ProcessTaskActivity, input).Get(ctx, &result); err != nil {
		state.Status = TaskStatusFailed
		state.Message = "Task activity failed; inspect workflow history for details"
		state.UpdatedAt = workflow.Now(ctx)
		return state, err
	}
	state.Status = result.Status
	state.Message = result.Message
	state.UpdatedAt = workflow.Now(ctx)
	return state, nil
}

// ProcessTaskActivity is intentionally a safe M1 placeholder. It proves the
// durable worker path without pretending that a cloud connector is configured.
func ProcessTaskActivity(_ context.Context, input TaskInput) (TaskExecutionResult, error) {
	if strings.TrimSpace(input.ID) == "" {
		return TaskExecutionResult{}, errors.New("task id is required")
	}
	return TaskExecutionResult{
		Status:  TaskStatusBlocked,
		Message: "Task was durably accepted, but no infrastructure connector or approved executor is configured. No infrastructure change was performed.",
	}, nil
}

type HTTPHandler struct {
	temporal client.Client
	taskQueue string
	logger   *log.Logger
	mux      *http.ServeMux
}

func NewHTTPHandler(tc client.Client, taskQueue string, logger *log.Logger) http.Handler {
	h := &HTTPHandler{temporal: tc, taskQueue: taskQueue, logger: logger, mux: http.NewServeMux()}
	h.routes()
	return h.mux
}

func (h *HTTPHandler) routes() {
	h.mux.HandleFunc("GET /healthz", h.health)
	h.mux.HandleFunc("POST /api/v1/tasks", h.createTask)
	h.mux.HandleFunc("GET /api/v1/tasks/{id}", h.getTask)
	h.mux.HandleFunc("POST /api/v1/tasks/{id}/cancel", h.cancelTask)
}

func (h *HTTPHandler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "opscopilot-api"})
}

func (h *HTTPHandler) createTask(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var req TaskRequest
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := ValidateTaskRequest(req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_task", err.Error())
		return
	}
	id := newTaskID()
	input := TaskInput{
		ID: id, Type: strings.TrimSpace(req.Type), Description: strings.TrimSpace(req.Description),
		Parameters: req.Parameters, CreatedAt: time.Now().UTC(),
	}
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID: "opscopilot-task-" + id, TaskQueue: h.taskQueue,
	}, TaskWorkflow, input)
	if err != nil {
		h.logger.Printf("start task failed: task_id=%s error=%v", id, err)
		writeError(w, http.StatusServiceUnavailable, "workflow_unavailable", "could not start durable task; retry after checking Temporal connectivity")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task": input, "workflow_id": "opscopilot-task-" + id, "status": TaskStatusQueued})
}

func (h *HTTPHandler) getTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "invalid_task_id", "task id is required")
		return
	}
	query, err := h.temporal.QueryWorkflow(r.Context(), "opscopilot-task-"+id, "", TaskStateQueryName)
	if err != nil {
		writeError(w, http.StatusNotFound, "task_not_found", "task was not found or its workflow has not started")
		return
	}
	var state TaskState
	if err := query.Get(&state); err != nil {
		writeError(w, http.StatusServiceUnavailable, "task_state_unavailable", "task state is not available yet")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": state})
}

func (h *HTTPHandler) cancelTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "invalid_task_id", "task id is required")
		return
	}
	if err := h.temporal.CancelWorkflow(r.Context(), "opscopilot-task-"+id, ""); err != nil {
		writeError(w, http.StatusConflict, "cancel_failed", "task could not be cancelled; it may already be closed")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"task_id": id, "status": "cancellation_requested"})
}

func newTaskID() string {
	return fmt.Sprintf("%d", time.Now().UTC().UnixNano())
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}
