package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/hongroot/opscopilot/internal/auth"
	"github.com/hongroot/opscopilot/internal/authz"
)

const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
	ApprovalExpired  = "expired"
)

var ErrApprovalNotFound = errors.New("approval not found")
var ErrApprovalConflict = errors.New("approval is no longer pending")

type Approval struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id,omitempty"`
	TaskID          string    `json:"task_id"`
	Requester       string    `json:"requester_subject"`
	RiskLevel       string    `json:"risk_level"`
	Rationale       string    `json:"rationale"`
	Status          string    `json:"status"`
	Approver        string    `json:"approver_subject,omitempty"`
	DecisionReason  string    `json:"decision_reason,omitempty"`
	RequestedAt     time.Time `json:"requested_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	DecidedAt       *time.Time `json:"decided_at,omitempty"`
}

type ApprovalRepository interface {
	CreateApproval(context.Context, Approval) error
	GetApproval(context.Context, string, string) (Approval, error)
	DecideApproval(context.Context, string, string, string, string, string, time.Time) (Approval, error)
	ListApprovals(context.Context, string, string, int, int) ([]Approval, int, error)
}

// ChangeRisk is deliberately conservative: all infrastructure change tasks are
// high risk until a trusted resource-aware policy engine can prove otherwise.
// User-supplied task parameters never lower this classification.
func ChangeRisk(task TaskState) (string, error) {
	if task.Type != "change" {
		return "", errors.New("approval is only available for change tasks")
	}
	return "high", nil
}

func (h *HTTPHandler) requestApproval(w http.ResponseWriter, r *http.Request) {
	principal, ok := requireAction(w, r, authz.ActionApprovalRequest)
	if !ok { return }
	repo, ok := h.repository.(ApprovalRepository)
	if !ok { writeError(w, http.StatusServiceUnavailable, "approval_unavailable", "approval persistence is unavailable"); return }
	taskID := r.PathValue("id")
	task, err := h.repository.GetTask(r.Context(), principal.TenantID, taskID)
	if errors.Is(err, ErrTaskNotFound) { writeError(w, http.StatusNotFound, "task_not_found", "task was not found"); return }
	if err != nil { writeError(w, http.StatusServiceUnavailable, "task_unavailable", "could not load task"); return }
	risk, err := ChangeRisk(task)
	if err != nil { writeError(w, http.StatusUnprocessableEntity, "approval_not_required", err.Error()); return }
	var body struct { Rationale string `json:"rationale"` }
	if err := decodeApprovalJSON(w, r, &body); err != nil { writeError(w, http.StatusBadRequest, "invalid_json", "provide one valid JSON object"); return }
	body.Rationale = strings.TrimSpace(body.Rationale)
	if body.Rationale == "" || len(body.Rationale) > 2000 { writeError(w, http.StatusUnprocessableEntity, "invalid_rationale", "rationale is required and must be at most 2000 characters"); return }
	now := time.Now().UTC()
	approval := Approval{ID:newApprovalID(), TenantID:principal.TenantID, TaskID:taskID, Requester:principal.Subject, RiskLevel:risk, Rationale:body.Rationale, Status:ApprovalPending, RequestedAt:now, ExpiresAt:now.Add(30*time.Minute)}
	if err := repo.CreateApproval(r.Context(), approval); err != nil {
		writeError(w, http.StatusConflict, "approval_exists", "a pending approval already exists or the request conflicts")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"approval":approval, "execution_status":"not_executed"})
}

func (h *HTTPHandler) listApprovals(w http.ResponseWriter, r *http.Request) {
	principal, ok := requireAction(w, r, authz.ActionApprovalRead)
	if !ok { return }
	repo, ok := h.repository.(ApprovalRepository)
	if !ok { writeError(w, http.StatusServiceUnavailable, "approval_unavailable", "approval persistence is unavailable"); return }
	limit, offset := 25, 0
	var err error
	if raw:=r.URL.Query().Get("limit"); raw!="" { limit,err=strconv.Atoi(raw) }
	if err==nil { if raw:=r.URL.Query().Get("offset"); raw!="" { offset,err=strconv.Atoi(raw) } }
	if err!=nil || limit<1 || limit>100 || offset<0 { writeError(w,http.StatusBadRequest,"invalid_pagination","limit must be 1..100 and offset non-negative"); return }
	items,total,err:=repo.ListApprovals(r.Context(),principal.TenantID,r.URL.Query().Get("status"),limit,offset)
	if err!=nil { writeError(w,http.StatusServiceUnavailable,"approval_list_unavailable","could not load approvals"); return }
	writeJSON(w,http.StatusOK,map[string]any{"approvals":items,"total":total,"limit":limit,"offset":offset})
}

func (h *HTTPHandler) decideApproval(w http.ResponseWriter, r *http.Request) {
	principal, ok := requireAction(w, r, authz.ActionApprovalDecide)
	if !ok { return }
	repo, ok := h.repository.(ApprovalRepository)
	if !ok { writeError(w,http.StatusServiceUnavailable,"approval_unavailable","approval persistence is unavailable"); return }
	var body struct { Decision string `json:"decision"`; Reason string `json:"reason"` }
	if err:=decodeApprovalJSON(w,r,&body); err!=nil { writeError(w,http.StatusBadRequest,"invalid_json","provide one valid JSON object"); return }
	body.Decision=strings.ToLower(strings.TrimSpace(body.Decision)); body.Reason=strings.TrimSpace(body.Reason)
	if (body.Decision!="approve" && body.Decision!="reject") || body.Reason=="" || len(body.Reason)>2000 {
		writeError(w,http.StatusUnprocessableEntity,"invalid_decision","decision must be approve or reject and reason is required (max 2000 characters)"); return
	}
	approval,err:=repo.GetApproval(r.Context(),principal.TenantID,r.PathValue("id"))
	if errors.Is(err,ErrApprovalNotFound) { writeError(w,http.StatusNotFound,"approval_not_found","approval was not found"); return }
	if err!=nil { writeError(w,http.StatusServiceUnavailable,"approval_unavailable","could not load approval"); return }
	if approval.Requester==principal.Subject { writeError(w,http.StatusForbidden,"self_approval_forbidden","requesters cannot approve or reject their own change"); return }
	status:=ApprovalApproved
	if body.Decision=="reject" { status=ApprovalRejected }
	updated,err:=repo.DecideApproval(r.Context(),principal.TenantID,approval.ID,principal.Subject,status,body.Reason,time.Now().UTC())
	if errors.Is(err,ErrApprovalConflict) { writeError(w,http.StatusConflict,"approval_not_pending","approval is expired or already decided"); return }
	if errors.Is(err,ErrApprovalNotFound) { writeError(w,http.StatusNotFound,"approval_not_found","approval was not found"); return }
	if err!=nil { writeError(w,http.StatusServiceUnavailable,"approval_update_failed","could not record approval decision"); return }
	writeJSON(w,http.StatusOK,map[string]any{"approval":updated,"execution_status":"not_executed"})
}

func decodeApprovalJSON(w http.ResponseWriter,r *http.Request,dst any) error {
	r.Body=http.MaxBytesReader(w,r.Body,16*1024)
	decoder:=json.NewDecoder(r.Body); decoder.DisallowUnknownFields()
	if err:=decoder.Decode(dst); err!=nil{return err}
	var trailing any
	if err:=decoder.Decode(&trailing); err==nil{return errors.New("multiple JSON values")}
	return nil
}

func newApprovalID() string {
	var raw [16]byte
	if _,err:=rand.Read(raw[:]); err!=nil{return time.Now().UTC().Format("20060102150405.000000000")}
	return hex.EncodeToString(raw[:])
}

var _ = auth.Principal{}
