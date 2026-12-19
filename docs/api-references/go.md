# Go API 参考

模块路径 `github.com/quanttide/quanttide-auth-toolkit/packages/go`，要求 `go 1.18`。本页是接口速查；接法与完整示例见 [Go 接入指南](../user-guide/index.md)。

| 包 | 提供什么 |
|----|----------|
| [`pkg/identity`](#pkgidentity) | userinfo 校验、失败语义、对外 HTTP 映射 |
| [`pkg/tokenverify`](#pkgtokenverify) | JWT 验签与 claims 标准化 |
| [`pkg/jwks`](#pkgjwks) | JWK/JWKS/PEM 解析、远程 JWKS 缓存 |
| [`pkg/middleware`](#pkgmiddleware) | Bearer 验签、身份注入、权限中间件 |
| [`pkg/rbac`](#pkgrbac) | 权限接口、内存检查器、权限匹配 |
| [`pkg/owner`](#pkgowner) | 属主校验 |
| [`pkg/servicetoken`](#pkgservicetoken) | HS256 服务间凭据签发 |

## pkg/identity

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/identity"`

通过身份云 `GET /userinfo` 校验 access token 与 personal access token（PAT，`qtpat_` 前缀）。不做缓存：撤销要即时生效。

### 构造与校验

```go
func New(baseURL string) *Client
func AuthBaseURL(apiBaseURL string) string
func (c *Client) UserInfo(ctx context.Context, authorization string) (User, error)
func Bearer(authorization string) (string, bool)
```

| 符号 | 说明 |
|------|------|
| `New(baseURL)` | 构造客户端，去掉基址尾部 `/`，其余原样保留。 |
| `AuthBaseURL(apiBaseURL)` | 从 API 网关基址派生身份云基址：去两侧空白与尾部 `/` 后拼 `/qtcloud-auth`；入参为空（或只有斜杠）返回空串。 |
| `Client.UserInfo(ctx, authorization)` | 用 `Authorization` 头向身份云取账号；`Authorization` 头原样传入，不在业务侧拆 token。 |
| `Bearer(authorization)` | 取 Bearer 令牌：方案名大小写不敏感，令牌去两侧空白，取空返回 `false`。 |

`Client`：

```go
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}
```

`HTTPClient` 为 `nil` 时用带 5 秒超时的默认客户端。超时不够的服务（容器冷启动首个请求）替换成 15 秒。

`UserInfo` 的行为：

- 取不到 Bearer 令牌时直接返回 `ErrUnauthorized`（`*Error` 的 `Status` 为 0），**不发请求**。
- `BaseURL` 为空时返回 `ErrUpstream`。
- 发 `GET <BaseURL>/userinfo`，请求头 `Authorization: Bearer <token>`，响应体最多读 1 MB。
- 200 且 `sub` 非空才算成功；JSON 解析失败或 `sub` 为空按 `ErrUpstream` 处理。
- 401/403 读响应体 `error` 字段：`token_revoked` → `ErrTokenRevoked`，`token_expired` → `ErrTokenExpired`，其余 → `ErrUnauthorized`。
- 其他状态码、网络错误、超时 → `ErrUpstream`。

### User

```go
type User struct {
	Sub           string `json:"sub"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	PhoneVerified bool   `json:"phone_verified"`
	Nickname      string `json:"nickname"`
	Picture       string `json:"picture"`
	Role          string `json:"role"`
	UpdatedAt     string `json:"updated_at"`
}
```

字段与 `/userinfo` 一一对应，包不替使用方裁剪。

| 字段 | 说明 |
|------|------|
| `Sub` | 唯一可信的用户标识，用于落库主键与资源归属；为空时 `UserInfo` 直接报 `ErrUpstream`。 |
| `Username` / `Nickname` | 展示用，不做判断。 |
| `Role` | 平台角色，只有 `admin` 有语义；不是组织内角色。 |
| `Email` / `Phone` / `PhoneVerified` / `Picture` | 原样透传给前端。 |
| `UpdatedAt` | 身份云当前实际回的是账号创建时间，不是最后更新时间。 |

### 失败语义

```go
var (
	ErrUnauthorized error
	ErrTokenRevoked error
	ErrTokenExpired error
	ErrUpstream     error
)
```

用 `errors.Is` 判断，不要比对字符串。

```go
type Error struct {
	Kind   error  // ErrUnauthorized / ErrTokenRevoked / ErrTokenExpired / ErrUpstream
	Code   string // 身份云 401/403 响应体里的 error 字段，可能为空
	Status int    // 上游响应状态码；未发出请求时为 0
}
```

`*Error` 实现 `Error() string` 与 `Unwrap() error`，因此 `errors.Is(err, ErrTokenRevoked)` 可用。需要身份云原始错误码时用 `errors.As` 取 `*identity.Error`。

### 对外错误输出

```go
const (
	CodeTokenRevoked          = "token_revoked"
	CodeTokenExpired          = "token_expired"
	CodeAuthorizationRequired = "authorization_required"
	CodeAuthUpstreamDown      = "auth_upstream_unavailable"
)

func HTTPError(err error) (status int, code, message string)
func WWWAuthenticate(err error) string
func WriteHTTPError(w http.ResponseWriter, err error)
```

`HTTPError` 的固定映射：

| 入参可 `errors.Is` 到 | status | code | message |
|------------------------|--------|------|---------|
| `ErrTokenRevoked` | 401 | `token_revoked` | 令牌已撤销，请重新创建 |
| `ErrTokenExpired` | 401 | `token_expired` | 令牌已过期，请重新登录 |
| `ErrUnauthorized` | 401 | `authorization_required` | 未登录或凭据无效 |
| 其他（含 `ErrUpstream` 与未知错误） | 502 | `auth_upstream_unavailable` | 身份云暂时不可用，请稍后重试 |

`WWWAuthenticate` 返回 RFC 6750 §3 的挑战头；502 与未知错误返回空串。

| 情形 | 返回值 |
|------|--------|
| `ErrTokenRevoked` | `ChallengeRevoked` |
| `ErrTokenExpired` | `ChallengeExpired` |
| `ErrUnauthorized`，且 `*Error.Status == 0` | `ChallengeNoCredentials` |
| `ErrUnauthorized`，其余情形 | `ChallengeInvalidToken` |
| 其他错误 | `""` |

挑战值常量：

```go
const (
	ChallengeNoCredentials     = "Bearer"
	ChallengeInvalidToken      = `Bearer error="invalid_token", error_description="The access token is invalid"`
	ChallengeRevoked           = `Bearer error="invalid_token", error_description="The access token was revoked"`
	ChallengeExpired           = `Bearer error="invalid_token", error_description="The access token is expired"`
	ChallengeInsufficientScope = `Bearer error="insufficient_scope", error_description="The request requires higher privileges than provided by the access token"`
)
```

`error_description` 只放 ASCII；中文文案在响应体的 `message` 里。

`WriteHTTPError` 写出两层响应体，并在有挑战值时补 `WWW-Authenticate`：

```json
{"error":{"code":"token_revoked","message":"令牌已撤销，请重新创建"}}
```

要保留自己的响应体形状时，用 `HTTPError` 取 `(status, code, message)` 自行渲染；需要挑战头时再调 `WWWAuthenticate`。

### 自定义错误映射

```go
type ErrorRule struct {
	Match   func(error) bool
	Status  int
	Code    string
	Message string
}

type ErrorMapper struct {
	Rules []ErrorRule
}

func Is(target error) func(error) bool
func (m ErrorMapper) Map(err error) (status int, code, message string)
func HTTPErrorWith(err error, mapper ErrorMapper) (status int, code, message string)
func WriteHTTPErrorWith(w http.ResponseWriter, err error, mapper ErrorMapper)
```

`ErrorMapper` 按顺序匹配 `Rules`，先命中先用；全部未命中时退回 `HTTPError`。`Is(target)` 便于按 `errors.Is` 匹配领域错误。

`WriteHTTPErrorWith` 写出与 `WriteHTTPError` 相同的两层响应体；自定义规则映射到 401 且无具体错误语义时补 `ChallengeInvalidToken`，映射到 403 时补 `ChallengeInsufficientScope`。

## pkg/tokenverify

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/tokenverify"`

本地验签 JWT。只接受 `RS256` 与 `HS256`，拒绝 `none` 与未知算法。

### Config

```go
type Config struct {
	HMACSecret          string
	StaticPublicJWK     string
	StaticPublicPEM     string
	StaticPublicPEMFile string
	JWKSURL             string
	JWKSCacheTTL        time.Duration
	JWKSRefreshOnUnknownKey bool
	JWKSStaleOnError    bool
	JWKSMinRefreshInterval time.Duration
	Issuer              string
	Audience            string
	Now                 func() time.Time
}
```

| 字段 | 说明 |
|------|------|
| `HMACSecret` | HS256 共享密钥。留空时 HS256 令牌一律 `ErrInvalidToken`。 |
| `StaticPublicJWK` | JWK 或 JWKS JSON 全文（`{"keys":[...]}`）。 |
| `StaticPublicPEM` | RSA 公钥 PEM 全文；兼容多块 PEM、PKIX / PKCS1、base64(PEM) 与文件路径。 |
| `StaticPublicPEMFile` | RSA 公钥 PEM 文件路径；文件内容也可为 base64(PEM)。 |
| `JWKSURL` | 远程 JWKS 地址。 |
| `JWKSCacheTTL` | 远程 JWKS 缓存时长；不填或 `<= 0` 时按 5 分钟。 |
| `JWKSRefreshOnUnknownKey` | 缓存中没有令牌 `kid` 时主动刷新一次；默认关闭。 |
| `JWKSStaleOnError` | 拉取 JWKS 失败时继续使用已有缓存；默认关闭。 |
| `JWKSMinRefreshInterval` | 未知 `kid` 强制刷新或失败重试的最小间隔；启用上述选项且未配置时按 30 秒。 |
| `Issuer` | 非空才校验 `iss`。 |
| `Audience` | 非空才校验 `aud`。 |
| `Now` | 注入时钟，测试用；`nil` 时用 `time.Now`。 |

RS256 令牌要能验，`StaticPublicJWK` / `StaticPublicPEM` / `JWKSURL` 三选一；都留空则 RS256 令牌一律 `ErrInvalidToken`。身份云当前没有发布 JWKS，走本地验签需要人工分发公钥 PEM。

### 函数与类型

```go
func New(cfg Config) (*Verifier, error)
func (v *Verifier) Verify(ctx context.Context, raw string) (*Claims, error)
func ParseClaims(payloadPart string) (*Claims, error)
```

| 符号 | 说明 |
|------|------|
| `New(cfg)` | 构造 `Verifier`。静态 JWK/PEM 解析失败时立即返回错误，不必等到第一个请求。 |
| `Verify(ctx, raw)` | 校验令牌并返回标准化 claims。`raw` 可带 `Bearer ` 前缀。 |
| `ParseClaims(payloadPart)` | 从 JWT payload 段解析并标准化 claims，不验签。 |

`Verify` 的规则：

- 不是三段式 JWT、header 解不开、算法不支持 → `ErrInvalidToken`。
- HS256：`HMACSecret` 为空或签名不匹配 → `ErrInvalidToken`。
- RS256：公钥来源为空、找不到匹配 `kid` 的公钥、验签失败 → `ErrInvalidToken`。
- `exp` 缺失或格式不对 → `ErrInvalidToken`；已过期 → `ErrExpiredToken`。
- 配置了 `Issuer` / `Audience` 时必须匹配，否则 `ErrInvalidToken`。

### Claims

```go
type Claims struct {
	Subject     string
	Issuer      string
	Audience    []string
	ExpiresAt   time.Time
	IssuedAt    time.Time
	ID          string
	Roles       []string
	Permissions []string
	Raw         map[string]any
}
```

| 字段 | 来源 |
|------|------|
| `Subject` | `sub`，兼容 `user_id`、`customer_id`；缺失时 `ErrInvalidToken`。 |
| `Issuer` | `iss`。 |
| `Audience` | `aud`，支持字符串或字符串数组。 |
| `ExpiresAt` | `exp`，必填。 |
| `IssuedAt` | `iat`，缺失时为零值。 |
| `ID` | `jti`。 |
| `Roles` | `roles`，支持数组或空格分隔字符串。 |
| `Permissions` | `permissions`，支持数组或空格分隔字符串。 |
| `Raw` | 未标准化的原始 claims。 |

错误：

```go
var (
	ErrInvalidToken error // auth: invalid token
	ErrExpiredToken error // auth: expired token
)
```

## pkg/jwks

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/jwks"`

RSA 公钥的 JWK/JWKS/PEM 解析与远程 JWKS 缓存。

```go
type Key struct {
	KeyID  string
	Public *rsa.PublicKey
}

type Provider interface {
	Keys(ctx context.Context) ([]Key, error)
}

type KeyIDProvider interface {
	KeysForKid(ctx context.Context, kid string) ([]Key, error)
}

type CachedProviderOptions struct {
	URL                 string
	TTL                 time.Duration
	Client              *http.Client
	RefreshOnUnknownKey bool
	StaleOnError        bool
	MinRefreshInterval  time.Duration
	Now                 func() time.Time
}

func NewStaticProvider(keys []Key) *StaticProvider
func (p *StaticProvider) Keys(ctx context.Context) ([]Key, error)

func NewCachedProvider(url string, ttl time.Duration, client *http.Client) *CachedProvider
func NewCachedProviderWithOptions(opts CachedProviderOptions) *CachedProvider
func (p *CachedProvider) Keys(ctx context.Context) ([]Key, error)
func (p *CachedProvider) KeysForKid(ctx context.Context, kid string) ([]Key, error)

func ParseJWKSet(raw string) ([]Key, error)
func ParseRSAPublicPEM(raw string) (Key, error)
func ParseRSAPublicPEMs(raw string) ([]Key, error)
func ParseRSAPublicPEMBase64(encoded string) ([]Key, error)
func ReadRSAPublicPEMFile(path string) ([]Key, error)
func LoadRSAPublicKeys(source string) ([]Key, error)
```

| 符号 | 说明 |
|------|------|
| `NewStaticProvider` | 固定公钥集合；空集合时 `Keys` 返回 `ErrNoKeys`。 |
| `NewCachedProvider` | 远程 JWKS；`client` 为 `nil` 时用 `http.DefaultClient`，`ttl <= 0` 时按 5 分钟缓存。保持只按 TTL 刷新的原行为。 |
| `NewCachedProviderWithOptions` | 按选项创建远程 JWKS；可启用未知 `kid` 刷新、失败时使用旧缓存与最小刷新间隔。 |
| `KeysForKid` | 按 `kid` 取公钥；启用 `RefreshOnUnknownKey` 时缓存未命中会触发一次刷新（singleflight + 最小间隔）。 |
| `ParseJWKSet` | 接受单个 JWK 或 JWKS JSON，只取 `kty: RSA` 的条目。 |
| `ParseRSAPublicPEM` | 解析第一个 RSA 公钥 PEM，兼容 PKIX 与 PKCS1。 |
| `ParseRSAPublicPEMs` | 解析多块 PEM 中的全部 RSA 公钥，支持 PKIX（`PUBLIC KEY`）与 PKCS1（`RSA PUBLIC KEY`）。 |
| `ParseRSAPublicPEMBase64` | 先 base64 解码再解析 PEM。 |
| `ReadRSAPublicPEMFile` | 读取文件并解析 PEM 或 base64(PEM)。 |
| `LoadRSAPublicKeys` | 统一加载入口：PEM 全文、base64(PEM) 或文件路径。 |

错误：

```go
var (
	ErrNoKeys     error // jwks: no rsa public keys
	ErrInvalidJWK error // jwks: invalid jwk
)
```

`CachedProvider.Keys` 在 TTL 内直接返回缓存；过期或首次调用时拉取 `url`，响应体最多读 1 MB，非 2xx 返回错误。启用 `StaleOnError` 后，拉取失败且已有缓存时返回旧公钥集合；`RefreshOnUnknownKey` 仅在 `KeysForKid` 命中未知 `kid` 时触发，最小刷新间隔避免重复打上游。

## pkg/middleware

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/middleware"`

把本地验签与权限检查挂到 `net/http` 上。

```go
type Verifier interface {
	Verify(ctx context.Context, raw string) (*tokenverify.Claims, error)
}

type Identity struct {
	Subject     string
	Roles       []string
	Permissions []string
	Claims      *tokenverify.Claims
}

func FromContext(ctx context.Context) (Identity, bool)
func RequireAuth(verifier Verifier) func(http.Handler) http.Handler
func RequirePermission(checker rbac.PermissionChecker, permission string) func(http.Handler) http.Handler
```

| 符号 | 说明 |
|------|------|
| `RequireAuth` | 从 `Authorization: Bearer <token>` 或服务间 `X-Service-Token` 取令牌，验过后把 `Identity` 注入上下文。 |
| `RequirePermission` | 在 `RequireAuth` 之后检查权限：先看令牌里的 `permissions`，没有再问 `rbac.PermissionChecker`。 |
| `FromContext` | 取上下文中的身份；不存在时 `ok` 为 `false`。 |

失败口径：

| 情形 | 状态码 | 响应体 | `WWW-Authenticate` |
|------|--------|--------|--------------------|
| 无令牌、不是 Bearer、`verifier` 为 `nil` | 401 | `{"error":"unauthorized"}` | `ChallengeNoCredentials` |
| 验签失败 | 401 | `{"error":"unauthorized"}` | `ChallengeInvalidToken` |
| `FromContext` 取不到身份 | 401 | `{"error":"unauthorized"}` | `ChallengeNoCredentials` |
| 令牌权限不足且 checker 判不通过（或 checker 为 `nil`） | 403 | `{"error":"forbidden"}` | `ChallengeInsufficientScope` |
| checker 自身报错 | 500 | `{"error":"permission lookup failed"}` | 无 |

中间件写的是一层 `{"error":"..."}`，与 `identity.WriteHTTPError` 的两层体不同。userinfo 校验与本地验签各有一套对外口径，选一套即可。

## pkg/rbac

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/rbac"`

角色权限纯逻辑。

```go
const PermissionAll = "*:*"

type PermissionChecker interface {
	HasPermission(ctx context.Context, subject, permission string) (bool, error)
}

type RolePermissions map[string][]string

func NewMemoryChecker(userRoles, rolePerms RolePermissions) *MemoryChecker
func (c *MemoryChecker) HasPermission(ctx context.Context, subject, permission string) (bool, error)
func HasAny(perms []string, required string) bool
```

| 符号 | 说明 |
|------|------|
| `PermissionAll` | 通配权限 `*:*`。 |
| `PermissionChecker` | 按主体和权限判断是否允许；数据来源由使用方提供。 |
| `NewMemoryChecker` | 用用户→角色、角色→权限两张表构造内存检查器；构造时复制入参。 |
| `MemoryChecker.HasPermission` | 去两侧空白后匹配；主体或权限为空返回 `false`。 |
| `HasAny` | 权限切片中是否含目标权限或 `*:*`。 |

## pkg/owner

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/owner"`

```go
func MatchSubject(subject, ownerID string) bool
```

两侧去空白后比较；`subject` 为空时返回 `false`。

## pkg/servicetoken

`import "github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/servicetoken"`

用 `SECRET_KEY` 签发 HS256 服务间凭据。

```go
func NewSigner(secret, issuer, audience string) *Signer
func (s *Signer) Sign(subject string, ttl time.Duration, options ...Option) (string, error)

func WithRoles(roles ...string) Option
func WithPermissions(perms ...string) Option
```

| 符号 | 说明 |
|------|------|
| `NewSigner` | 构造签发器；三个入参都去两侧空白。 |
| `Sign` | 签发服务 token。`secret`、`subject` 为空或 `ttl <= 0` 时返回 `ErrInvalidInput`。 |
| `WithRoles` | 写入 `roles`。 |
| `WithPermissions` | 写入 `permissions`。 |

签名算法固定 HS256，header 为 `{"alg":"HS256","typ":"JWT"}`，`jti` 为 16 字节随机数。

### Claims

```go
type Claims struct {
	Issuer      string   `json:"iss,omitempty"`
	Subject     string   `json:"sub"`
	Audience    string   `json:"aud,omitempty"`
	Expires     int64    `json:"exp"`
	IssuedAt    int64    `json:"iat"`
	ID          string   `json:"jti"`
	Roles       []string `json:"roles,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

type Option func(*Claims)
```

`Sign` 必填 `sub`、`exp`、`iat`、`jti`；`iss` / `aud` 为空时省略。

错误：

```go
var ErrInvalidInput error // servicetoken: invalid input
```

## 版本

| 版本 | API |
|------|-----|
| `v0.1.1-alpha.1` 起 | `identity.HTTPError`、`identity.WriteHTTPError` 与 `Code*` 常量 |
| `v0.1.1-alpha.2` 起 | `identity.AuthBaseURL`；`WriteHTTPError` 与中间件补 `WWW-Authenticate`；`Challenge*` 常量 |
| `v0.1.1` 起 | 收口 alpha 线，API 与 `v0.1.1-alpha.2` 一致，正式版 |
| `v0.1.2-alpha.1` 起 | JWKS 未知 `kid` 刷新与 stale-on-error、多块/PKCS1/base64/文件公钥加载；`identity.ErrorMapper` 自定义错误映射 |
| `v0.1.2` 起 | 收口 `v0.1.2-alpha.1`，API 与之一致，正式版 |
| `v0.1.3` 起 | 最低 Go 版本降至 `1.18`，API 无变化 |
| `v0.1.0` 及更早 | 只有 `identity.Err*` 四类错误语义，状态码、响应体、响应头由使用方自定 |

alpha/beta 阶段允许破坏性变更；升级前读 `packages/go/CHANGELOG.md` 的「破坏点」与「迁移动作」。
