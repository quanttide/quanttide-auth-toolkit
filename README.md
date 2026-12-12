# quanttide-auth-toolkit

量潮身份认证标准库是身份云（authorization server）与各 resource server 之间的接入契约库。它不是认证服务本身，而是把登录后 token 验签、身份注入、权限判断、属主校验和服务间凭据这些重复接入工作标准化。

## 仓库结构

| 路径 | 说明 |
|------|------|
| `docs/` | 身份云接入需求、端点规格和 provider/client 契约 |
| `packages/go/` | Go 实现，模块路径 `github.com/quanttide/quanttide-auth-toolkit/packages/go` |
| `packages/typescript/` | TypeScript 客户端接入包（npm 包 `quanttide-auth`）：登录、token 存储、身份解析、账号信息 |
| `packages/react/` | React 绑定（npm 包 `react-quanttide-auth`）：登录态 Provider 与 `useAuth`，依赖 `quanttide-auth`；框架一套、语言核心一套 |
| `packages/go/pkg/tokenverify` | JWT/JWK/PEM 验签与 claims 标准化 |
| `packages/go/pkg/jwks` | 静态 JWK/JWKS 与远程 JWKS 缓存 |
| `packages/go/pkg/middleware` | HTTP 身份注入与权限检查中间件 |
| `packages/go/pkg/rbac` | 角色/权限纯逻辑模型与内存检查器 |
| `packages/go/pkg/owner` | 属主校验纯函数 |
| `packages/go/pkg/servicetoken` | HS256 服务间凭据签发 |

## Go 使用

```go
verifier, err := tokenverify.New(tokenverify.Config{
    HMACSecret:      os.Getenv("SECRET_KEY"),
    StaticPublicJWK: os.Getenv("AUTH_JWT_PUBLIC_JWK"),
    Issuer:          os.Getenv("AUTH_JWT_ISSUER"),
    Audience:        os.Getenv("AUTH_JWT_AUDIENCE"),
})
```

完整示例见 `packages/go/examples/http-server`。

## TypeScript 使用

```ts
import { AuthClient } from "quanttide-auth";

const auth = new AuthClient({ baseUrl: "https://api.quanttide.com/qtcloud-auth" });
await auth.login(username, password); // 含冷启动唤醒重试
auth.userId(); // 解 JWT 取 sub
```

详见 `packages/typescript/README.md`。

## 参考文档

- [Go API 参考](docs/api-references/go.md)
- [接入需求](docs/dev-guide/requirements.md)
- [API 与领域模型规格](docs/dev-guide/specification.md)
- [toolkit 契约](docs/dev-guide/toolkit-contract.md)

## 发布

Go 包从下一版本起使用人类发布 tag `go/vX.Y.Z`；CI 会自动创建 Go 子目录模块别名 tag `packages/go/vX.Y.Z`，供 `go get github.com/quanttide/quanttide-auth-toolkit/packages/go@vX.Y.Z` 解析。历史 tag `packages/go/v0.0.1` 保留不变，不回溯创建 `go/v0.0.1`。

## 许可

[Apache License 2.0](LICENSE)
