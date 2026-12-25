package edge

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"regexp"
	"sync"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// Google's sign-in for service accounts.
const (
	GoogleTokenURI = "https://oauth2.googleapis.com/token"
	GoogleScope    = "https://www.googleapis.com/auth/cloud-platform"
	// GoogleJWTLifetime is how long a JWT asks to be valid, in seconds:
	// Google's maximum.
	GoogleJWTLifetime = 3600
)

// GoogleServiceAccount is a Google Cloud service account, from its JSON
// key, signing in with a JWT as Google documents it
// (https://developers.google.com/identity/protocols/oauth2/service-account#httprest)
// (PHP GoogleServiceAccount): a JWT with the claims iss (the account's
// email), scope, aud (GoogleTokenURI), iat and exp (at most an hour
// later), signed RS256 (RSASSA-PKCS1-v1_5 with SHA-256, crypto/rsa) with
// the key's private key, is exchanged at GoogleTokenURI (grant_type
// urn:ietf:params:oauth:grant-type:jwt-bearer) for an access token, which
// is kept and reused until a minute before it expires.
//
// The key file's own token_uri is not followed: the token is always asked
// of Google's endpoint. The private key and the token are never printed.
// It is safe for concurrent use.
type GoogleServiceAccount struct {
	clientEmail string
	projectID   string
	// A pointer, so that printing the account shows an address.
	privateKey *rsa.PrivateKey

	mu    sync.Mutex
	token *accessToken
}

var serviceAccountEmail = regexp.MustCompile(`^[^@\t\n\v\f\r ]+@[^@\t\n\v\f\r ]+$`)

// NewGoogleServiceAccount returns the account of a JSON key, as Google
// hands it out. It returns an *InvalidSettingError (key
// "google_credentials") when it is not a service account key or its
// private key cannot be read (an RSA key in PEM, PKCS #8 or PKCS #1); the
// message never quotes the key.
func NewGoogleServiceAccount(json string) (*GoogleServiceAccount, error) {
	key, _ := decodeJSON(json)
	email, isEmail := dig(key, "client_email").(string)
	pemText, isPEM := dig(key, "private_key").(string)
	if dig(key, "type") != "service_account" || !isEmail || !serviceAccountEmail.MatchString(email) || !isPEM {
		return nil, invalidSetting("google_credentials", "The Google credentials must be a service account's JSON key.")
	}
	privateKey, ok := parseRSAKey(pemText)
	if !ok {
		return nil, invalidSetting("google_credentials", "The private key of the Google service account cannot be read.")
	}
	return &GoogleServiceAccount{clientEmail: email, projectID: stringOr(dig(key, "project_id"), ""), privateKey: privateKey}, nil
}

func parseRSAKey(text string) (*rsa.PrivateKey, bool) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, false
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, true
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(*rsa.PrivateKey)
	return key, err == nil && ok
}

// ClientEmail returns the account's email.
func (g *GoogleServiceAccount) ClientEmail() string { return g.clientEmail }

// ProjectID returns the key's project_id, or "".
func (g *GoogleServiceAccount) ProjectID() string { return g.projectID }

// AccessToken returns an access token for the Google Cloud APIs, signing
// in through http when the one kept has expired or is about to. It
// returns a *SyncFailedError when Google refuses the key or cannot be
// reached.
func (g *GoogleServiceAccount) AccessToken(ctx context.Context, http Sender, clock contracts.Clock) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := clock.Now()
	if g.token == nil || !g.token.isFreshAt(now) {
		body := formBody(
			[2]string{"grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer"},
			[2]string{"assertion", g.Assertion(now.Unix())},
		)
		response, err := http.Send(ctx, GoogleProvider, "POST", GoogleTokenURI, map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Accept":       "application/json",
		}, body)
		if err != nil {
			return "", err
		}
		token, err := tokenFromResponse(GoogleProvider, response, now)
		if err != nil {
			return "", err
		}
		g.token = token
	}
	return g.token.value.Reveal(), nil
}

// Assertion returns the signed JWT that asks for a token, issued at
// issuedAt (Unix seconds).
func (g *GoogleServiceAccount) Assertion(issuedAt int64) string {
	header := base64URL(encodeJSON(object{{"alg", "RS256"}, {"typ", "JWT"}}))
	claims := base64URL(encodeJSON(object{
		{"iss", g.clientEmail},
		{"scope", GoogleScope},
		{"aud", GoogleTokenURI},
		{"iat", issuedAt},
		{"exp", issuedAt + GoogleJWTLifetime},
	}))
	digest := sha256.Sum256([]byte(header + "." + claims))
	// PKCS #1 v1.5 signing is deterministic (no randomness is read). The
	// key was read when the account was built; a signature that still
	// fails (a key too small) comes out empty, and Google refuses it, as
	// in PHP.
	signature, _ := rsa.SignPKCS1v15(nil, g.privateKey, crypto.SHA256, digest[:]) // NOSONAR: RS256, which Google asks for
	return header + "." + claims + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func base64URL(data string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(data))
}
