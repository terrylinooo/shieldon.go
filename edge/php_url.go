package edge

import "strings"

// rawURLEncode encodes s as PHP's rawurlencode() (RFC 3986): every byte
// but letters, digits and "-_.~" as %XX, upper-case.
func rawURLEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAlnum(c) || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte("0123456789ABCDEF"[c>>4])
		b.WriteByte("0123456789ABCDEF"[c&0xF])
	}
	return b.String()
}

// rawURLDecode decodes s as PHP's rawurldecode(): every %XX with two hex
// digits as its byte; "+" and any other "%" stay as they are.
func rawURLDecode(s string) string {
	var b strings.Builder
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
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// formBody encodes pairs as PHP's http_build_query($pairs, ”, '&',
// PHP_QUERY_RFC3986), in order.
func formBody(pairs ...[2]string) string {
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = rawURLEncode(p[0]) + "=" + rawURLEncode(p[1])
	}
	return strings.Join(parts, "&")
}
