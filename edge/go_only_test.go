package edge_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

// Go only: the numbers of Azure decoded by encoding/json (float64, or
// json.Number with UseNumber), or given as int64, count as numbers.
func TestFromSettingsTakesAzureNumbersDecodedFromJSON(t *testing.T) {
	config := fmt.Sprintf(`{"azure_tenant_id": %q, "azure_client_id": %q, "azure_client_secret": %q,
		"azure_subscription_id": %q, "azure_resource_group": "rg-web", "azure_policy_name": "ShieldonPolicy",
		"azure_first_priority": 50, "azure_max_rules": 20, "azure_values_per_rule": 300}`, azureTenant, azureClient, azureSecret, azureSubscription)
	decode := func(useNumber bool) map[string]any {
		t.Helper()
		decoder := json.NewDecoder(strings.NewReader(config))
		if useNumber {
			decoder.UseNumber()
		}
		var settings map[string]any
		if err := decoder.Decode(&settings); err != nil {
			t.Fatal(err)
		}
		return settings
	}
	plain, numbers, wide := decode(false), decode(true), decode(false)
	wide["azure_max_rules"], wide["azure_values_per_rule"] = int64(20), int64(300)
	for label, settings := range map[string]map[string]any{"float64": plain, "json.Number": numbers, "int64": wide} {
		var reported []reportedSetting
		edges := edge.FromSettings(newFakeAzure(true), settings, recordReports(t, &reported), nil)
		if len(edges) != 1 || len(reported) != 0 || edges[0].Blocklist.BatchSize() != 20*300 {
			t.Errorf("%s: %v %v", label, names(edges), reported)
		}
	}

	for label, value := range map[string]any{
		"fraction":          20.5,
		"negative":          -3.0,
		"huge":              1e300,
		"negative int64":    int64(-1),
		"json fraction":     json.Number("2.5"),
		"json out of range": json.Number("1e400"),
		"json not a number": json.Number("ten"),
	} {
		settings := decode(false)
		settings["azure_max_rules"] = value
		var reported []reportedSetting
		edges := edge.FromSettings(newFakeAzure(true), settings, recordReports(t, &reported), nil)
		if len(edges) != 0 || len(reported) != 1 || reported[0].key != "azure_max_rules" {
			t.Errorf("%s: %v %v", label, names(edges), reported)
		}
	}
	// Other settings still take strings only.
	var reported []reportedSetting
	if edges := edge.FromSettings(fakes.NewCloudflare(), map[string]any{"cloudflare_account_id": 42.0, "cloudflare_list_id": json.Number("7"), "cloudflare_api_token": int64(1)}, recordReports(t, &reported), nil); len(edges) != 0 || len(reported) != 0 {
		t.Errorf("%v %v", names(edges), reported)
	}
}

// Go only: a cancelled or timed-out sync says so through HTTPSender,
// rather than "network error".
func TestHTTPSenderSaysTheContextEndedTheRequest(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithTimeout(context.Background(), 0)
	defer stop()
	for _, c := range []struct {
		ctx  context.Context
		want string
	}{
		{cancelled, "Cloudflare could not be reached (context canceled)."},
		{expired, "Cloudflare could not be reached (context deadline exceeded)."},
	} {
		failing := fakes.NewHTTPClientFailing(&url.Error{Op: "Get", URL: "https://api.cloudflare.com/", Err: c.ctx.Err()})
		_, err := edge.NewHTTPSender(failing).Send(c.ctx, "Cloudflare", "GET", "https://api.cloudflare.com/", map[string]string{"Authorization": edgeToken}, "")
		if got := edge.Describe(edgeFailure(t, err)); got != c.want {
			t.Errorf("%q", got)
		}
	}
}

// Go only: the nil dependencies PHP's types rule out are refused at
// construction; a nil HTTP means NewHTTPSender(nil).
func TestRefusesTheNilDependenciesPHPsTypesRuleOut(t *testing.T) {
	if _, err := edge.NewSync(nil, nil); settingKey(t, err) != "" || err.Error() != "An edge sync needs a desired blocklist." {
		t.Errorf("sync: %v", err)
	}
	google := edge.DefaultGoogleConfig()
	google.IPv4Group = "shieldon-v4"
	if _, err := edge.NewGoogleAddressGroups(newFakeGoogleCloud(), nil, google); settingKey(t, err) != "google_credentials" {
		t.Errorf("google: %v", err)
	}
	if _, err := edge.NewAzureWAFPolicy(newFakeAzure(true), nil, azureConfig(true)); settingKey(t, err) != "" || err.Error() != "The Azure WAF edge needs client credentials." {
		t.Errorf("azure: %v", err)
	}

	cloudflare := edge.DefaultCloudflareConfig()
	cloudflare.AccountID, cloudflare.ListID, cloudflare.APIToken = fakes.CloudflareAccount, fakes.CloudflareList, fakes.CloudflareToken
	aws := awsConfig()
	aws.IPv4SetName, aws.IPv4SetID = "shieldon-v4", awsV4ID
	for label, build := range map[string]func() (edge.Blocklist, error){
		"cloudflare": func() (edge.Blocklist, error) { return edge.NewCloudflareIPList(nil, cloudflare) },
		"aws":        func() (edge.Blocklist, error) { return edge.NewAWSWAFIPSets(nil, aws) },
		"google": func() (edge.Blocklist, error) {
			return edge.NewGoogleAddressGroups(nil, serviceAccount(t, googleProject), google)
		},
		"azure": func() (edge.Blocklist, error) {
			return edge.NewAzureWAFPolicy(nil, azureCredentials(t, azureSecret), azureConfig(true))
		},
	} {
		if list, err := build(); err != nil || list == nil {
			t.Errorf("%s with a nil HTTP: %v", label, err)
		}
	}
}

// Go only: PHP's \w under /u (PCRE2 10.44) also takes nonspacing marks and
// connector punctuation in a resource group's name.
func TestTakesTheResourceGroupsPHPsUnicodeWordTakes(t *testing.T) {
	for _, group := range []string{"rg-cafe\u0301", "rg\u203fweb", "資源群組_1", "rg(web)"} {
		cfg := azureConfig(true)
		cfg.ResourceGroup = group
		if _, err := edge.NewAzureWAFPolicy(newFakeAzure(true), azureCredentials(t, azureSecret), cfg); err != nil {
			t.Errorf("%q: %v", group, err)
		}
	}
	for _, group := range []string{"rg web", "rg.", "rg/web", ""} {
		cfg := azureConfig(true)
		cfg.ResourceGroup = group
		if _, err := edge.NewAzureWAFPolicy(newFakeAzure(true), azureCredentials(t, azureSecret), cfg); settingKey(t, err) != "azure_resource_group" {
			t.Errorf("%q: %v", group, err)
		}
	}
}

// Go only: the configs that hold credentials print and log them redacted.
func TestConfigsPrintAndLogTheirCredentialsRedacted(t *testing.T) {
	cloudflare := edge.DefaultCloudflareConfig()
	cloudflare.AccountID, cloudflare.APIToken = fakes.CloudflareAccount, fakes.CloudflareToken
	aws := awsConfig()
	aws.SessionToken = "aws-session-token-0123456789"
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "cloudflare", cloudflare, "aws", aws)
	dump := fmt.Sprintf("%v %+v %#v %s %v %+v %#v %s", cloudflare, cloudflare, cloudflare, cloudflare, aws, aws, aws, aws) + logged.String()
	for _, secret := range []string{fakes.CloudflareToken, awsSecret, aws.SessionToken} {
		if strings.Contains(dump, secret) {
			t.Errorf("%q in %s", secret, dump)
		}
	}
	for _, shown := range []string{fakes.CloudflareAccount, awsKey, "APIToken:[redacted]", "SessionToken:[redacted]"} {
		if !strings.Contains(dump, shown) {
			t.Errorf("%q missing from %s", shown, dump)
		}
	}
	if got := edge.DefaultAWSWAFConfig().String(); !strings.Contains(got, "SecretAccessKey: SessionToken: ") {
		t.Errorf("an unset credential shows as empty: %s", got)
	}
}
