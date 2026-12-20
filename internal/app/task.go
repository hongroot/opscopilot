package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hongroot/opscopilot/internal/auth"
	"github.com/hongroot/opscopilot/internal/authz"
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
	TaskStatusCancelled = "cancelled"
	TaskWorkflowName   = "TaskWorkflow"
	TaskStateQueryName = "task_state"
)

type TaskRequest struct {
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type TaskInput struct {
	TenantID string `json:"tenant_id"`
	CreatedBySubject string `json:"created_by_subject"`
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
}

type TaskState struct {
	TenantID string `json:"tenant_id,omitempty"`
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
	UpdateTask(context.Context, string, TaskState, string) error
	GetTask(context.Context, string, string) (TaskState, error)
	ListTasks(context.Context, string, int, int) ([]TaskState, int, error)
	AppendAudit(context.Context, AuditEvent) error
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
	if len(req.Parameters) > 0 {
		encoded, err := json.Marshal(req.Parameters)
		if err != nil { return fmt.Errorf("parameters must be valid JSON: %w", err) }
		if len(encoded) > 64*1024 { return errors.New("parameters must be 64 KiB or fewer") }
		if err := rejectSecretKeys(req.Parameters, "parameters"); err != nil { return err }
	}
	return nil
}

func rejectSecretKeys(value any, path string) error {
	forbidden := []string{"password", "passwd", "token", "secret", "credential", "kubeconfig", "private_key", "access_key"}
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_"))
			for _, word := range forbidden { if strings.Contains(normalized, word) { return fmt.Errorf("%s.%s is not allowed; credentials and secrets must use a dedicated secret manager", path, key) } }
			if err := rejectSecretKeys(child, path+"."+key); err != nil { return err }
		}
	case []any:
		for i, child := range v { if err := rejectSecretKeys(child, fmt.Sprintf("%s[%d]", path, i)); err != nil { return err } }
	}
	return nil
}

func TaskWorkflow(ctx workflow.Context, input TaskInput) (TaskState, error) {
	state := TaskState{TenantID: input.TenantID, ID: input.ID, Type: input.Type, Status: TaskStatusQueued, Description: input.Description, CreatedAt: input.CreatedAt, UpdatedAt: input.CreatedAt}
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
		state.UpdatedAt = workflow.Now(ctx)
		if temporal.IsCanceledError(err) {
			state.Status = TaskStatusCancelled
			state.Message = "Task was cancelled before its activity completed"
			disconnected, _ := workflow.NewDisconnectedContext(ctx)
			disconnected = workflow.WithActivityOptions(disconnected, workflow.ActivityOptions{StartToCloseTimeout: 15 * time.Second})
			_ = workflow.ExecuteActivity(disconnected, "MarkCancelled", state).Get(disconnected, nil)
			return state, nil
		}
		state.Status = TaskStatusFailed
		state.Message = "Task activity failed; inspect workflow history for details"
		_ = workflow.ExecuteActivity(ctx, "MarkFailed", state).Get(ctx, nil)
		return state, err
	}
	state.Status, state.Message, state.UpdatedAt = result.Status, result.Message, workflow.Now(ctx)
	return state, nil
}

type TaskActivities struct { Repository TaskRepository }

func (a *TaskActivities) ProcessTask(ctx context.Context, input TaskInput) (TaskExecutionResult, error) {
	now := time.Now().UTC()
	state := TaskState{TenantID: input.TenantID, ID: input.ID, Type: input.Type, Status: TaskStatusRunning, Description: input.Description, CreatedAt: input.CreatedAt, UpdatedAt: now}
	if err := a.Repository.UpdateTask(ctx, input.TenantID, state, "task.running"); err != nil { return TaskExecutionResult{}, err }
	result := TaskExecutionResult{
		Status: TaskStatusBlocked,
		Message: "Task was durably accepted, but no infrastructure connector or approved executor is configured. No infrastructure change was performed.",
	}
	state.Status, state.Message, state.UpdatedAt = result.Status, result.Message, time.Now().UTC()
	if err := a.Repository.UpdateTask(ctx, input.TenantID, state, "task.blocked"); err != nil { return TaskExecutionResult{}, err }
	return result, nil
}

func (a *TaskActivities) MarkFailed(ctx context.Context, state TaskState) error {
	return a.Repository.UpdateTask(ctx, state.TenantID, state, "task.failed")
}

func (a *TaskActivities) MarkCancelled(ctx context.Context, state TaskState) error {
	return a.Repository.UpdateTask(ctx, state.TenantID, state, "task.cancelled")
}

type HTTPHandler struct {
	temporal client.Client
	taskQueue string
	logger *log.Logger
	repository TaskRepository
	k8s KubernetesReader
	mux *http.ServeMux
}

func NewHTTPHandler(tc client.Client, taskQueue string, logger *log.Logger, repository TaskRepository, kubernetes ...KubernetesReader) http.Handler {
	h := &HTTPHandler{temporal: tc, taskQueue: taskQueue, logger: logger, repository: repository, mux: http.NewServeMux()}
	if len(kubernetes)>0 { h.k8s=kubernetes[0] }
	h.routes()
	return securityHeaders(auditRequests(h.mux, repository))
}

func (h *HTTPHandler) routes() {
	h.mux.HandleFunc("GET /healthz", h.health)
	h.mux.HandleFunc("POST /api/v1/tasks", h.createTask)
	h.mux.HandleFunc("GET /api/v1/tasks", h.listTasks)
	h.mux.HandleFunc("GET /api/v1/tasks/{id}", h.getTask)
	h.mux.HandleFunc("POST /api/v1/tasks/{id}/cancel", h.cancelTask)
	h.mux.HandleFunc("POST /api/v1/tasks/{id}/approval", h.requestApproval)
	h.mux.HandleFunc("GET /api/v1/approvals", h.listApprovals)
	h.mux.HandleFunc("POST /api/v1/approvals/{id}/decision", h.decideApproval)
	h.mux.HandleFunc("POST /api/v1/approvals/{id}/revoke", h.revokeApproval)
	h.mux.HandleFunc("GET /api/v1/audit/verify", h.verifyAudit)
	h.mux.HandleFunc("GET /api/v1/audit/export", h.exportAudit)
	h.mux.HandleFunc("GET /api/v1/policies", h.listPolicies)
	h.mux.HandleFunc("POST /api/v1/policies", h.createPolicy)
	h.mux.HandleFunc("POST /api/v1/policies/{id}/disable", h.disablePolicy)
	h.mux.HandleFunc("POST /api/v1/policies/evaluate", h.previewPolicy)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters", h.listKubernetesClusters)
	h.mux.HandleFunc("POST /api/v1/kubernetes/clusters", h.createKubernetesCluster)
	h.mux.HandleFunc("POST /api/v1/kubernetes/clusters/{id}/disable", h.disableKubernetesCluster)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/summary", h.getKubernetesSummary)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/nodes", h.listKubernetesNodes)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/pods", h.listKubernetesPods)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/events", h.listKubernetesEvents)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/workloads", h.listKubernetesWorkloads)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/storage", h.listKubernetesStorage)
	h.mux.HandleFunc("GET /api/v1/kubernetes/clusters/{id}/diagnostics", h.getKubernetesDiagnostics)
}

func (h *HTTPHandler) health(w http.ResponseWriter, r *http.Request) {
	principal, ok := requireAction(w,r,authz.ActionHealthRead)
	if !ok { return }
	if _, _, err := h.repository.ListTasks(r.Context(), principal.TenantID, 1, 0); err != nil {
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
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must contain one valid JSON object"); return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must contain exactly one JSON value"); return
	}
	if err := ValidateTaskRequest(req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_task", err.Error()); return
	}
	principal, ok := requireAction(w,r,authz.ActionTaskCreate)
	if !ok { return }
	id := newTaskID()
	input := TaskInput{TenantID:principal.TenantID, CreatedBySubject:principal.Subject, ID:id, Type:strings.TrimSpace(req.Type), Description:strings.TrimSpace(req.Description), Parameters:req.Parameters, CreatedAt:time.Now().UTC()}
	if err := h.repository.CreateTask(r.Context(), input); err != nil {
		h.logger.Printf("persist task failed: task_id=%s error=%v", id, err)
		writeError(w, http.StatusServiceUnavailable, "task_persistence_failed", "could not persist task"); return
	}
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{ID:"opscopilot-task-"+id, TaskQueue:h.taskQueue}, TaskWorkflow, input)
	if err != nil {
		state := TaskState{ID:id, Type:input.Type, Status:TaskStatusFailed, Description:input.Description, Message:"Temporal workflow could not be started", CreatedAt:input.CreatedAt, UpdatedAt:time.Now().UTC()}
		state.TenantID = input.TenantID
		_ = h.repository.UpdateTask(context.Background(), input.TenantID, state, "task.start_failed")
		h.logger.Printf("start task failed: task_id=%s error=%v", id, err)
		writeError(w, http.StatusServiceUnavailable, "workflow_unavailable", "task was recorded but the durable workflow could not start"); return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task":map[string]any{"id":input.ID,"type":input.Type,"description":input.Description,"parameters":input.Parameters,"created_at":input.CreatedAt}, "workflow_id":"opscopilot-task-"+id, "status":TaskStatusQueued})
}

func (h *HTTPHandler) listTasks(w http.ResponseWriter, r *http.Request) {
	limit := 25
	offset := 0
	var parseErr error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, parseErr = strconv.Atoi(raw)
		if parseErr != nil { writeError(w, http.StatusBadRequest, "invalid_pagination", "limit must be an integer"); return }
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, parseErr = strconv.Atoi(raw)
		if parseErr != nil { writeError(w, http.StatusBadRequest, "invalid_pagination", "offset must be an integer"); return }
	}
	if limit < 1 || limit > 100 || offset < 0 {
		writeError(w, http.StatusBadRequest, "invalid_pagination", "limit must be 1..100 and offset must be non-negative"); return
	}
	principal, ok := requireAction(w,r,authz.ActionTaskRead)
	if !ok { return }
	tasks, total, err := h.repository.ListTasks(r.Context(), principal.TenantID, limit, offset)
	if err != nil { writeError(w, http.StatusServiceUnavailable, "task_list_unavailable", "could not load tasks"); return }
	writeJSON(w, http.StatusOK, map[string]any{"tasks":tasks, "total":total, "limit":limit, "offset":offset})
}

func (h *HTTPHandler) getTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" { writeError(w, http.StatusBadRequest, "invalid_task_id", "task id is required"); return }
	principal, ok := requireAction(w,r,authz.ActionTaskRead)
	if !ok { return }
	state, err := h.repository.GetTask(r.Context(), principal.TenantID, id)
	if errors.Is(err, ErrTaskNotFound) { writeError(w, http.StatusNotFound, "task_not_found", "task was not found"); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable, "task_state_unavailable", "could not load task state"); return }
	writeJSON(w, http.StatusOK, map[string]any{"task":state})
}

func (h *HTTPHandler) cancelTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" { writeError(w, http.StatusBadRequest, "invalid_task_id", "task id is required"); return }
	principal, ok := requireAction(w,r,authz.ActionTaskCancel)
	if !ok { return }
	state, err := h.repository.GetTask(r.Context(), principal.TenantID, id)
	if errors.Is(err, ErrTaskNotFound) { writeError(w, http.StatusNotFound, "task_not_found", "task was not found"); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable, "task_state_unavailable", "could not load task"); return }
	if err := h.temporal.CancelWorkflow(r.Context(), "opscopilot-task-"+id, ""); err != nil {
		writeError(w, http.StatusConflict, "cancel_failed", "task could not be cancelled; it may already be closed"); return
	}
	state.Status, state.UpdatedAt = TaskStatusCancelRequested, time.Now().UTC()
	if err := h.repository.UpdateTask(r.Context(), principal.TenantID, state, "task.cancellation_requested"); err != nil {
		h.logger.Printf("record cancellation request failed: task_id=%s error=%v", id, err)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"task_id":id, "status":TaskStatusCancelRequested})
}

func newTaskID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil { return fmt.Sprintf("%d", time.Now().UTC().UnixNano()) }
	return hex.EncodeToString(raw[:])
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8"); w.WriteHeader(status); _ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code, message string) { writeJSON(w, status, map[string]string{"error":code, "message":message}) }

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func requireAction(w http.ResponseWriter, r *http.Request, action authz.Action) (auth.Principal,bool) {
	principal, ok := auth.FromContext(r.Context())
	if !ok || strings.TrimSpace(principal.Subject)=="" || strings.TrimSpace(principal.TenantID)=="" {
		writeError(w,http.StatusUnauthorized,"unauthorized","authenticated tenant identity is required")
		return auth.Principal{},false
	}
	if err:=authz.Authorize(principal,action,principal.TenantID); err!=nil {
		writeError(w,http.StatusForbidden,"forbidden","the authenticated role is not permitted to perform this action")
		return auth.Principal{},false
	}
	return principal,true
}
