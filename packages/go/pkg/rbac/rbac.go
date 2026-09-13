// Package rbac 提供角色权限纯逻辑。
package rbac

import (
	"context"
	"strings"
)

const PermissionAll = "*:*"

// PermissionChecker 判断主体是否拥有指定权限。
type PermissionChecker interface {
	HasPermission(ctx context.Context, subject, permission string) (bool, error)
}

// RolePermissions 是角色到权限列表的映射。
type RolePermissions map[string][]string

// MemoryChecker 是适合测试和小型服务的内存权限检查器。
type MemoryChecker struct {
	userRoles RolePermissions
	rolePerms RolePermissions
}

// NewMemoryChecker 创建内存权限检查器。
func NewMemoryChecker(userRoles, rolePerms RolePermissions) *MemoryChecker {
	return &MemoryChecker{userRoles: clone(userRoles), rolePerms: clone(rolePerms)}
}

// HasPermission 判断主体是否拥有权限。
func (c *MemoryChecker) HasPermission(_ context.Context, subject, permission string) (bool, error) {
	subject = strings.TrimSpace(subject)
	permission = strings.TrimSpace(permission)
	if subject == "" || permission == "" {
		return false, nil
	}
	for _, role := range c.userRoles[subject] {
		for _, perm := range c.rolePerms[role] {
			if perm == PermissionAll || perm == permission {
				return true, nil
			}
		}
	}
	return false, nil
}

// HasAny 判断权限集合是否包含目标权限。
func HasAny(perms []string, required string) bool {
	for _, perm := range perms {
		if perm == PermissionAll || perm == required {
			return true
		}
	}
	return false
}

func clone(in RolePermissions) RolePermissions {
	out := make(RolePermissions, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}
