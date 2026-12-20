package alerts

import (
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
)

// KindOf returns the kind of alert a ban event calls for (PHP
// AlertKind::fromEvent, which moves here because package enums must stay
// a leaf). event is a *events.IPBanned or a *events.BanEscalated; for any
// other value, or a nil pointer, ok is false.
func KindOf(event any) (kind enums.AlertKind, ok bool) {
	switch e := event.(type) {
	case *events.BanEscalated:
		if e == nil {
			return "", false
		}
		return enums.AlertKindBanEscalated, true
	case *events.IPBanned:
		if e == nil {
			return "", false
		}
		return banKind(e), true
	}
	return "", false
}

func banKind(e *events.IPBanned) enums.AlertKind {
	switch {
	case e.Manual:
		return enums.AlertKindManualBan
	// Without an administrator, only a stage's request stores a deny.
	case e.Rule.Type() == enums.RuleTypeDeny:
		switch e.Rule.Reason() {
		case enums.ReasonHoneypot:
			return enums.AlertKindHoneypotBan
		case enums.ReasonScanProbe:
			return enums.AlertKindProbeBan
		}
		return enums.AlertKindStageBan
	}
	return enums.AlertKindTemporaryBan
}
