# quanttide-auth-toolkit Go 基础库

Go 基础库提供接入身份云所需的公共能力：JWT 验签、claims 标准化、HTTP 身份注入、权限检查接口、属主校验和服务间凭据。

## 布局

| 路径 | 说明 |
|------|------|
| `pkg/identity` | userinfo 校验身份云 `/userinfo`：同时覆盖 access token 与 personal access token（PAT，`qtpat_`），四类失败语义，带现成对外映射（`HTTPError` / `WriteHTTPError`）与可叠加的 `ErrorMapper`；`AuthBaseURL` 由网关基址派生身份云基址 |
| `pkg/tokenverify` | JWT 验签与 claims 标准化，支持 RS256/HS256；可选启用 JWKS 未知 `kid` 刷新与故障保活 |
| `pkg/jwks` | JWK/JWKS 解析、多块 PEM（PKIX/PKCS1）与 base64(PEM)/文件加载、远程 JWKS 缓存（可选未知 `kid` 刷新与 stale-on-error） |
| `pkg/middleware` | HTTP 中间件：Bearer token 验签、身份注入、可选权限检查 |
| `pkg/rbac` | 角色/权限纯逻辑与内存检查器 |
| `pkg/owner` | 属主匹配函数 |
| `pkg/servicetoken` | HS256 服务间凭据签发 |
| `docs/` | 设计说明 |
| `examples/` | 可运行示例 |

## 两种校验方式

| 校验方式 | 用什么 | 适用 |
|------|--------|------|
| `GET /userinfo` | `pkg/identity` | **默认**。JWT 与 PAT 通吃；PAT 是不透明串，只有 userinfo 校验能验 |
| 本地验签 | `pkg/tokenverify` + `pkg/jwks` | 只接 access token、且能拿到公钥时。少一次往返，覆盖窄 |

两者并列，不互相封装：不要把两种校验合并成一个统一接口。

## 从自写鉴权迁移

| 自写实现 | 包内替代 |
|------|----------|
| 公钥读取与解析（文件路径、PEM、base64(PEM)、多密钥、PKCS1） | `jwks.LoadRSAPublicKeys` / `jwks.ReadRSAPublicPEMFile` / `jwks.ParseRSAPublicPEMs` |
| 远程 JWKS 缓存、未知 `kid` 刷新与故障保活 | `jwks.NewCachedProviderWithOptions`，或 `tokenverify.Config` 的 `JWKSRefreshOnUnknownKey` / `JWKSStaleOnError` / `JWKSMinRefreshInterval` |
| 错误码 switch / `mapAuthError` | `identity.ErrorMapper` + `identity.WriteHTTPErrorWith`（或自行渲染时用 `ErrorMapper.Map`） |

## 开发

```bash
go test ./...
go vet ./...
```

## 版本

新版本发布使用人类 tag `go/vX.Y.Z`；release CI 自动创建 `packages/go/vX.Y.Z` 模块别名。历史 `packages/go/v0.0.1` 保留不变。

**代理收录有延迟**：别名 tag 建好后，`proxy.golang.org` / `goproxy.cn` 仍可能返回 `not found: invalid version: unknown revision`（它们缓存了建 tag 之前的 refs 列表，约半小时量级）。这期间 `GOPROXY=direct` 能拉到，代理侧要等；急着发下游时别只盯着「拉不到」当成 tag 打错。
