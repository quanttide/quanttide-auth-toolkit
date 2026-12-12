package consult

import (
	"context"
	"testing"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/owner"
	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/rbac"
)

const (
	consultantUser  = "consultant-1"
	implementerUser = "implementer-1"
	clientUser      = "client-1"
)

// newChecker 按默认映射构造检查器；主体到角色的绑定在业务云，测试里固定三条。
func newChecker() *rbac.MemoryChecker {
	return rbac.NewMemoryChecker(
		rbac.RolePermissions{
			consultantUser:  {RoleConsultant},
			implementerUser: {RoleImplementer},
			clientUser:      {RoleClient},
		},
		DefaultRolePermissions(),
	)
}

// allowFeedback 是业务侧接法的样板：先看权限，再看归属，两步都过才放行。
func allowFeedback(ctx context.Context, checker rbac.PermissionChecker, subject, permission string, caller, resource owner.Scope) bool {
	allowed, err := checker.HasPermission(ctx, subject, permission)
	if err != nil || !allowed {
		return false
	}
	return owner.MatchScope(caller, resource)
}

func TestDefaultRolePermissions(t *testing.T) {
	cases := []struct {
		role   string
		want   []string
		denied []string
	}{
		{
			role:   RoleConsultant,
			want:   []string{PermissionSolutionRead, PermissionSolutionWrite, PermissionFeedbackRead, PermissionFeedbackReview, PermissionArtifactAttach},
			denied: []string{PermissionFeedbackSubmit},
		},
		{
			role:   RoleImplementer,
			want:   []string{PermissionSolutionRead, PermissionFeedbackSubmit, PermissionFeedbackRead, PermissionArtifactAttach},
			denied: []string{PermissionSolutionWrite, PermissionFeedbackReview},
		},
		{
			role:   RoleClient,
			want:   []string{PermissionSolutionRead, PermissionFeedbackRead},
			denied: []string{PermissionSolutionWrite, PermissionFeedbackSubmit, PermissionFeedbackReview, PermissionArtifactAttach},
		},
	}
	all := DefaultRolePermissions()
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			for _, perm := range tc.want {
				if !rbac.HasAny(all[tc.role], perm) {
					t.Fatalf("%s 缺 %s", tc.role, perm)
				}
			}
			for _, perm := range tc.denied {
				if rbac.HasAny(all[tc.role], perm) {
					t.Fatalf("%s 不该有 %s", tc.role, perm)
				}
			}
		})
	}
}

// 默认映射必须是副本：业务侧改本域口径不能污染下一次调用。
func TestDefaultRolePermissionsIsCopy(t *testing.T) {
	first := DefaultRolePermissions()
	first[RoleClient] = append(first[RoleClient], PermissionSolutionWrite)
	first[RoleConsultant][0] = "tampered"

	second := DefaultRolePermissions()
	if rbac.HasAny(second[RoleClient], PermissionSolutionWrite) {
		t.Fatal("客户权限被上一次调用的修改污染")
	}
	if second[RoleConsultant][0] != PermissionSolutionRead {
		t.Fatalf("顾问权限被改写: %v", second[RoleConsultant])
	}
}

func TestConsultantCanReview(t *testing.T) {
	ctx := context.Background()
	checker := newChecker()
	feedback := owner.Scope{Enterprise: "ent-1", Solution: "consulting-intro"}

	if !allowFeedback(ctx, checker, consultantUser, PermissionFeedbackReview, feedback, feedback) {
		t.Fatal("顾问应能复核实施反馈")
	}
	// 复核是顾问专属：实施方与客户都不能复核，哪怕归属对得上。
	for _, subject := range []string{implementerUser, clientUser} {
		if allowFeedback(ctx, checker, subject, PermissionFeedbackReview, feedback, feedback) {
			t.Fatalf("%s 不该能复核", subject)
		}
	}
}

func TestImplementerFeedbackScope(t *testing.T) {
	ctx := context.Background()
	checker := newChecker()
	own := owner.Scope{Enterprise: "ent-1", Solution: "consulting-intro"}

	cases := []struct {
		name       string
		permission string
		caller     owner.Scope
		resource   owner.Scope
		want       bool
	}{
		{"提交本企业反馈", PermissionFeedbackSubmit, own, own, true},
		{"查看本企业反馈", PermissionFeedbackRead, own, own, true},
		{"提交别企业反馈", PermissionFeedbackSubmit, own, owner.Scope{Enterprise: "ent-2", Solution: "consulting-intro"}, false},
		{"查看别企业反馈", PermissionFeedbackRead, own, owner.Scope{Enterprise: "ent-2", Solution: "consulting-intro"}, false},
		{"跨方案查看", PermissionFeedbackRead, own, owner.Scope{Enterprise: "ent-1", Solution: "other-solution"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowFeedback(ctx, checker, implementerUser, tc.permission, tc.caller, tc.resource); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClientFeedbackScope(t *testing.T) {
	ctx := context.Background()
	checker := newChecker()
	own := owner.Scope{Enterprise: "ent-1", Solution: "consulting-intro"}

	if !allowFeedback(ctx, checker, clientUser, PermissionFeedbackRead, own, own) {
		t.Fatal("客户应能查看本企业反馈")
	}
	if allowFeedback(ctx, checker, clientUser, PermissionFeedbackRead, own, owner.Scope{Enterprise: "ent-2", Solution: "consulting-intro"}) {
		t.Fatal("客户不该看到别企业反馈")
	}
	// 客户只能看：提交与复核都无权限，归属对得上也不放行。
	if allowFeedback(ctx, checker, clientUser, PermissionFeedbackSubmit, own, own) {
		t.Fatal("客户不该能提交实施反馈")
	}
	if allowFeedback(ctx, checker, clientUser, PermissionArtifactAttach, own, own) {
		t.Fatal("客户不该能挂载成果文档")
	}
}

// 归属缺维度即拒：空企业或空方案不能当通配。
func TestFeedbackScopeRejectsIncompleteScope(t *testing.T) {
	ctx := context.Background()
	checker := newChecker()
	own := owner.Scope{Enterprise: "ent-1", Solution: "consulting-intro"}
	for _, caller := range []owner.Scope{
		{Solution: "consulting-intro"},
		{Enterprise: "ent-1"},
		{},
	} {
		if allowFeedback(ctx, checker, implementerUser, PermissionFeedbackSubmit, caller, own) {
			t.Fatalf("调用方缺维度不该放行: %+v", caller)
		}
	}
	for _, resource := range []owner.Scope{
		{Solution: "consulting-intro"},
		{Enterprise: "ent-1"},
		{},
	} {
		if allowFeedback(ctx, checker, implementerUser, PermissionFeedbackSubmit, own, resource) {
			t.Fatalf("资源缺维度不该放行: %+v", resource)
		}
	}
}
