package edge

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// ProviderFactory builds the driver of a provider named Name (PHP's
// closures handed to EdgeProviders::build).
type ProviderFactory struct {
	Name  string
	Build func() (Blocklist, error)
}

// Build returns the providers whose drivers could be built, in order,
// leaving out the others (PHP EdgeProviders::build): what a factory
// returns as an error goes to report with the provider's name, or to
// logger without it (nil means slog.Default()). A factory whose name is
// empty, a number or given before, or without Build, or whose Build
// returns no driver and no error, is refused with an *InvalidSettingError
// (empty Key) the same way, Build not called.
func Build(factories []ProviderFactory, report ReportFunc, logger *slog.Logger) []Provider {
	var providers []Provider
	seen := map[string]bool{}
	for _, f := range factories {
		blocklist, err := buildProvider(f, seen)
		if err != nil {
			edgeReport(logger, report, err, f.Name, fmt.Sprintf(`set up the edge provider "%s"`, f.Name))
			continue
		}
		seen[f.Name] = true
		providers = append(providers, Provider{Name: f.Name, Blocklist: blocklist})
	}
	return providers
}

func buildProvider(f ProviderFactory, seen map[string]bool) (Blocklist, error) {
	if err := checkProviderName(f.Name, seen); err != nil {
		return nil, err
	}
	noDriver := invalidSetting("", `The edge provider "%s" has no driver.`, f.Name)
	if f.Build == nil {
		return nil, noDriver
	}
	blocklist, err := f.Build()
	if err == nil && blocklist == nil {
		err = noDriver
	}
	return blocklist, err
}

var providerKeys = []struct {
	name string
	keys []string
}{
	{"cloudflare", []string{"cloudflare_api_token", "cloudflare_account_id", "cloudflare_list_id"}},
	{"aws", []string{"aws_access_key_id", "aws_secret_access_key", "aws_session_token", "aws_region", "aws_scope", "aws_ipv4_set_name", "aws_ipv4_set_id", "aws_ipv6_set_name", "aws_ipv6_set_id"}},
	{"google", []string{"google_credentials", "google_project_id", "google_location", "google_ipv4_group", "google_ipv6_group"}},
	{"azure", []string{"azure_tenant_id", "azure_client_id", "azure_client_secret", "azure_subscription_id", "azure_resource_group", "azure_policy_name", "azure_policy_type", "azure_rule_prefix", "azure_first_priority", "azure_max_rules", "azure_values_per_rule", "azure_match_variable", "azure_ipv6"}},
}

// FromSettings returns the built-in drivers, from settings as they come
// from a configuration file or the environment (PHP
// EdgeProviders::fromSettings):
//
//   - "cloudflare_api_token", "cloudflare_account_id" and
//     "cloudflare_list_id", all three needed: the "cloudflare" provider.
//   - "aws_access_key_id", "aws_secret_access_key", "aws_region", and
//     "aws_ipv4_set_name" with "aws_ipv4_set_id", "aws_ipv6_set_name"
//     with "aws_ipv6_set_id" or both pairs; optional "aws_session_token"
//     and "aws_scope" ("REGIONAL", the default, or "CLOUDFRONT"): the
//     "aws" provider.
//   - "google_credentials" (a service account's JSON key, or the path of
//     the file holding it), and "google_ipv4_group", "google_ipv6_group"
//     or both; optional "google_project_id" (the key's by default) and
//     "google_location" ("global"): the "google" provider.
//   - "azure_tenant_id", "azure_client_id", "azure_client_secret",
//     "azure_subscription_id", "azure_resource_group" and
//     "azure_policy_name"; optional "azure_policy_type" ("front_door",
//     the default, or "application_gateway"), "azure_rule_prefix",
//     "azure_first_priority", "azure_max_rules", "azure_values_per_rule",
//     "azure_match_variable" ("SocketAddr" or "RemoteAddr") and
//     "azure_ipv6" (true or "1"): the "azure" provider.
//
// Values are strings, trimmed, but for the numbers of Azure, which may
// also be numbers (an int or int64, a float64 or json.Number as
// encoding/json decodes them; one that is not a whole number is refused),
// and its switch, which may be true; anything else counts as empty.
// A provider whose settings are all empty or missing is left out,
// quietly; one that is set but malformed or incomplete is left out and
// reported as Build does. Other keys are ignored.
func FromSettings(http Sender, settings map[string]any, report ReportFunc, logger *slog.Logger) []Provider {
	var factories []ProviderFactory
	for _, group := range providerKeys {
		s := map[string]string{}
		joined := ""
		for _, key := range group.keys {
			s[key] = settingValue(key, settings[key])
			joined += s[key]
		}
		if joined == "" {
			continue
		}
		build := map[string]func(Sender, map[string]string) (Blocklist, error){
			"cloudflare": cloudflareFromSettings,
			"aws":        awsFromSettings,
			"google":     googleFromSettings,
			"azure":      azureFromSettings,
		}[group.name]
		factories = append(factories, ProviderFactory{Name: group.name, Build: func() (Blocklist, error) { return build(http, s) }})
	}
	return Build(factories, report, logger)
}

// settingValue returns a setting as a string, "" for what does not count.
func settingValue(key string, value any) string {
	switch v := value.(type) {
	case string:
		return phpstr.Trim(v)
	case int:
		if azureNumbers[key] {
			return strconv.Itoa(v)
		}
	case int64:
		if azureNumbers[key] {
			return strconv.FormatInt(v, 10)
		}
	case float64:
		if azureNumbers[key] {
			return floatSetting(v)
		}
	case json.Number:
		if !azureNumbers[key] {
			break
		}
		if i, err := v.Int64(); err == nil {
			return strconv.FormatInt(i, 10)
		}
		if f, err := v.Float64(); err == nil {
			return floatSetting(f)
		}
		return string(v)
	case bool:
		if v && key == "azure_ipv6" {
			return "1"
		}
	}
	return ""
}

// azureNumbers are the settings that may be given as numbers.
var azureNumbers = map[string]bool{"azure_first_priority": true, "azure_max_rules": true, "azure_values_per_rule": true}

// floatSetting writes a number decoded as a float64 (encoding/json): an
// integral one as an integer ("20"), any other as it is ("20.5", "NaN"),
// which azureFromSettings then refuses as not a whole number.
func floatSetting(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// require returns an *InvalidSettingError with message, naming the first
// of keys missing, or nil.
func require(s map[string]string, keys []string, message string) error {
	for _, key := range keys {
		if s[key] == "" {
			return invalidSetting(key, "%s", message)
		}
	}
	return nil
}

func cloudflareFromSettings(http Sender, s map[string]string) (Blocklist, error) {
	if err := require(s, []string{"cloudflare_api_token", "cloudflare_account_id", "cloudflare_list_id"}, "The Cloudflare edge needs cloudflare_api_token, cloudflare_account_id and cloudflare_list_id."); err != nil {
		return nil, err
	}
	cfg := DefaultCloudflareConfig()
	cfg.AccountID, cfg.ListID, cfg.APIToken = s["cloudflare_account_id"], s["cloudflare_list_id"], s["cloudflare_api_token"]
	return NewCloudflareIPList(http, cfg)
}

func awsFromSettings(http Sender, s map[string]string) (Blocklist, error) {
	if err := require(s, []string{"aws_access_key_id", "aws_secret_access_key", "aws_region"}, "The AWS WAF edge needs aws_access_key_id, aws_secret_access_key, aws_region and an IP set."); err != nil {
		return nil, err
	}
	scope := enums.AWSWAFScopeRegional
	if s["aws_scope"] != "" {
		parsed, ok := enums.ParseAWSWAFScope(phpstr.Upper(s["aws_scope"]))
		if !ok {
			return nil, invalidSetting("aws_scope", "aws_scope must be REGIONAL or CLOUDFRONT.")
		}
		scope = parsed
	}
	cfg := DefaultAWSWAFConfig()
	cfg.AccessKeyID, cfg.SecretAccessKey, cfg.SessionToken = s["aws_access_key_id"], s["aws_secret_access_key"], s["aws_session_token"]
	cfg.Region, cfg.Scope = s["aws_region"], scope
	cfg.IPv4SetName, cfg.IPv4SetID = s["aws_ipv4_set_name"], s["aws_ipv4_set_id"]
	cfg.IPv6SetName, cfg.IPv6SetID = s["aws_ipv6_set_name"], s["aws_ipv6_set_id"]
	return NewAWSWAFIPSets(http, cfg)
}

func googleFromSettings(http Sender, s map[string]string) (Blocklist, error) {
	if err := require(s, []string{"google_credentials"}, "The Google Cloud Armor edge needs google_credentials and an address group."); err != nil {
		return nil, err
	}
	key := s["google_credentials"]
	if !strings.HasPrefix(key, "{") {
		key = readKeyFile(key)
		if key == "" {
			return nil, invalidSetting("google_credentials", "google_credentials must be a service account's JSON key or the path of a readable file holding it.")
		}
	}
	account, err := NewGoogleServiceAccount(key)
	if err != nil {
		return nil, err
	}
	cfg := DefaultGoogleConfig()
	cfg.IPv4Group, cfg.IPv6Group, cfg.ProjectID = s["google_ipv4_group"], s["google_ipv6_group"], s["google_project_id"]
	if s["google_location"] != "" {
		cfg.Location = s["google_location"]
	}
	return NewGoogleAddressGroups(http, account, cfg)
}

// readKeyFile returns what the regular file at path holds, or "".
func readKeyFile(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	data, _ := os.ReadFile(path)
	return string(data)
}

var settingNumber = regexp.MustCompile(`^[0-9]{1,9}$`)

func azureFromSettings(http Sender, s map[string]string) (Blocklist, error) {
	if err := require(s, []string{"azure_tenant_id", "azure_client_id", "azure_client_secret", "azure_subscription_id", "azure_resource_group", "azure_policy_name"},
		"The Azure WAF edge needs azure_tenant_id, azure_client_id, azure_client_secret, azure_subscription_id, azure_resource_group and azure_policy_name."); err != nil {
		return nil, err
	}
	cfg := DefaultAzureWAFConfig()
	if s["azure_policy_type"] != "" {
		parsed, ok := enums.ParseAzureWAFPolicyType(phpstr.Lower(s["azure_policy_type"]))
		if !ok {
			return nil, invalidSetting("azure_policy_type", "azure_policy_type must be front_door or application_gateway.")
		}
		cfg.Type = parsed
	}
	if s["azure_match_variable"] != "" {
		parsed, ok := enums.ParseAzureMatchVariable(s["azure_match_variable"])
		if !ok {
			return nil, invalidSetting("azure_match_variable", "azure_match_variable must be SocketAddr or RemoteAddr.")
		}
		cfg.MatchVariable = parsed
	}
	credentials, err := NewAzureClientCredentials(s["azure_tenant_id"], s["azure_client_id"], s["azure_client_secret"])
	if err != nil {
		return nil, err
	}
	for _, n := range []struct {
		key    string
		target *int
	}{{"azure_first_priority", &cfg.FirstPriority}, {"azure_max_rules", &cfg.MaxRules}, {"azure_values_per_rule", &cfg.ValuesPerRule}} {
		if s[n.key] == "" {
			continue
		}
		if !settingNumber.MatchString(s[n.key]) {
			return nil, invalidSetting(n.key, "%s must be a whole number.", n.key)
		}
		*n.target, _ = strconv.Atoi(s[n.key])
	}
	if s["azure_values_per_rule"] != "" && cfg.ValuesPerRule == 0 {
		// Given as 0, it is refused, as in PHP; 0 in the configuration
		// means the default.
		cfg.ValuesPerRule = -1
	}
	if s["azure_rule_prefix"] != "" {
		cfg.RulePrefix = s["azure_rule_prefix"]
	}
	switch phpstr.Lower(s["azure_ipv6"]) {
	case "1", "true", "yes", "on":
		cfg.IPv6 = true
	}
	cfg.SubscriptionID, cfg.ResourceGroup, cfg.PolicyName = s["azure_subscription_id"], s["azure_resource_group"], s["azure_policy_name"]
	return NewAzureWAFPolicy(http, credentials, cfg)
}
