# quanttide-auth-toolkit Go 基础库

Go 基础库提供业务云接入身份云所需的公共能力：JWT 验签、claims 标准化、HTTP 身份注入、权限检查接口、属主校验和服务间凭据。

## 布局

| 路径 | 说明 |
|------|------|
| `pkg/identity` | 回查身份云 `/userinfo`：同时覆盖登录态 JWT 与长期令牌（`qtpat_`），三码失败语义 |
| `pkg/tokenverify` | JWT 验签与 claims 标准化，支持 RS256/HS256 |
| `pkg/jwks` | JWK/JWKS 解析、PEM 解析和远程 JWKS 缓存 |
| `pkg/middleware` | HTTP 中间件：Bearer token 验签、身份注入、可选权限检查 |
| `pkg/rbac` | 角色/权限纯逻辑与内存检查器 |
| `pkg/owner` | 属主匹配：主体属主 `MatchSubject`、企业+方案归属 `MatchScope` |
| `pkg/consult` | 咨询域角色、动作与默认权限映射 |
| `pkg/servicetoken` | HS256 服务间凭据签发 |
| `docs/` | 使用指南与设计说明 |
| `examples/` | 可运行示例 |

## 两条接入路线

| 路线 | 用什么 | 适用 |
|------|--------|------|
| 回查 `/userinfo` | `pkg/identity` | **默认**。JWT 与长期令牌通吃；长期令牌是不透明串，只有这条路能验 |
| 本地验签 | `pkg/tokenverify` + `pkg/jwks` | 只接登录态 JWT、且能拿到公钥时。省一跳，覆盖窄 |

两者并列，不互相封装：不要造「统一 Verifier」。

## 开发

```bash
go test ./...
go vet ./...
```

## 版本

新版本发布使用人类 tag `go/vX.Y.Z`；release CI 自动创建 `packages/go/vX.Y.Z` 模块别名。历史 `packages/go/v0.0.1` 保留不变。

**代理收录有延迟**：别名 tag 建好后，`proxy.golang.org` / `goproxy.cn` 仍可能返回 `not found: invalid version: unknown revision`（它们缓存了建 tag 之前的 refs 列表，约半小时量级）。这期间 `GOPROXY=direct` 能拉到，代理侧要等；急着发下游时别只盯着「拉不到」当成 tag 打错。
