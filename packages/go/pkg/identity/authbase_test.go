package identity

import "testing"

func TestAuthBaseURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"常规", "https://api.quanttide.com", "https://api.quanttide.com/qtcloud-auth"},
		{"带尾斜杠", "https://api.quanttide.com/", "https://api.quanttide.com/qtcloud-auth"},
		{"带多个尾斜杠", "https://api.quanttide.com///", "https://api.quanttide.com/qtcloud-auth"},
		{"两侧空白", "  https://api.quanttide.com  ", "https://api.quanttide.com/qtcloud-auth"},
		{"空值", "", ""},
		{"只有空白", "   ", ""},
		{"只有斜杠", "/", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AuthBaseURL(tc.in); got != tc.want {
				t.Fatalf("AuthBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
