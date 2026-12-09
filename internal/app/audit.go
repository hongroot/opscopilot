package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	CanonicalPayload string `json:"canonical_payload"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditVerification struct {
	Valid bool `json:"valid"`
	ChainLinked bool `json:"chain_linked"`
	LegacyUnverifiableCount int64 `json:"legacy_unverifiable_count"`
	EventCount int64 `json:"event_count"`
	FirstInvalidID int64 `json:"first_invalid_id,omitempty"`
	FirstUnverifiableID int64 `json:"first_unverifiable_id,omitempty"`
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
var ErrAuditCanonicalPayloadUnavailable = errors.New("legacy audit event has no stored canonical payload")

func CanonicalAuditPayload(event AuditEvent) (string, error) {
	canonical, err := json.Marshal(struct {
		TenantID string `json:"tenant_id"`
		ActorSubject string `json:"actor_subject"`
		Action string `json:"action"`
		Outcome string `json:"outcome"`
		HTTPStatus int `json:"http_status"`
		ResourcePath string `json:"resource_path"`
		PreviousHash string `json:"previous_hash"`
		CreatedAt time.Time `json:"created_at"`
	}{event.TenantID,event.ActorSubject,event.Action,event.Outcome,event.HTTPStatus,event.ResourcePath,event.PreviousHash,event.CreatedAt})
	return string(canonical), err
}

func ComputeAuditEventHash(event AuditEvent) (string, error) {
	payload, err := CanonicalAuditPayload(event)
	if err != nil { return "", err }
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:]), nil
}

func VerifyAuditEvent(event AuditEvent, expectedPrevious string) error {
	if event.PreviousHash != expectedPrevious { return fmt.Errorf("previous hash mismatch") }
	if event.CanonicalPayload == "" { return ErrAuditCanonicalPayloadUnavailable }
	sum := sha256.Sum256([]byte(event.CanonicalPayload))
	if hex.EncodeToString(sum[:]) != event.EventHash { return fmt.Errorf("event hash mismatch") }
	var canonical struct {
		TenantID string `json:"tenant_id"`
		ActorSubject string `json:"actor_subject"`
		Action string `json:"action"`
		Outcome string `json:"outcome"`
		HTTPStatus int `json:"http_status"`
		ResourcePath string `json:"resource_path"`
		PreviousHash string `json:"previous_hash"`
		CreatedAt time.Time `json:"created_at"`
	}
	if err := json.Unmarshal([]byte(event.CanonicalPayload), &canonical); err != nil { return fmt.Errorf("canonical payload is invalid JSON") }
	if canonical.TenantID != event.TenantID || canonical.ActorSubject != event.ActorSubject ||
		canonical.Action != event.Action || canonical.Outcome != event.Outcome ||
		canonical.HTTPStatus != event.HTTPStatus || canonical.ResourcePath != event.ResourcePath ||
		canonical.PreviousHash != event.PreviousHash ||
		!canonical.CreatedAt.UTC().Truncate(time.Microsecond).Equal(event.CreatedAt.UTC().Truncate(time.Microsecond)) {
		return fmt.Errorf("canonical payload does not match stored event columns")
	}
	return nil
}

func VerifyAuditChain(events []AuditEvent) AuditVerification {
	result := AuditVerification{Valid:true,ChainLinked:true,VerifiedAt:time.Now().UTC()}
	previous := ""
	for _, event := range events {
		result.EventCount++
		err := VerifyAuditEvent(event, previous)
		if err != nil {
			if errors.Is(err, ErrAuditCanonicalPayloadUnavailable) {
				result.LegacyUnverifiableCount++
				if result.FirstUnverifiableID == 0 { result.FirstUnverifiableID = event.ID }
			} else {
				result.Valid=false;result.ChainLinked=false;result.FirstInvalidID=event.ID;result.Reason=err.Error();result.FinalHash=previous
				return result
			}
		}
		previous=event.EventHash
	}
	result.FinalHash=previous
	if result.LegacyUnverifiableCount>0 {
		result.Valid=false
		result.Reason="legacy audit events lack stored canonical payload; their hashes cannot be independently recomputed"
	}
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
