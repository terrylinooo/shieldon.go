package httpx

import "github.com/terrylinooo/shieldon.go/internal/requestpath"

// RoutedPath returns the path the router matches (PHP RequestPath::routed):
// the raw path, cut at "?" or "#", with its trailing "/" trimmed, then
// decoded once. "/%61dmin" and "/admin/" are "/admin", but a leading "//",
// "." and ".." segments stay, and so does a "/" that was encoded
// ("/admin%2F" is "/admin/", "/%2Fadmin" is "//admin").
//
// Components compare both readings (RoutedPath and NormalizePath), so an
// allow needs both to match. For a path without "//", ".", ".." or an
// encoded "/", they are the same.
func RoutedPath(path string) string { return requestpath.Routed(path) }

// NormalizePath returns the path as it would be once resolved (PHP
// RequestPath::normalize), which a web server, a proxy or the app itself
// may do: cut at "?" or "#", decoded once, without "//", "." or "..", so
// "/x/../admin" is "/admin". It always starts with "/".
func NormalizePath(path string) string { return requestpath.Normalize(path) }
