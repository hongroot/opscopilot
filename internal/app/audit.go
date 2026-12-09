package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/hongroot/opscopilot/internal/auth"
)

type AuditEvent struct {
	TenantID string
	ActorSubject string
	Action string
	Outcome string
	HTTPStatus int
	ResourcePath string
	PreviousHash string
	EventHash string
	CreatedAt time.Time
}

type AuditRepository interface {
	AppendAudit(context.Context, AuditEvent) error
}

type auditResponseWriter struct {
	http.ResponseWriter
	status int
}
func (w *auditResponseWriter) WriteHeader(status int) { if w.status==0 { w.status=status }; w.ResponseWriter.WriteHeader(status) }
func (w *auditResponseWriter) Write(p []byte)(int,error) { if w.status==0 { w.status=http.StatusOK }; return w.ResponseWriter.Write(p) }

func auditRequests(next http.Handler, repository AuditRepository) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		principal,ok:=auth.FromContext(r.Context())
		if !ok || principal.TenantID=="" || principal.Subject=="" || r.URL.Path!="/healthz" && !strings.HasPrefix(r.URL.Path,"/api/v1/") {
			next.ServeHTTP(w,r); return
		}
		event:=AuditEvent{TenantID:principal.TenantID,ActorSubject:principal.Subject,Action:fmt.Sprintf("%s %s",r.Method,r.URL.Path),Outcome:"attempt",ResourcePath:r.URL.Path,CreatedAt:time.Now().UTC()}
		if err:=repository.AppendAudit(r.Context(),event);err!=nil {
			writeError(w,http.StatusServiceUnavailable,"audit_unavailable","request was not processed because the audit ledger is unavailable");return
		}
		recorder:=&auditResponseWriter{ResponseWriter:w}
		next.ServeHTTP(recorder,r)
		status:=recorder.status
		outcome:="success"
		if status==http.StatusForbidden || status==http.StatusUnauthorized { outcome="denied" } else if status>=400 { outcome="error" }
		event.Outcome=outcome;event.HTTPStatus=status;event.CreatedAt=time.Now().UTC()
		// The durable attempt event is already recorded; a failed outcome append
		// cannot erase evidence that the operation was attempted.
		outcomeCtx,cancel:=context.WithTimeout(context.Background(),2*time.Second)
		defer cancel()
		_ = repository.AppendAudit(outcomeCtx,event)
	})
}
