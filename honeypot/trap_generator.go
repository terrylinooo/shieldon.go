package honeypot

import (
	"crypto/rand"
	"encoding/binary"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxTrapCount is the most traps Generate makes at once.
const MaxTrapCount = 100

// DefaultKeywords returns the keywords used when none are given.
func DefaultKeywords() []string {
	return []string{
		"payment", "order", "user", "apple-pay", "paypal", "google-pay", "invoice", "checkout",
		"refund", "wallet", "billing", "card", "subscription", "payout", "account", "admin",
	}
}

// templates by keyword. "{p}" is an API prefix ("/api/v2", "/v1",
// "/internal/api"...), "{hex}" a token of 6 to 10 hexadecimal digits,
// "{id}" a number of 5 to 7 digits and "{k}" the keyword itself. Each holds
// "{hex}" or "{id}", so no two sites share a path.
var templates = map[string][]string{
	"payment":      {"{p}/payments/{hex}/capture", "{p}/payments/intents/{hex}/confirm", "{p}/payment-methods/{id}/verify", "{p}/payments/{id}/refunds"},
	"order":        {"{p}/orders/{id}/refund", "{p}/orders/{hex}/fulfillment", "{p}/orders/export/{hex}", "{p}/orders/{id}/cancel"},
	"user":         {"{p}/users/{id}/payment-methods", "{p}/users/{id}/sessions/revoke", "{p}/users/{hex}/impersonate", "{p}/users/{id}/api-tokens"},
	"apple-pay":    {"{p}/payments/apple-pay/validate-merchant/{hex}", "/checkout/apple-pay/session/{hex}", "{p}/wallets/apple-pay/{id}/merchant-session"},
	"paypal":       {"/checkout/paypal/capture/{hex}", "{p}/paypal/orders/{hex}/authorize", "{p}/payments/paypal/webhook/{hex}", "/paypal/ipn/{hex}"},
	"google-pay":   {"{p}/payments/google-pay/{hex}/token", "/checkout/google-pay/payment-data/{hex}", "{p}/wallets/google-pay/{id}/session"},
	"invoice":      {"/internal/invoices/export/{hex}", "{p}/invoices/{id}/pdf", "{p}/invoices/{hex}/mark-paid", "{p}/billing/invoices/{id}/void"},
	"checkout":     {"/checkout/{hex}/complete", "{p}/checkout/sessions/{hex}", "{p}/cart/{hex}/checkout"},
	"refund":       {"{p}/refunds/{id}/approve", "/internal/refunds/{hex}/process", "{p}/orders/{id}/refunds/{hex}"},
	"wallet":       {"{p}/wallet/{id}/withdraw", "{p}/wallets/{hex}/balance", "{p}/wallet/transfer/{hex}"},
	"billing":      {"{p}/billing/{hex}/portal", "{p}/billing/accounts/{id}/charge", "/internal/billing/reconcile/{hex}"},
	"card":         {"{p}/cards/{id}/tokenize", "{p}/cards/{hex}/reveal", "{p}/payment-cards/{id}/cvc-check"},
	"subscription": {"{p}/subscriptions/{id}/cancel", "{p}/subscriptions/{hex}/upgrade", "{p}/subscriptions/{id}/invoices/{hex}"},
	"payout":       {"{p}/payouts/{hex}/release", "/internal/payouts/{id}/batch", "{p}/payouts/{id}/bank-account"},
	"account":      {"{p}/accounts/{id}/close", "{p}/account/{hex}/recovery-codes", "{p}/accounts/{id}/transfer-ownership"},
	"admin":        {"/internal/admin/users/{id}/export", "/_internal/admin/{hex}/audit", "{p}/admin/feature-flags/{hex}", "/internal/staff/{hex}/impersonate"},
}

// general templates, for a keyword without templates of its own.
var general = []string{"{p}/{k}/{id}/export", "{p}/{k}/{hex}/sync", "/internal/{k}/{id}/{hex}", "{p}/{k}/{hex}/confirm"}

var (
	prefixes = []string{"/api", "/api/{v}", "/api/{v}", "/api/{v}", "/{v}", "/rest/{v}", "/internal/api", "/api/internal"}
	versions = []string{"v1", "v1", "v2", "v2", "v3"}
	// plain segments say nothing about what a path does; left out of its
	// name.
	plain       = []string{"api", "rest", "internal", "_internal", "v1", "v2", "v3"}
	placeholder = regexp.MustCompile(`\{(p|hex|id)\}`)
	nonWord     = regexp.MustCompile(`[^a-z0-9]+`)
)

// tries is how many paths may be refused per trap before giving up.
const tries = 50

// TrapGenerator makes decoy URLs that look like the endpoints a scanner
// hopes to find in a site's scripts: payments, orders, users, wallets,
// invoices.
//
// Each keyword ("paypal", "invoice") has templates of real-looking paths; a
// keyword without any gets general ones built around it. Every template
// holds a random id or hexadecimal token, and the prefix and API version
// are picked at random too, so each site's set is its own:
//
//	/api/v2/payments/apple-pay/validate-merchant/7f3a9c2e
//	/checkout/paypal/capture/b81d04f6a2
//	/internal/invoices/export/3e9a1c77
//	/api/users/482107/payment-methods
//
// Randomness comes from crypto/rand unless another source is given.
type TrapGenerator struct {
	random io.Reader
}

// NewTrapGenerator returns a generator drawing its random bytes from
// random; nil is crypto/rand.Reader. Tests pass a seeded source for a set
// they can repeat.
func NewTrapGenerator(random io.Reader) *TrapGenerator {
	if random == nil {
		random = rand.Reader
	}
	return &TrapGenerator{random: random}
}

// Generate makes count traps around keywords (lower case letters, digits
// and "-"; DefaultKeywords when empty), made at now (the current time when
// zero). allowed says whether a path may be used; nil allows every path.
//
// It returns an error wrapping ErrInvalidArgument when the count is not
// between 1 and MaxTrapCount or a keyword does not fit, one wrapping
// ErrGaveUp when allowed refuses too many paths in a row, and the random
// source's error when it fails.
func (g *TrapGenerator) Generate(count int, keywords []string, allowed func(path string) bool, now time.Time) (*TrapSet, error) {
	if count < 1 || count > MaxTrapCount {
		return nil, &sentenceError{msg: "Make between 1 and " + strconv.Itoa(MaxTrapCount) + " traps, " + strconv.Itoa(count) + " asked.", kind: ErrInvalidArgument}
	}
	if len(keywords) == 0 {
		keywords = DefaultKeywords()
	}
	var unique []string
	for _, keyword := range keywords {
		if !slices.Contains(unique, keyword) {
			unique = append(unique, keyword)
		}
	}
	for _, keyword := range unique {
		if !trapFamily.MatchString(keyword) {
			return nil, &sentenceError{msg: `"` + keyword + `" is not a keyword: use lower case letters, digits and "-", 32 at most.`, kind: ErrInvalidArgument}
		}
	}
	r := &randomizer{source: g.random}
	// Spread over the keywords, in a random order, so a short set does not
	// always start with the same ones.
	r.shuffle(unique)
	traps := []Trap{}
	taken := map[string]bool{}
	refused := 0
	for len(traps) < count {
		keyword := unique[len(traps)%len(unique)]
		path, name := g.path(r, keyword)
		if r.err != nil {
			return nil, r.err
		}
		if taken[path] || (allowed != nil && !allowed(path)) {
			refused++
			if refused > tries*count {
				return nil, &sentenceError{msg: "Gave up after " + strconv.Itoa(refused) + " paths were taken or refused; make fewer traps or give other keywords.", kind: ErrGaveUp}
			}
			continue
		}
		taken[path] = true
		traps = append(traps, Trap{Path: path, Family: keyword, Name: name})
	}
	if now.IsZero() {
		now = time.Now()
	}
	return NewTrapSet(traps, now)
}

// path returns a path for keyword and its name.
func (g *TrapGenerator) path(r *randomizer, keyword string) (string, string) {
	list, ok := templates[keyword]
	if !ok {
		list = general
	}
	template := strings.ReplaceAll(list[r.intn(0, len(list)-1)], "{k}", keyword)
	prefix := prefixes[r.intn(0, len(prefixes)-1)]
	path := placeholder.ReplaceAllStringFunc(template, func(match string) string {
		switch match {
		case "{p}":
			return strings.ReplaceAll(prefix, "{v}", versions[r.intn(0, len(versions)-1)])
		case "{hex}":
			return r.hex(r.intn(6, 10))
		}
		return strconv.Itoa(r.intn(10_000, 9_999_999))
	})
	return path, nameOf(template)
}

// nameOf returns a camelCase JavaScript name made of what a template says
// the path does: "{p}/payments/apple-pay/validate-merchant/{hex}" is
// "paymentsApplePayValidateMerchant". The prefix, ids and tokens are left
// out, so two traps may share a name; the build tells them apart.
func nameOf(template string) string {
	var words []string
	for _, segment := range strings.Split(template, "/") {
		if segment == "" || strings.HasPrefix(segment, "{") || slices.Contains(plain, segment) {
			continue
		}
		for _, word := range nonWord.Split(segment, -1) {
			if word == "" {
				continue
			}
			if len(words) > 0 {
				word = strings.ToUpper(word[:1]) + word[1:]
			}
			words = append(words, word)
		}
	}
	name := strings.Join(words, "")
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		if name != "" {
			name = strings.ToUpper(name[:1]) + name[1:]
		}
		return "endpoint" + name
	}
	return name
}

// randomizer draws uniform integers from a byte source by rejection
// sampling, as PHP's Random\Randomizer::getInt does. The first error of the
// source is kept and every later draw returns the lowest value.
type randomizer struct {
	source io.Reader
	err    error
}

// intn returns a uniform integer in [min, max].
func (r *randomizer) intn(lo, hi int) int {
	span := uint64(hi - lo + 1)
	limit := (1<<64 - 1) - (1<<64-1)%span
	var buf [8]byte
	for r.err == nil {
		if _, err := io.ReadFull(r.source, buf[:]); err != nil {
			r.err = err
			break
		}
		if v := binary.LittleEndian.Uint64(buf[:]); v < limit {
			return lo + int(v%span)
		}
	}
	return lo
}

func (r *randomizer) hex(length int) string {
	const digits = "0123456789abcdef"
	b := make([]byte, length)
	for i := range b {
		b[i] = digits[r.intn(0, 15)]
	}
	return string(b)
}

// shuffle shuffles list in place (Fisher-Yates).
func (r *randomizer) shuffle(list []string) {
	for i := len(list) - 1; i > 0; i-- {
		j := r.intn(0, i)
		list[i], list[j] = list[j], list[i]
	}
}
