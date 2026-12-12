# 使用指南

## 静态 JWK 接入

```go
verifier, err := tokenverify.New(tokenverify.Config{
    HMACSecret:      os.Getenv("SECRET_KEY"),
    StaticPublicJWK: os.Getenv("AUTH_JWT_PUBLIC_JWK"),
    Issuer:          os.Getenv("AUTH_JWT_ISSUER"),
    Audience:        os.Getenv("AUTH_JWT_AUDIENCE"),
})
```

`Issuer` 和 `Audience` 为空时不强校验，对齐当前 `qtcloud-auth` 的空 `iss`、无 `aud` 现状。

## HTTP 中间件

```go
mw := middleware.RequireAuth(verifier)
http.ListenAndServe(":8080", mw(next))
```

中间件从 `Authorization: Bearer` 或 `X-Service-Token` 读取 token，校验后把 `Identity` 写入请求上下文。

## 服务间凭据

```go
signer := servicetoken.NewSigner("secret", "qtcloud-pay", "qtcloud-pay")
token, err := signer.Sign("worker", time.Hour)
```

## 咨询域权限模型

`pkg/consult` 给出咨询平台的角色、动作与默认映射。权限判断仍用
`rbac.MemoryChecker`，资源归属用 `owner.MatchScope`——包只给静态口径，
不做路由保护，也不存角色绑定。

### 角色与默认权限

| 角色 | 含义 | 默认权限 |
|------|------|----------|
| `consultant` | 顾问：维护方案契约、复核实施反馈 | `solution:read` `solution:write` `feedback:read` `feedback:review` `artifact:attach` |
| `implementer` | 实施方：把实施结果与问题反馈入库 | `solution:read` `feedback:submit` `feedback:read` `artifact:attach` |
| `client` | 客户：查看本企业的实施记录 | `solution:read` `feedback:read` |

### 动作与必填的属主维度

| 动作 | 权限 | 必填属主维度 | 谁能做 |
|------|------|--------------|--------|
| 读方案契约 | `solution:read` | 无 | 全部角色 |
| 写方案契约 | `solution:write` | 无 | `consultant` |
| 提交实施反馈 | `feedback:submit` | 企业 + 方案 | `implementer` |
| 查看实施反馈 | `feedback:read` | 企业 + 方案 | `implementer` / `client`（限本企业）、`consultant` |
| 复核实施反馈 | `feedback:review` | 企业 + 方案 | `consultant` |
| 挂载成果文档 | `artifact:attach` | 企业 + 方案 | `implementer` / `consultant` |

实施反馈挂在「企业 + 方案」之下：`owner.Scope{Enterprise, Solution}`
两个维度都必须非空。`owner.MatchScope` 不做通配——空企业或空方案一律不匹配，
缺归属的记录不放行。

企业维度在咨询平台的存储键里叫 `owner`（`claims/<owner>/<solution>.json`），
接入时映射为 `owner.Scope.Enterprise`。

### 业务侧声明

```go
checker := rbac.NewMemoryChecker(subjectRoles, consult.DefaultRolePermissions())

// 调用方归属来自身份侧（claims 或本域企业绑定），不由请求体传入。
caller := owner.Scope{Enterprise: callerEnterprise, Solution: solution}
// 一条实施反馈记录自带的归属。
feedback := owner.Scope{Enterprise: row.Enterprise, Solution: row.Solution}

// 权限与归属两步都过才放行；checker 报错按拒绝处理，不降级。
allowed, err := checker.HasPermission(ctx, subject, consult.PermissionFeedbackSubmit)
if err != nil || !allowed || !owner.MatchScope(caller, feedback) {
	// 401 / 403 的对外口径由业务侧决定
}
```

`DefaultRolePermissions` 返回副本，业务侧可按本域口径增删，不污染下一次调用。
