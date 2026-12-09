package policy

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type Effect string

const (
	EffectAllow Effect = "allow"
	EffectDeny  Effect = "deny"
)

var actionPattern = regexp.MustCompile(`^[a-z][a-z0-9:_-]{1,127}$`)

type Rule struct {
	ID             string            `json:"id"`
	TenantID       string            `json:"tenant_id,omitempty"`
	Name           string            `json:"name"`
	Action         string            `json:"action"`
	Effect         Effect            `json:"effect"`
	Priority       int               `json:"priority"`
	SubjectRoles   []string          `json:"subject_roles,omitempty"`
	ProjectID      string            `json:"project_id,omitempty"`
	Environment    string            `json:"environment,omitempty"`
	ClusterID      string            `json:"cluster_id,omitempty"`
	ResourceKind   string            `json:"resource_kind,omitempty"`
	ResourceName   string            `json:"resource_name,omitempty"`
	RequiredLabels map[string]string `json:"required_labels,omitempty"`
	Enabled        bool              `json:"enabled"`
	Version        int               `json:"version,omitempty"`
	CreatedBy      string            `json:"created_by,omitempty"`
}

type Attributes struct {
	TenantID      string
	Subject       string
	Roles         []string
	ProjectID     string
	Environment   string
	ClusterID     string
	ResourceKind  string
	ResourceName  string
	ResourceLabels map[string]string
}

type Decision struct {
	Allowed       bool   `json:"allowed"`
	Reason        string `json:"reason"`
	MatchedRuleID string `json:"matched_rule_id,omitempty"`
}

func ValidateRule(rule Rule) error {
	if strings.TrimSpace(rule.Name)=="" || len(rule.Name)>120 { return errors.New("policy name is required and must be at most 120 characters") }
	if !actionPattern.MatchString(rule.Action) { return errors.New("policy action must be a specific action identifier") }
	if rule.Effect!=EffectAllow && rule.Effect!=EffectDeny { return errors.New("policy effect must be allow or deny") }
	if rule.Priority<0 || rule.Priority>1000 { return errors.New("policy priority must be between 0 and 1000") }
	if len(rule.SubjectRoles)>20 || len(rule.RequiredLabels)>50 { return errors.New("policy selectors exceed supported limits") }
	if rule.Effect==EffectAllow && len(rule.SubjectRoles)==0 && rule.ProjectID=="" && rule.Environment=="" && rule.ClusterID=="" && rule.ResourceKind=="" && rule.ResourceName=="" && len(rule.RequiredLabels)==0 {
		return errors.New("allow policies must constrain at least one subject or resource attribute")
	}
	for _,role:=range rule.SubjectRoles { if strings.TrimSpace(role)=="" || len(role)>128 { return errors.New("subject roles must be non-empty and at most 128 characters") } }
	for key,value:=range rule.RequiredLabels { if strings.TrimSpace(key)=="" || len(key)>253 || len(value)>1024 { return fmt.Errorf("invalid required label %q",key) } }
	for _,v:=range []string{rule.ProjectID,rule.Environment,rule.ClusterID,rule.ResourceKind,rule.ResourceName} { if len(v)>256 { return errors.New("resource selector values must be at most 256 characters") } }
	return nil
}

// Evaluate applies tenant isolation first, then explicit-deny precedence, then
// the highest-priority matching allow. Missing or ambiguous policy always denies.
func Evaluate(rules []Rule, attrs Attributes, action string) Decision {
	if strings.TrimSpace(attrs.TenantID)=="" || strings.TrimSpace(attrs.Subject)=="" {
		return Decision{Allowed:false,Reason:"authenticated tenant and subject are required"}
	}
	if !actionPattern.MatchString(action) {
		return Decision{Allowed:false,Reason:"invalid action"}
	}
	matches:=make([]Rule,0)
	for _,rule:=range rules {
		if !rule.Enabled || rule.TenantID!=attrs.TenantID || rule.Action!=action || !matchesAttributes(rule,attrs) { continue }
		matches=append(matches,rule)
	}
	for _,rule:=range matches {
		if rule.Effect==EffectDeny {
			return Decision{Allowed:false,Reason:"explicit deny policy matched",MatchedRuleID:rule.ID}
		}
	}
	allows:=make([]Rule,0)
	for _,rule:=range matches { if rule.Effect==EffectAllow { allows=append(allows,rule) } }
	if len(allows)==0 { return Decision{Allowed:false,Reason:"no matching allow policy"} }
	sort.Slice(allows,func(i,j int)bool{
		if allows[i].Priority==allows[j].Priority { return allows[i].ID<allows[j].ID }
		return allows[i].Priority>allows[j].Priority
	})
	return Decision{Allowed:true,Reason:"matching allow policy",MatchedRuleID:allows[0].ID}
}

func matchesAttributes(rule Rule,attrs Attributes) bool {
	if rule.ProjectID!="" && rule.ProjectID!=attrs.ProjectID{return false}
	if rule.Environment!="" && rule.Environment!=attrs.Environment{return false}
	if rule.ClusterID!="" && rule.ClusterID!=attrs.ClusterID{return false}
	if rule.ResourceKind!="" && rule.ResourceKind!=attrs.ResourceKind{return false}
	if rule.ResourceName!="" && rule.ResourceName!=attrs.ResourceName{return false}
	if len(rule.SubjectRoles)>0 {
		found:=false
		for _,required:=range rule.SubjectRoles { for _,actual:=range attrs.Roles { if strings.EqualFold(strings.TrimSpace(required),strings.TrimSpace(actual)){found=true;break} }; if found{break} }
		if !found{return false}
	}
	for key,value:=range rule.RequiredLabels { if attrs.ResourceLabels[key]!=value{return false} }
	return true
}
