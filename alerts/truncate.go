package alerts

import "github.com/terrylinooo/shieldon.go/internal/textlimit"

// truncate shortens text to a chat service's limit, ending it with "…"
// (PHP Truncate::to; textlimit.Truncate).
func truncate(text string, limit int, utf16 bool) string {
	return textlimit.Truncate(text, limit, utf16)
}
