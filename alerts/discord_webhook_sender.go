package alerts

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// DiscordMaxLength is the longest message: Discord refuses longer
	// ones.
	DiscordMaxLength = 2000
	// DiscordSubjectLength is the longest subject, cut before it is set in
	// bold, so a cut of the whole message never takes its closing "**".
	DiscordSubjectLength = 256
	// DiscordSuppressEmbeds is the message flag SUPPRESS_EMBEDS: no
	// previews of the links in it.
	DiscordSuppressEmbeds = 4
)

// DiscordMessage is the JSON body of a Discord webhook.
type DiscordMessage struct {
	Content         string                 `json:"content"`
	AllowedMentions DiscordAllowedMentions `json:"allowed_mentions"`
	Flags           int                    `json:"flags"`
}

// DiscordAllowedMentions says which mentions of a DiscordMessage ping;
// Parse is empty, so none does.
type DiscordAllowedMentions struct {
	Parse []string `json:"parse"`
}

// DiscordWebhookSender sends alerts to a Discord webhook (PHP
// DiscordWebhookSender). The message pings no one and shows no link
// previews, whatever its text says.
type DiscordWebhookSender struct {
	poster WebhookPoster
	url    Secret
}

var _ Sender = (*DiscordWebhookSender)(nil)

// NewDiscordWebhookSender returns a sender posting through poster to
// rawURL, the webhook URL (https://discord.com/api/webhooks/...); keep it
// in your configuration, it is a secret. It returns an
// *InvalidSettingError (key "discord_webhook_url") when rawURL is not an
// https URL; the message leaves the URL out.
func NewDiscordWebhookSender(poster WebhookPoster, rawURL string) (*DiscordWebhookSender, error) {
	if err := assertHTTPS("The Discord webhook URL", "discord_webhook_url", rawURL); err != nil {
		return nil, err
	}
	return &DiscordWebhookSender{poster: poster, url: NewSecret(rawURL)}, nil
}

// Send posts alert to the webhook.
func (s *DiscordWebhookSender) Send(ctx context.Context, alert Alert) error {
	return s.poster.Post(ctx, "Discord", s.url.Reveal(), DiscordPayload(alert))
}

// DiscordPayload returns the webhook's JSON body for alert.
func DiscordPayload(alert Alert) DiscordMessage {
	lines := []string{"**" + discordEscape(truncate(alert.Subject, DiscordSubjectLength, false)) + "**", discordEscape(alert.Intro)}
	for _, line := range alert.DetailLines() {
		lines = append(lines, discordEscape(line))
	}
	return DiscordMessage{
		Content:         dropLoneBackslash(truncate(strings.Join(lines, "\n"), DiscordMaxLength, false)),
		AllowedMentions: DiscordAllowedMentions{Parse: []string{}},
		Flags:           DiscordSuppressEmbeds,
	}
}

// dropLoneBackslash drops an escaping backslash a cut left right before
// the "…", where it would escape the "…".
func dropLoneBackslash(content string) string {
	if !utf8.ValidString(content) {
		// PHP's preg_replace() with /u gives up on text that is not UTF-8.
		return ""
	}
	body, cut := strings.CutSuffix(content, "…")
	if !cut {
		return content
	}
	run := len(body) - len(strings.TrimRight(body, `\`))
	if run%2 == 1 {
		return body[:len(body)-1] + "…"
	}
	return content
}

var (
	discordLink     = regexp.MustCompile(`(?i)https?://[^\t\n\v\f\r <>]+`)
	discordMarkdown = regexp.MustCompile("[\\\\*_~`|<>\\[\\]]")
	discordBlock    = regexp.MustCompile(`(?m)^([ \t]*)([#+-])`)
	discordOrdered  = regexp.MustCompile(`(?m)^([ \t]*\d+)\.`)
)

// discordEscape escapes what Discord reads as Markdown, "<" as the start of
// a mention or timestamp tag, and "#", "-", "+" and "1." at the start of a
// line as a heading or a list.
//
// A link (a site's URL in its name, say) is left as it is: Discord links it
// before it reads Markdown, so a backslash in it would end up in the link.
// It shows no preview (SUPPRESS_EMBEDS), and pings no one
// (allowed_mentions), whatever it holds.
func discordEscape(text string) string {
	var b strings.Builder
	last := 0
	for _, link := range discordLink.FindAllStringIndex(text, -1) {
		b.WriteString(discordMarkdown.ReplaceAllString(text[last:link[0]], `\${0}`))
		b.WriteString(text[link[0]:link[1]])
		last = link[1]
	}
	b.WriteString(discordMarkdown.ReplaceAllString(text[last:], `\${0}`))

	// A digit is no Markdown escape, so "1." becomes "1\.".
	escaped := discordBlock.ReplaceAllString(b.String(), `${1}\${2}`)
	return discordOrdered.ReplaceAllString(escaped, `${1}\.`)
}
