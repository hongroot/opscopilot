package policy

import "testing"

func TestEvaluateRequiresMatchingTenantScopedAllow(t *testing.T) {
	rules:=[]Rule{{ID:"allow-prod",TenantID:"tenant-a",Name:"prod operators",Action:"task:change",Effect:EffectAllow,Priority:10,SubjectRoles:[]string{"ops_operator"},Environment:"production",Enabled:true}}
	attrs:=Attributes{TenantID:"tenant-a",Subject:"user-1",Roles:[]string{"OPS_OPERATOR"},Environment:"production"}
	got:=Evaluate(rules,attrs,"task:change")
	if !got.Allowed||got.MatchedRuleID!="allow-prod"{t.Fatalf("unexpected allow decision: %#v",got)}
	attrs.TenantID="tenant-b"
	if got:=Evaluate(rules,attrs,"task:change");got.Allowed{t.Fatalf("cross-tenant policy matched: %#v",got)}
	attrs.TenantID="tenant-a";attrs.Environment="staging"
	if got:=Evaluate(rules,attrs,"task:change");got.Allowed{t.Fatalf("environment mismatch allowed: %#v",got)}
}

func TestExplicitDenyOverridesHigherPriorityAllow(t *testing.T) {
	rules:=[]Rule{
		{ID:"allow",TenantID:"t1",Name:"allow",Action:"k8s:deploy",Effect:EffectAllow,Priority:1000,SubjectRoles:[]string{"ops_operator"},Enabled:true},
		{ID:"deny",TenantID:"t1",Name:"deny prod",Action:"k8s:deploy",Effect:EffectDeny,Priority:1,Environment:"production",Enabled:true},
	}
	attrs:=Attributes{TenantID:"t1",Subject:"u1",Roles:[]string{"ops_operator"},Environment:"production"}
	got:=Evaluate(rules,attrs,"k8s:deploy")
	if got.Allowed||got.MatchedRuleID!="deny"{t.Fatalf("explicit deny did not win: %#v",got)}
}

func TestLabelSelectorsRequireAllLabels(t *testing.T) {
	rule:=Rule{ID:"gpu-prod",TenantID:"t1",Name:"GPU team",Action:"gpu:allocate",Effect:EffectAllow,RequiredLabels:map[string]string{"team":"ml","tier":"gold"},Enabled:true}
	attrs:=Attributes{TenantID:"t1",Subject:"u1",ResourceLabels:map[string]string{"team":"ml","tier":"gold","region":"sg"}}
	if !Evaluate([]Rule{rule},attrs,"gpu:allocate").Allowed{t.Fatal("matching label policy denied")}
	attrs.ResourceLabels["tier"]="silver"
	if Evaluate([]Rule{rule},attrs,"gpu:allocate").Allowed{t.Fatal("label mismatch allowed")}
}

func TestValidateRuleRejectsUnscopedAllowAndWildcards(t *testing.T) {
	tests:=[]Rule{
		{ID:"1",Name:"broad",Action:"*",Effect:EffectAllow},
		{ID:"2",Name:"broad",Action:"k8s:delete",Effect:EffectAllow},
		{ID:"3",Name:"invalid effect",Action:"k8s:read",Effect:"maybe",SubjectRoles:[]string{"ops_viewer"}},
		{ID:"4",Name:"bad priority",Action:"k8s:read",Effect:EffectDeny,Priority:1001},
	}
	for _,rule:=range tests{if err:=ValidateRule(rule);err==nil{t.Fatalf("expected validation error for %#v",rule)}}
}
