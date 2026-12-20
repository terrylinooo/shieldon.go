package contracts

import "net/http"

// HTTPClient sends HTTP requests (the PSR-18 ClientInterface in PHP). It has
// the shape of (*http.Client).Do, so an *http.Client is one; the context
// travels on the request (http.NewRequestWithContext).
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}
