package alerts

import "unicode/utf8"

// truncate shortens text to a chat service's limit, ending it with "…"
// (PHP Truncate::to).
//
// The limit counts characters, or UTF-16 code units when utf16 is set (for
// services that count like JavaScript, such as Telegram), where a
// character outside the BMP counts twice. Text that is not valid UTF-8 is
// cut by bytes, ending with "..."; below three, such text comes out as
// "...".
func truncate(text string, limit int, utf16 bool) string {
	if !utf8.ValidString(text) {
		if len(text) <= limit {
			return text
		}
		return text[:max(0, limit-3)] + "..."
	}
	length := 0
	kept := 0
	for i, r := range text {
		size := utf8.RuneLen(r)
		if utf16 && size == 4 {
			length += 2
		} else {
			length++
		}
		if length > limit {
			return text[:kept] + "…"
		}
		if length < limit {
			kept = i + size
		}
	}
	return text
}
