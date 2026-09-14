# quanttide-auth-toolkit Go 基础库

Go 基础库提供业务云接入身份云所需的公共能力：JWT 验签、claims 标准化、HTTP 身份注入、权限检查接口、属主校验和服务间凭据。

## 布局

| 路径 | 说明 |
|------|------|
| `pkg/tokenverify` | JWT 验签与 claims 标准化，支持 RS256/HS256 |
| `pkg/jwks` | JWK/JWKS 解析、PEM 解析和远程 JWKS 缓存 |
| `pkg/middleware` | HTTP 中间件：Bearer token 验签、身份注入、可选权限检查 |
| `pkg/rbac` | 角色/权限纯逻辑与内存检查器 |
| `pkg/owner` | 属主匹配函数 |
| `pkg/servicetoken` | HS256 服务间凭据签发 |
| `docs/` | 使用指南与设计说明 |
| `examples/` | 可运行示例 |

## 开发

```bash
go test ./...
go vet ./...
```

## 版本

新版本发布使用人类 tag `go/vX.Y.Z`；release CI 自动创建 `packages/go/vX.Y.Z` 模块别名。历史 `packages/go/v0.0.1` 保留不变。
