package storage

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/storeerr"
	"github.com/terrylinooo/shieldon.go/rules"
)

// InMemoryRuleRepository is a rules.RuleRepository that lives in the
// current process. Meant for tests; rules are lost when the process ends.
// It is safe for concurrent use.
type InMemoryRuleRepository struct {
	clock contracts.Clock
	mu    sync.Mutex
	rules map[string]rules.Rule
}

var _ rules.RuleRepository = (*InMemoryRuleRepository)(nil)

// NewInMemoryRuleRepository returns an empty repository reading the time
// from c (clock.System when nil).
func NewInMemoryRuleRepository(c contracts.Clock) *InMemoryRuleRepository {
	if c == nil {
		c = clock.System{}
	}
	return &InMemoryRuleRepository{clock: c, rules: map[string]rules.Rule{}}
}

// Find returns the active rule for ip, or nil.
func (r *InMemoryRuleRepository) Find(_ context.Context, ip string) (*rules.Rule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.find(ip), nil
}

func (r *InMemoryRuleRepository) find(ip string) *rules.Rule {
	rule, ok := r.rules[ip]
	if !ok || !rule.IsActiveAt(r.clock.Now()) {
		return nil
	}
	return &rule
}

// Save stores rule, replacing any rule for the same address. It refuses
// the zero Rule with an error wrapping ErrInvalidArgument.
func (r *InMemoryRuleRepository) Save(_ context.Context, rule rules.Rule) error {
	if rule.IsZero() {
		return storeerr.ZeroRule()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules[rule.IP()] = rule
	return nil
}

// Delete deletes the rule for ip, when it is of one of types (any type when
// none are given).
func (r *InMemoryRuleRepository) Delete(_ context.Context, ip string, types ...enums.RuleType) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[ip]
	if !ok || (len(types) > 0 && !slices.Contains(types, rule.Type())) {
		return false, nil
	}
	delete(r.rules, ip)
	return true, nil
}

// RecordAttempt counts one more attempt of an active rule.
func (r *InMemoryRuleRepository) RecordAttempt(_ context.Context, ip string, within, resetAfter int) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule := r.find(ip)
	if rule == nil {
		return 0, nil
	}
	updated := rule.AfterAttempt(r.clock.Now(), within, resetAfter)
	r.rules[ip] = updated
	return updated.Attempts(), nil
}

// Escalate turns the active temporary ban of ip into a permanent one.
func (r *InMemoryRuleRepository) Escalate(_ context.Context, ip string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule := r.find(ip)
	if rule == nil || rule.Type() != enums.RuleTypeTemporaryDeny {
		return false, nil
	}
	r.rules[ip] = rule.Escalated(r.clock.Now())
	return true, nil
}

// Lift deletes the active temporary ban of ip.
func (r *InMemoryRuleRepository) Lift(_ context.Context, ip string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule := r.find(ip)
	if rule == nil || rule.Type() != enums.RuleTypeTemporaryDeny {
		return false, nil
	}
	delete(r.rules, ip)
	return true, nil
}

// List returns active rules of ruleType ("" for any), newest first.
func (r *InMemoryRuleRepository) List(_ context.Context, ruleType enums.RuleType, limit, offset int) ([]rules.Rule, error) {
	if err := CheckPaging(limit, offset); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return page(newestFirst(r.active(ruleType)), offset, limit), nil
}

// Count returns the number of active rules of ruleType ("" for any).
func (r *InMemoryRuleRepository) Count(_ context.Context, ruleType enums.RuleType) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.active(ruleType)), nil
}

// EdgeBans returns the bans the edge firewalls get, newest first.
func (r *InMemoryRuleRepository) EdgeBans(_ context.Context, manual bool, limit int, after *rules.Rule) ([]rules.Rule, error) {
	if err := CheckPaging(limit, 0); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var bans []rules.Rule
	for _, rule := range r.active(enums.RuleTypeDeny) {
		if (rule.Reason() == enums.ReasonManualBan) != manual || (!manual && !rule.ExpiresAt().IsZero()) {
			continue
		}
		if after != nil && !olderThan(rule, *after) {
			continue
		}
		bans = append(bans, rule)
	}
	return page(newestFirst(bans), 0, limit), nil
}

// CountEdgeBans returns the number of rules EdgeBans gives, both kinds.
func (r *InMemoryRuleRepository) CountEdgeBans(_ context.Context) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, rule := range r.active(enums.RuleTypeDeny) {
		if rule.Reason() == enums.ReasonManualBan || rule.ExpiresAt().IsZero() {
			n++
		}
	}
	return n, nil
}

// Prune deletes every rule that expired at or before cutoff.
func (r *InMemoryRuleRepository) Prune(_ context.Context, cutoff time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for ip, rule := range r.rules {
		if !rule.IsActiveAt(cutoff) {
			delete(r.rules, ip)
			n++
		}
	}
	return n, nil
}

func (r *InMemoryRuleRepository) active(ruleType enums.RuleType) []rules.Rule {
	now := r.clock.Now()
	var list []rules.Rule
	for _, rule := range r.rules {
		if rule.IsActiveAt(now) && (ruleType == "" || rule.Type() == ruleType) {
			list = append(list, rule)
		}
	}
	return list
}

// newestFirst sorts by creation time, newest first, then by address.
func newestFirst(list []rules.Rule) []rules.Rule {
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if !a.CreatedAt().Equal(b.CreatedAt()) {
			return a.CreatedAt().After(b.CreatedAt())
		}
		return a.IP() < b.IP()
	})
	return list
}

// olderThan reports whether rule comes after the key of after in
// newest-first order: [after.createdAt, rule.ip] > [rule.createdAt, after.ip].
func olderThan(rule, after rules.Rule) bool {
	a, r := after.CreatedAt().Unix(), rule.CreatedAt().Unix()
	if a != r {
		return a > r
	}
	return rule.IP() > after.IP()
}

func page(list []rules.Rule, offset, limit int) []rules.Rule {
	if offset >= len(list) {
		return []rules.Rule{}
	}
	return list[offset:min(len(list), offset+limit)]
}
