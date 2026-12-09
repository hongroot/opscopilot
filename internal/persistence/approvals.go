package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
)

func (p *Postgres) CreateApproval(ctx context.Context,a app.Approval) error {
	if a.ID==""||a.TenantID==""||a.TaskID==""||a.Requester==""||a.Rationale==""||a.PlanDigest==""||a.ExpiresAt.IsZero() {
		return errors.New("approval identity, tenant, task, requester, plan digest, rationale and expiry are required")
	}
	tx,err:=p.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
	var currentDigest string
	err=tx.QueryRowContext(ctx,`SELECT plan_digest FROM tasks WHERE tenant_id=$1 AND id=$2 FOR SHARE`,a.TenantID,a.TaskID).Scan(&currentDigest)
	if errors.Is(err,sql.ErrNoRows){return app.ErrTaskNotFound};if err!=nil{return err}
	if currentDigest==""||currentDigest!=a.PlanDigest{return app.ErrApprovalPlanChanged}
	_,err=tx.ExecContext(ctx,`INSERT INTO task_approvals(id,tenant_id,task_id,requester_subject,risk_level,risk_tier,plan_digest,rationale,status,requested_at,expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		a.ID,a.TenantID,a.TaskID,a.Requester,a.RiskLevel,a.RiskTier,a.PlanDigest,a.Rationale,a.Status,a.RequestedAt,a.ExpiresAt)
	if err!=nil{return err}
	return tx.Commit()
}

func (p *Postgres) GetApproval(ctx context.Context,tenantID,id string)(app.Approval,error){
	var a app.Approval;var decided sql.NullTime
	err:=p.db.QueryRowContext(ctx,`SELECT id,tenant_id,task_id,requester_subject,risk_level,risk_tier,plan_digest,rationale,status,
		COALESCE(approver_subject,''),COALESCE(decision_reason,''),requested_at,expires_at,decided_at
		FROM task_approvals WHERE tenant_id=$1 AND id=$2`,tenantID,id).Scan(
		&a.ID,&a.TenantID,&a.TaskID,&a.Requester,&a.RiskLevel,&a.RiskTier,&a.PlanDigest,&a.Rationale,&a.Status,
		&a.Approver,&a.DecisionReason,&a.RequestedAt,&a.ExpiresAt,&decided)
	if errors.Is(err,sql.ErrNoRows){return a,app.ErrApprovalNotFound};if err!=nil{return a,err}
	if decided.Valid{a.DecidedAt=&decided.Time}
	if a.Status==app.ApprovalPending&&!time.Now().UTC().Before(a.ExpiresAt){
		res,err:=p.db.ExecContext(ctx,`UPDATE task_approvals SET status='expired',decided_at=now(),decision_reason='approval expired'
			WHERE tenant_id=$1 AND id=$2 AND status='pending' AND expires_at<=now()`,tenantID,id)
		if err!=nil{return a,err}
		n,err:=res.RowsAffected();if err!=nil{return a,err}
		if n==1{a.Status=app.ApprovalExpired;now:=time.Now().UTC();a.DecidedAt=&now;a.DecisionReason="approval expired"}else{
			err=p.db.QueryRowContext(ctx,`SELECT status,COALESCE(approver_subject,''),COALESCE(decision_reason,''),decided_at
				FROM task_approvals WHERE tenant_id=$1 AND id=$2`,tenantID,id).Scan(&a.Status,&a.Approver,&a.DecisionReason,&decided)
			if err!=nil{return a,err};if decided.Valid{a.DecidedAt=&decided.Time}
		}
	}
	return a,nil
}

func (p *Postgres) DecideApproval(ctx context.Context,tenantID,id,approver,status,reason,currentPlanDigest string,now time.Time)(app.Approval,error){
	tx,err:=p.db.BeginTx(ctx,nil);if err!=nil{return app.Approval{},err};defer tx.Rollback()
	var a app.Approval
	err=tx.QueryRowContext(ctx,`SELECT id,tenant_id,task_id,requester_subject,risk_level,risk_tier,plan_digest,rationale,status,requested_at,expires_at
		FROM task_approvals WHERE tenant_id=$1 AND id=$2 FOR UPDATE`,tenantID,id).Scan(
		&a.ID,&a.TenantID,&a.TaskID,&a.Requester,&a.RiskLevel,&a.RiskTier,&a.PlanDigest,&a.Rationale,&a.Status,&a.RequestedAt,&a.ExpiresAt)
	if errors.Is(err,sql.ErrNoRows){return a,app.ErrApprovalNotFound};if err!=nil{return a,err}
	if a.Status!=app.ApprovalPending{return a,app.ErrApprovalConflict}
	var persistedDigest string
	err=tx.QueryRowContext(ctx,`SELECT plan_digest FROM tasks WHERE tenant_id=$1 AND id=$2 FOR SHARE`,tenantID,a.TaskID).Scan(&persistedDigest)
	if errors.Is(err,sql.ErrNoRows){return a,app.ErrTaskNotFound};if err!=nil{return a,err}
	if persistedDigest==""||persistedDigest!=a.PlanDigest||currentPlanDigest!=a.PlanDigest{return a,app.ErrApprovalPlanChanged}
	if !now.Before(a.ExpiresAt){
		_,err=tx.ExecContext(ctx,`UPDATE task_approvals SET status='expired',decided_at=$3,decision_reason='approval expired' WHERE tenant_id=$1 AND id=$2`,tenantID,id,now)
		if err!=nil{return a,err};if err=tx.Commit();err!=nil{return a,err};return a,app.ErrApprovalConflict
	}
	if approver==a.Requester{return a,errors.New("requester cannot approve own change")}
	if status!=app.ApprovalApproved&&status!=app.ApprovalRejected{return a,errors.New("invalid approval decision")}
	_,err=tx.ExecContext(ctx,`UPDATE task_approvals SET status=$3,approver_subject=$4,decision_reason=$5,decided_at=$6 WHERE tenant_id=$1 AND id=$2`,tenantID,id,status,approver,reason,now)
	if err!=nil{return a,err}
	a.Status=status;a.Approver=approver;a.DecisionReason=reason;a.DecidedAt=&now
	if err=tx.Commit();err!=nil{return a,err}
	return a,nil
}

func (p *Postgres) ListApprovals(ctx context.Context,tenantID,status string,limit,offset int)([]app.Approval,int,error){
	var total int
	if err:=p.db.QueryRowContext(ctx,`SELECT count(*) FROM task_approvals WHERE tenant_id=$1 AND ($2='' OR status=$2)`,tenantID,status).Scan(&total);err!=nil{return nil,0,err}
	rows,err:=p.db.QueryContext(ctx,`SELECT id,tenant_id,task_id,requester_subject,risk_level,risk_tier,plan_digest,rationale,status,
		COALESCE(approver_subject,''),COALESCE(decision_reason,''),requested_at,expires_at,decided_at
		FROM task_approvals WHERE tenant_id=$1 AND ($2='' OR status=$2)
		ORDER BY requested_at DESC LIMIT $3 OFFSET $4`,tenantID,status,limit,offset)
	if err!=nil{return nil,0,err};defer rows.Close()
	items:=make([]app.Approval,0)
	for rows.Next(){
		var a app.Approval;var decided sql.NullTime
		if err:=rows.Scan(&a.ID,&a.TenantID,&a.TaskID,&a.Requester,&a.RiskLevel,&a.RiskTier,&a.PlanDigest,&a.Rationale,&a.Status,&a.Approver,&a.DecisionReason,&a.RequestedAt,&a.ExpiresAt,&decided);err!=nil{return nil,0,err}
		if decided.Valid{a.DecidedAt=&decided.Time};items=append(items,a)
	}
	return items,total,rows.Err()
}
