// Package owner 提供资源属主校验工具。
package owner

import "strings"

// MatchSubject 判断资源属主是否与认证主体一致。
func MatchSubject(subject, ownerID string) bool {
	subject = strings.TrimSpace(subject)
	ownerID = strings.TrimSpace(ownerID)
	return subject != "" && subject == ownerID
}

// Scope 是资源归属维度：企业与其下属方案。
//
// 与 MatchSubject 的分工：MatchSubject 比的是「这个人是不是资源的属主」，
// Scope 比的是「这条记录属于哪个企业、哪个方案」——企业归属不是 sub，
// 所以不能用 MatchSubject 代替。
type Scope struct {
	Enterprise string
	Solution   string
}

// MatchScope 判断调用方归属与资源归属是否一致。
//
// 两个维度都要求非空且相等：缺企业或缺方案的记录没有归属，一律不匹配，
// 避免空值当成通配把跨企业访问放进来。
func MatchScope(caller, resource Scope) bool {
	callerEnterprise := strings.TrimSpace(caller.Enterprise)
	callerSolution := strings.TrimSpace(caller.Solution)
	resourceEnterprise := strings.TrimSpace(resource.Enterprise)
	resourceSolution := strings.TrimSpace(resource.Solution)
	if callerEnterprise == "" || callerSolution == "" {
		return false
	}
	if resourceEnterprise == "" || resourceSolution == "" {
		return false
	}
	return callerEnterprise == resourceEnterprise && callerSolution == resourceSolution
}
