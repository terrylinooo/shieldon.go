package alerts

import (
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
)

// messages are the English messages (PHP AlertComposer::MESSAGES).
var messages = map[string]string{
	"subject.ban_escalated": ":app: :ip is now banned for good",
	"subject.temporary_ban": ":app: :ip is banned for a while",
	"subject.manual_ban":    ":app: :ip was banned by an administrator",
	"subject.honeypot_ban":  ":app: :ip requested a decoy URL and is banned",
	"subject.probe_ban":     ":app: :ip kept probing for paths scanners try and is banned",
	"subject.stage_ban":     ":app: :ip is banned by an inspection stage",
	"intro.ban_escalated":   "A temporarily banned visitor kept sending requests in quick succession, so the ban became permanent. It stays until you lift it.",
	"intro.temporary_ban":   "A visitor tripped a filter. They are challenged until the ban expires or they solve the CAPTCHA.",
	"intro.manual_ban":      "An administrator banned this address.",
	"intro.honeypot_ban":    "A client requested one of the decoy URLs hidden in your scripts, which no person follows, so it was banned. The firewall log shows which one.",
	"intro.probe_ban":       "A client kept requesting paths vulnerability scanners try (such as /.env or /wp-login.php) that no route of your app answers, so it was banned. The firewall log shows which paths.",
	"intro.stage_ban":       "A stage of the inspection pipeline denied this address and asked for a ban. The firewall log shows the stage's reason.",
	"summary.ban_escalated": ":app: :count more ban made permanent during this period|:app: :count more bans made permanent during this period",
	"summary.temporary_ban": ":app: :count more temporary ban during this period|:app: :count more temporary bans during this period",
	"summary.manual_ban":    ":app: :count more manual ban during this period|:app: :count more manual bans during this period",
	"summary.honeypot_ban":  ":app: :count more decoy URL ban during this period|:app: :count more decoy URL bans during this period",
	"summary.probe_ban":     ":app: :count more scanner probe ban during this period|:app: :count more scanner probe bans during this period",
	"summary.stage_ban":     ":app: :count more stage ban during this period|:app: :count more stage bans during this period",
	"summary_intro":         "Only the first alert of a kind in each period is sent, so a flood of bans does not flood this channel. These were held back; the firewall logs list every one.",
	"test.subject":          ":app: test alert",
	"test.intro":            "Shieldon alerts reach this channel. Nothing was banned.",
	"ip":                    "IP address",
	"reason":                "Reason",
	"attempts":              "Requests in a row",
	"expires":               "Expires",
	"never":                 "Never",
	"time":                  "Time",
	"from":                  "From",
	"until":                 "Until",
	"site":                  "Site",
}

// DefaultMessages returns a copy of the English messages, by key (PHP
// AlertComposer::MESSAGES).
func DefaultMessages() map[string]string { return maps.Clone(messages) }

// ComposerConfig configures a Composer. The zero value writes in English,
// in UTC, for a site named "Shieldon".
type ComposerConfig struct {
	// Site is your site's name or URL, to tell sites apart in a shared
	// channel.
	Site string
	// URL is your site's address, shown after its name in the "site"
	// detail ("Shop (https://shop.example)") but not in the subject, so
	// sites with the same name can be told apart.
	URL string
	// TimeZone is the IANA name of the zone the times are written in;
	// "" means UTC. Location, when set, is used instead.
	TimeZone string
	// Location is the zone the times are written in (PHP DateTimeZone).
	Location *time.Location
	// Messages are messages to use instead of the English ones, by key
	// (see DefaultMessages); missing keys stay English.
	Messages map[string]string
	// MessagesFunc, when set, is called once per alert, when it is
	// written, not before, for translations that are not loaded yet when
	// the composer is built; it is used instead of Messages.
	MessagesFunc func() map[string]string
	// Plural picks the form of a "summary.<kind>" message for the count,
	// given the message with its forms ("one|many"), the count and the
	// message's key. nil takes the first form for 1 and the second for any
	// other count, as English does; a language with other plural forms
	// (Russian has three, Arabic six) passes its own.
	Plural func(message string, count int, key string) string
}

// Composer writes the alerts about the firewall's bans: in English, or in
// the messages you give it (PHP AlertComposer).
//
// DefaultMessages lists every key: "subject.ban_escalated",
// "intro.manual_ban", "reason" and so on, with ":app" for the site's name
// and ":ip" for the address. "summary.<kind>" (for each ban kind) has
// ":count", written "one|many" when the plural differs. The labels of the
// details ("ip", "reason", "time", "from", "site"...) should differ from
// one another; when two come out the same, the second has its English
// label added in brackets (and its key, if that is taken too), so no line
// is lost.
type Composer struct {
	site         string
	url          string
	location     *time.Location
	messages     map[string]string
	messagesFunc func() map[string]string
	plural       func(message string, count int, key string) string
}

var _ Writer = (*Composer)(nil)

// NewComposer returns a composer. It returns an *InvalidSettingError (key
// "timezone") when TimeZone is not a known time zone. Strict on purpose:
// pass a constant, or validate a zone that comes from a user's settings
// first.
func NewComposer(cfg ComposerConfig) (*Composer, error) {
	location := cfg.Location
	if location == nil {
		loaded, err := time.LoadLocation(cfg.TimeZone)
		// "Local" is Go's name for the host's zone, not a time zone.
		if err != nil || cfg.TimeZone == "Local" {
			return nil, invalidSetting("timezone", `The alert time zone "%s" is not a known time zone.`, cfg.TimeZone)
		}
		location = loaded
	}
	return &Composer{
		site:         cfg.Site,
		url:          cfg.URL,
		location:     location,
		messages:     maps.Clone(cfg.Messages),
		messagesFunc: cfg.MessagesFunc,
		plural:       cfg.Plural,
	}, nil
}

// detail is a detail's value by message key, before its label is worded.
type detail struct {
	key   string
	value string
}

// ForBan returns the alert about a new ban. It never fails.
func (c *Composer) ForBan(event *events.IPBanned) (Alert, error) {
	m := c.currentMessages()
	rule := event.Rule
	expires := c.message(m, "never", nil)
	if !rule.ExpiresAt().IsZero() {
		expires = c.time(rule.ExpiresAt())
	}
	return c.alert(m, banKind(event), rule.IP(), []detail{
		{"ip", rule.IP()},
		{"reason", string(rule.Reason())},
		{"expires", expires},
		{"time", c.time(rule.CreatedAt())},
	}), nil
}

// ForEscalation returns the alert about a ban made permanent. It never
// fails.
func (c *Composer) ForEscalation(event *events.BanEscalated) (Alert, error) {
	m := c.currentMessages()
	ip := event.Visitor.IP()
	return c.alert(m, enums.AlertKindBanEscalated, ip, []detail{
		{"ip", ip},
		{"reason", string(event.Reason)},
		{"attempts", strconv.Itoa(event.Attempts)},
		{"expires", c.message(m, "never", nil)},
		{"time", c.time(event.OccurredAt)},
	}), nil
}

// Summary returns the summary of the alerts a Throttle held back. It never
// fails.
func (c *Composer) Summary(s Suppressed) (Alert, error) {
	m := c.currentMessages()
	subject := c.pluralForm(m, "summary."+string(s.Kind()), s.Count())
	return c.write(m, s.Kind(),
		c.replace(subject, map[string]string{"count": strconv.Itoa(s.Count())}),
		c.message(m, "summary_intro", nil),
		[]detail{{"from", c.time(s.From())}, {"until", c.time(s.Until())}},
		"",
	), nil
}

// Test returns a test alert, written at now. It never fails.
func (c *Composer) Test(now time.Time) (Alert, error) {
	m := c.currentMessages()
	return c.write(m, "", c.message(m, "test.subject", nil), c.message(m, "test.intro", nil), []detail{{"time", c.time(now)}}, ""), nil
}

// currentMessages returns the messages for one alert: MessagesFunc is
// called once per alert, so every part of it comes from the same answer.
func (c *Composer) currentMessages() map[string]string {
	if c.messagesFunc != nil {
		return c.messagesFunc()
	}
	return c.messages
}

func (c *Composer) alert(m map[string]string, kind enums.AlertKind, ip string, details []detail) Alert {
	replace := map[string]string{"ip": ip}
	return c.write(m, kind,
		c.message(m, "subject."+string(kind), replace),
		c.message(m, "intro."+string(kind), replace),
		details, ip)
}

func (c *Composer) write(m map[string]string, kind enums.AlertKind, subject, intro string, details []detail, ip string) Alert {
	site := c.site
	switch {
	case c.url == "":
	case c.site == "":
		site = c.url
	default:
		site = fmt.Sprintf("%s (%s)", c.site, c.url)
	}
	if site != "" {
		details = append(details, detail{"site", site})
	}

	labelled := make([]Detail, 0, len(details))
	taken := map[string]bool{}
	for _, d := range details {
		label := c.message(m, d.key, nil)
		// Two labels that come out the same keep both lines: the English
		// label, then the key as often as needed, tell them apart.
		if taken[label] {
			label += " (" + messages[d.key] + ")"
		}
		for taken[label] {
			label += " (" + d.key + ")"
		}
		taken[label] = true
		labelled = append(labelled, Detail{Label: label, Value: d.value})
	}
	return Alert{Kind: kind, Subject: subject, Intro: intro, Details: labelled, IP: ip}
}

func (c *Composer) message(m map[string]string, key string, replace map[string]string) string {
	return c.replace(raw(m, key), replace)
}

// pluralForm returns the form of the message key for count, before its
// placeholders are replaced.
func (c *Composer) pluralForm(m map[string]string, key string, count int) string {
	message := raw(m, key)
	if c.plural != nil {
		return c.plural(message, count, key)
	}
	forms := strings.Split(message, "|")
	if count == 1 || len(forms) == 1 {
		return forms[0]
	}
	return forms[1]
}

// raw returns the message key, before its placeholders are replaced.
func raw(m map[string]string, key string) string {
	if message, ok := m[key]; ok {
		return message
	}
	return messages[key]
}

// replace replaces ":app" and the ":name" placeholders of replace in text,
// as PHP's strtr() does: longest name first, never twice over.
func (c *Composer) replace(text string, replace map[string]string) string {
	app := c.site
	if app == "" {
		app = "Shieldon"
	}
	pairs := map[string]string{":app": app}
	for name, value := range replace {
		pairs[":"+name] = value
	}
	names := make([]string, 0, len(pairs))
	for name := range pairs {
		names = append(names, name)
	}
	sort.Strings(names)
	sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	oldnew := make([]string, 0, 2*len(names))
	for _, name := range names {
		oldnew = append(oldnew, name, pairs[name])
	}
	return strings.NewReplacer(oldnew...).Replace(text)
}

func (c *Composer) time(t time.Time) string {
	return t.In(c.location).Format("2006-01-02 15:04:05 MST")
}
