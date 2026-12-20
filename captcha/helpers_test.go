package captcha

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/terrylinooo/shieldon.go/inspection"
)

var ctx = context.Background()

func visitor(t *testing.T, ip string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// submatch returns the first group of pattern in s, or "".
func submatch(pattern, s string) string {
	m := regexp.MustCompile(pattern).FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

func mustForm(t *testing.T, c Captcha, v *inspection.Visitor, o FormOptions) string {
	t.Helper()
	html, err := c.Form(ctx, v, o)
	if err != nil {
		t.Fatal(err)
	}
	return html
}

func mustVerify(t *testing.T, c Captcha, v *inspection.Visitor, input map[string][]string) bool {
	t.Helper()
	ok, err := c.Verify(ctx, v, input)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// wantInvalid checks that err is an ErrInvalidArgument with the message.
func wantInvalid(t *testing.T, err error, message string) {
	t.Helper()
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("error %v, want ErrInvalidArgument", err)
	}
	if message != "" && err.Error() != message {
		t.Fatalf("message\n got %q\nwant %q", err.Error(), message)
	}
}
