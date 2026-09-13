package rbac

import (
	"context"
	"testing"
)

func TestMemoryChecker(t *testing.T) {
	checker := NewMemoryChecker(
		RolePermissions{"admin-user": {"admin"}, "viewer-user": {"viewer"}},
		RolePermissions{"admin": {PermissionAll}, "viewer": {"account:read"}},
	)
	ok, err := checker.HasPermission(context.Background(), "admin-user", "security:admin")
	if err != nil || !ok {
		t.Fatalf("admin permission = %v, %v", ok, err)
	}
	ok, err = checker.HasPermission(context.Background(), "viewer-user", "account:write")
	if err != nil || ok {
		t.Fatalf("viewer write = %v, %v", ok, err)
	}
}
