package edge

import (
	"regexp"
	"time"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// accessTokenMargin is how close to its expiry a token is fetched again,
// in seconds, so a request never goes out with one that expires on the
// way.
const accessTokenMargin = 60

// longestTokenLife caps a token's lifetime, in seconds, so its expiry
// stays a time Go can hold; no endpoint gives tokens for a century.
const longestTokenLife = 100 * 365 * 24 * 3600

// accessToken is an OAuth 2.0 access token an edge driver got for its API
// (Google's from a service-account key, Azure's from Entra ID client
// credentials), kept in a vault.Secret until it expires (PHP
// AccessToken).
type accessToken struct {
	value     vault.Secret
	expiresAt time.Time
}

// isFreshAt reports whether the token can still be sent at now.
func (t *accessToken) isFreshAt(now time.Time) bool {
	return now.Unix() < t.expiresAt.Unix()-accessTokenMargin
}

var printableToken = regexp.MustCompile(`^[\x21-\x7E]+$`)
var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

// tokenFromResponse returns the token in a token endpoint's answer (RFC
// 6749, section 5.1): {"access_token": ..., "expires_in": ...,
// "token_type": "Bearer"}. secrets are redacted from the endpoint's error
// text. It returns a *SyncFailedError when the endpoint refused the
// request (section 5.2) or answered without a token.
func tokenFromResponse(provider string, response Response, now time.Time, secrets ...string) (*accessToken, error) {
	json, ok := response.JSON()
	if !response.IsSuccessful() || !ok {
		code := stringOr(dig(json, "error"), "")
		description := stringOr(dig(json, "error_description"), "")
		if description != "" {
			description = ": " + description
		}
		return nil, SignInRefused(provider, response.Status, phpstr.Trim(code+description), secrets...)
	}

	token, isString := dig(json, "access_token").(string)
	expiresIn, isInt := jsonInt(dig(json, "expires_in"))
	// A numeric string is taken too; some token endpoints send one.
	if text, ok := dig(json, "expires_in").(string); ok && digitsOnly.MatchString(text) {
		expiresIn, isInt = parseDigits(text), true
	}
	if !isString || !printableToken.MatchString(token) || !isInt || expiresIn < 1 {
		return nil, Unexpected(provider, "no access token from the sign-in")
	}
	expiresIn = min(expiresIn, longestTokenLife)
	return &accessToken{value: vault.New(token), expiresAt: now.Add(time.Duration(expiresIn) * time.Second)}, nil
}

// parseDigits returns the number a string of digits writes, saturated at
// longestTokenLife.
func parseDigits(text string) int64 {
	var n int64
	for i := 0; i < len(text); i++ {
		n = min(n*10+int64(text[i]-'0'), longestTokenLife+1)
	}
	return n
}
