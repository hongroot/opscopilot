package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
	"github.com/hongroot/opscopilot/internal/policy"
)

type policySelectors struct {
	ProjectID string `json:"project_id,omitempty"`
	Environment string `json:"environment,omitempty"`
	ClusterID string `json:"cluster_id,omitempty"`
	ResourceKind string `json:"resource_kind,omitempty"`
	ResourceName string `json:"resource_name,omitempty"`
	RequiredLabels map[string]string `json:"required_labels,omitempty"`
}

func (p *Postgres) CreatePolicy(ctx context.Context,rule policy.Rule) error {
	if rule.ID==""||rule.TenantID==""||rule.CreatedBy==""{return errors.New("policy identity, tenant and creator are required")}
	roles:=rule.SubjectRoles
	if roles==nil { roles=[]string{} }
	rolesJSON,err:=json.Marshal(roles)
	if err!=nil{return err}
	selectors,err:=json.Marshal(policySelectors{ProjectID:rule.ProjectID,Environment:rule.Environment,ClusterID:rule.ClusterID,ResourceKind:rule.ResourceKind,ResourceName:rule.ResourceName,RequiredLabels:rule.RequiredLabels})
	if err!=nil{return err}
	_,err=p.db.ExecContext(ctx,`INSERT INTO policy_rules(id,tenant_id,name,action,effect,priority,subject_roles,selectors,enabled,created_by,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		rule.ID,rule.TenantID,rule.Name,rule.Action,string(rule.Effect),rule.Priority,rolesJSON,selectors,rule.Enabled,rule.CreatedBy,time.Now().UTC())
	return err
}

func (p *Postgres) ListPolicies(ctx context.Context,tenantID string,includeDisabled bool,limit,offset int)([]policy.Rule,int,error){
	var total int
	if err:=p.db.QueryRowContext(ctx,`SELECT count(*) FROM policy_rules WHERE tenant_id=$1 AND ($2 OR enabled=TRUE)`,tenantID,includeDisabled).Scan(&total);err!=nil{return nil,0,err}
	rows,err:=p.db.QueryContext(ctx,`SELECT id,tenant_id,name,action,effect,priority,subject_roles,selectors,enabled,created_by
		FROM policy_rules WHERE tenant_id=$1 AND ($2 OR enabled=TRUE)
		ORDER BY priority DESC,created_at DESC LIMIT $3 OFFSET $4`,tenantID,includeDisabled,limit,offset)
	if err!=nil{return nil,0,err};defer rows.Close()
	items:=make([]policy.Rule,0)
	for rows.Next(){
		var rule policy.Rule;var effect string;var rolesJSON []byte;var selectors []byte
		if err:=rows.Scan(&rule.ID,&rule.TenantID,&rule.Name,&rule.Action,&effect,&rule.Priority,&rolesJSON,&selectors,&rule.Enabled,&rule.CreatedBy);err!=nil{return nil,0,err}
		rule.Effect=policy.Effect(effect)
		if err:=json.Unmarshal(rolesJSON,&rule.SubjectRoles);err!=nil{return nil,0,err}
		var fields policySelectors
		if err:=json.Unmarshal(selectors,&fields);err!=nil{return nil,0,err}
		rule.ProjectID=fields.ProjectID;rule.Environment=fields.Environment;rule.ClusterID=fields.ClusterID;rule.ResourceKind=fields.ResourceKind;rule.ResourceName=fields.ResourceName;rule.RequiredLabels=fields.RequiredLabels
		items=append(items,rule)
	}
	return items,total,rows.Err()
}

func (p *Postgres) DisablePolicy(ctx context.Context,tenantID,id string,at time.Time)error{
	res,err:=p.db.ExecContext(ctx,`UPDATE policy_rules SET enabled=FALSE,disabled_at=$3 WHERE tenant_id=$1 AND id=$2 AND enabled=TRUE`,tenantID,id,at)
	if err!=nil{return err}
	n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return app.ErrPolicyNotFound}
	return nil
}

