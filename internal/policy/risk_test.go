package policy

import "testing"

func TestAssessTaskRiskLevels(t *testing.T) {
	tests:=[]struct{name,taskType string;trusted TrustedRiskContext;want RiskLevel;approval bool}{
		{"diagnostic L0","diagnostic",TrustedRiskContext{},RiskL0,false},
		{"recommendation L1","recommendation",TrustedRiskContext{},RiskL1,false},
		{"verified allowlisted change L3","change",TrustedRiskContext{Allowlisted:true,RollbackVerified:true,ScopeVerified:true,BlastRadius:"single-resource"},RiskL3,false},
		{"change without rollback L2","change",TrustedRiskContext{Allowlisted:true,ScopeVerified:true,BlastRadius:"single-resource"},RiskL2,true},
		{"change broad blast radius L2","change",TrustedRiskContext{Allowlisted:true,RollbackVerified:true,ScopeVerified:true,BlastRadius:"cluster"},RiskL2,true},
		{"unknown defaults L2","arbitrary",TrustedRiskContext{},RiskL2,true},
	}
	for _,tt:=range tests{t.Run(tt.name,func(t *testing.T){
		got:=AssessTaskRisk(tt.taskType,tt.trusted)
		if got.Level!=tt.want||got.RequiresApproval!=tt.approval{t.Fatalf("assessment=%#v want level=%s approval=%v",got,tt.want,tt.approval)}
		if got.ExecutionEnabled{t.Fatal("risk classification must never enable infrastructure execution")}
	})}
}

func TestL3RequiresEveryTrustedSafetyGate(t *testing.T) {
	base:=TrustedRiskContext{Allowlisted:true,RollbackVerified:true,ScopeVerified:true,BlastRadius:"single-resource"}
	if got:=AssessTaskRisk("change",base);got.Level!=RiskL3{t.Fatalf("fully verified context got %#v",got)}
	variants:=[]TrustedRiskContext{
		{RollbackVerified:true,ScopeVerified:true,BlastRadius:"single-resource"},
		{Allowlisted:true,ScopeVerified:true,BlastRadius:"single-resource"},
		{Allowlisted:true,RollbackVerified:true,BlastRadius:"single-resource"},
		{Allowlisted:true,RollbackVerified:true,ScopeVerified:true,BlastRadius:"namespace"},
	}
	for i,v:=range variants{if got:=AssessTaskRisk("change",v);got.Level!=RiskL2||!got.RequiresApproval{t.Fatalf("variant %d bypassed L3 gates: %#v",i,got)}}
}
