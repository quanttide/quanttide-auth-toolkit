package identity

import (
	"encoding/json"
	"errors"
	"net/http"
)

// 对外错误响应的固定形状：{"error":{"code":"...","message":"..."}}。
// code 是给机器看的稳定标识，message 是给人看的文案。
const (
	CodeTokenRevoked          = "token_revoked"
	CodeTokenExpired          = "token_expired"
	CodeAuthorizationRequired = "authorization_required"
	CodeAuthUpstreamDown      = "auth_upstream_unavailable"
)

// RFC 6750 §3 的挑战值。error_description 只放 ASCII——中文文案进响应体，
// 头里放中文会让严格的 OAuth 客户端解析失败。
const (
	// ChallengeNoCredentials 请求没带凭据时用。此时规范要求不附错误信息。
	ChallengeNoCredentials = "Bearer"
	// ChallengeInvalidToken 凭据无效、过期或已撤销。
	ChallengeInvalidToken = `Bearer error="invalid_token", error_description="The access token is invalid"`
	// ChallengeRevoked 凭据已被撤销（401）。
	ChallengeRevoked = `Bearer error="invalid_token", error_description="The access token was revoked"`
	// ChallengeExpired 凭据已过期（401）。
	ChallengeExpired = `Bearer error="invalid_token", error_description="The access token is expired"`
	// ChallengeInsufficientScope 已认证但权限不足（403）。
	ChallengeInsufficientScope = `Bearer error="insufficient_scope", error_description="The request requires higher privileges than provided by the access token"`
)

// HTTPError 把四类失败语义换算成对外的状态码、错误码与文案。
// 关掉「每个使用方各写一份映射」这条路：要自定义响应体（例如保持一层的
// {"error":"..."}）时用这个函数，其余情况直接用 WriteHTTPError。
func HTTPError(err error) (status int, code, message string) {
	switch {
	case errors.Is(err, ErrTokenRevoked):
		return http.StatusUnauthorized, CodeTokenRevoked, "令牌已撤销，请重新创建"
	case errors.Is(err, ErrTokenExpired):
		return http.StatusUnauthorized, CodeTokenExpired, "令牌已过期，请重新登录"
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized, CodeAuthorizationRequired, "未登录或凭据无效"
	default:
		// 上游故障与未知错误一律 502：身份判定失败不放行。
		return http.StatusBadGateway, CodeAuthUpstreamDown, "身份云暂时不可用，请稍后重试"
	}
}

// WWWAuthenticate 返回该错误对应的 WWW-Authenticate 头（RFC 6750 §3）。
// 401 与 403 必须带这个头，否则声明支持 Bearer 的客户端拿不到 challenge。
// 上游故障（502）不是认证挑战，返回空串。
func WWWAuthenticate(err error) string {
	switch {
	case errors.Is(err, ErrTokenRevoked):
		return ChallengeRevoked
	case errors.Is(err, ErrTokenExpired):
		return ChallengeExpired
	case errors.Is(err, ErrUnauthorized):
		var e *Error
		if errors.As(err, &e) && e.Status == 0 {
			// 根本没向上游发请求：缺凭据或不是 Bearer 方案。
			return ChallengeNoCredentials
		}
		return ChallengeInvalidToken
	default:
		return ""
	}
}

// WriteHTTPError 按 HTTPError 的换算写出响应体，并补上 WWW-Authenticate。
func WriteHTTPError(w http.ResponseWriter, err error) {
	status, code, message := HTTPError(err)
	writeJSONError(w, status, code, message, WWWAuthenticate(err))
}

func writeJSONError(w http.ResponseWriter, status int, code, message, challenge string) {
	if challenge != "" {
		w.Header().Set("WWW-Authenticate", challenge)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
