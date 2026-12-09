package authz

import (
	"errors"
	"strings"

	"github.com/hongroot/opscopilot/internal/auth"
)

type Action string

const (
	ActionHealthRead Action = "health:read"
	ActionTaskCreate Action = "task:create"
	ActionTaskRead   Action = "task:read"
	ActionTaskCancel Action = "task:cancel"
)

var ErrForbidden = errors.New("permission denied")

var rolePermissions = map[string]map[Action]bool{
	"developer": {"health:read":true,"task:create":true,"task:read":true,"task:cancel":true},
	"ops_viewer": {"health:read":true,"task:read":true},
	"ops_operator": {"health:read":true,"task:read":true,"task:create":true,"task:cancel":true},
	"ops_admin": {"health:read":true,"task:read":true,"task:create":true,"task:cancel":true},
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
