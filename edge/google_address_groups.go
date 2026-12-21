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
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// Google Cloud Armor's API and limits.
const (
	GoogleProvider = "Google Cloud Armor"
	GoogleAPI      = "https://networksecurity.googleapis.com/v1/"
	// GoogleMaxBatch is the most ranges one addItems or removeItems call
	// changes: the IPv6 limit, the lower of the two.
	GoogleMaxBatch = 20_000
)

// GoogleConfig configures a GoogleAddressGroups. Start from
// DefaultGoogleConfig, which has PHP's defaults.
type GoogleConfig struct {
	// Give one group or both ("" for none); bans of a version without a
	// group are left out as unsupported.
	IPv4Group, IPv6Group string
	// ProjectID is the groups' project; "" means the key's project_id.
	ProjectID string
	// Location is the groups' location: "global" for Cloud Armor.
	Location string
	// Clock dates the JWTs; nil means the system clock.
	Clock contracts.Clock
	// BatchSize is the number of entries added or removed per call, 1 to
	// 20,000 (1000).
	BatchSize int
	// PollMillis is the wait between two polls of an operation (1000).
	PollMillis int
	// MaxPolls is the number of polls before the operation is reported as
	// still running (120).
	MaxPolls int
	// Pause waits between polls; nil sleeps.
	Pause PauseFunc
}

// DefaultGoogleConfig returns the configuration with PHP's defaults and
// no group.
func DefaultGoogleConfig() GoogleConfig {
	return GoogleConfig{Location: "global", BatchSize: 1000, PollMillis: 1000, MaxPolls: 120}
}

type googleGroup struct {
	family enums.IPFamily
	name   string
}

// GoogleAddressGroups is Google Cloud Armor: two Network Security address
// groups (one IPv4, one IPv6; a group holds one version, fixed when it is
// created), each used by one deny rule of a global backend security
// policy, `evaluateAddressGroup('shieldon-bans-v4', origin.ip)`
// (https://docs.cloud.google.com/armor/docs/address-groups-using) (PHP
// GoogleAddressGroups). A security policy rule holds only ten ranges
// itself, so the bans go to the groups. Through the Network Security API
// (https://docs.cloud.google.com/firewall/docs/reference/network-security/rest/v1/projects.locations.addressGroups):
//
//   - Read: GET .../addressGroups/{group}, whose items are the addresses.
//   - Change: POST .../addressGroups/{group}:removeItems and :addItems
//     with {"items": [...]}; each answers with a long-running operation,
//     polled at GET /v1/{operation name} until it is done, before the
//     next.
//
// Limits (https://docs.cloud.google.com/armor/quotas): a group holds up
// to its capacity, set at creation, at most 150,000 IPv4 or 50,000 IPv6
// ranges; one call changes at most 50,000 IPv4 or 20,000 IPv6 ranges, so
// the batch size is at most 20,000. Address groups need Cloud Armor
// Enterprise.
//
// Signs in as a service account (GoogleServiceAccount) with the
// cloud-platform scope; the account needs networksecurity.addressGroups.get,
// networksecurity.addressGroups.update and networksecurity.operations.get.
type GoogleAddressGroups struct {
	http       Sender
	account    *GoogleServiceAccount
	groups     []googleGroup
	projectID  string
	location   string
	clock      contracts.Clock
	batchSize  int
	pollMillis int
	maxPolls   int
	pause      PauseFunc
}

var _ Blocklist = (*GoogleAddressGroups)(nil)

var (
	googleProjectID = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	googleLocation  = regexp.MustCompile(`^[a-z0-9-]{1,63}$`)
	googleGroupName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)
	googleOperation = regexp.MustCompile(`^projects/[a-z0-9-]+/locations/[a-z0-9-]+/operations/[A-Za-z0-9._-]{1,128}$`)
)

// NewGoogleAddressGroups returns the driver of the groups cfg names,
// signing in as account. It returns an *InvalidSettingError when the
// project, the location, a group or a number is malformed, or account is
// nil (key "google_credentials"). A nil http means NewHTTPSender(nil).
func NewGoogleAddressGroups(http Sender, account *GoogleServiceAccount, cfg GoogleConfig) (*GoogleAddressGroups, error) {
	if account == nil {
		return nil, invalidSetting("google_credentials", "The Google Cloud Armor edge needs a service account.")
	}
	http = httpOrDefault(http)
	project := cfg.ProjectID
	if project == "" {
		project = account.ProjectID()
	}
	if !googleProjectID.MatchString(project) {
		return nil, invalidSetting("google_project_id", "The Google Cloud project id must be 6 to 30 lower-case letters, digits and hyphens.")
	}
	if !googleLocation.MatchString(cfg.Location) {
		return nil, invalidSetting("google_location", `The Google Cloud location must look like "global".`)
	}
	var groups []googleGroup
	for _, g := range []googleGroup{{enums.IPFamilyV4, cfg.IPv4Group}, {enums.IPFamilyV6, cfg.IPv6Group}} {
		if g.name == "" {
			continue
		}
		if !googleGroupName.MatchString(g.name) {
			return nil, invalidSetting(fmt.Sprintf("google_%s_group", g.family), "The Google Cloud %s address group must be a name of 1 to 63 letters, digits, hyphens and underscores.", g.family)
		}
		groups = append(groups, g)
	}
	if len(groups) == 0 {
		return nil, invalidSetting("google_ipv4_group", "Google Cloud Armor needs an IPv4 or an IPv6 address group, or both.")
	}
	if cfg.BatchSize < 1 || cfg.BatchSize > GoogleMaxBatch || cfg.PollMillis < 0 || cfg.MaxPolls < 1 {
		return nil, invalidSetting("google_batch_size", "The Google Cloud Armor batch size must be 1 to 20000, the poll interval at least 0 and the polls at least 1.")
	}
	c := cfg.Clock
	if c == nil {
		c = clock.System{}
	}
	return &GoogleAddressGroups{
		http: http, account: account, groups: groups, projectID: project, location: cfg.Location, clock: c,
		batchSize: cfg.BatchSize, pollMillis: cfg.PollMillis, maxPolls: cfg.MaxPolls, pause: pauseOrSleep(cfg.Pause),
	}, nil
}

// Provider returns "Google Cloud Armor".
func (g *GoogleAddressGroups) Provider() string { return GoogleProvider }

// BatchSize returns the configured batch size.
func (g *GoogleAddressGroups) BatchSize() int { return g.batchSize }

// ProjectID returns the groups' project.
func (g *GoogleAddressGroups) ProjectID() string { return g.projectID }

// Normalize keeps the entries of a version with a group.
func (g *GoogleAddressGroups) Normalize(entry Entry) (Entry, bool) {
	for _, group := range g.groups {
		if group.family == entry.Family() {
			return entry, true
		}
	}
	return entry, false
}

// Read reads every group.
func (g *GoogleAddressGroups) Read(ctx context.Context) (Set, error) {
	var entries []Entry
	refs := map[string]string{}
	var duplicates []string
	for _, group := range g.groups {
		json, err := g.call(ctx, "GET", g.groupPath(group.name), nil)
		if err != nil {
			return Set{}, err
		}
		kind, isString := dig(json, "type").(string)
		itemsValue := dig(json, "items")
		if itemsValue == nil {
			itemsValue = []any{}
		}
		items, isList := stringList(itemsValue)
		if !isString || phpstr.Lower(kind) != string(group.family) {
			return Set{}, Unexpected(GoogleProvider, fmt.Sprintf(`the %s address group "%s" is not of type %s; give each address version its own group`,
				group.family, group.name, phpstr.Upper(string(group.family))))
		}
		if !isList {
			return Set{}, Unexpected(GoogleProvider, "the address group items are not a list")
		}
		for _, item := range items {
			entry, err := NewEntry(item, "", time.Time{})
			if err != nil {
				return Set{}, Unexpected(GoogleProvider, "an item that cannot be read")
			}
			// An IPv4-mapped item ("::ffff:192.0.2.1") in the IPv6 group
			// reads as IPv4; it is not the IPv4 ban, so it is removed from
			// this group like a repeat.
			if _, held := refs[entry.CIDR()]; entry.Family() != group.family || held {
				duplicates = append(duplicates, string(group.family)+" "+item)
				continue
			}
			entries = append(entries, entry)
			refs[entry.CIDR()] = item
		}
	}
	return NewSet(entries, refs, nil, duplicates), nil
}

// Apply removes the items of each group as Google holds them and adds the
// new ones, waiting for each operation.
func (g *GoogleAddressGroups) Apply(ctx context.Context, current Set, add, remove []Entry) (Set, error) {
	for _, group := range g.groups {
		removing := []string{}
		for _, id := range current.Duplicates() {
			family, item, _ := strings.Cut(id, " ")
			if family == string(group.family) {
				removing = append(removing, item)
			}
		}
		for _, entry := range remove {
			if entry.Family() != group.family {
				continue
			}
			item, ok := current.Ref(entry)
			if !ok {
				item = entry.Notation()
			}
			removing = append(removing, item)
		}
		adding := []string{}
		for _, entry := range add {
			if entry.Family() == group.family {
				adding = append(adding, entry.Notation())
			}
		}
		for _, change := range []struct {
			method string
			items  []string
		}{{":removeItems", removing}, {":addItems", adding}} {
			if len(change.items) == 0 {
				continue
			}
			operation, err := g.call(ctx, "POST", g.groupPath(group.name)+change.method, object{{"items", change.items}})
			if err != nil {
				return Set{}, err
			}
			if err := g.wait(ctx, operation); err != nil {
				return Set{}, err
			}
		}
	}
	return current.With(add, remove, nil), nil
}

func (g *GoogleAddressGroups) groupPath(group string) string {
	return "projects/" + g.projectID + "/locations/" + g.location + "/addressGroups/" + group
}

// wait polls the operation an answer started until it is done. It
// returns a *SyncFailedError when it failed, is still running after the
// last poll, or the answer is not understood.
func (g *GoogleAddressGroups) wait(ctx context.Context, operation any) error {
	name, ok := dig(operation, "name").(string)
	if !ok || !googleOperation.MatchString(name) {
		return Unexpected(GoogleProvider, "no operation name for the change")
	}
	for poll := 0; ; poll++ {
		if dig(operation, "done") == true {
			if failure := dig(operation, "error"); isArray(failure) {
				return OperationFailed(GoogleProvider, stringOr(dig(failure, "message"), ""))
			}
			return nil
		}
		if poll >= g.maxPolls {
			return StillPending(GoogleProvider, g.pollMillis*g.maxPolls/1000)
		}
		if err := g.pause(ctx, g.pollMillis); err != nil {
			return err
		}
		var err error
		if operation, err = g.call(ctx, "GET", name, nil); err != nil {
			return err
		}
	}
}

// call sends one API request and returns its JSON answer. It returns a
// *SyncFailedError when Google cannot be reached, refuses the sign-in or
// the request.
func (g *GoogleAddressGroups) call(ctx context.Context, method, path string, body any) (any, error) {
	token, err := g.account.AccessToken(ctx, g.http, g.clock)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{"Authorization": "Bearer " + token, "Accept": "application/json"}
	payload := ""
	if body != nil {
		payload = encodeJSON(body)
		headers["Content-Type"] = "application/json"
	}
	response, err := g.http.Send(ctx, GoogleProvider, method, GoogleAPI+path, headers, payload)
	if err != nil {
		return nil, err
	}
	json, ok := response.JSON()
	if !response.IsSuccessful() || !ok {
		detail := stringOr(dig(json, "error", "status"), "")
		if message, ok := dig(json, "error", "message").(string); ok {
			detail += ": " + message
		}
		return nil, Refused(GoogleProvider, response.Status, strings.Trim(detail, ": "), token)
	}
	return json, nil
}
