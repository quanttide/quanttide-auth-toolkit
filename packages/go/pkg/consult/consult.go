// Package consult 提供咨询域的角色、动作与默认权限映射。
//
// 本包只给「角色 × 动作」的静态事实与默认口径，不做授权判断：
// 权限判断用 rbac.MemoryChecker，资源归属用 owner.MatchScope，
// 角色绑定、权限存储与归属查询仍留在业务云。
package consult

import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/rbac"

// 角色。与咨询平台的三种参与方一一对应。
const (
	// RoleConsultant 顾问：维护方案契约，复核实施反馈。
	RoleConsultant = "consultant"
	// RoleImplementer 实施方：把实施结果与问题反馈入库。
	RoleImplementer = "implementer"
	// RoleClient 客户：查看本企业的实施记录。
	RoleClient = "client"
)

// 动作。沿用 rbac 的 resource:action 字符串风格。
const (
	PermissionSolutionRead   = "solution:read"
	PermissionSolutionWrite  = "solution:write"
	PermissionFeedbackSubmit = "feedback:submit"
	PermissionFeedbackRead   = "feedback:read"
	PermissionFeedbackReview = "feedback:review"
	PermissionArtifactAttach = "artifact:attach"
)

// DefaultRolePermissions 返回咨询域默认的角色到权限映射。
//
// 返回的是副本：调用方可按本域口径增删，不影响包内默认值。
// 实施反馈的查看范围不由权限收窄——「只看本企业」由 owner.MatchScope 判定。
func DefaultRolePermissions() rbac.RolePermissions {
	return rbac.RolePermissions{
		RoleConsultant: {
			PermissionSolutionRead,
			PermissionSolutionWrite,
			PermissionFeedbackRead,
			PermissionFeedbackReview,
			PermissionArtifactAttach,
		},
		RoleImplementer: {
			PermissionSolutionRead,
			PermissionFeedbackSubmit,
			PermissionFeedbackRead,
			PermissionArtifactAttach,
		},
		RoleClient: {
			PermissionSolutionRead,
			PermissionFeedbackRead,
		},
	}
}
