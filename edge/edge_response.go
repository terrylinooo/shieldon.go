package edge

import "github.com/terrylinooo/shieldon.go/internal/phpstr"

// Response is an edge provider's answer, as a Sender returns it, whatever
// its status (PHP EdgeResponse).
type Response struct {
	Status int
	Body   string
	// Headers has lower-case names; repeated headers are joined with ", ".
	Headers map[string]string
}

// IsSuccessful reports whether the status is 2xx.
func (r Response) IsSuccessful() bool { return r.Status >= 200 && r.Status < 300 }

// JSON returns the body decoded, when it is a JSON object (a
// map[string]any) or array (a []any); numbers are json.Number. It returns
// false for anything else, as PHP's json() returns null.
func (r Response) JSON() (any, bool) {
	v, ok := decodeJSON(r.Body)
	if !ok || !isArray(v) {
		return nil, false
	}
	return v, true
}

// Header returns the header name (any case), or false.
func (r Response) Header(name string) (string, bool) {
	value, ok := r.Headers[phpstr.Lower(name)]
	return value, ok
}
