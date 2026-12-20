package alerts_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/rules"
)

func details(pairs ...string) []alerts.Detail {
	out := []alerts.Detail{}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, alerts.Detail{Label: pairs[i], Value: pairs[i+1]})
	}
	return out
}

func sameDetails(t *testing.T, got []alerts.Detail, want ...string) {
	t.Helper()
	if w := details(want...); !reflect.DeepEqual(got, w) {
		t.Errorf("details = %v, want %v", got, w)
	}
}

func mustAlert(t *testing.T) func(alerts.Alert, error) alerts.Alert {
	return must[alerts.Alert](t)
}

func ban(t *testing.T, rule rules.Rule, manual bool) *events.IPBanned {
	t.Helper()
	return &events.IPBanned{Rule: rule, Manual: manual}
}

func deny(t *testing.T, ip string, reason enums.Reason, expires time.Time) rules.Rule {
	t.Helper()
	return must[rules.Rule](t)(rules.Deny(ip, reason, clock.At(1_700_000_000), expires))
}

// PHP AlertComposerTest: "writes an escalated ban"
func TestComposerWritesAnEscalatedBan(t *testing.T) {
	alert := mustAlert(t)(composer(t, alerts.ComposerConfig{Site: "example.com", TimeZone: "Asia/Taipei"}).ForEscalation(escalated(t, "192.0.2.1")))

	equal(t, "kind", alert.Kind, enums.AlertKindBanEscalated)
	equal(t, "ip", alert.IP, "192.0.2.1")
	equal(t, "subject", alert.Subject, "example.com: 192.0.2.1 is now banned for good")
	sameDetails(t, alert.Details,
		"IP address", "192.0.2.1",
		"Reason", "secondly_limit",
		"Requests in a row", "10",
		"Expires", "Never",
		"Time", "2023-11-15 06:13:20 CST",
		"Site", "example.com",
	)
}

// PHP AlertComposerTest: "writes temporary and manual bans"
func TestComposerWritesTemporaryAndManualBans(t *testing.T) {
	c := composer(t, alerts.ComposerConfig{Location: time.UTC})
	now := clock.At(1_700_000_000)

	temporary := mustAlert(t)(c.ForBan(ban(t, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.2", enums.ReasonMinutelyLimit, now, now.Add(time.Hour))), false)))
	manual := mustAlert(t)(c.ForBan(ban(t, deny(t, "192.0.2.3", enums.ReasonManualBan, time.Time{}), true)))

	equal(t, "temporary kind", temporary.Kind, enums.AlertKindTemporaryBan)
	equal(t, "temporary subject", temporary.Subject, "Shieldon: 192.0.2.2 is banned for a while")
	sameDetails(t, temporary.Details,
		"IP address", "192.0.2.2",
		"Reason", "minutely_limit",
		"Expires", "2023-11-14 23:13:20 UTC",
		"Time", "2023-11-14 22:13:20 UTC",
	)
	equal(t, "manual kind", manual.Kind, enums.AlertKindManualBan)
	equal(t, "manual subject", manual.Subject, "Shieldon: 192.0.2.3 was banned by an administrator")
	expires, _ := manual.Detail("Expires")
	equal(t, "manual expires", expires, "Never")
}

// PHP AlertComposerTest: "writes the ban of a client that requested a decoy URL"
func TestComposerWritesTheBanOfAClientThatRequestedADecoyURL(t *testing.T) {
	alert := mustAlert(t)(composer(t, alerts.ComposerConfig{TimeZone: "UTC"}).ForBan(ban(t, deny(t, "192.0.2.4", enums.ReasonHoneypot, clock.At(1_700_000_000+86400)), false)))

	equal(t, "kind", alert.Kind, enums.AlertKindHoneypotBan)
	equal(t, "subject", alert.Subject, "Shieldon: 192.0.2.4 requested a decoy URL and is banned")
	if !strings.Contains(alert.Intro, "decoy URLs hidden in your scripts") {
		t.Error(alert.Intro)
	}
	sameDetails(t, alert.Details,
		"IP address", "192.0.2.4",
		"Reason", "honeypot",
		"Expires", "2023-11-15 22:13:20 UTC",
		"Time", "2023-11-14 22:13:20 UTC",
	)
}

// PHP AlertComposerTest: "writes the ban of a client that kept probing for paths scanners try"
func TestComposerWritesTheBanOfAClientThatKeptProbing(t *testing.T) {
	alert := mustAlert(t)(composer(t, alerts.ComposerConfig{TimeZone: "UTC"}).ForBan(ban(t, deny(t, "192.0.2.5", enums.ReasonScanProbe, clock.At(1_700_000_000+86400)), false)))

	equal(t, "kind", alert.Kind, enums.AlertKindProbeBan)
	equal(t, "subject", alert.Subject, "Shieldon: 192.0.2.5 kept probing for paths scanners try and is banned")
	if !strings.Contains(alert.Intro, "/.env or /wp-login.php") {
		t.Error(alert.Intro)
	}
	reason, _ := alert.Detail("Reason")
	equal(t, "reason", reason, "scan_probe")
}

// PHP AlertComposerTest: "writes the summary of held back alerts"
func TestComposerWritesTheSummaryOfHeldBackAlerts(t *testing.T) {
	for _, c := range []struct {
		kind    enums.AlertKind
		count   int
		subject string
	}{
		{enums.AlertKindBanEscalated, 1, "Shieldon: 1 more ban made permanent during this period"},
		{enums.AlertKindBanEscalated, 5, "Shieldon: 5 more bans made permanent during this period"},
		{enums.AlertKindTemporaryBan, 2, "Shieldon: 2 more temporary bans during this period"},
		{enums.AlertKindManualBan, 3, "Shieldon: 3 more manual bans during this period"},
		{enums.AlertKindHoneypotBan, 1, "Shieldon: 1 more decoy URL ban during this period"},
		{enums.AlertKindHoneypotBan, 4, "Shieldon: 4 more decoy URL bans during this period"},
		{enums.AlertKindProbeBan, 1, "Shieldon: 1 more scanner probe ban during this period"},
		{enums.AlertKindProbeBan, 6, "Shieldon: 6 more scanner probe bans during this period"},
		{enums.AlertKindStageBan, 2, "Shieldon: 2 more stage bans during this period"},
	} {
		alert := mustAlert(t)(composer(t, alerts.ComposerConfig{}).Summary(suppressed(t, c.kind, c.count, 1_700_000_400, 1_700_001_000)))
		equal(t, "kind", alert.Kind, c.kind)
		equal(t, "subject", alert.Subject, c.subject)
		equal(t, "ip", alert.IP, "")
		sameDetails(t, alert.Details, "From", "2023-11-14 22:20:00 UTC", "Until", "2023-11-14 22:30:00 UTC")
	}
}

// PHP AlertComposerTest: "refuses an unknown time zone with an alert setting error"
func TestComposerRefusesAnUnknownTimeZoneWithAnAlertSettingError(t *testing.T) {
	for _, zone := range []string{"Mars/Olympus_Mons", "Local"} {
		_, err := alerts.NewComposer(alerts.ComposerConfig{TimeZone: zone})
		var invalid *alerts.InvalidSettingError
		if !errors.As(err, &invalid) || !errors.Is(err, alerts.ErrInvalidSetting) ||
			invalid.Key != "timezone" || err.Error() != `The alert time zone "`+zone+`" is not a known time zone.` {
			t.Errorf("%s: %v", zone, err)
		}
	}
}

// PHP AlertComposerTest: "asks a messages closure for the messages once per alert, when it writes one"
func TestComposerAsksAMessagesFuncOncePerAlertWhenItWritesOne(t *testing.T) {
	calls := 0
	c := composer(t, alerts.ComposerConfig{Site: "example.com", MessagesFunc: func() map[string]string {
		calls++
		return map[string]string{"test.subject": ":app：測試"}
	}})
	equal(t, "calls", calls, 0)

	alert := mustAlert(t)(c.Test(clock.At(1_700_000_000)))
	equal(t, "calls", calls, 1)
	equal(t, "subject", alert.Subject, "example.com：測試")
	equal(t, "intro", alert.Intro, alerts.DefaultMessages()["test.intro"])

	mustAlert(t)(c.ForEscalation(escalated(t, "192.0.2.1")))
	equal(t, "calls", calls, 2)
	mustAlert(t)(c.ForBan(manualBan(t, "192.0.2.3")))
	equal(t, "calls", calls, 3)
	mustAlert(t)(c.Summary(suppressed(t, enums.AlertKindManualBan, 2, 0, 600)))
	equal(t, "calls", calls, 4)
}

// PHP AlertComposerTest: "keeps every detail when a label is taken even with its English one added"
func TestComposerKeepsEveryDetailWhenALabelIsTakenEvenWithItsEnglishOneAdded(t *testing.T) {
	alert := mustAlert(t)(composer(t, alerts.ComposerConfig{Messages: map[string]string{
		"ip": "X (Requests in a row)", "reason": "X", "attempts": "X",
	}}).ForEscalation(escalated(t, "192.0.2.1")))

	sameDetails(t, alert.Details[:3],
		"X (Requests in a row)", "192.0.2.1",
		"X", "secondly_limit",
		"X (Requests in a row) (attempts)", "10",
	)
}

// PHP AlertComposerTest: "has no summary of nothing"
func TestHasNoSummaryOfNothing(t *testing.T) {
	_, err := alerts.NewSuppressed(enums.AlertKindManualBan, 0, clock.At(1_700_000_000), clock.At(1_700_000_600))
	if !errors.Is(err, alerts.ErrInvalidArgument) || !strings.HasSuffix(err.Error(), "A summary counts at least one alert held back, 0 given.") {
		t.Fatal(err)
	}
}

// PHP AlertComposerTest: "keeps every detail when two labels are worded the same"
func TestComposerKeepsEveryDetailWhenTwoLabelsAreWordedTheSame(t *testing.T) {
	alert := mustAlert(t)(composer(t, alerts.ComposerConfig{Site: "example.com", Messages: map[string]string{"from": "Zeit", "until": "Zeit"}}).
		Summary(suppressed(t, enums.AlertKindManualBan, 2, 1_700_000_400, 1_700_000_600)))

	sameDetails(t, alert.Details, "Zeit", "2023-11-14 22:20:00 UTC", "Zeit (Until)", "2023-11-14 22:23:20 UTC", "Site", "example.com")
}

// PHP AlertComposerTest: "writes a test alert"
func TestComposerWritesATestAlert(t *testing.T) {
	alert := mustAlert(t)(composer(t, alerts.ComposerConfig{Site: "example.com"}).Test(clock.At(1_700_000_000)))

	equal(t, "kind", alert.Kind, "")
	equal(t, "subject", alert.Subject, "example.com: test alert")
	sameDetails(t, alert.Details, "Time", "2023-11-14 22:13:20 UTC", "Site", "example.com")
}

// PHP AlertComposerTest: "adds the site's address to its line, not to the subject"
func TestComposerAddsTheSitesAddressToItsLineNotToTheSubject(t *testing.T) {
	for name, c := range map[string]struct{ site, line, subject string }{
		"with a name": {"Shop", "Shop (https://shop.example)", "Shop: test alert"},
		"without one": {"", "https://shop.example", "Shieldon: test alert"},
	} {
		alert := mustAlert(t)(composer(t, alerts.ComposerConfig{Site: c.site, URL: "https://shop.example"}).Test(clock.At(1_700_000_000)))
		line, _ := alert.Detail("Site")
		equal(t, name+" subject", alert.Subject, c.subject)
		equal(t, name+" line", line, c.line)
	}
}

// PHP AlertComposerTest: "words the alerts in the messages it is given, keyed as the Laravel translations are"
func TestComposerWordsTheAlertsInTheMessagesItIsGiven(t *testing.T) {
	c := composer(t, alerts.ComposerConfig{Site: "範例網站", TimeZone: "Asia/Taipei", Messages: map[string]string{
		"subject.ban_escalated": ":app：:ip 已永久封鎖",
		"intro.ban_escalated":   ":ip 持續快速送出請求。",
		"summary.ban_escalated": ":app：這段期間另有 :count 次永久封鎖",
		"ip":                    "IP 位址",
		"never":                 "永不",
		"site":                  "網站",
	}})

	alert := mustAlert(t)(c.ForEscalation(escalated(t, "192.0.2.1")))
	one := mustAlert(t)(c.Summary(suppressed(t, enums.AlertKindBanEscalated, 1, 0, 600)))
	many := mustAlert(t)(c.Summary(suppressed(t, enums.AlertKindBanEscalated, 3, 0, 600)))

	equal(t, "subject", alert.Subject, "範例網站：192.0.2.1 已永久封鎖")
	equal(t, "intro", alert.Intro, "192.0.2.1 持續快速送出請求。")
	sameDetails(t, alert.Details,
		"IP 位址", "192.0.2.1",
		"Reason", "secondly_limit",
		"Requests in a row", "10",
		"Expires", "永不",
		"Time", "2023-11-15 06:13:20 CST",
		"網站", "範例網站",
	)
	equal(t, "one", one.Subject, "範例網站：這段期間另有 1 次永久封鎖")
	equal(t, "many", many.Subject, "範例網站：這段期間另有 3 次永久封鎖")
}

// PHP AlertComposerTest: "lets the plural rule of the messages' language pick a summary's form"
func TestComposerLetsThePluralRuleOfTheMessagesLanguagePickASummarysForm(t *testing.T) {
	var asked []string
	c := composer(t, alerts.ComposerConfig{Site: "Shop", TimeZone: "UTC", Messages: map[string]string{
		"summary.manual_ban": ":app: ещё :count блокировка|:app: ещё :count блокировки|:app: ещё :count блокировок",
	}, Plural: func(message string, count int, key string) string {
		asked = append(asked, key)
		forms := strings.Split(message, "|")
		switch {
		case count%10 == 1 && count%100 != 11:
			return forms[0]
		case count%10 >= 2 && count%10 <= 4 && (count%100 < 10 || count%100 >= 20):
			return forms[1]
		}
		return forms[2]
	}})
	subject := func(count int) string {
		return mustAlert(t)(c.Summary(suppressed(t, enums.AlertKindManualBan, count, 0, 600))).Subject
	}

	got := []string{subject(1), subject(3), subject(5), subject(21)}
	want := []string{"Shop: ещё 1 блокировка", "Shop: ещё 3 блокировки", "Shop: ещё 5 блокировок", "Shop: ещё 21 блокировка"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("subjects = %q", got)
	}
	if !reflect.DeepEqual(asked, []string{"summary.manual_ban", "summary.manual_ban", "summary.manual_ban", "summary.manual_ban"}) {
		t.Errorf("asked = %q", asked)
	}
}

// PHP AlertComposerTest: "tells the kind of alert a ban calls for" (AlertKind::fromEvent)
func TestTellsTheKindOfAlertABanCallsFor(t *testing.T) {
	now := clock.At(1_700_000_000)
	temporary := must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonSecondlyLimit, now, now.Add(time.Hour)))
	for _, c := range []struct {
		name  string
		event any
		want  enums.AlertKind
	}{
		{"escalated", escalated(t, "192.0.2.1"), enums.AlertKindBanEscalated},
		{"manual", ban(t, deny(t, "192.0.2.1", enums.ReasonManualBan, time.Time{}), true), enums.AlertKindManualBan},
		{"temporary", ban(t, temporary, false), enums.AlertKindTemporaryBan},
		// A deny an app's stage asked for, with a reason of its own choosing.
		{"stage", ban(t, deny(t, "192.0.2.1", enums.ReasonSecondlyLimit, time.Time{}), false), enums.AlertKindStageBan},
		{"honeypot", ban(t, deny(t, "192.0.2.1", enums.ReasonHoneypot, time.Time{}), false), enums.AlertKindHoneypotBan},
		{"probe", ban(t, deny(t, "192.0.2.1", enums.ReasonScanProbe, time.Time{}), false), enums.AlertKindProbeBan},
		{"manual probe", ban(t, deny(t, "192.0.2.1", enums.ReasonScanProbe, time.Time{}), true), enums.AlertKindManualBan},
		// An administrator's ban stays one, whatever reason it carries.
		{"manual honeypot", ban(t, deny(t, "192.0.2.1", enums.ReasonHoneypot, time.Time{}), true), enums.AlertKindManualBan},
	} {
		if got, ok := alerts.KindOf(c.event); !ok || got != c.want {
			t.Errorf("%s: KindOf = %q, %v; want %q", c.name, got, ok, c.want)
		}
	}
	// Go only: anything else has no kind.
	for _, event := range []any{&events.CountersReset{}, (*events.IPBanned)(nil), (*events.BanEscalated)(nil), nil} {
		if got, ok := alerts.KindOf(event); ok || got != "" {
			t.Errorf("KindOf(%T) = %q, %v", event, got, ok)
		}
	}
}

// Go only: DefaultMessages is a copy, and a Composer keeps its own copy of
// the messages it is given.
func TestComposerKeepsItsMessagesApart(t *testing.T) {
	m := alerts.DefaultMessages()
	m["test.subject"] = "changed"
	given := map[string]string{"test.intro": "mine"}
	c := composer(t, alerts.ComposerConfig{Messages: given})
	given["test.intro"] = "changed"

	alert := mustAlert(t)(c.Test(clock.At(0)))
	equal(t, "subject", alert.Subject, "Shieldon: test alert")
	equal(t, "intro", alert.Intro, "mine")
}
