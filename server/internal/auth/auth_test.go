package auth

import "testing"

func TestSafeReturn(t *testing.T) {
	cases := map[string]string{
		"":                    "/",
		"/library":            "/library",
		"/f/abc?photo=1":      "/f/abc?photo=1",
		"https://evil.com":    "/",
		"//evil.com":          "/",
		"/\\evil.com":         "/",
		"library":             "/",
		"javascript:alert(1)": "/",
	}
	for in, want := range cases {
		if got := safeReturn(in); got != want {
			t.Errorf("safeReturn(%q) = %q, want %q", in, got, want)
		}
	}
}
