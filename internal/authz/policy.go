package authz

import (
	"errors"
	"strings"

	"github.com/hongroot/opscopilot/internal/auth"
)

type Action string

const (
	ActionHealthRead       Action = "health:read"
	ActionTaskCreate       Action = "task:create"
	ActionTaskRead         Action = "task:read"
	ActionTaskCancel       Action = "task:cancel"
	ActionApprovalRequest  Action = "approval:request"
	ActionApprovalRead     Action = "approval:read"
	ActionApprovalDecide   Action = "approval:decide"
	ActionApprovalRevoke   Action = "approval:revoke"
	ActionAuditRead        Action = "audit:read"
	ActionPolicyRead       Action = "policy:read"
	ActionPolicyWrite      Action = "policy:write"
	ActionPolicyEvaluate   Action = "policy:evaluate"
	ActionK8sRead           Action = "k8s:read"
	ActionK8sManage         Action = "k8s:manage"
)

var ErrForbidden = errors.New("permission denied")

var rolePermissions = map[string]map[Action]bool{
	"developer":   {ActionHealthRead:true, ActionTaskCreate:true, ActionTaskRead:true, ActionTaskCancel:true},
	"ops_viewer":  {ActionHealthRead:true, ActionTaskRead:true, ActionApprovalRead:true, ActionK8sRead:true},
	"ops_operator": {ActionHealthRead:true, ActionTaskRead:true, ActionTaskCreate:true, ActionTaskCancel:true, ActionApprovalRequest:true, ActionApprovalRead:true, ActionK8sRead:true},
	"ops_approver": {ActionHealthRead:true, ActionTaskRead:true, ActionApprovalRead:true, ActionApprovalDecide:true},
	"ops_admin":   {ActionHealthRead:true, ActionTaskRead:true, ActionTaskCreate:true, ActionTaskCancel:true, ActionApprovalRequest:true, ActionApprovalRead:true, ActionApprovalDecide:true, ActionApprovalRevoke:true, ActionAuditRead:true, ActionPolicyRead:true, ActionPolicyWrite:true, ActionPolicyEvaluate:true, ActionK8sRead:true, ActionK8sManage:true},
}

// Authorize applies role-based permission and tenant attribute checks.
// A missing role, unknown role, empty tenant or cross-tenant resource is denied.
func Authorize(principal auth.Principal, action Action, resourceTenant string) error {
	if strings.TrimSpace(principal.Subject)=="" || strings.TrimSpace(principal.TenantID)=="" {
		return ErrForbidden
	}
	if strings.TrimSpace(resourceTenant)=="" || principal.TenantID != resourceTenant {
		return ErrForbidden
	}
	for _, role := range principal.Roles {
		permissions, ok := rolePermissions[strings.ToLower(strings.TrimSpace(role))]
		if ok && permissions[action] { return nil }
	}
	return ErrForbidden
}
