package edge_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

func names(providers []edge.Provider) []string {
	out := []string{}
	for _, p := range providers {
		out = append(out, p.Name)
	}
	return out
}

type reportedSetting struct {
	key, name, message string
}

// recordReports returns a ReportFunc keeping what it is given.
func recordReports(t *testing.T, reported *[]reportedSetting) edge.ReportFunc {
	return func(err error, name string) error {
		key := "<none>"
		var invalid *edge.InvalidSettingError
		if errors.As(err, &invalid) {
			key = invalid.Key
		}
		*reported = append(*reported, reportedSetting{key, name, err.Error()})
		return nil
	}
}

// PHP EdgeProvidersTest: "builds Cloudflare from its three settings"
func TestBuildsCloudflareFromItsThreeSettings(t *testing.T) {
	edges := edge.FromSettings(fakes.NewCloudflare(), map[string]any{
		"cloudflare_api_token":  " " + fakes.CloudflareToken + " ",
		"cloudflare_account_id": fakes.CloudflareAccount,
		"cloudflare_list_id":    fakes.CloudflareList,
		"slack_webhook_url":     "ignored",
	}, nil, nil)
	if !slices.Equal(names(edges), []string{"cloudflare"}) {
		t.Fatalf("names = %q", names(edges))
	}
	if _, ok := edges[0].Blocklist.(*edge.CloudflareIPList); !ok || readSet(t, edges[0].Blocklist).Count() != 0 {
		t.Errorf("blocklist = %T", edges[0].Blocklist)
	}
}

// PHP EdgeProvidersTest: "leaves out a provider without settings, quietly"
func TestLeavesOutAProviderWithoutSettingsQuietly(t *testing.T) {
	var reported []reportedSetting
	edges := edge.FromSettings(fakes.NewCloudflare(), map[string]any{"cloudflare_api_token": "", "cloudflare_list_id": nil, "cloudflare_account_id": 42, "azure_ipv6": false}, recordReports(t, &reported), nil)
	if len(edges) != 0 || len(reported) != 0 {
		t.Errorf("edges %q, reported %v", names(edges), reported)
	}
}

// PHP EdgeProvidersTest: "leaves out and reports a provider whose settings
// are incomplete or malformed"
func TestLeavesOutAndReportsAProviderWhoseSettingsAreIncompleteOrMalformed(t *testing.T) {
	for name, c := range map[string]struct {
		settings map[string]any
		key      string
	}{
		"no list":     {map[string]any{"cloudflare_api_token": fakes.CloudflareToken, "cloudflare_account_id": fakes.CloudflareAccount}, "cloudflare_list_id"},
		"no token":    {map[string]any{"cloudflare_account_id": fakes.CloudflareAccount, "cloudflare_list_id": fakes.CloudflareList}, "cloudflare_api_token"},
		"bad account": {map[string]any{"cloudflare_api_token": fakes.CloudflareToken, "cloudflare_account_id": "acme", "cloudflare_list_id": fakes.CloudflareList}, "cloudflare_account_id"},
	} {
		var reported []reportedSetting
		edges := edge.FromSettings(fakes.NewCloudflare(), c.settings, recordReports(t, &reported), nil)
		if len(edges) != 0 || len(reported) != 1 || reported[0].key != c.key || reported[0].name != "cloudflare" || strings.Contains(reported[0].message, fakes.CloudflareToken) {
			t.Errorf("%s: %v", name, reported)
		}
	}
}

// PHP EdgeProvidersTest: "builds providers of your own, keeping the ones
// that work" (and, in Go, refusing names PHP's array keys rule out)
func TestBuildsProvidersOfYourOwnKeepingTheOnesThatWork(t *testing.T) {
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	working := func() (edge.Blocklist, error) { return cloudflare(t, fakes.NewCloudflare(), nil), nil }
	edges := edge.Build([]edge.ProviderFactory{
		{Name: "broken", Build: func() (edge.Blocklist, error) {
			return nil, edge.NewInvalidSetting("The broken edge needs a key.", "broken_key")
		}},
		{Name: "cloudflare", Build: working},
		{Name: "cloudflare", Build: working},
		{Name: "7", Build: working},
		{Name: "nothing", Build: func() (edge.Blocklist, error) { return nil, nil }},
		{Name: "no factory"},
	}, nil, logger)
	written := log.String()
	if !slices.Equal(names(edges), []string{"cloudflare"}) ||
		!strings.Contains(written, `Shieldon could not set up the edge provider \"broken\": The broken edge needs a key.`) ||
		!strings.Contains(written, `An edge provider's name must be unique; \"cloudflare\" is given twice.`) ||
		!strings.Contains(written, `An edge provider's name must not be empty or a number.`) ||
		!strings.Contains(written, `The edge provider \"nothing\" has no driver.`) ||
		!strings.Contains(written, `The edge provider \"no factory\" has no driver.`) {
		t.Error(written)
	}
}

// PHP EdgeProvidersTest: "builds AWS WAF from its settings"
func TestBuildsAWSWAFFromItsSettings(t *testing.T) {
	api := newFakeAWSWAF("CLOUDFRONT", "us-east-1")
	edges := edge.FromSettings(api, map[string]any{
		"aws_access_key_id": awsKey, "aws_secret_access_key": awsSecret, "aws_region": "us-east-1", "aws_scope": "cloudfront",
		"aws_ipv4_set_name": "shieldon-v4", "aws_ipv4_set_id": awsV4ID, "aws_ipv6_set_name": " ",
	}, nil, nil)
	if !slices.Equal(names(edges), []string{"aws"}) {
		t.Fatalf("names = %q", names(edges))
	}
	_, v6 := edges[0].Blocklist.Normalize(mustEntry(t, "2001:db8::1"))
	if _, ok := edges[0].Blocklist.(*edge.AWSWAFIPSets); !ok || readSet(t, edges[0].Blocklist).Count() != 0 || v6 {
		t.Errorf("blocklist = %T", edges[0].Blocklist)
	}
}

// PHP EdgeProvidersTest: "builds Google Cloud Armor from a JSON key or the
// path of one"
func TestBuildsGoogleCloudArmorFromAJSONKeyOrThePathOfOne(t *testing.T) {
	file := filepath.Join(t.TempDir(), "gsa.json")
	if err := os.WriteFile(file, []byte(serviceAccountKey(googleProject)), 0o600); err != nil {
		t.Fatal(err)
	}
	fromJSON := edge.FromSettings(newFakeGoogleCloud(), map[string]any{"google_credentials": serviceAccountKey(googleProject), "google_ipv4_group": "shieldon-v4"}, nil, nil)
	fromFile := edge.FromSettings(newFakeGoogleCloud(), map[string]any{"google_credentials": file, "google_ipv6_group": "shieldon-v6", "google_project_id": "acme-prod", "google_location": "global"}, nil, nil)
	if len(fromJSON) != 1 || len(fromFile) != 1 {
		t.Fatalf("%q %q", names(fromJSON), names(fromFile))
	}
	if _, ok := fromJSON[0].Blocklist.(*edge.GoogleAddressGroups); !ok || readSet(t, fromJSON[0].Blocklist).Count() != 0 || readSet(t, fromFile[0].Blocklist).Count() != 0 {
		t.Errorf("blocklist = %T", fromJSON[0].Blocklist)
	}
}

// PHP EdgeProvidersTest: "builds Azure WAF from its settings"
func TestBuildsAzureWAFFromItsSettings(t *testing.T) {
	settings := func(more map[string]any) map[string]any {
		s := map[string]any{
			"azure_tenant_id": azureTenant, "azure_client_id": azureClient, "azure_client_secret": azureSecret,
			"azure_subscription_id": azureSubscription, "azure_resource_group": "rg-web",
		}
		for k, v := range more {
			s[k] = v
		}
		return s
	}
	frontDoor := edge.FromSettings(newFakeAzure(true), settings(map[string]any{"azure_policy_name": "ShieldonPolicy", "azure_ipv6": true, "azure_match_variable": "RemoteAddr", "azure_max_rules": 20}), nil, nil)
	gateway := edge.FromSettings(newFakeAzure(false), settings(map[string]any{
		"azure_policy_name": "shieldon-policy", "azure_policy_type": "Application_Gateway", "azure_rule_prefix": "Bans",
		"azure_first_priority": "50", "azure_max_rules": "5", "azure_values_per_rule": 600,
	}), nil, nil)
	if len(frontDoor) != 1 || len(gateway) != 1 {
		t.Fatalf("%q %q", names(frontDoor), names(gateway))
	}
	_, v6 := frontDoor[0].Blocklist.Normalize(mustEntry(t, "2001:db8::1"))
	if _, ok := frontDoor[0].Blocklist.(*edge.AzureWAFPolicy); !ok || readSet(t, frontDoor[0].Blocklist).Count() != 0 || !v6 ||
		frontDoor[0].Blocklist.BatchSize() != 12_000 || readSet(t, gateway[0].Blocklist).Count() != 0 || gateway[0].Blocklist.BatchSize() != 3000 {
		t.Errorf("batch sizes %d %d", frontDoor[0].Blocklist.BatchSize(), gateway[0].Blocklist.BatchSize())
	}
	// azure_ipv6 as text.
	for value, want := range map[string]bool{"yes": true, "On": true, "0": false} {
		edges := edge.FromSettings(newFakeAzure(true), settings(map[string]any{"azure_policy_name": "ShieldonPolicy", "azure_ipv6": value}), nil, nil)
		if _, v6 := edges[0].Blocklist.Normalize(mustEntry(t, "2001:db8::1")); v6 != want {
			t.Errorf("azure_ipv6 %q: %v", value, v6)
		}
	}
}

// PHP EdgeProvidersTest: "leaves out and reports a cloud provider whose
// settings are incomplete or malformed"
func TestLeavesOutAndReportsACloudProviderWhoseSettingsAreIncompleteOrMalformed(t *testing.T) {
	azure := func(more map[string]any) map[string]any {
		s := map[string]any{
			"azure_tenant_id": azureTenant, "azure_client_id": azureClient, "azure_client_secret": azureSecret,
			"azure_subscription_id": azureSubscription, "azure_resource_group": "rg", "azure_policy_name": "p",
		}
		for k, v := range more {
			s[k] = v
		}
		return s
	}
	unreadable := filepath.Join(t.TempDir(), "directory")
	if err := os.Mkdir(unreadable, 0o700); err != nil {
		t.Fatal(err)
	}
	for label, c := range map[string]struct {
		settings  map[string]any
		name, key string
	}{
		"aws without secret":   {map[string]any{"aws_access_key_id": awsKey, "aws_region": "us-east-1"}, "aws", "aws_secret_access_key"},
		"aws bad scope":        {map[string]any{"aws_access_key_id": awsKey, "aws_secret_access_key": awsSecret, "aws_region": "us-east-1", "aws_scope": "global"}, "aws", "aws_scope"},
		"aws without set":      {map[string]any{"aws_access_key_id": awsKey, "aws_secret_access_key": awsSecret, "aws_region": "us-east-1"}, "aws", "aws_ipv4_set_name"},
		"google without key":   {map[string]any{"google_ipv4_group": "shieldon-v4"}, "google", "google_credentials"},
		"google missing file":  {map[string]any{"google_credentials": "/nonexistent/key.json", "google_ipv4_group": "shieldon-v4"}, "google", "google_credentials"},
		"google directory":     {map[string]any{"google_credentials": unreadable, "google_ipv4_group": "shieldon-v4"}, "google", "google_credentials"},
		"google bad key":       {map[string]any{"google_credentials": `{"type": "user"}`, "google_ipv4_group": "shieldon-v4"}, "google", "google_credentials"},
		"azure without secret": {map[string]any{"azure_tenant_id": azureTenant, "azure_client_id": azureClient}, "azure", "azure_client_secret"},
		"azure bad type":       {azure(map[string]any{"azure_policy_type": "cdn"}), "azure", "azure_policy_type"},
		"azure bad variable":   {azure(map[string]any{"azure_match_variable": "XFF"}), "azure", "azure_match_variable"},
		"azure bad number":     {azure(map[string]any{"azure_max_rules": "ten"}), "azure", "azure_max_rules"},
		"azure zero values":    {azure(map[string]any{"azure_values_per_rule": 0}), "azure", "azure_values_per_rule"},
		"azure bad tenant":     {azure(map[string]any{"azure_tenant_id": "contoso tenant"}), "azure", "azure_tenant_id"},
	} {
		var reported []reportedSetting
		edges := edge.FromSettings(fakes.NewCloudflare(), c.settings, recordReports(t, &reported), nil)
		if len(edges) != 0 || len(reported) != 1 || reported[0].key != c.key || reported[0].name != c.name {
			t.Errorf("%s: %v", label, reported)
			continue
		}
		for _, secret := range []string{awsSecret, azureSecret, "PRIVATE KEY"} {
			if strings.Contains(reported[0].message, secret) {
				t.Errorf("%s quotes a secret: %s", label, reported[0].message)
			}
		}
	}
}
