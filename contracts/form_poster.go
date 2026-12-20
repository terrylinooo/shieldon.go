package contracts

import "context"

// FormPoster posts a form to a CAPTCHA provider's verification endpoint and
// returns its JSON answer. An implementation bounds the request with a short
// timeout: it runs while the visitor waits.
type FormPoster interface {
	// Post sends fields form-encoded to url and returns the decoded JSON
	// object. It returns an error when the request fails, the status is not
	// 2xx or the body is not a JSON object (PHP returns null for all three).
	Post(ctx context.Context, url string, fields map[string]string) (map[string]any, error)
}
