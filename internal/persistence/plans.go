package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/hongroot/opscopilot/internal/app"
)

func (p *Postgres) GetTaskPlan(ctx context.Context,tenantID,taskID string)(app.TaskPlan,error){
	var plan app.TaskPlan
	var raw []byte
	err:=p.db.QueryRowContext(ctx,`SELECT tenant_id,id,task_type,description,parameters,plan_digest
		FROM tasks WHERE tenant_id=$1 AND id=$2`,tenantID,taskID).Scan(
		&plan.TenantID,&plan.TaskID,&plan.Type,&plan.Description,&raw,&plan.Digest)
	if errors.Is(err,sql.ErrNoRows){return plan,app.ErrTaskNotFound}
	if err!=nil{return plan,err}
	if err:=json.Unmarshal(raw,&plan.Parameters);err!=nil{return plan,app.ErrTaskPlanIntegrity}
	expected,err:=app.CanonicalTaskPlanDigest(app.TaskInput{TenantID:plan.TenantID,ID:plan.TaskID,Type:plan.Type,Description:plan.Description,Parameters:plan.Parameters})
	if err!=nil||plan.Digest==""||expected!=plan.Digest{return plan,app.ErrTaskPlanIntegrity}
	return plan,nil
}
