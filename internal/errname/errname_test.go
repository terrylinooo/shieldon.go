package errname_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"testing"

	"github.com/terrylinooo/shieldon.go/internal/errname"
)

type Exported struct{}

func (*Exported) Error() string { return "https://user:pass@example.com/" }

type unexported struct{}

func (unexported) Error() string { return "token" }

func TestTypeNameNamesExportedTypesOnly(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{&Exported{}, "errname_test.Exported"},
		{&url.Error{}, "url.Error"},
		{unexported{}, ""},
		{errors.New("x"), ""},
		{nil, ""},
	} {
		if got := errname.TypeName(c.err); got != c.want {
			t.Errorf("%T: %q, want %q", c.err, got, c.want)
		}
	}
}

func TestHTTPCauseSaysWhatWentWrongWithoutTheMessage(t *testing.T) {
	refused := func(err error) error { return &url.Error{Op: "Get", URL: "https://example.com/?token=x", Err: err} }
	for _, c := range []struct {
		err  error
		want string
	}{
		{refused(&net.OpError{Op: "dial", Err: errors.New("refused")}), "network error"},
		{refused(context.DeadlineExceeded), "network error"},
		{refused(context.Canceled), "network error"},
		{refused(io.ErrUnexpectedEOF), "network error"},
		{refused(&tls.CertificateVerificationError{Err: errors.New("x")}), "network error"},
		{refused(x509.UnknownAuthorityError{}), "network error"},
		{refused(x509.HostnameError{}), "network error"},
		{refused(x509.CertificateInvalidError{}), "network error"},
		{refused(errors.New("unsupported protocol scheme")), "request refused by the HTTP client"},
		{fmt.Errorf("wrapped: %w", io.EOF), "network error"},
		{&Exported{}, "errname_test.Exported"},
		{unexported{}, ""},
	} {
		if got := errname.HTTPCause(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}
