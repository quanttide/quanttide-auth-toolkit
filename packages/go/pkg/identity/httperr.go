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

// WriteHTTPError 按 HTTPError 的换算写出响应体。业务侧不再自己拼这份 JSON。
func WriteHTTPError(w http.ResponseWriter, err error) {
	status, code, message := HTTPError(err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
