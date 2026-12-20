package actions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// brokenWrites is a rule store that finds rules but cannot write them, or
// whose Delete deletes nothing (lost a race with another server).
type brokenWrites struct {
	*storage.InMemoryRuleRepository
	deleteNothing bool
}

func (brokenWrites) Save(context.Context, rules.Rule) error { return errors.New("save failed") }

func (b brokenWrites) Delete(context.Context, string, ...enums.RuleType) (bool, error) {
	if b.deleteNothing {
		return false, nil
	}
	return false, errors.New("delete failed")
}

func TestTheRuleActionsReturnTheStoresAndListenersErrors(t *testing.T) {
	ctx := t.Context()
	c := clock.NewFrozenAt(1_728_000_000)
	repo := storage.NewInMemoryRuleRepository(c)
	ban, _ := rules.Deny("192.0.2.1", enums.ReasonManualBan, c.Now(), time.Time{})
	allow, _ := rules.Allow("192.0.2.2", c.Now(), time.Time{})
	_ = repo.Save(ctx, ban)
	_ = repo.Save(ctx, allow)
	broken := brokenWrites{InMemoryRuleRepository: repo}

	if _, err := actions.NewBanIP(broken, c, nil).Ban(ctx, "192.0.2.9"); err == nil || err.Error() != "save failed" {
		t.Errorf("ban: %v", err)
	}
	if _, err := actions.NewAllowIP(broken, c, nil).Allow(ctx, "192.0.2.9"); err == nil || err.Error() != "save failed" {
		t.Errorf("allow: %v", err)
	}
	if _, err := actions.NewAllowIP(repo, c, nil).Allow(ctx, "nope"); !errors.Is(err, actions.ErrInvalidArgument) {
		t.Errorf("allow nope: %v", err)
	}
	if _, _, err := actions.NewUnbanIP(broken, nil).Unban(ctx, "192.0.2.1"); err == nil || err.Error() != "delete failed" {
		t.Errorf("unban: %v", err)
	}
	if _, ok, err := actions.NewRevokeAllow(brokenWrites{repo, true}, nil).Revoke(ctx, "192.0.2.2"); ok || err != nil {
		t.Errorf("revoke, nothing deleted: %v, %v", ok, err)
	}
	if _, _, err := actions.NewUnbanIP(failingRules{failFind: true}, nil).Unban(ctx, "192.0.2.1"); err == nil || err.Error() != "find failed" {
		t.Errorf("unban find: %v", err)
	}
	if rule, err := actions.NewBanIP(repo, c, failingDispatcher{}).Ban(ctx, "192.0.2.8"); rule.IsZero() || err == nil || err.Error() != "listener failed" {
		t.Errorf("ban listener: %v, %v", rule, err)
	}
}
