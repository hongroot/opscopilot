package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hongroot/opscopilot/internal/authz"
	"github.com/hongroot/opscopilot/internal/policy"
)

var ErrPolicyNotFound = errors.New("policy rule not found")

type PolicyRepository interface {
	CreatePolicy(context.Context, policy.Rule) error
	ListPolicies(context.Context, string, bool, int, int) ([]policy.Rule, int, error)
	DisablePolicy(context.Context, string, string, time.Time) error
}

func (h *HTTPHandler) createPolicy(w http.ResponseWriter,r *http.Request) {
	principal,ok:=requireAction(w,r,authz.ActionPolicyWrite);if !ok{return}
	repo,ok:=h.repository.(PolicyRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"policy_unavailable","policy persistence is unavailable");return}
	var body struct {
		Name string `json:"name"`
		Action string `json:"action"`
		Effect policy.Effect `json:"effect"`
		Priority int `json:"priority"`
		SubjectRoles []string `json:"subject_roles"`
		ProjectID string `json:"project_id"`
		Environment string `json:"environment"`
		ClusterID string `json:"cluster_id"`
		ResourceKind string `json:"resource_kind"`
		ResourceName string `json:"resource_name"`
		RequiredLabels map[string]string `json:"required_labels"`
	}
	if err:=decodeApprovalJSON(w,r,&body);err!=nil{writeError(w,http.StatusBadRequest,"invalid_json","provide one valid JSON object");return}
	rule:=policy.Rule{ID:newApprovalID(),TenantID:principal.TenantID,Name:strings.TrimSpace(body.Name),Action:strings.TrimSpace(body.Action),Effect:body.Effect,Priority:body.Priority,SubjectRoles:body.SubjectRoles,ProjectID:strings.TrimSpace(body.ProjectID),Environment:strings.TrimSpace(body.Environment),ClusterID:strings.TrimSpace(body.ClusterID),ResourceKind:strings.TrimSpace(body.ResourceKind),ResourceName:strings.TrimSpace(body.ResourceName),RequiredLabels:body.RequiredLabels,Enabled:true,CreatedBy:principal.Subject}
	if err:=policy.ValidateRule(rule);err!=nil{writeError(w,http.StatusUnprocessableEntity,"invalid_policy",err.Error());return}
	if err:=repo.CreatePolicy(r.Context(),rule);err!=nil{writeError(w,http.StatusServiceUnavailable,"policy_persist_failed","could not persist policy rule");return}
	writeJSON(w,http.StatusCreated,map[string]any{"policy":rule})
}

func (h *HTTPHandler) listPolicies(w http.ResponseWriter,r *http.Request) {
	principal,ok:=requireAction(w,r,authz.ActionPolicyRead);if !ok{return}
	repo,ok:=h.repository.(PolicyRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"policy_unavailable","policy persistence is unavailable");return}
	limit,offset:=25,0
	var err error
	if raw:=r.URL.Query().Get("limit");raw!=""{limit,err=strconv.Atoi(raw)}
	if err==nil{if raw:=r.URL.Query().Get("offset");raw!=""{offset,err=strconv.Atoi(raw)}}
	if err!=nil||limit<1||limit>100||offset<0{writeError(w,http.StatusBadRequest,"invalid_pagination","limit must be 1..100 and offset non-negative");return}
	includeDisabled:=r.URL.Query().Get("include_disabled")=="true"
	items,total,err:=repo.ListPolicies(r.Context(),principal.TenantID,includeDisabled,limit,offset)
	if err!=nil{writeError(w,http.StatusServiceUnavailable,"policy_list_unavailable","could not load policy rules");return}
	writeJSON(w,http.StatusOK,map[string]any{"policies":items,"total":total,"limit":limit,"offset":offset})
}

func (h *HTTPHandler) disablePolicy(w http.ResponseWriter,r *http.Request) {
	principal,ok:=requireAction(w,r,authz.ActionPolicyWrite);if !ok{return}
	repo,ok:=h.repository.(PolicyRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"policy_unavailable","policy persistence is unavailable");return}
	if err:=repo.DisablePolicy(r.Context(),principal.TenantID,r.PathValue("id"),time.Now().UTC());errors.Is(err,ErrPolicyNotFound){writeError(w,http.StatusNotFound,"policy_not_found","policy rule was not found or is already disabled");return}else if err!=nil{writeError(w,http.StatusServiceUnavailable,"policy_disable_failed","could not disable policy rule");return}
	writeJSON(w,http.StatusOK,map[string]string{"id":r.PathValue("id"),"status":"disabled"})
}

func (h *HTTPHandler) previewPolicy(w http.ResponseWriter,r *http.Request) {
	principal,ok:=requireAction(w,r,authz.ActionPolicyEvaluate);if !ok{return}
	repo,ok:=h.repository.(PolicyRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"policy_unavailable","policy persistence is unavailable");return}
	var body struct {
		Action string `json:"action"`
		ProjectID string `json:"project_id"`
		Environment string `json:"environment"`
		ClusterID string `json:"cluster_id"`
		ResourceKind string `json:"resource_kind"`
		ResourceName string `json:"resource_name"`
		ResourceLabels map[string]string `json:"resource_labels"`
	}
	if err:=decodeApprovalJSON(w,r,&body);err!=nil{writeError(w,http.StatusBadRequest,"invalid_json","provide one valid JSON object");return}
	rules,total,err:=repo.ListPolicies(r.Context(),principal.TenantID,false,1000,0)
	if err!=nil{writeError(w,http.StatusServiceUnavailable,"policy_list_unavailable","could not load policy rules");return}
	if total>len(rules){writeError(w,http.StatusServiceUnavailable,"policy_set_too_large","policy set exceeds safe preview limit; decision denied");return}
	attrs:=policy.Attributes{TenantID:principal.TenantID,Subject:principal.Subject,Roles:principal.Roles,ProjectID:body.ProjectID,Environment:body.Environment,ClusterID:body.ClusterID,ResourceKind:body.ResourceKind,ResourceName:body.ResourceName,ResourceLabels:body.ResourceLabels}
	decision:=policy.Evaluate(rules,attrs,body.Action)
	writeJSON(w,http.StatusOK,map[string]any{"decision":decision,"advisory_only":true,"trusted_resource_context":false,"execution_authorized":false})
}
