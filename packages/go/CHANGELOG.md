# Changelog

## [Unreleased]

## [0.0.1] - 2026-09-13

- 初始化 `pkg/jwks`：静态 JWK/JWKS、RSA 公钥 PEM 解析与远程 JWKS 缓存。
- 初始化 `pkg/tokenverify`：RS256/HS256 JWT 验签、过期校验与 claims 标准化。
- 初始化 `pkg/middleware`：HTTP Bearer token 验签、身份注入与权限检查中间件。
- 初始化 `pkg/rbac`：角色/权限纯逻辑与内存权限检查器。
- 初始化 `pkg/owner`：属主匹配工具。
- 初始化 `pkg/servicetoken`：HS256 服务间凭据签发。
- 初始化文档与示例：`docs/user-guide/auth.md`、`docs/dev-guide/design.md`、`examples/http-server`。
