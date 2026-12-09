package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
)

func (p *Postgres) ListAuditEvents(ctx context.Context,tenantID string,afterID int64,limit int)([]app.AuditEvent,error){
	rows,err:=p.db.QueryContext(ctx,`SELECT id,tenant_id,actor_subject,action,outcome,http_status,resource_path,previous_hash,event_hash,created_at,canonical_payload
		FROM audit_events WHERE tenant_id=$1 AND id>$2 ORDER BY id ASC LIMIT $3`,tenantID,afterID,limit)
	if err!=nil{return nil,err};defer rows.Close()
	items:=make([]app.AuditEvent,0)
	for rows.Next(){
		var event app.AuditEvent
		if err:=rows.Scan(&event.ID,&event.TenantID,&event.ActorSubject,&event.Action,&event.Outcome,&event.HTTPStatus,&event.ResourcePath,&event.PreviousHash,&event.EventHash,&event.CreatedAt,&event.CanonicalPayload);err!=nil{return nil,err}
		items=append(items,event)
	}
	return items,rows.Err()
}

func (p *Postgres) VerifyAuditChain(ctx context.Context,tenantID string)(app.AuditVerification,error){
	rows,err:=p.db.QueryContext(ctx,`SELECT id,tenant_id,actor_subject,action,outcome,http_status,resource_path,previous_hash,event_hash,created_at,canonical_payload
		FROM audit_events WHERE tenant_id=$1 ORDER BY id ASC`,tenantID)
	if err!=nil{return app.AuditVerification{},err};defer rows.Close()
	result:=app.AuditVerification{Valid:true,ChainLinked:true,VerifiedAt:time.Now().UTC()}
	previous:=""
	for rows.Next(){
		var event app.AuditEvent
		if err:=rows.Scan(&event.ID,&event.TenantID,&event.ActorSubject,&event.Action,&event.Outcome,&event.HTTPStatus,&event.ResourcePath,&event.PreviousHash,&event.EventHash,&event.CreatedAt,&event.CanonicalPayload);err!=nil{return result,err}
		result.EventCount++
		verifyErr:=app.VerifyAuditEvent(event,previous)
		if verifyErr!=nil{
			if errors.Is(verifyErr,app.ErrAuditCanonicalPayloadUnavailable){
				result.LegacyUnverifiableCount++
				if result.FirstUnverifiableID==0{result.FirstUnverifiableID=event.ID}
			}else{
				result.Valid=false;result.ChainLinked=false;result.FirstInvalidID=event.ID;result.Reason=verifyErr.Error();result.FinalHash=previous
				return result,nil
			}
		}
		previous=event.EventHash
	}
	if err:=rows.Err();err!=nil{return result,err}
	result.FinalHash=previous
	if result.LegacyUnverifiableCount>0{
		result.Valid=false
		result.Reason="legacy audit events lack stored canonical payload; their hashes cannot be independently recomputed"
	}
	return result,nil
}
