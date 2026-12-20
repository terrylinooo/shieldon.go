package captcha

import (
	"context"
	"net/url"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// maxTokenLength bounds the provider tokens that are sent: they are a few
// hundred to about two thousand characters.
const maxTokenLength = 4096

// siteVerification is the server-side check that reCAPTCHA and Turnstile
// share (PHP SiteVerification): post the token from the form, with the
// secret key and the visitor's IP, to the provider's siteverify endpoint.
type siteVerification struct {
	poster contracts.FormPoster
	url    string
	secret string
	field  string
}

func newSiteVerification(poster contracts.FormPoster, url, secret, field string) (siteVerification, error) {
	if phpstr.Trim(secret) == "" {
		return siteVerification{}, invalid("The CAPTCHA secret key must not be empty.")
	}
	return siteVerification{poster: poster, url: url, secret: secret, field: field}, nil
}

// confirm returns the provider's answer when it confirms the token, nil
// otherwise, and the poster's error when it could not ask.
func (s siteVerification) confirm(ctx context.Context, visitor *inspection.Visitor, input url.Values) (map[string]any, error) {
	token, ok := field(input, s.field)
	if !ok || token == "" || len(token) > maxTokenLength {
		return nil, nil
	}
	answer, err := s.poster.Post(ctx, s.url, map[string]string{
		"secret":   s.secret,
		"response": token,
		"remoteip": visitor.IP(),
	})
	if err != nil {
		return nil, err
	}
	if success, _ := answer["success"].(bool); !success {
		return nil, nil
	}
	return answer, nil
}

// checkSiteKey returns an error when the site key is empty.
func checkSiteKey(siteKey string) error {
	if phpstr.Trim(siteKey) == "" {
		return invalid("The CAPTCHA site key must not be empty.")
	}
	return nil
}
