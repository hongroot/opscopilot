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
	var a app.Approval;var decided,revoked sql.NullTime
	err:=p.db.QueryRowContext(ctx,`SELECT a.id,a.tenant_id,a.task_id,a.requester_subject,a.risk_level,a.risk_tier,a.plan_digest,a.rationale,
		CASE WHEN r.approval_id IS NOT NULL THEN 'revoked' WHEN a.status IN ('pending','approved') AND a.expires_at<=now() THEN 'expired' ELSE a.status END,
		COALESCE(a.approver_subject,''),COALESCE(a.decision_reason,''),a.requested_at,a.expires_at,a.decided_at,
		COALESCE(r.revoked_by_subject,''),COALESCE(r.reason,''),r.revoked_at
		FROM task_approvals a LEFT JOIN approval_revocations r ON r.approval_id=a.id AND r.tenant_id=a.tenant_id
		WHERE a.tenant_id=$1 AND a.id=$2`,tenantID,id).Scan(
		&a.ID,&a.TenantID,&a.TaskID,&a.Requester,&a.RiskLevel,&a.RiskTier,&a.PlanDigest,&a.Rationale,&a.Status,
		&a.Approver,&a.DecisionReason,&a.RequestedAt,&a.ExpiresAt,&decided,&a.RevokedBy,&a.RevocationReason,&revoked)
	if errors.Is(err,sql.ErrNoRows){return a,app.ErrApprovalNotFound};if err!=nil{return a,err}
	if decided.Valid{a.DecidedAt=&decided.Time};if revoked.Valid{a.RevokedAt=&revoked.Time}
	if a.Status==app.ApprovalPending&&!time.Now().UTC().Before(a.ExpiresAt){
		res,err:=p.db.ExecContext(ctx,`UPDATE task_approvals SET status='expired',decided_at=now(),decision_reason='approval expired'
			WHERE tenant_id=$1 AND id=$2 AND status='pending' AND expires_at<=now()`,tenantID,id)
		if err!=nil{return a,err}
		n,err:=res.RowsAffected();if err!=nil{return a,err}
		if n==1{a.Status=app.ApprovalExpired;now:=time.Now().UTC();a.DecidedAt=&now;a.DecisionReason="approval expired"}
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

func (p *Postgres) RevokeApproval(ctx context.Context,tenantID,id,actor,reason string,now time.Time)error{
	if tenantID==""||id==""||actor==""||reason==""{return errors.New("tenant, approval, actor and reason are required")}
	tx,err:=p.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
	var status string;var expires time.Time
	err=tx.QueryRowContext(ctx,`SELECT status,expires_at FROM task_approvals WHERE tenant_id=$1 AND id=$2 FOR UPDATE`,tenantID,id).Scan(&status,&expires)
	if errors.Is(err,sql.ErrNoRows){return app.ErrApprovalNotFound};if err!=nil{return err}
	if status!=app.ApprovalApproved||!now.Before(expires){return app.ErrApprovalNotRevocable}
	res,err:=tx.ExecContext(ctx,`INSERT INTO approval_revocations(approval_id,tenant_id,revoked_by_subject,reason,revoked_at)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(approval_id) DO NOTHING`,id,tenantID,actor,reason,now)
	if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return app.ErrApprovalNotRevocable}
	return tx.Commit()
}

func (p *Postgres) ListApprovals(ctx context.Context,tenantID,status string,limit,offset int)([]app.Approval,int,error){
	statusExpr:=`CASE WHEN r.approval_id IS NOT NULL THEN 'revoked' WHEN a.status='approved' AND a.expires_at<=now() THEN 'expired' ELSE a.status END`
	countQuery:=`SELECT count(*) FROM task_approvals a LEFT JOIN approval_revocations r ON r.approval_id=a.id AND r.tenant_id=a.tenant_id WHERE a.tenant_id=$1 AND ($2='' OR `+statusExpr+`=$2)`
	var total int
	if err:=p.db.QueryRowContext(ctx,countQuery,tenantID,status).Scan(&total);err!=nil{return nil,0,err}
	query:=`SELECT a.id,a.tenant_id,a.task_id,a.requester_subject,a.risk_level,a.risk_tier,a.plan_digest,a.rationale,`+statusExpr+`,
		COALESCE(a.approver_subject,''),COALESCE(a.decision_reason,''),a.requested_at,a.expires_at,a.decided_at,
		COALESCE(r.revoked_by_subject,''),COALESCE(r.reason,''),r.revoked_at
		FROM task_approvals a LEFT JOIN approval_revocations r ON r.approval_id=a.id AND r.tenant_id=a.tenant_id
		WHERE a.tenant_id=$1 AND ($2='' OR `+statusExpr+`=$2)
		ORDER BY a.requested_at DESC LIMIT $3 OFFSET $4`
	rows,err:=p.db.QueryContext(ctx,query,tenantID,status,limit,offset)
	if err!=nil{return nil,0,err};defer rows.Close()
	items:=make([]app.Approval,0)
	for rows.Next(){
		var a app.Approval;var decided,revoked sql.NullTime
		if err:=rows.Scan(&a.ID,&a.TenantID,&a.TaskID,&a.Requester,&a.RiskLevel,&a.RiskTier,&a.PlanDigest,&a.Rationale,&a.Status,
			&a.Approver,&a.DecisionReason,&a.RequestedAt,&a.ExpiresAt,&decided,&a.RevokedBy,&a.RevocationReason,&revoked);err!=nil{return nil,0,err}
		if decided.Valid{a.DecidedAt=&decided.Time};if revoked.Valid{a.RevokedAt=&revoked.Time}
		items=append(items,a)
	}
	return items,total,rows.Err()
}
