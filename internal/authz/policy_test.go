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
