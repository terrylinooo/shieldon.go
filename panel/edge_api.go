package panel

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/internal/edgestate"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// The Edge firewalls page's reading operations (PHP EdgeController::test,
// EdgeBlocklistController::show with EdgeBlocklistView,
// EdgeRangesController's index, show and check): a provider's connection
// test, what each provider blocks, and the ranges each edge network
// connects from.

// driverNames is the {provider} and {edge} a route takes: the built-in
// drivers, which are the trusted edges too.
const driverNames = `cloudflare|aws|google|azure`

// The largest pages of the Edge firewalls page's lists.
const (
	maxBlocklistPerPage = 100
	maxRangesPerPage    = 200
)

// testEdgeProvider answers POST /api/edge/test/{provider}: the provider
// built from the settings in force, switched on or not, asked for its
// list. Nothing is changed; a failure is a result, with a message safe to
// show.
func (p *Panel) testEdgeProvider(c *call) reply {
	ctx := c.ctx()
	name := c.param("provider")
	failed := func(message string) reply {
		return jsonReply(http.StatusOK, map[string]any{"ok": false, "provider": providerOf(name), "message": message})
	}
	s, err := p.firewall.settings(ctx)
	if err != nil {
		return failed(describeEdge(err))
	}
	e := p.firewall.edgeOf(ctx, s, []string{name})
	driver, built := e.built[name]
	if !built {
		return failed(e.problems[name])
	}
	held, err := driver.Read(ctx)
	if err != nil {
		return failed(describeEdge(err))
	}
	return jsonReply(http.StatusOK, map[string]any{"ok": true, "provider": driver.Provider(), "held": held.Count()})
}

// blocklistViews are the views of a provider's blocklist.
var blocklistViews = []string{"held", "pending", "excluded"}

// blocklistItem is the contract's BlocklistItem.
type blocklistItem struct {
	CIDR    string    `json:"cidr"`
	Address string    `json:"address"`
	Status  string    `json:"status"`
	Reason  *string   `json:"reason"`
	Rule    *ruleBody `json:"rule"`
}

// getEdgeBlocklist answers GET /api/edge/blocklist/{provider}?view=&search=&page=&per_page=:
// a page of what a provider switched on holds, will hold, or is kept off
// (404 for one that is off).
func (p *Panel) getEdgeBlocklist(c *call) reply {
	q := newListQuery(readInput(c.r))
	view := q.oneOf("view", blocklistViews)
	search := q.text("search", 64)
	if search != "" && !searchSyntax.MatchString(search) {
		q.errs.add("search", "Search by an address or a part of one: digits, a to f, dots, colons and a slash.")
	}
	pg := paging{page: q.integer("page", 1, 1, 1000000), perPage: q.integer("per_page", 50, 1, maxBlocklistPerPage)}
	if !q.errs.empty() {
		return invalid(q.errs)
	}
	if view == "" {
		view = "held"
	}
	ctx := c.ctx()
	f := &p.firewall
	s, err := f.settings(ctx)
	if err != nil {
		return p.failure(c.r, "the settings cannot be read", err)
	}
	name := c.param("provider")
	e := f.edge(ctx, s)
	if !slices.Contains(e.names, name) {
		return jsonReply(http.StatusNotFound, map[string]string{"message": ""})
	}
	body, err := (&blocklistView{f: f, e: e, settings: s, name: name, now: p.clock.Now()}).page(ctx, view, search, pg)
	if err != nil {
		return p.failure(c.r, "the edge state cannot be read", err)
	}
	return jsonReply(http.StatusOK, body)
}

// searchSyntax is what a search may hold: digits, a to f in any case,
// dots, colons, slashes and spaces.
var searchSyntax = regexp.MustCompile(`^[0-9A-Fa-f:./ ]*$`)

// blocklistView is one provider's blocklist, a page at a time (PHP
// EdgeBlocklistView): the entries it held after its last sync, each with
// the ban it stands for and whether the next sync keeps it; the bans it
// does not hold yet; the bans kept off it. The cap is applied as the sync
// applies it (edge.DesiredBlocklist), so the work is bounded by it. The
// provider itself is never asked.
type blocklistView struct {
	f        *firewall
	e        *edgeSetup
	settings *settings.Settings
	name     string
	now      time.Time
}

// banMatch is the ban examined for a held entry, and why it is kept off.
type banMatch struct {
	rule   rules.Rule
	reason string
}

func (v *blocklistView) page(ctx context.Context, view, search string, pg paging) (map[string]any, error) {
	now := v.now
	state := v.f.EdgeState
	normalized, searchable := edgestate.Search(search)
	cap, _ := v.settings.Int("edge.max_entries", edge.DefaultMaxEntries)
	offset := pg.offset()

	// The held entries of this page, matched to their bans below.
	var heldPage []string
	held := map[string]*banMatch{}
	total := 0
	if view == "held" && searchable {
		var err error
		if heldPage, err = state.Entries(ctx, v.name, search, pg.perPage, offset); err == nil {
			total, err = state.CountEntries(ctx, v.name, search)
		}
		if err != nil {
			return nil, err
		}
		for _, cidr := range heldPage {
			held[cidr] = nil
		}
	}
	all, err := state.CountEntries(ctx, v.name, "")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{"held": all, "pending": 0, "excluded": 0, "removing": 0}
	items := []blocklistItem{}
	desired, keptHeld, examined, overCap := 0, 0, 0, 0

	// The bans the sync pushes, in its order: the manual bans, then the
	// rest.
scan:
	for _, manual := range []bool{true, false} {
		var after *rules.Rule
		for {
			list, err := v.f.Rules.EdgeBans(ctx, manual, edge.DesiredBlocklistPage, after)
			if err != nil {
				return nil, err
			}
			if len(list) > 0 {
				last := list[len(list)-1]
				after = &last
			}
			states, err := v.e.classify(ctx, list, []string{v.name})
			if err != nil {
				return nil, err
			}
			for _, rule := range list {
				if desired >= cap {
					bans, err := v.f.Rules.CountEdgeBans(ctx)
					if err != nil {
						return nil, err
					}
					overCap = max(0, bans-examined)
					break scan
				}
				examined++
				// Each ban is one address, so one entry of its own.
				ps := states[rule.IP()][v.name]
				if _, onPage := held[ps.cidr]; onPage {
					held[ps.cidr] = &banMatch{rule: rule, reason: ps.reason}
				}
				status := "pending"
				switch {
				case ps.reason != "":
					status = "excluded"
				case ps.held:
					status = "held"
				}
				if ps.reason == "" {
					desired++
				}
				if status == "held" {
					keptHeld++
					continue
				}
				counts[status]++
				if status == view && searchable && (normalized == "" || strings.Contains(ps.cidr, normalized)) {
					if total >= offset && len(items) < pg.perPage {
						items = append(items, toBlocklistItem(ps.cidr, status, ps.reason, &rule, now))
					}
					total++
				}
			}
			if len(list) != edge.DesiredBlocklistPage {
				break
			}
		}
	}
	for _, cidr := range heldPage {
		item, err := v.heldItem(ctx, cidr, held[cidr], now)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	counts["removing"] = max(0, counts["held"]-keptHeld)
	syncs, err := state.Syncs(ctx)
	if err != nil {
		return nil, err
	}
	provider := providerOf(v.name)
	var sync *syncBody
	for _, record := range syncs {
		if record.Name == v.name {
			body := toSync(record)
			sync, provider = &body, record.Provider
			break
		}
	}
	dryRun, _ := v.settings.Bool("edge.dry_run", false)
	onChange, _ := v.settings.Bool("edge.sync_on_change", true)
	meta := map[string]any{
		"name": v.name, "provider": provider, "view": view, "counts": counts, "over_cap": overCap,
		"max_entries": cap, "dry_run": dryRun, "sync_on_change": onChange,
		// No queue here: a sync runs when it is asked for.
		"sync_queued": false, "sync": sync,
	}
	for key, value := range pg.meta(total) {
		meta[key] = value
	}
	return map[string]any{"data": items, "meta": meta}, nil
}

// heldItem is a held entry: kept when it stands for a ban the next sync
// pushes, removing otherwise, with why.
func (v *blocklistView) heldItem(ctx context.Context, cidr string, m *banMatch, now time.Time) (blocklistItem, error) {
	if m != nil {
		status := "kept"
		if m.reason != "" {
			status = "removing"
		}
		return toBlocklistItem(cidr, status, m.reason, &m.rule, now), nil
	}
	// Not among the bans examined: a ban past the cap, or none at all.
	address, single := singleAddress(cidr)
	if single {
		rule, err := v.f.Rules.Find(ctx, address)
		if err != nil {
			return blocklistItem{}, err
		}
		if rule != nil && edge.Pushes(*rule) {
			return toBlocklistItem(cidr, "removing", "over_cap", rule, now), nil
		}
	}
	return toBlocklistItem(cidr, "removing", "no_ban", nil, now), nil
}

// singleAddress returns the address of a CIDR of one address (a /32 or a
// /128), and false for a wider range.
func singleAddress(cidr string) (string, bool) {
	address, prefix, _ := strings.Cut(cidr, "/")
	if strings.Contains(address, ":") {
		return address, prefix == "128"
	}
	return address, prefix == "32"
}

func toBlocklistItem(cidr, status, reason string, rule *rules.Rule, now time.Time) blocklistItem {
	address, single := singleAddress(cidr)
	if !single {
		address = cidr
	}
	item := blocklistItem{CIDR: cidr, Address: address, Status: status, Reason: text(reason)}
	if rule != nil {
		body := toRule(*rule, now)
		item.Rule = &body
	}
	return item
}

// edgeRangesBody is the contract's EdgeRangesSummary.
type edgeRangesBody struct {
	Edge        string  `json:"edge"`
	Label       string  `json:"label"`
	Active      bool    `json:"active"`
	Refreshed   bool    `json:"refreshed"`
	Edited      *string `json:"edited"`
	Updated     string  `json:"updated"`
	Source      string  `json:"source"`
	Problem     *string `json:"problem"`
	IPv4        int     `json:"ipv4"`
	IPv6        int     `json:"ipv6"`
	Refreshable bool    `json:"refreshable"`
	Published   *string `json:"published"`
}

func (f *firewall) summary(ranges httpx.ProxyRanges) edgeRangesBody {
	ipv4 := 0
	for _, r := range ranges.Ranges {
		if !strings.Contains(r, ":") {
			ipv4++
		}
	}
	source, refreshable := httpx.EdgeSource(ranges.Edge)
	published := text(source)
	if ranges.Edge == enums.TrustedEdgeAzure {
		published = text(httpx.AzureDownload)
	}
	return edgeRangesBody{
		Edge: string(ranges.Edge), Label: ranges.Edge.Label(), Active: f.TrustedEdge == ranges.Edge,
		Refreshed: ranges.Refreshed, Edited: text(ranges.Edited), Updated: ranges.Updated, Source: ranges.Source,
		Problem: text(ranges.Problem), IPv4: ipv4, IPv6: len(ranges.Ranges) - ipv4, Refreshable: refreshable, Published: published,
	}
}

// listEdgeRanges answers GET /api/edge/ranges: each edge network, its
// ranges counted, and the preset in force.
func (p *Panel) listEdgeRanges(c *call) reply {
	f := &p.firewall
	edges := []edgeRangesBody{}
	for _, e := range enums.TrustedEdges() {
		edges = append(edges, f.summary(f.EdgeRanges(c.ctx(), e)))
	}
	return jsonReply(http.StatusOK, map[string]any{"preset": text(string(f.TrustedEdge)), "edges": edges})
}

// getEdgeRanges answers GET /api/edge/ranges/{edge}?search=&page=&per_page=:
// a page of an edge network's ranges, those holding search (in any case).
func (p *Panel) getEdgeRanges(c *call) reply {
	q := newListQuery(readInput(c.r))
	search := strings.ToLower(q.text("search", 64))
	pg := paging{page: q.integer("page", 1, 1, 1000000), perPage: q.integer("per_page", 100, 1, maxRangesPerPage)}
	if !q.errs.empty() {
		return invalid(q.errs)
	}
	f := &p.firewall
	ranges := f.EdgeRanges(c.ctx(), enums.TrustedEdge(c.param("edge")))
	matching := []string{}
	for _, r := range ranges.Ranges {
		if strings.Contains(r, search) {
			matching = append(matching, r)
		}
	}
	data := []string{}
	if offset := pg.offset(); offset < len(matching) {
		data = matching[offset:min(len(matching), offset+pg.perPage)]
	}
	meta := map[string]any{"edge": f.summary(ranges)}
	for key, value := range pg.meta(len(matching)) {
		meta[key] = value
	}
	return jsonReply(http.StatusOK, map[string]any{"data": data, "meta": meta})
}

// checkEdgeRange answers GET /api/edge/ranges/{edge}/check?ip=: whether an
// address is inside the edge's ranges, and the range that holds it.
func (p *Panel) checkEdgeRange(c *call) reply {
	in := readInput(c.r)
	if errs := validate(in, field{name: "ip", required: true, maxLength: 64}); !errs.empty() {
		return invalid(errs)
	}
	given := inputText(in, "ip")
	ip, ok := ipnet.Canonical(given)
	if !ok {
		return invalidField("ip", fmt.Sprintf(`"%s" is not a valid IP address.`, given))
	}
	var holder *string
	for _, notation := range p.firewall.EdgeRanges(c.ctx(), enums.TrustedEdge(c.param("edge"))).Ranges {
		if r, err := ipnet.ParseRange(notation); err == nil && r.Contains(ip) {
			holder = &notation
			break
		}
	}
	return jsonReply(http.StatusOK, map[string]any{"ip": ip, "inside": holder != nil, "range": holder})
}
