package edge

import (
	"context"
	"regexp"
	"sync"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// Entra ID's sign-in.
const (
	AzureLogin = "https://login.microsoftonline.com/"
	AzureScope = "https://management.azure.com/.default"
)

// AzureClientCredentials is an Entra ID app registration signing in with
// its client secret, by the OAuth 2.0 client credentials flow
// (https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-client-creds-grant-flow)
// (PHP AzureClientCredentials): POST
// https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token with
// client_id, client_secret, scope "https://management.azure.com/.default"
// and grant_type client_credentials. The access token is kept and reused
// until a minute before it expires; the client secret is kept in a secret
// and redacted from every error. It is safe for concurrent use.
type AzureClientCredentials struct {
	tenantID     string
	clientID     string
	clientSecret vault.Secret

	mu    sync.Mutex
	token *accessToken
}

var (
	azureTenant = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)
	azureGUID   = regexp.MustCompile(`^[0-9a-fA-F]{8}-(?:[0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)
	azureSecret = regexp.MustCompile(`^[\x21-\x7E]{1,512}$`)
)

// NewAzureClientCredentials returns the credentials of the app clientID
// (a GUID) in the directory tenantID (a GUID or one of its domains,
// "contoso.onmicrosoft.com"). It returns an *InvalidSettingError when the
// tenant, the client id or the secret is malformed; the message never
// quotes the secret.
func NewAzureClientCredentials(tenantID, clientID, clientSecret string) (*AzureClientCredentials, error) {
	if !azureTenant.MatchString(tenantID) {
		return nil, invalidSetting("azure_tenant_id", "The Azure tenant id must be a GUID or a domain name.")
	}
	if !azureGUID.MatchString(clientID) {
		return nil, invalidSetting("azure_client_id", "The Azure client id must be a GUID.")
	}
	if !azureSecret.MatchString(clientSecret) {
		return nil, invalidSetting("azure_client_secret", "The Azure client secret must be printable ASCII without spaces.")
	}
	return &AzureClientCredentials{tenantID: tenantID, clientID: clientID, clientSecret: vault.New(clientSecret)}, nil
}

// TenantID returns the directory.
func (c *AzureClientCredentials) TenantID() string { return c.tenantID }

// ClientID returns the app's id.
func (c *AzureClientCredentials) ClientID() string { return c.clientID }

// AccessToken returns an access token for Azure Resource Manager, signing
// in through http when the one kept has expired or is about to. It
// returns a *SyncFailedError when Entra ID refuses the credentials or
// cannot be reached.
func (c *AzureClientCredentials) AccessToken(ctx context.Context, http Sender, clock contracts.Clock) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := clock.Now()
	if c.token == nil || !c.token.isFreshAt(now) {
		body := formBody(
			[2]string{"client_id", c.clientID},
			[2]string{"client_secret", c.clientSecret.Reveal()},
			[2]string{"scope", AzureScope},
			[2]string{"grant_type", "client_credentials"},
		)
		response, err := http.Send(ctx, AzureWAFProvider, "POST", AzureLogin+rawURLEncode(c.tenantID)+"/oauth2/v2.0/token", map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Accept":       "application/json",
		}, body)
		if err != nil {
			return "", err
		}
		token, err := tokenFromResponse(AzureWAFProvider, response, now, c.clientSecret.Reveal())
		if err != nil {
			return "", err
		}
		c.token = token
	}
	return c.token.value.Reveal(), nil
}
