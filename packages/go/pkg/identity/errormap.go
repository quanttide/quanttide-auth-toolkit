package identity

import (
	"errors"
	"net/http"
)

// ErrorRule 把命中的错误映射成固定的对外响应。
type ErrorRule struct {
	// Match 判断错误是否适用本规则；为 nil 时不匹配。
	Match func(error) bool
	// Status 为对外状态码。
	Status int
	// Code 为对外错误码。
	Code string
	// Message 为对外文案。
	Message string
}

// Is 返回按 errors.Is 匹配 target 的 Match 函数。
func Is(target error) func(error) bool {
	return func(err error) bool {
		return errors.Is(err, target)
	}
}

// ErrorMapper 在默认 HTTPError 映射之上叠加自定义规则：
// 规则按顺序匹配，先命中先用；全部未命中时退回 HTTPError。
type ErrorMapper struct {
	Rules []ErrorRule
}

// Map 返回错误对应的状态码、错误码与文案。
func (m ErrorMapper) Map(err error) (status int, code, message string) {
	for _, rule := range m.Rules {
		if rule.Match != nil && rule.Match(err) {
			return rule.Status, rule.Code, rule.Message
		}
	}
	return HTTPError(err)
}

// HTTPErrorWith 按错误映射器换算错误；默认口径与 HTTPError 一致。
func HTTPErrorWith(err error, mapper ErrorMapper) (status int, code, message string) {
	return mapper.Map(err)
}

// WriteHTTPErrorWith 按错误映射器写出响应体，并补上包内统一的 WWW-Authenticate 挑战头。
func WriteHTTPErrorWith(w http.ResponseWriter, err error, mapper ErrorMapper) {
	status, code, message := mapper.Map(err)
	writeJSONError(w, status, code, message, challengeFor(status, err))
}

// challengeFor 优先使用错误自身的挑战头；自定义映射到 401/403 时补齐默认挑战。
func challengeFor(status int, err error) string {
	if challenge := WWWAuthenticate(err); challenge != "" {
		return challenge
	}
	switch status {
	case http.StatusUnauthorized:
		return ChallengeInvalidToken
	case http.StatusForbidden:
		return ChallengeInsufficientScope
	default:
		return ""
	}
}
