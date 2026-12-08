package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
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
	TaskStatusCancelRequested = "cancellation_requested"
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

type TaskRepository interface {
	CreateTask(context.Context, TaskInput) error
	UpdateTask(context.Context, TaskState, string) error
	GetTask(context.Context, string) (TaskState, error)
	ListTasks(context.Context, int, int) ([]TaskState, int, error)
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
	if len(req.Parameters) > 100 {
		return errors.New("parameters must contain 100 keys or fewer")
	}
	for key := range req.Parameters {
		normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_"))
		for _, forbidden := range []string{"password", "passwd", "token", "secret", "credential", "kubeconfig", "private_key", "access_key"} {
			if strings.Contains(normalized, forbidden) {
				return fmt.Errorf("parameter key %q is not allowed; credentials and secrets must use a dedicated secret manager", key)
			}
		}
	}
	return nil
}

func TaskWorkflow(ctx workflow.Context, input TaskInput) (TaskState, error) {
	state := TaskState{ID: input.ID, Type: input.Type, Status: TaskStatusQueued, Description: input.Description, CreatedAt: input.CreatedAt, UpdatedAt: input.CreatedAt}
	if err := workflow.SetQueryHandler(ctx, TaskStateQueryName, func() (TaskState, error) { return state, nil }); err != nil {
		return TaskState{}, err
	}
	state.Status = TaskStatusRunning
	state.UpdatedAt = workflow.Now(ctx)

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 10 * time.Second, MaximumAttempts: 3},
	})
	var result TaskExecutionResult
	if err := workflow.ExecuteActivity(ctx, "ProcessTask", input).Get(ctx, &result); err != nil {
		state.Status = TaskStatusFailed
		state.Message = "Task activity failed; inspect workflow history for details"
		state.UpdatedAt = workflow.Now(ctx)
		_ = workflow.ExecuteActivity(ctx, "MarkFailed", state).Get(ctx, nil)
		return state, err
	}
	state.Status, state.Message, state.UpdatedAt = result.Status, result.Message, workflow.Now(ctx)
	return state, nil
}

type TaskActivities struct { Repository TaskRepository }

func (a *TaskActivities) ProcessTask(ctx context.Context, input TaskInput) (TaskExecutionResult, error) {
	now := time.Now().UTC()
	state := TaskState{ID: input.ID, Type: input.Type, Status: TaskStatusRunning, Description: input.Description, CreatedAt: input.CreatedAt, UpdatedAt: now}
	if err := a.Repository.UpdateTask(ctx, state, "task.running"); err != nil { return TaskExecutionResult{}, err }
	result := TaskExecutionResult{
		Status: TaskStatusBlocked,
		Message: "Task was durably accepted, but no infrastructure connector or approved executor is configured. No infrastructure change was performed.",
	}
	state.Status, state.Message, state.UpdatedAt = result.Status, result.Message, time.Now().UTC()
	if err := a.Repository.UpdateTask(ctx, state, "task.blocked"); err != nil { return TaskExecutionResult{}, err }
	return result, nil
}

func (a *TaskActivities) MarkFailed(ctx context.Context, state TaskState) error {
	return a.Repository.UpdateTask(ctx, state, "task.failed")
}

type HTTPHandler struct {
	temporal client.Client
	taskQueue string
	logger *log.Logger
	repository TaskRepository
	mux *http.ServeMux
}

func NewHTTPHandler(tc client.Client, taskQueue string, logger *log.Logger, repository TaskRepository) http.Handler {
	h := &HTTPHandler{temporal: tc, taskQueue: taskQueue, logger: logger, repository: repository, mux: http.NewServeMux()}
	h.routes()
	return h.mux
}

func (h *HTTPHandler) routes() {
	h.mux.HandleFunc("GET /healthz", h.health)
	h.mux.HandleFunc("POST /api/v1/tasks", h.createTask)
	h.mux.HandleFunc("GET /api/v1/tasks", h.listTasks)
	h.mux.HandleFunc("GET /api/v1/tasks/{id}", h.getTask)
	h.mux.HandleFunc("POST /api/v1/tasks/{id}/cancel", h.cancelTask)
}

func (h *HTTPHandler) health(w http.ResponseWriter, r *http.Request) {
	if _, _, err := h.repository.ListTasks(r.Context(), 1, 0); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "task persistence is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "opscopilot-api", "database": "ok"})
}

func (h *HTTPHandler) createTask(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var req TaskRequest
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error()); return
	}
	if err := ValidateTaskRequest(req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_task", err.Error()); return
	}
	id := newTaskID()
	input := TaskInput{ID:id, Type:strings.TrimSpace(req.Type), Description:strings.TrimSpace(req.Description), Parameters:req.Parameters, CreatedAt:time.Now().UTC()}
	if err := h.repository.CreateTask(r.Context(), input); err != nil {
		h.logger.Printf("persist task failed: task_id=%s error=%v", id, err)
		writeError(w, http.StatusServiceUnavailable, "task_persistence_failed", "could not persist task"); return
	}
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{ID:"opscopilot-task-"+id, TaskQueue:h.taskQueue}, TaskWorkflow, input)
	if err != nil {
		state := TaskState{ID:id, Type:input.Type, Status:TaskStatusFailed, Description:input.Description, Message:"Temporal workflow could not be started", CreatedAt:input.CreatedAt, UpdatedAt:time.Now().UTC()}
		_ = h.repository.UpdateTask(context.Background(), state, "task.start_failed")
		h.logger.Printf("start task failed: task_id=%s error=%v", id, err)
		writeError(w, http.StatusServiceUnavailable, "workflow_unavailable", "task was recorded but the durable workflow could not start"); return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task":input, "workflow_id":"opscopilot-task-"+id, "status":TaskStatusQueued})
}

func (h *HTTPHandler) listTasks(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit == 0 { limit = 25 }
	if limit < 1 || limit > 100 || offset < 0 {
		writeError(w, http.StatusBadRequest, "invalid_pagination", "limit must be 1..100 and offset must be non-negative"); return
	}
	tasks, total, err := h.repository.ListTasks(r.Context(), limit, offset)
	if err != nil { writeError(w, http.StatusServiceUnavailable, "task_list_unavailable", "could not load tasks"); return }
	writeJSON(w, http.StatusOK, map[string]any{"tasks":tasks, "total":total, "limit":limit, "offset":offset})
}

func (h *HTTPHandler) getTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" { writeError(w, http.StatusBadRequest, "invalid_task_id", "task id is required"); return }
	state, err := h.repository.GetTask(r.Context(), id)
	if errors.Is(err, ErrTaskNotFound) { writeError(w, http.StatusNotFound, "task_not_found", "task was not found"); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable, "task_state_unavailable", "could not load task state"); return }
	writeJSON(w, http.StatusOK, map[string]any{"task":state})
}

func (h *HTTPHandler) cancelTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" { writeError(w, http.StatusBadRequest, "invalid_task_id", "task id is required"); return }
	if _, err := h.repository.GetTask(r.Context(), id); errors.Is(err, ErrTaskNotFound) {
		writeError(w, http.StatusNotFound, "task_not_found", "task was not found"); return
	} else if err != nil { writeError(w, http.StatusServiceUnavailable, "task_state_unavailable", "could not load task"); return }
	state, _ := h.repository.GetTask(r.Context(), id)
	if err := h.temporal.CancelWorkflow(r.Context(), "opscopilot-task-"+id, ""); err != nil {
		writeError(w, http.StatusConflict, "cancel_failed", "task could not be cancelled; it may already be closed"); return
	}
	state.Status, state.UpdatedAt = TaskStatusCancelRequested, time.Now().UTC()
	if err := h.repository.UpdateTask(r.Context(), state, "task.cancellation_requested"); err != nil {
		h.logger.Printf("record cancellation request failed: task_id=%s error=%v", id, err)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"task_id":id, "status":TaskStatusCancelRequested})
}

func newTaskID() string { return fmt.Sprintf("%d", time.Now().UTC().UnixNano()) }

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8"); w.WriteHeader(status); _ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code, message string) { writeJSON(w, status, map[string]string{"error":code, "message":message}) }
