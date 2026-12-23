package panel

import (
	"cmp"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// expectsJSON reports whether the request wants a JSON answer, as
// Laravel's Request::expectsJson() decides: an XMLHttpRequest (not PJAX)
// that accepts anything, or an Accept whose preferred type is JSON. The
// frontend sends both on every API call.
func expectsJSON(r *http.Request) bool {
	accepted := acceptable(r.Header.Values("Accept"))
	ajax := r.Header.Get("X-Requested-With") == "XMLHttpRequest" && r.Header.Get("X-PJAX") == ""
	if ajax && (len(accepted) == 0 || accepted[0] == "*/*" || accepted[0] == "*") {
		return true
	}
	return len(accepted) > 0 && (strings.Contains(accepted[0], "/json") || strings.Contains(accepted[0], "+json"))
}

// acceptable returns the media types of Accept, lower-case, by quality
// (highest first; ties keep their order), without those of quality 0.
func acceptable(values []string) []string {
	type accepted struct {
		media   string
		quality float64
	}
	var list []accepted
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			media, params, _ := strings.Cut(item, ";")
			media = strings.ToLower(strings.TrimSpace(media))
			if media == "" {
				continue
			}
			quality := 1.0
			for _, param := range strings.Split(params, ";") {
				name, v, _ := strings.Cut(strings.TrimSpace(param), "=")
				if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); strings.EqualFold(name, "q") && err == nil {
					quality = q
				}
			}
			if quality > 0 {
				list = append(list, accepted{media, quality})
			}
		}
	}
	slices.SortStableFunc(list, func(a, b accepted) int { return cmp.Compare(b.quality, a.quality) })
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = a.media
	}
	return out
}

// writeJSON answers status with body as JSON.
func writeJSON(w http.ResponseWriter, status int, body any) {
	// The bodies are maps of strings and the API's own structs: they
	// always encode.
	data, _ := json.Marshal(body)
	w.Header().Set("Content-Type", "application/json")
	// The API's answers hold CSRF tokens, TOTP secrets and recovery
	// codes: no cache keeps them (Laravel adds "no-cache, private" to
	// every answer, PHP's API middleware "no-store").
	w.Header().Set("Cache-Control", "no-store, private")
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

// writeHTMLError answers status with a plain HTML error page, as Laravel
// answers a request that does not ask for JSON.
func writeHTMLError(w http.ResponseWriter, status int) {
	text := http.StatusText(status)
	if status == statusPageExpired {
		text = "Page Expired"
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write([]byte("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"robots\" content=\"noindex, nofollow\">\n<title>" +
		text + "</title>\n</head>\n<body>\n<h1>" + strconv.Itoa(status) + " " + text + "</h1>\n</body>\n</html>\n"))
}

// notFound answers 404: {"message": ""} to a request that asks for JSON
// (Laravel's answer to a missing route), an HTML page otherwise.
func notFound(w http.ResponseWriter, r *http.Request) {
	if expectsJSON(r) {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": ""})
		return
	}
	writeHTMLError(w, http.StatusNotFound)
}

// equal compares two secrets (tokens, fingerprints) in constant time.
func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
