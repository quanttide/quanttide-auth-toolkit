// Package owner 提供资源属主校验工具。
package owner

import "strings"

// MatchSubject 判断资源属主是否与认证主体一致。
func MatchSubject(subject, ownerID string) bool {
	subject = strings.TrimSpace(subject)
	ownerID = strings.TrimSpace(ownerID)
	return subject != "" && subject == ownerID
}
