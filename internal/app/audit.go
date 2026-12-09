package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/hongroot/opscopilot/internal/auth"
)

type AuditEvent struct {
	ID int64 `json:"id,omitempty"`
	TenantID string `json:"tenant_id"`
	ActorSubject string `json:"actor_subject"`
	Action string `json:"action"`
	Outcome string `json:"outcome"`
	HTTPStatus int `json:"http_status"`
	ResourcePath string `json:"resource_path"`
	PreviousHash string `json:"previous_hash"`
	EventHash string `json:"event_hash"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditVerification struct {
	Valid bool `json:"valid"`
	EventCount int64 `json:"event_count"`
	FirstInvalidID int64 `json:"first_invalid_id,omitempty"`
	Reason string `json:"reason,omitempty"`
	FinalHash string `json:"final_hash,omitempty"`
	VerifiedAt time.Time `json:"verified_at"`
}

type AuditRepository interface {
	AppendAudit(context.Context, AuditEvent) error
}

type AuditQueryRepository interface {
	ListAuditEvents(context.Context,string,int64,int)([]AuditEvent,error)
	VerifyAuditChain(context.Context,string)(AuditVerification,error)
}

// ComputeAuditEventHash is shared by append and verification paths so both use
// exactly the same canonical event representation.
func ComputeAuditEventHash(event AuditEvent)(string,error){
	canonical,err:=json.Marshal(struct{
		TenantID string `json:"tenant_id"`
		ActorSubject string `json:"actor_subject"`
		Action string `json:"action"`
		Outcome string `json:"outcome"`
		HTTPStatus int `json:"http_status"`
		ResourcePath string `json:"resource_path"`
		PreviousHash string `json:"previous_hash"`
		CreatedAt time.Time `json:"created_at"`
	}{event.TenantID,event.ActorSubject,event.Action,event.Outcome,event.HTTPStatus,event.ResourcePath,event.PreviousHash,event.CreatedAt})
	if err!=nil{return "",err}
	sum:=sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]),nil
}

func VerifyAuditEvent(event AuditEvent,expectedPrevious string)error{
	if event.PreviousHash!=expectedPrevious{return fmt.Errorf("previous hash mismatch")}
	expected,err:=ComputeAuditEventHash(event);if err!=nil{return err}
	if event.EventHash!=expected{return fmt.Errorf("event hash mismatch")}
	return nil
}

func VerifyAuditChain(events []AuditEvent)AuditVerification{
	result:=AuditVerification{Valid:true,VerifiedAt:time.Now().UTC()}
	previous:=""
	for _,event:=range events{
		result.EventCount++
		if err:=VerifyAuditEvent(event,previous);err!=nil{
			result.Valid=false;result.FirstInvalidID=event.ID;result.Reason=err.Error();result.FinalHash=previous
			return result
		}
		previous=event.EventHash
	}
	result.FinalHash=previous
	return result
}

func auditRequests(next http.Handler, repository AuditRepository) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		principal,ok:=auth.FromContext(r.Context())
		if !ok||principal.TenantID==""||principal.Subject==""||r.URL.Path!="/healthz"&&!strings.HasPrefix(r.URL.Path,"/api/v1/"){
			next.ServeHTTP(w,r);return
		}
		event:=AuditEvent{TenantID:principal.TenantID,ActorSubject:principal.Subject,Action:fmt.Sprintf("%s %s",r.Method,r.URL.Path),Outcome:"attempt",ResourcePath:r.URL.Path,CreatedAt:time.Now().UTC()}
		if err:=repository.AppendAudit(r.Context(),event);err!=nil{
			writeError(w,http.StatusServiceUnavailable,"audit_unavailable","request was not processed because the audit ledger is unavailable");return
		}
		recorder:=&auditResponseWriter{ResponseWriter:w}
		next.ServeHTTP(recorder,r)
		status:=recorder.status;outcome:="success"
		if status==http.StatusForbidden||status==http.StatusUnauthorized{outcome="denied"}else if status>=400{outcome="error"}
		event.Outcome=outcome;event.HTTPStatus=status;event.CreatedAt=time.Now().UTC()
		outcomeCtx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
		_ = repository.AppendAudit(outcomeCtx,event)
	})
}

type auditResponseWriter struct { http.ResponseWriter; status int }
func (w *auditResponseWriter) WriteHeader(status int){if w.status==0{w.status=status};w.ResponseWriter.WriteHeader(status)}
func (w *auditResponseWriter) Write(p []byte)(int,error){if w.status==0{w.status=http.StatusOK};return w.ResponseWriter.Write(p)}
