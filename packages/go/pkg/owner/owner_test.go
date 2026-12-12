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
