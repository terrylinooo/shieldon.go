// Package errname names an error without quoting it, for the logs and
// messages of the alerts and the edge drivers: an HTTP client's or a
// store's message may quote a URL, a header or a DSN, while its type and
// its kind are safe to show.
package errname

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/url"
	"reflect"
	"unicode"
	"unicode/utf8"
)

// TypeName returns the package-qualified name of err's type ("url.Error"),
// or "" when the type is unnamed or unexported (PHP: an anonymous class).
func TypeName(err error) string {
	t := reflect.TypeOf(err)
	if t == nil {
		return ""
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	first, _ := utf8.DecodeRuneInString(t.Name())
	if !unicode.IsUpper(first) {
		return ""
	}
	return t.String()
}

// HTTPCause says what went wrong with an HTTP request, without the
// client's message, which may quote the URL or a header: "network error"
// for a failure of the connection (a net.Error, a timeout, a cancelled
// context, a cut answer, a TLS certificate that does not verify, as
// Guzzle's ConnectException), "request refused by the HTTP client" for any
// other error *http.Client reports (a *url.Error), otherwise the error
// type's name, or "" for an unexported type.
func HTTPCause(err error) string {
	var refused *url.Error
	if errors.As(err, &refused) {
		if isNetworkError(refused.Err) {
			return "network error"
		}
		return "request refused by the HTTP client"
	}
	if isNetworkError(err) {
		return "network error"
	}
	return TypeName(err)
}

func isNetworkError(err error) bool {
	var network net.Error
	return errors.As(err, &network) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		isCertificateError(err)
}

func isCertificateError(err error) bool {
	var verification *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	return errors.As(err, &verification) || errors.As(err, &authority) ||
		errors.As(err, &hostname) || errors.As(err, &invalid)
}
