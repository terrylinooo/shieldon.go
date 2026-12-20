package requestpath

import "testing"

// The PHP cases live in httpx/request_path_test.go, next to the public API;
// these cover the decoder's corners.
func TestRawURLDecode(t *testing.T) {
	cases := map[string]string{
		"":       "",
		"%41%62": "Ab",
		"%4":     "%4",
		"%zz":    "%zz",
		"a+b":    "a+b",
		"%2f%2F": "//",
		"%e4%BD": "\xe4\xbd",
		"100%":   "100%",
		"%%41":   "%A",
	}
	for in, want := range cases {
		if got := rawURLDecode(in); got != want {
			t.Errorf("rawURLDecode(%q) = %q, want %q", in, got, want)
		}
	}
}
