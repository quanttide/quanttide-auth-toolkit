# 本地校验

概念与术语见[概念](../dev-guide/concepts.md)。本页只讲 Go 的本地校验接法。

只在「手里已有密钥或公钥、且只接 JWT」时才用本地校验。请求上可能带 `qtpat_` 开头的 PAT 时改用[远程校验](remote-verify.md)——那是不透明串，本地没有签可验。

## 配置验签

验签用 `tokenverify`，材料从环境变量读进来，字段都是 `string`：

```go
var (
	// HS256 服务间令牌的共享密钥，与签发方是同一串；只验 RS256 时可留空
	hmacSecret = os.Getenv("SECRET_KEY")
	// RS256 身份云公钥，PEM 全文（含 BEGIN / END 两行）
	authPublicPEM = os.Getenv("AUTH_JWT_PUBLIC_PEM")
	// iss / aud：留空则不校验，填身份云对外根 URL 与本服务标识
	issuer   = os.Getenv("AUTH_JWT_ISSUER")  // 例：https://auth.cloud.quanttide.com
	audience = os.Getenv("AUTH_JWT_AUDIENCE") // 例：mpay
)

verifier, err := tokenverify.New(tokenverify.Config{
	HMACSecret:      hmacSecret,
	StaticPublicPEM: authPublicPEM,
	Issuer:          issuer,
	Audience:        audience,
})
if err != nil {
	return err // 公钥解析不了在这里就报，不必等到第一个请求
}

raw, err := identity.Bearer(r.Header.Get("Authorization")) // 剥 Bearer 前缀；Verify 自己也认裸 token
if err != nil {
	identity.WriteHTTPError(w, err) // 没带凭据 → 401 authorization_required
	return
}

claims, err := verifier.Verify(r.Context(), raw)
if err != nil {
	if errors.Is(err, tokenverify.ErrExpiredToken) {
		return nil, errTokenExpired // 业务侧自己定义的错误，过期提示重新登录
	}
	return nil, errInvalidToken
}
// claims.Subject 是用户标识；Roles / Permissions 是令牌自带的授权；Raw 是未标准化的原始 claims
```

`tokenverify.Config` 的字段与取值见 [API 参考的 `Config`](../api-references/go.md#config)。要点：RS256 的 `StaticPublicJWK` / `StaticPublicPEM` / `StaticPublicPEMFile` / `JWKSURL` 至少配置一种，都留空则该令牌一律 `ErrInvalidToken`；`StaticPublicPEM` 支持多块 PEM、PKIX / PKCS1、base64(PEM) 与文件路径；`Issuer` / `Audience` 非空才校验；`Now` 用于注入测试时钟。

远程 JWKS 默认按 TTL 刷新且拉取失败即本次验签失败；需要容忍上游短暂故障或支持密钥轮换时，可把 `JWKSRefreshOnUnknownKey`、`JWKSStaleOnError` 设为 `true`，并用 `JWKSMinRefreshInterval` 控制未知 `kid` 刷新与失败重试的最小间隔（默认 30 秒）。身份云当前没有发布 JWKS，走本地校验就得人工分发公钥 PEM——这也是远程校验作默认的原因之一。

## 签发服务间令牌

服务间令牌用 `servicetoken`：

```go
signer := servicetoken.NewSigner(os.Getenv("SECRET_KEY"), "my-service", "mpay")
token, err := signer.Sign(subject, time.Hour,
	servicetoken.WithRoles("service"),
	servicetoken.WithPermissions("payment:write"),
)
```

签出来的是 HS256 JWT，claims 为 `iss` / `sub` / `aud` / `exp` / `iat` / `jti`，`roles` 与 `permissions` 可选；输入为空（secret、subject、ttl）时 `Sign` 报 `ErrInvalidInput`。字段与函数签名见 [API 参考的 `servicetoken`](../api-references/go.md#pkgservicetoken)。

## 挂到 HTTP 中间件

`pkg/middleware` 把本地校验挂到 `net/http` 上：

```go
handler := authmw.RequireAuth(verifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	id, _ := authmw.FromContext(r.Context())
	fmt.Fprintf(w, "hello %s\n", id.Subject)
}))
```

`RequireAuth` 认 `Authorization: Bearer <token>`，也认服务间用的 `X-Service-Token`，验过把 `Identity{Subject, Roles, Permissions, Claims}` 注入上下文；`RequirePermission(checker, permission)` 在它之后判权限，先看令牌里的 `permissions`，没有再问 `rbac.PermissionChecker`。

失败口径是现成的：无令牌或验签失败 401，权限不够 403，checker 自己报错 500；401/403 同样带 `WWW-Authenticate`。响应体是一层 `{"error":"..."}`，与 `identity.WriteHTTPError` 的两层体不同——远程校验与本地校验各有自己的对外口径，选一套即可，混用就在外层改写一次。逐项状态码与响应体见 [API 参考的中间件失败口径](../api-references/go.md#pkgmiddleware)。

