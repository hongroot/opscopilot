package authz

import (
	"testing"

	"github.com/hongroot/opscopilot/internal/auth"
)

func TestAuthorizeRoleMatrix(t *testing.T) {
	p:=auth.Principal{Subject:"user-1",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	if err:=Authorize(p,ActionTaskRead,"tenant-a"); err!=nil { t.Fatalf("viewer read denied: %v",err) }
	if err:=Authorize(p,ActionTaskCreate,"tenant-a"); err==nil { t.Fatal("viewer must not create tasks") }
	if err:=Authorize(p,ActionTaskCancel,"tenant-a"); err==nil { t.Fatal("viewer must not cancel tasks") }
	p.Roles=[]string{"ops_operator"}
	for _, action:=range []Action{ActionHealthRead,ActionTaskRead,ActionTaskCreate,ActionTaskCancel} {
		if err:=Authorize(p,action,"tenant-a"); err!=nil { t.Fatalf("operator action %s denied: %v",action,err) }
	}
}
func TestAuthorizeDeniesTenantAndIdentityMismatch(t *testing.T) {
	tests:=[]struct{name string;p auth.Principal;tenant string}{
		{"cross tenant",auth.Principal{Subject:"u",TenantID:"tenant-a",Roles:[]string{"ops_admin"}},"tenant-b"},
		{"empty subject",auth.Principal{TenantID:"tenant-a",Roles:[]string{"ops_admin"}},"tenant-a"},
		{"empty tenant",auth.Principal{Subject:"u",Roles:[]string{"ops_admin"}},"tenant-a"},
		{"unknown role",auth.Principal{Subject:"u",TenantID:"tenant-a",Roles:[]string{"root"}},"tenant-a"},
		{"no role",auth.Principal{Subject:"u",TenantID:"tenant-a"},"tenant-a"},
	}
	for _,tt:=range tests { t.Run(tt.name,func(t *testing.T){if err:=Authorize(tt.p,ActionTaskRead,tt.tenant);err==nil{t.Fatal("expected deny")}}) }
}


func TestApprovalRoleSeparation(t *testing.T) {
	operator:=auth.Principal{Subject:"operator",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	approver:=auth.Principal{Subject:"reviewer",TenantID:"tenant-a",Roles:[]string{"ops_approver"}}
	admin:=auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	if err:=Authorize(operator,ActionApprovalRequest,"tenant-a");err!=nil{t.Fatalf("operator cannot request approval: %v",err)}
	if err:=Authorize(operator,ActionApprovalDecide,"tenant-a");err==nil{t.Fatal("operator must not approve changes")}
	if err:=Authorize(approver,ActionApprovalDecide,"tenant-a");err!=nil{t.Fatalf("approver cannot decide: %v",err)}
	if err:=Authorize(approver,ActionApprovalRequest,"tenant-a");err==nil{t.Fatal("approver role must not request changes")}
	if err:=Authorize(admin,ActionApprovalRequest,"tenant-a");err!=nil{t.Fatalf("admin cannot request: %v",err)}
	if err:=Authorize(admin,ActionApprovalDecide,"tenant-a");err!=nil{t.Fatalf("admin cannot decide: %v",err)}
}


func TestPolicyAdministrationIsOpsAdminOnly(t *testing.T) {
	admin:=auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	approver:=auth.Principal{Subject:"approver",TenantID:"tenant-a",Roles:[]string{"ops_approver"}}
	operator:=auth.Principal{Subject:"operator",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	for _,action:=range []Action{ActionPolicyRead,ActionPolicyWrite,ActionPolicyEvaluate}{
		if err:=Authorize(admin,action,"tenant-a");err!=nil{t.Fatalf("admin denied %s: %v",action,err)}
		if err:=Authorize(approver,action,"tenant-a");err==nil{t.Fatalf("approver unexpectedly allowed %s",action)}
		if err:=Authorize(operator,action,"tenant-a");err==nil{t.Fatalf("operator unexpectedly allowed %s",action)}
	}
}


func TestApprovalRevocationAndAuditReadAreAdminOnly(t *testing.T) {
	admin:=auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	approver:=auth.Principal{Subject:"approver",TenantID:"tenant-a",Roles:[]string{"ops_approver"}}
	for _,action:=range []Action{ActionApprovalRevoke,ActionAuditRead}{
		if err:=Authorize(admin,action,"tenant-a");err!=nil{t.Fatalf("admin denied %s: %v",action,err)}
		if err:=Authorize(approver,action,"tenant-a");err==nil{t.Fatalf("approver unexpectedly allowed %s",action)}
	}
}


func TestKubernetesReadAndManagementRoles(t *testing.T) {
	viewer:=auth.Principal{Subject:"viewer",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	operator:=auth.Principal{Subject:"operator",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	admin:=auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	if err:=Authorize(viewer,ActionK8sRead,"tenant-a");err!=nil{t.Fatalf("viewer cannot read cluster: %v",err)}
	if err:=Authorize(operator,ActionK8sRead,"tenant-a");err!=nil{t.Fatalf("operator cannot read cluster: %v",err)}
	if err:=Authorize(viewer,ActionK8sManage,"tenant-a");err==nil{t.Fatal("viewer unexpectedly manages clusters")}
	if err:=Authorize(operator,ActionK8sManage,"tenant-a");err==nil{t.Fatal("operator unexpectedly manages clusters")}
	if err:=Authorize(admin,ActionK8sManage,"tenant-a");err!=nil{t.Fatalf("admin cannot manage clusters: %v",err)}
}
