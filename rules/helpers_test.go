package rules_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/rules"
)

var errFlaky = errors.New("the rule store failed")

// flakyRules passes calls to a RuleRepository and fails the failAt-th
// (1-based) with errFlaky; with strict, any call fails the test.
type flakyRules struct {
	rules.RuleRepository
	t      *testing.T
	failAt int
	calls  int
	strict bool
}

func (r *flakyRules) fail(method string) bool {
	if r.strict {
		r.t.Fatalf("%s called", method)
	}
	r.calls++
	return r.calls == r.failAt
}

func (r *flakyRules) Find(ctx context.Context, ip string) (*rules.Rule, error) {
	if r.fail("Find") {
		return nil, errFlaky
	}
	return r.RuleRepository.Find(ctx, ip)
}

func (r *flakyRules) Save(ctx context.Context, rule rules.Rule) error {
	if r.fail("Save") {
		return errFlaky
	}
	return r.RuleRepository.Save(ctx, rule)
}

func visitor(t *testing.T, ip string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func banFor(t *testing.T, seconds int64) *inspection.BanRequest {
	t.Helper()
	ban, err := inspection.BanFor(seconds)
	if err != nil {
		t.Fatal(err)
	}
	return &ban
}

func forGood() *inspection.BanRequest {
	ban := inspection.BanForGood()
	return &ban
}

func find(t *testing.T, repo rules.RuleRepository, ip string) *rules.Rule {
	t.Helper()
	rule, err := repo.Find(context.Background(), ip)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func count(t *testing.T, repo rules.RuleRepository) int {
	t.Helper()
	n, err := repo.Count(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// save returns a function storing the rule a constructor returns.
func save(t *testing.T, repo rules.RuleRepository) func(rules.Rule, error) rules.Rule {
	return func(rule rules.Rule, err error) rules.Rule {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(context.Background(), rule); err != nil {
			t.Fatal(err)
		}
		return rule
	}
}

func plus(now time.Time, seconds int) time.Time { return now.Add(time.Duration(seconds) * time.Second) }
