package identity

import "strings"

// authBasePath 身份云挂在接入方 API 网关下的路径。
const authBasePath = "/qtcloud-auth"

// AuthBaseURL 从接入方的 API 网关基址派生身份云基址。
//
// 四个业务仓都在各自的 Config 里写过同一句 TrimRight + 拼接，这段约定归包。
// 入参为空时返回空串，让 New("") 之后的 userinfo 校验按 ErrUpstream 报错，
// 而不是拿一个相对路径去发请求。
func AuthBaseURL(apiBaseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(apiBaseURL), "/")
	if base == "" {
		return ""
	}
	return base + authBasePath
}
