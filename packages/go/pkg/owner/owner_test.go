package owner

import "testing"

func TestMatchSubject(t *testing.T) {
	if !MatchSubject(" user-1 ", "user-1") {
		t.Fatal("expected subject to match owner")
	}
	if MatchSubject("", "") {
		t.Fatal("empty values must not match")
	}
}

func TestMatchScope(t *testing.T) {
	own := Scope{Enterprise: "ent-1", Solution: "consulting-intro"}
	cases := []struct {
		name     string
		caller   Scope
		resource Scope
		want     bool
	}{
		{"同一企业与方案", own, own, true},
		{"尾空格不算差异", Scope{Enterprise: " ent-1 ", Solution: " consulting-intro "}, own, true},
		{"跨企业", own, Scope{Enterprise: "ent-2", Solution: "consulting-intro"}, false},
		{"跨方案", own, Scope{Enterprise: "ent-1", Solution: "other-solution"}, false},
		{"调用方缺企业", Scope{Solution: "consulting-intro"}, own, false},
		{"调用方缺方案", Scope{Enterprise: "ent-1"}, own, false},
		{"资源缺企业", own, Scope{Solution: "consulting-intro"}, false},
		{"资源缺方案", own, Scope{Enterprise: "ent-1"}, false},
		{"两边都空", Scope{}, Scope{}, false},
		{"空对非空", Scope{}, own, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MatchScope(tc.caller, tc.resource); got != tc.want {
				t.Fatalf("MatchScope(%+v, %+v) = %v, want %v", tc.caller, tc.resource, got, tc.want)
			}
		})
	}
}
