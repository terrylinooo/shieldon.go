package phpstr

import "testing"

func TestTrim(t *testing.T) {
	cases := map[string]string{
		" \t\n\r\x00\x0baws \x00": "aws",
		"\faws":                   "\faws",
		" aws":                    " aws",
		"\u0085aws":               "\u0085aws",
		"":                        "",
	}
	for in, want := range cases {
		if got := Trim(in); got != want {
			t.Errorf("Trim(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestLower(t *testing.T) {
	cases := map[string]string{
		"AWS":          "aws",
		"Mixed-Case.1": "mixed-case.1",
		"K":            "K", // Kelvin sign stays: PHP folds ASCII only.
		"ÄBC":          "Äbc",
	}
	for in, want := range cases {
		if got := Lower(in); got != want {
			t.Errorf("Lower(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestUpper(t *testing.T) {
	cases := map[string]string{
		"get":          "GET",
		"Mixed-Case.1": "MIXED-CASE.1",
		"\u0131d":      "\u0131D", // dotless i stays: PHP folds ASCII only.
		"äbc":          "äBC",
		"g\xffet":      "G\xffET", // invalid UTF-8 is kept byte for byte.
	}
	for in, want := range cases {
		if got := Upper(in); got != want {
			t.Errorf("Upper(%q) = %q; want %q", in, got, want)
		}
	}
}
