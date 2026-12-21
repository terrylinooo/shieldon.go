package edge

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// Cloudflare's API and limits.
const (
	CloudflareAPI      = "https://api.cloudflare.com/client/v4"
	CloudflareProvider = "Cloudflare"
	// CloudflarePerPage is the most items Cloudflare returns in one page
	// (per_page, 1 to 500).
	CloudflarePerPage = 500
	// CloudflareMaxPages is the number of pages read before giving up:
	// more than the 500,000 items an Enterprise account may keep across
	// all its lists.
	CloudflareMaxPages = 1001
)

// CloudflareConfig configures a CloudflareIPList. Start from
// DefaultCloudflareConfig, which has PHP's defaults.
//
// It holds the API token in clear. fmt and log/slog show it redacted
// (String, GoString, LogValue), but encoding/json and the like do not:
// never encode or store a CloudflareConfig.
type CloudflareConfig struct {
	// AccountID is the account's id, 32 hexadecimal characters.
	AccountID string
	// ListID is the list's id, 32 hexadecimal characters.
	ListID string
	// APIToken needs the "Account Filter Lists Edit" permission and
	// nothing else.
	APIToken string
	// BatchSize is the number of items added or removed per bulk
	// operation, 1 to 10,000 (1000).
	BatchSize int
	// PollMillis is the wait between two polls of a bulk operation (1000).
	PollMillis int
	// MaxPolls is the number of polls before the operation is reported as
	// still pending (120).
	MaxPolls int
	// Pause waits between polls; nil sleeps.
	Pause PauseFunc
}

// DefaultCloudflareConfig returns the configuration with PHP's defaults
// and no account, list or token.
func DefaultCloudflareConfig() CloudflareConfig {
	return CloudflareConfig{BatchSize: 1000, PollMillis: 1000, MaxPolls: 120}
}

// CloudflareIPList is a Cloudflare account-level IP list, blocked by one
// WAF custom rule (`ip.src in $shieldon_bans`, action Block), through the
// Lists API (PHP CloudflareIpList):
// https://developers.cloudflare.com/waf/tools/lists/lists-api/endpoints/
//
//   - Read: GET .../rules/lists/{list_id}/items, at most CloudflarePerPage
//     items a page (the documented maximum), following
//     result_info.cursors.after.
//   - Add: POST .../items with [{"ip", "comment"}]; remove: DELETE
//     .../items with {"items": [{"id"}]}. Both are bulk operations that
//     Cloudflare applies asynchronously and that answer with an
//     operation_id, polled at GET .../rules/lists/bulk_operations/{id}
//     until "completed" or "failed". Cloudflare allows one pending bulk
//     operation per account, so each is waited for before the next is
//     sent.
//
// Cloudflare documents no limit of items per request, only 1,000,000 item
// changes and 30,000 item-changing requests per 12 hours
// (https://developers.cloudflare.com/waf/tools/lists/lists-api/), so the
// batch size is this driver's own choice; keep it large. An IP list takes
// IPv4 ranges from /8 to /32 and IPv6 ranges from /12 to /128
// (https://developers.cloudflare.com/waf/tools/lists/custom-lists/);
// Normalize refuses wider ones.
//
// The API token is kept in a secret, sent only in the Authorization
// header, and redacted from every error.
type CloudflareIPList struct {
	http       Sender
	accountID  string
	listID     string
	token      vault.Secret
	batchSize  int
	pollMillis int
	maxPolls   int
	pause      PauseFunc
}

var _ Blocklist = (*CloudflareIPList)(nil)

var hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)
var printableASCII = regexp.MustCompile(`^[\x21-\x7E]+$`)

// NewCloudflareIPList returns the driver of the list cfg names. It returns
// an *InvalidSettingError when an id, the token or a number is malformed;
// the message never quotes the token. A nil http means NewHTTPSender(nil).
func NewCloudflareIPList(http Sender, cfg CloudflareConfig) (*CloudflareIPList, error) {
	http = httpOrDefault(http)
	if !hex32.MatchString(cfg.AccountID) {
		return nil, invalidSetting("cloudflare_account_id", "The Cloudflare account id must be 32 hexadecimal characters.")
	}
	if !hex32.MatchString(cfg.ListID) {
		return nil, invalidSetting("cloudflare_list_id", "The Cloudflare list id must be 32 hexadecimal characters.")
	}
	if !printableASCII.MatchString(cfg.APIToken) {
		return nil, invalidSetting("cloudflare_api_token", "The Cloudflare API token must be printable ASCII without spaces.")
	}
	if cfg.BatchSize < 1 || cfg.BatchSize > 10_000 || cfg.PollMillis < 0 || cfg.MaxPolls < 1 {
		return nil, invalidSetting("cloudflare_batch_size", "The Cloudflare batch size must be 1 to 10000, the poll interval at least 0 and the polls at least 1.")
	}
	return &CloudflareIPList{
		http: http, accountID: cfg.AccountID, listID: cfg.ListID, token: vault.New(cfg.APIToken),
		batchSize: cfg.BatchSize, pollMillis: cfg.PollMillis, maxPolls: cfg.MaxPolls, pause: pauseOrSleep(cfg.Pause),
	}, nil
}

// Provider returns "Cloudflare".
func (c *CloudflareIPList) Provider() string { return CloudflareProvider }

// BatchSize returns the configured batch size.
func (c *CloudflareIPList) BatchSize() int { return c.batchSize }

// Normalize keeps IPv4 ranges from /8 and IPv6 ranges from /12.
func (c *CloudflareIPList) Normalize(entry Entry) (Entry, bool) {
	r := entry.Range()
	least := 12
	if r.IsIPv4() {
		least = 8
	}
	return entry, r.Prefix() >= least
}

// Read reads every page of the list.
func (c *CloudflareIPList) Read(ctx context.Context) (Set, error) {
	var entries []Entry
	refs := map[string]string{}
	var duplicates []string
	cursor := ""
	seen := map[string]bool{}

	for page := 0; page < CloudflareMaxPages; page++ {
		query := fmt.Sprintf("per_page=%d", CloudflarePerPage)
		if page > 0 {
			query += "&cursor=" + rawURLEncode(cursor)
		}
		json, err := c.call(ctx, "GET", c.listPath()+"/items?"+query, nil)
		if err != nil {
			return Set{}, err
		}
		items := dig(json, "result")
		if !isArray(items) {
			return Set{}, Unexpected(CloudflareProvider, "the list items are missing")
		}
		for _, item := range values(items) {
			entry, id, err := cloudflareItem(item)
			if err != nil {
				return Set{}, err
			}
			// Cloudflare keeps "192.0.2.1" and "::ffff:192.0.2.1" as two
			// items; the first is the entry, the rest are removed.
			if _, held := refs[entry.CIDR()]; held {
				duplicates = append(duplicates, id)
				continue
			}
			entries = append(entries, entry)
			refs[entry.CIDR()] = id
		}

		after, _ := dig(json, "result_info", "cursors", "after").(string)
		if after == "" {
			return NewSet(entries, refs, nil, duplicates), nil
		}
		if seen[after] {
			return Set{}, Unexpected(CloudflareProvider, "the same page of the list twice")
		}
		seen[after] = true
		cursor = after
	}
	return Set{}, Unexpected(CloudflareProvider, fmt.Sprintf("more than %d pages of list items", CloudflareMaxPages))
}

// Apply removes by id (the duplicates and remove), then adds with a
// comment, waiting for each bulk operation.
func (c *CloudflareIPList) Apply(ctx context.Context, current Set, add, remove []Entry) (Set, error) {
	ids := []any{}
	for _, id := range current.Duplicates() {
		ids = append(ids, object{{"id", id}})
	}
	for _, entry := range remove {
		if id, ok := current.Ref(entry); ok {
			ids = append(ids, object{{"id", id}})
		}
	}
	if len(ids) > 0 {
		if err := c.change(ctx, "DELETE", object{{"items", ids}}); err != nil {
			return Set{}, err
		}
	}
	if len(add) > 0 {
		items := make([]any, len(add))
		for i, entry := range add {
			items[i] = object{{"ip", entry.Notation()}, {"comment", CloudflareComment(entry)}}
		}
		if err := c.change(ctx, "POST", items); err != nil {
			return Set{}, err
		}
	}
	return current.With(add, remove, nil), nil
}

func (c *CloudflareIPList) change(ctx context.Context, method string, body any) error {
	json, err := c.call(ctx, method, c.listPath()+"/items", body)
	if err != nil {
		return err
	}
	return c.wait(ctx, json)
}

// CloudflareComment returns what the item says in the dashboard:
// "Shieldon: manual_ban since 2026-12-01T08:00:00Z".
func CloudflareComment(entry Entry) string {
	comment := "Shieldon"
	if entry.Reason() != "" {
		comment += ": " + string(entry.Reason())
	}
	if !entry.Since().IsZero() {
		comment += " since " + entry.Since().UTC().Format("2006-01-02T15:04:05Z")
	}
	return comment
}

func (c *CloudflareIPList) listPath() string {
	return "/accounts/" + c.accountID + "/rules/lists/" + c.listID
}

var operationID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// wait polls the bulk operation an answer started until it completes. It
// returns a *SyncFailedError when it failed, is still pending after the
// last poll, or the answer is not understood.
func (c *CloudflareIPList) wait(ctx context.Context, json any) error {
	id, ok := dig(json, "result", "operation_id").(string)
	if !ok || !operationID.MatchString(id) {
		return Unexpected(CloudflareProvider, "no operation id for the change")
	}
	for poll := 1; ; poll++ {
		json, err := c.call(ctx, "GET", "/accounts/"+c.accountID+"/rules/lists/bulk_operations/"+id, nil)
		if err != nil {
			return err
		}
		status := dig(json, "result", "status")
		switch status {
		case "completed":
			return nil
		case "failed":
			return OperationFailed(CloudflareProvider, stringOr(dig(json, "result", "error"), ""), c.token.Reveal())
		case "pending", "running":
		default:
			return Unexpected(CloudflareProvider, "an unknown state of the change")
		}
		if poll >= c.maxPolls {
			return StillPending(CloudflareProvider, c.pollMillis*c.maxPolls/1000)
		}
		if err := c.pause(ctx, c.pollMillis); err != nil {
			return err
		}
	}
}

// call sends one API request and returns its JSON answer. It returns a
// *SyncFailedError when Cloudflare cannot be reached or does not answer
// with success.
func (c *CloudflareIPList) call(ctx context.Context, method, path string, body any) (any, error) {
	headers := map[string]string{"Authorization": "Bearer " + c.token.Reveal(), "Accept": "application/json"}
	payload := ""
	if body != nil {
		payload = encodeJSON(body)
		headers["Content-Type"] = "application/json"
	}
	response, err := c.http.Send(ctx, CloudflareProvider, method, CloudflareAPI+path, headers, payload)
	if err != nil {
		return nil, err
	}
	json, ok := response.JSON()
	if !response.IsSuccessful() || !ok || dig(json, "success") != true {
		return nil, Refused(CloudflareProvider, response.Status, cloudflareErrors(json), c.token.Reveal())
	}
	return json, nil
}

// cloudflareErrors returns Cloudflare's explanation: "10000
// Authentication error; ...".
func cloudflareErrors(json any) string {
	var errors []string
	for _, e := range values(dig(json, "errors")) {
		message, ok := dig(e, "message").(string)
		if !ok {
			continue
		}
		if code, ok := jsonInt(dig(e, "code")); ok {
			message = fmt.Sprint(code) + " " + message
		}
		errors = append(errors, message)
	}
	return strings.Join(errors, "; ")
}

// cloudflareItem returns the entry and Cloudflare's id of a list item, or
// a *SyncFailedError when item is not an IP list item.
func cloudflareItem(item any) (Entry, string, error) {
	id, isID := dig(item, "id").(string)
	ip, isIP := dig(item, "ip").(string)
	if !isID || !isIP {
		return Entry{}, "", Unexpected(CloudflareProvider, "an item without an IP address; the list must be an IP list of its own")
	}
	entry, err := NewEntry(ip, "", time.Time{})
	if err != nil {
		return Entry{}, "", Unexpected(CloudflareProvider, "an item whose IP address cannot be read")
	}
	return entry, id, nil
}
