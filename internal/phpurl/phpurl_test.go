package phpurl

import "testing"

// Every expected value below is what parse_url() returns on PHP 8.2 and
// 8.4 (false is ok == false). The port and the drive letter, the forms
// net/url reads differently, and every branch of php_url_parse_ex2() are
// covered.
func TestParseReadsURLsAsPHPDoes(t *testing.T) {
	for in, want := range map[string]URL{
		"https://u:p@Example.com:8443/a b/%zz?q=1#f": {Scheme: "https", User: "u", Pass: "p", HasUser: true, Host: "Example.com", Port: 8443, HasPort: true, Path: "/a b/%zz", Query: "q=1"},
		"https://@h/":                {Scheme: "https", HasUser: true, Host: "h", Path: "/"},
		"https://u:@h/":              {Scheme: "https", User: "u", HasUser: true, Host: "h", Path: "/"},
		"//h:80/p?q":                 {Host: "h", Port: 80, HasPort: true, Path: "/p", Query: "q"},
		"//a:80":                     {Host: "a", Port: 80, HasPort: true},
		"a/b:80":                     {Host: "a", Port: 80, HasPort: true, Path: "/b:80"},
		"a@b:0/x":                    {User: "a", HasUser: true, Host: "b", HasPort: true, Path: "/x"},
		"h:0/x":                      {Host: "h", HasPort: true, Path: "/x"},
		"h:80?x":                     {Scheme: "h", Path: "80", Query: "x"},
		"x:":                         {Scheme: "x"},
		"mailto:a@b":                 {Scheme: "mailto", Path: "a@b"},
		"http:/p":                    {Scheme: "http", Path: "/p"},
		"FILE:///c:/x":               {Scheme: "FILE", Path: "c:/x"},
		"file:///x":                  {Scheme: "file", Path: "/x"},
		"file://h/x":                 {Scheme: "file", Host: "h", Path: "/x"},
		":x":                         {Path: ":x"},
		"a b:x":                      {Path: "a b:x"},
		"a b:":                       {Path: "a b:"},
		"a b:80/x":                   {Host: "a b", Port: 80, HasPort: true, Path: "/x"},
		"a b:123456/x":               {Path: "a b:123456/x"},
		"//x@y:1:80":                 {User: "x", HasUser: true, Host: "y:1", Port: 80, HasPort: true},
		"http://h: +8/x":             {Scheme: "http", Host: "h", Port: 8, HasPort: true, Path: "/x"},
		"http://h:-0/":               {Scheme: "http", Host: "h", HasPort: true, Path: "/"},
		"http://h:/x":                {Scheme: "http", Host: "h", Path: "/x"},
		"http://[::1]:8443/p":        {Scheme: "http", Host: "[::1]", Port: 8443, HasPort: true, Path: "/p"},
		"http://[::1]":               {Scheme: "http", Host: "[::1]"},
		"http://[::1/a":              {Scheme: "http", Host: "[:", Port: 1, HasPort: true, Path: "/a"},
		"http://h\x01/a\x7f?q\x01#f": {Scheme: "http", Host: "h_", Path: "/a_", Query: "q_"},
		"no-scheme/path":             {Path: "no-scheme/path"},
		"://example.com/":            {Path: "://example.com/"},
		"?q#f":                       {Query: "q"},
		"":                           {},
		"a?b:c":                      {Path: "a", Query: "b:c"},
		"#a:b":                       {},
	} {
		got, ok := Parse(in)
		if !ok || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"h:65536/x", ":80/x", ":", "http:///p", "http://u@/p", "http://h:123456/x",
		"http://h:99999/x", "http://h:-1/x", "http://h:x/x", "http://", "//",
	} {
		if got, ok := Parse(in); ok {
			t.Errorf("Parse(%q) = %+v, want false", in, got)
		}
	}
}
