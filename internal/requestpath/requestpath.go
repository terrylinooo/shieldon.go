// Package requestpath holds the two readings of a request path (PHP
// Http\RequestPath). It is a leaf so that both inspection.Visitor and the
// public httpx.RoutedPath / httpx.NormalizePath can use it: httpx builds
// visitors, so inspection cannot import httpx.
package requestpath

import (
	"strings"
)

// Routed returns the path as Laravel's router matches it: the raw path cut
// at "?" or "#", its trailing "/" trimmed, then percent-decoded once.
func Routed(path string) string {
	path = strings.TrimRight(cut(path), "/")
	if path == "" {
		path = "/"
	}
	return rawURLDecode(path)
}

// Normalize returns the path as it would be once resolved: cut at "?" or
// "#", decoded once, without "//", "." or ".." segments, starting with "/".
func Normalize(path string) string {
	var segments []string
	for _, segment := range strings.Split(rawURLDecode(cut(path)), "/") {
		switch segment {
		case "", ".":
			continue
		case "..":
			if len(segments) > 0 {
				segments = segments[:len(segments)-1]
			}
			continue
		}
		segments = append(segments, segment)
	}
	return "/" + strings.Join(segments, "/")
}

// cut drops anything from the first "?" or "#" on (PHP strcspn).
func cut(path string) string {
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		return path[:i]
	}
	return path
}

// rawURLDecode decodes %XX sequences as PHP's rawurldecode() does: a "%"
// not followed by two hexadecimal digits stays as it is, and "+" is left
// alone.
func rawURLDecode(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isHex(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}

func unhex(c byte) byte {
	switch {
	case '0' <= c && c <= '9':
		return c - '0'
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10
	}
	return c - 'A' + 10
}
