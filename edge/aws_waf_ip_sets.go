package edge

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
)

// AWS WAF's API and limits.
const (
	AWSWAFProvider     = "AWS WAF"
	AWSWAFTargetPrefix = "AWSWAF_20190729"
	// AWSWAFMaxAddresses is the number of addresses an IP set holds at
	// most.
	AWSWAFMaxAddresses = 10_000
	// AWSWAFMaxAttempts is the number of tries of one update, the first
	// included.
	AWSWAFMaxAttempts = 3
)

// AWSWAFConfig configures an AWSWAFIPSets. Start from
// DefaultAWSWAFConfig, which has PHP's defaults.
//
// It holds the secret access key and the session token in clear. fmt and
// log/slog show them redacted (String, GoString, LogValue), but
// encoding/json and the like do not: never encode or store an
// AWSWAFConfig.
type AWSWAFConfig struct {
	AccessKeyID     string
	SecretAccessKey string
	// SessionToken is for temporary credentials (an assumed role); "" for
	// none.
	SessionToken string
	// Region is the web ACL's Region; us-east-1 for CloudFront.
	Region string
	// Scope is REGIONAL (the default) or CLOUDFRONT.
	Scope enums.AWSWAFScope
	// Give one IP set or both ("" for none); bans of a version without a
	// set are left out as unsupported.
	IPv4SetName, IPv4SetID string
	IPv6SetName, IPv6SetID string
	// Clock signs the requests; nil means the system clock.
	Clock contracts.Clock
	// BatchSize is the number of entries added or removed per update, 1
	// to 10,000 (10,000).
	BatchSize int
	// RetryMillis is the wait before a throttled update is tried again,
	// times the attempt (1000).
	RetryMillis int
	// Pause waits before a try again; nil sleeps.
	Pause PauseFunc
}

// DefaultAWSWAFConfig returns the configuration with PHP's defaults and
// no credentials, Region or IP set.
func DefaultAWSWAFConfig() AWSWAFConfig {
	return AWSWAFConfig{Scope: enums.AWSWAFScopeRegional, BatchSize: AWSWAFMaxAddresses, RetryMillis: 1000}
}

type awsIPSet struct {
	family enums.IPFamily
	name   string
	id     string
}

// AWSWAFIPSets is two AWS WAF IP sets, one per address version (an IP set
// holds one), each referenced by a Block rule of the web ACL, through the
// WAFV2 API (https://docs.aws.amazon.com/waf/latest/APIReference/) (PHP
// AwsWafIpSets):
//
//   - Read: GetIPSet, which returns the addresses and a LockToken.
//   - Change: UpdateIPSet, which replaces the whole address list and the
//     description, and needs the LockToken of the last read; a stale
//     token is refused with WAFOptimisticLockException. Apply therefore
//     reads the set again, applies the batch to what it holds now (so a
//     hand edit made meanwhile is kept, for the next run to judge), keeps
//     its description, and sends the update with the fresh token; it
//     reads and tries again on WAFOptimisticLockException, and waits and
//     tries again on ThrottlingException, up to AWSWAFMaxAttempts.
//
// Fixed quotas (https://docs.aws.amazon.com/waf/latest/developerguide/limits.html):
// 10,000 addresses in CIDR notation per IP set; one call to an Update
// action and five to a Get action per second per account and Region.
// Every address is sent in CIDR notation ("192.0.2.44/32"); every range
// but /0 is accepted.
//
// Requests are JSON 1.1 to https://wafv2.{region}.amazonaws.com/ (the
// commercial and GovCloud Regions; China and isolated Regions are
// refused) with X-Amz-Target "AWSWAF_20190729.{action}", signed with
// Signature Version 4 for the service "wafv2" (AWSSigV4). The IAM
// identity needs wafv2:GetIPSet and wafv2:UpdateIPSet on the two IP sets
// only. The secret key and the session token are kept in secrets and
// redacted from every error.
type AWSWAFIPSets struct {
	http        Sender
	signer      *AWSSigV4
	region      string
	scope       enums.AWSWAFScope
	sets        []awsIPSet
	clock       contracts.Clock
	batchSize   int
	retryMillis int
	pause       PauseFunc
}

var _ Blocklist = (*AWSWAFIPSets)(nil)

var (
	awsIsolatedRegion = regexp.MustCompile(`-iso[a-z]?-`)
	awsSetName        = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,128}$`)
	awsSetID          = regexp.MustCompile(`^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)
)

// NewAWSWAFIPSets returns the driver of the IP sets cfg names. It returns
// an *InvalidSettingError when a credential, the Region, the scope, a
// set's name or id, or a number is malformed; the message never quotes a
// secret. A nil http means NewHTTPSender(nil).
func NewAWSWAFIPSets(http Sender, cfg AWSWAFConfig) (*AWSWAFIPSets, error) {
	http = httpOrDefault(http)
	signer, err := NewAWSSigV4(cfg.AccessKeyID, cfg.SecretAccessKey, cfg.Region, "wafv2", cfg.SessionToken)
	if err != nil {
		return nil, err
	}
	// The endpoint is wafv2.{region}.amazonaws.com, which serves the
	// commercial and GovCloud Regions
	// (https://docs.aws.amazon.com/general/latest/gr/waf.html); China
	// (amazonaws.com.cn) and the isolated Regions use other domains.
	if strings.HasPrefix(cfg.Region, "cn-") || awsIsolatedRegion.MatchString(cfg.Region) {
		return nil, invalidSetting("aws_region", "AWS WAF is reached in the commercial and GovCloud Regions only; China and isolated Regions are not supported.")
	}
	if _, ok := enums.ParseAWSWAFScope(string(cfg.Scope)); !ok {
		return nil, invalidSetting("aws_scope", "aws_scope must be REGIONAL or CLOUDFRONT.")
	}
	if cfg.Scope == enums.AWSWAFScopeCloudFront && cfg.Region != "us-east-1" {
		return nil, invalidSetting("aws_region", "AWS WAF IP sets for CloudFront are reached in the Region us-east-1.")
	}

	var sets []awsIPSet
	for _, s := range []awsIPSet{
		{enums.IPFamilyV4, cfg.IPv4SetName, cfg.IPv4SetID},
		{enums.IPFamilyV6, cfg.IPv6SetName, cfg.IPv6SetID},
	} {
		if s.name == "" && s.id == "" {
			continue
		}
		if !awsSetName.MatchString(s.name) {
			return nil, invalidSetting(fmt.Sprintf("aws_%s_set_name", s.family), "The AWS WAF %s IP set name must be 1 to 128 letters, digits, hyphens and underscores.", s.family)
		}
		if !awsSetID.MatchString(s.id) {
			return nil, invalidSetting(fmt.Sprintf("aws_%s_set_id", s.family), "The AWS WAF %s IP set id must be a lower-case UUID.", s.family)
		}
		sets = append(sets, s)
	}
	if len(sets) == 0 {
		return nil, invalidSetting("aws_ipv4_set_name", "AWS WAF needs an IPv4 or an IPv6 IP set, or both.")
	}
	if cfg.BatchSize < 1 || cfg.BatchSize > AWSWAFMaxAddresses || cfg.RetryMillis < 0 {
		return nil, invalidSetting("aws_batch_size", "The AWS WAF batch size must be 1 to 10000 and the retry wait at least 0.")
	}
	c := cfg.Clock
	if c == nil {
		c = clock.System{}
	}
	return &AWSWAFIPSets{
		http: http, signer: signer, region: cfg.Region, scope: cfg.Scope, sets: sets, clock: c,
		batchSize: cfg.BatchSize, retryMillis: cfg.RetryMillis, pause: pauseOrSleep(cfg.Pause),
	}, nil
}

// Provider returns "AWS WAF".
func (a *AWSWAFIPSets) Provider() string { return AWSWAFProvider }

// BatchSize returns the configured batch size.
func (a *AWSWAFIPSets) BatchSize() int { return a.batchSize }

// Normalize keeps the entries of a version with a set, but /0.
func (a *AWSWAFIPSets) Normalize(entry Entry) (Entry, bool) {
	return entry, a.has(entry.Family()) && entry.Range().Prefix() > 0
}

func (a *AWSWAFIPSets) has(family enums.IPFamily) bool {
	for _, s := range a.sets {
		if s.family == family {
			return true
		}
	}
	return false
}

// Read reads every set, with its lock token.
func (a *AWSWAFIPSets) Read(ctx context.Context) (Set, error) {
	var entries []Entry
	versions := map[string]string{}
	var duplicates []string
	for _, s := range a.sets {
		got, err := a.get(ctx, s)
		if err != nil {
			return Set{}, err
		}
		entries = append(entries, got.held.list()...)
		versions[string(s.family)] = got.token
		for _, address := range got.repeated {
			duplicates = append(duplicates, string(s.family)+" "+address)
		}
	}
	return NewSet(entries, nil, versions, duplicates), nil
}

// Apply updates the sets the batch touches.
func (a *AWSWAFIPSets) Apply(ctx context.Context, current Set, add, remove []Entry) (Set, error) {
	touched := map[string]bool{}
	for _, entry := range append(append([]Entry{}, add...), remove...) {
		touched[string(entry.Family())] = true
	}
	for _, id := range current.Duplicates() {
		family, _, _ := strings.Cut(id, " ")
		touched[family] = true
	}
	versions := map[string]string{}
	for _, s := range a.sets {
		if !touched[string(s.family)] {
			continue
		}
		token, err := a.update(ctx, s, add, remove)
		if err != nil {
			return Set{}, err
		}
		versions[string(s.family)] = token
	}
	return current.With(add, remove, versions), nil
}

// update applies the entries of the set's family in add and remove to what
// it holds now, and returns its new lock token.
func (a *AWSWAFIPSets) update(ctx context.Context, s awsIPSet, add, remove []Entry) (string, error) {
	for attempt := 1; ; attempt++ {
		got, err := a.get(ctx, s)
		if err != nil {
			return "", err
		}
		for _, entry := range remove {
			got.held.remove(entry.CIDR())
		}
		for _, entry := range add {
			if entry.Family() == s.family {
				got.held.put(entry)
			}
		}
		if got.held.len() > AWSWAFMaxAddresses {
			return "", TooMany(AWSWAFProvider, got.held.len(), AWSWAFMaxAddresses, "lower max_entries.")
		}
		body := object{{"Name", s.name}, {"Id", s.id}, {"Scope", string(a.scope)}, {"Addresses", got.held.keys()}, {"LockToken", got.token}}
		if got.description != "" {
			body = append(body, field{"Description", got.description})
		}
		response, err := a.send(ctx, "UpdateIPSet", body)
		if err != nil {
			return "", err
		}
		if response.IsSuccessful() {
			json, _ := response.JSON()
			next, ok := dig(json, "NextLockToken").(string)
			if !ok || next == "" {
				return "", Unexpected(AWSWAFProvider, "no lock token after the update")
			}
			return next, nil
		}
		kind := awsErrorType(response)
		if attempt < AWSWAFMaxAttempts && kind == "WAFOptimisticLockException" {
			continue
		}
		if attempt < AWSWAFMaxAttempts && kind == "ThrottlingException" {
			if err := a.pause(ctx, a.retryMillis*attempt); err != nil {
				return "", err
			}
			continue
		}
		return "", a.refused(response)
	}
}

// awsHeld is what a set holds: its entries keyed by CIDR, its lock token,
// its description ("" for none), and the addresses that repeat an entry
// or are not of its family.
type awsHeld struct {
	held        entryMap
	token       string
	description string
	repeated    []string
}

func (a *AWSWAFIPSets) get(ctx context.Context, s awsIPSet) (awsHeld, error) {
	response, err := a.send(ctx, "GetIPSet", object{{"Name", s.name}, {"Id", s.id}, {"Scope", string(a.scope)}})
	if err != nil {
		return awsHeld{}, err
	}
	json, ok := response.JSON()
	if !response.IsSuccessful() || !ok {
		return awsHeld{}, a.refused(response)
	}
	token, isToken := dig(json, "LockToken").(string)
	addressesValue := dig(json, "IPSet", "Addresses")
	if addressesValue == nil {
		addressesValue = []any{}
	}
	addresses, isList := stringList(addressesValue)
	if !isToken || token == "" || !isList {
		return awsHeld{}, Unexpected(AWSWAFProvider, "an IP set without addresses or lock token")
	}
	version := "IPV6"
	if s.family == enums.IPFamilyV4 {
		version = "IPV4"
	}
	if dig(json, "IPSet", "IPAddressVersion") != version {
		return awsHeld{}, Unexpected(AWSWAFProvider, fmt.Sprintf("the %s IP set is not an %s set; give each address version its own set", s.family, version))
	}

	got := awsHeld{held: entryMap{at: map[string]placed{}}, token: token}
	for _, address := range addresses {
		entry, err := NewEntry(address, "", time.Time{})
		if err != nil {
			return awsHeld{}, Unexpected(AWSWAFProvider, "an address that cannot be read")
		}
		// An IPv4-mapped item ("::ffff:192.0.2.1/128") in the IPv6 set
		// reads as IPv4; it is not the IPv4 ban, so it goes like a repeat,
		// left out of the next update.
		if entry.Family() != s.family || got.held.has(entry.CIDR()) {
			got.repeated = append(got.repeated, address)
			continue
		}
		got.held.put(entry)
	}
	got.description = stringOr(dig(json, "IPSet", "Description"), "")
	return got, nil
}

// send sends one signed WAFV2 action.
func (a *AWSWAFIPSets) send(ctx context.Context, action string, body object) (Response, error) {
	url := "https://wafv2." + a.region + ".amazonaws.com/"
	payload := encodeJSON(body)
	headers := a.signer.Sign("POST", url, map[string]string{
		"Content-Type": "application/x-amz-json-1.1",
		"X-Amz-Target": AWSWAFTargetPrefix + "." + action,
	}, payload, a.clock.Now())
	return a.http.Send(ctx, AWSWAFProvider, "POST", url, headers, payload)
}

// refused returns the error AWS answered with, its secrets redacted:
// "WAFNonexistentItemException: ...".
func (a *AWSWAFIPSets) refused(response Response) *SyncFailedError {
	json, _ := response.JSON()
	message := dig(json, "message")
	if message == nil {
		message = dig(json, "Message")
	}
	detail := awsErrorType(response)
	if text, ok := message.(string); ok && text != "" {
		detail += ": " + text
	}
	detail = strings.Trim(detail, ": ")
	return Refused(AWSWAFProvider, response.Status, detail, a.signer.secretAccessKey.Reveal(), a.signer.sessionToken.Reveal())
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// awsErrorType returns the error's short name ("WAFOptimisticLockException"),
// from the body's __type or the X-Amzn-ErrorType header, without the
// namespace before "#" or the details after ":".
func awsErrorType(response Response) string {
	json, _ := response.JSON()
	value := dig(json, "__type")
	if value == nil {
		if header, ok := response.Header("x-amzn-errortype"); ok {
			value = header
		}
	}
	kind, ok := value.(string)
	if !ok {
		return ""
	}
	if i := strings.LastIndexByte(kind, '#'); i >= 0 {
		kind = kind[i+1:]
	}
	kind, _, _ = strings.Cut(kind, ":")
	return nonAlnum.ReplaceAllString(kind, "")
}
