// Package identity 通过 userinfo 校验身份云 `/userinfo` 取当前凭据对应的账号。
//
// 与 pkg/tokenverify 的分工：
//   - tokenverify 本地验签 access token（用户访问令牌），需要公钥，少一次往返但只覆盖 JWT；
//   - 本包 userinfo 校验，同时覆盖 JWT 与 personal access token（PAT，`qtpat_` 前缀）。PAT 没有签名可验，
//     userinfo 校验是唯一路径，所以接身份云默认用本包。
//
// 本包不做缓存：撤销要即时生效，缓存会让「撤销后还能用」出现一段窗口。
package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// User 是 `/userinfo` 的账号信息。字段与身份云返回一一对应；
// 落库只取需要的字段由使用方决定，本包不替使用方做裁剪。
type User struct {
	Sub           string `json:"sub"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	PhoneVerified bool   `json:"phone_verified"`
	Nickname      string `json:"nickname"`
	Picture       string `json:"picture"`
	Role          string `json:"role"` // 平台角色（admin / 空），不是组织内角色
	// UpdatedAt 身份云当前实际回的是账号创建时间，不是最后更新时间。
	UpdatedAt string `json:"updated_at"`
}

// 失败语义。调用方用 errors.Is 判断，不要比对字符串。
var (
	// ErrUnauthorized 无凭据，或凭据无效（含身份云未知的 401 语义）
	ErrUnauthorized = errors.New("identity: unauthorized")
	// ErrTokenRevoked PAT 已撤销——提示用户重新创建，而不是怀疑密码
	ErrTokenRevoked = errors.New("identity: token revoked")
	// ErrTokenExpired PAT 已过期
	ErrTokenExpired = errors.New("identity: token expired")
	// ErrUpstream 身份云不可用或返回了无法解析的东西。
	// 身份判定不本地化：上游故障就报故障，不自行放行。
	ErrUpstream = errors.New("identity: upstream unavailable")
)

// Error 带上身份云返回的错误码与状态码，便于日志与对外映射。
type Error struct {
	Kind   error  // ErrUnauthorized / ErrTokenRevoked / ErrTokenExpired / ErrUpstream
	Code   string // 身份云 401 响应体里的 error 字段（可能为空）
	Status int    // 对上响应状态码，未发出请求时为 0
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%v (code=%s, status=%d)", e.Kind, e.Code, e.Status)
	}
	return fmt.Sprintf("%v (status=%d)", e.Kind, e.Status)
}

// Unwrap 让 errors.Is(err, ErrTokenRevoked) 可用。
func (e *Error) Unwrap() error { return e.Kind }

// bearerPrefix 大小写不敏感比较，统一按这个写回上游。
const bearerPrefix = "bearer "

// Client 是身份云客户端。BaseURL 指向身份云根（直连或经网关的 /qtcloud-auth）。
type Client struct {
	BaseURL string
	// HTTPClient 可替换（测试注入）；nil 时用带超时的默认客户端。
	HTTPClient *http.Client
}

// New 构造客户端。baseURL 允许带尾部斜杠。
func New(baseURL string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/")}
}

var defaultHTTPClient = &http.Client{Timeout: 5 * time.Second}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return defaultHTTPClient
}

// Bearer 从 Authorization 头取出令牌。只接受 Bearer 方案，大小写不敏感。
func Bearer(authorization string) (string, bool) {
	if len(authorization) <= len(bearerPrefix) {
		return "", false
	}
	if !strings.EqualFold(authorization[:len(bearerPrefix)], bearerPrefix) {
		return "", false
	}
	token := strings.TrimSpace(authorization[len(bearerPrefix):])
	if token == "" {
		return "", false
	}
	return token, true
}

// UserInfo 用 Authorization 头向身份云取账号。
//
// 返回的错误可被 errors.Is 判定为 ErrUnauthorized / ErrTokenRevoked / ErrTokenExpired / ErrUpstream；
// 需要身份云原始错误码时用 errors.As 取 *Error。
func (c *Client) UserInfo(ctx context.Context, authorization string) (User, error) {
	token, ok := Bearer(authorization)
	if !ok {
		return User{}, &Error{Kind: ErrUnauthorized}
	}
	if c.BaseURL == "" {
		return User{}, &Error{Kind: ErrUpstream}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/userinfo", nil)
	if err != nil {
		return User{}, &Error{Kind: ErrUpstream}
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return User{}, &Error{Kind: ErrUpstream}
	}
	defer resp.Body.Close() //nolint:errcheck

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	switch {
	case resp.StatusCode == http.StatusOK:
		var user User
		if readErr != nil || json.Unmarshal(body, &user) != nil {
			return User{}, &Error{Kind: ErrUpstream, Status: resp.StatusCode}
		}
		// 没有 sub 就等于没有身份：不拿用户名当主键，也不放行。
		if user.Sub == "" {
			return User{}, &Error{Kind: ErrUpstream, Status: resp.StatusCode}
		}
		return user, nil

	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		code := errorCode(body)
		kind := ErrUnauthorized
		switch code {
		case "token_revoked":
			kind = ErrTokenRevoked
		case "token_expired":
			kind = ErrTokenExpired
		}
		return User{}, &Error{Kind: kind, Code: code, Status: resp.StatusCode}

	default:
		return User{}, &Error{Kind: ErrUpstream, Status: resp.StatusCode}
	}
}

// errorCode 读身份云 401 响应体里的 error 字段（契约见 provider README：
// invalid_token / token_revoked / token_expired 三码，不许再并入其他语义）。
func errorCode(body []byte) string {
	var payload struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return ""
	}
	return payload.Error
}
