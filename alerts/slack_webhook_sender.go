package alerts

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// SlackMaxLength is the longest message: Slack cuts or refuses longer
	// ones.
	SlackMaxLength = 40000
	// SlackHeaderLength is the longest text of a header block.
	SlackHeaderLength = 150
	// SlackSectionLength is the longest text of a section block.
	SlackSectionLength = 3000
)

// SlackMessage is the JSON body of a Slack incoming webhook.
type SlackMessage struct {
	Text string `json:"text"`
	// Blocks is left out when the alert has no text for one (an empty
	// message of your own).
	Blocks      []SlackBlock `json:"blocks,omitempty"`
	UnfurlLinks bool         `json:"unfurl_links"`
	UnfurlMedia bool         `json:"unfurl_media"`
}

// SlackBlock is a Block Kit block of a SlackMessage.
type SlackBlock struct {
	Type string    `json:"type"`
	Text SlackText `json:"text"`
}

// SlackText is the text of a SlackBlock.
type SlackText struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Emoji bool   `json:"emoji"`
}

// SlackWebhookSender sends alerts to a Slack incoming webhook, without
// link previews (PHP SlackWebhookSender).
//
// The message is made of Block Kit blocks in plain text: the subject as a
// header, then the intro and the details. Slack reads nothing in them as
// formatting, so a "*" or "_" in a site's name shows as it is, as on
// Discord and Telegram. The plain "text" alongside is what notifications
// show.
type SlackWebhookSender struct {
	poster WebhookPoster
	url    Secret
}

var _ Sender = (*SlackWebhookSender)(nil)

// NewSlackWebhookSender returns a sender posting through poster to
// rawURL, the webhook URL (https://hooks.slack.com/services/...); keep it
// in your configuration, it is a secret. It returns an
// *InvalidSettingError (key "slack_webhook_url") when rawURL is not an
// https URL; the message leaves the URL out.
func NewSlackWebhookSender(poster WebhookPoster, rawURL string) (*SlackWebhookSender, error) {
	if err := assertHTTPS("The Slack webhook URL", "slack_webhook_url", rawURL); err != nil {
		return nil, err
	}
	return &SlackWebhookSender{poster: poster, url: NewSecret(rawURL)}, nil
}

// Send posts alert to the webhook.
func (s *SlackWebhookSender) Send(ctx context.Context, alert Alert) error {
	return s.poster.Post(ctx, "Slack", s.url.Reveal(), SlackPayload(alert))
}

// halfEntity is an entity a cut ended inside ("&am…").
var halfEntity = regexp.MustCompile(`&[a-z]*…$`)

// SlackPayload returns the webhook's JSON body for alert.
func SlackPayload(alert Alert) SlackMessage {
	var blocks []SlackBlock
	body := strings.Join(append([]string{alert.Intro}, alert.DetailLines()...), "\n")

	// Slack refuses a block with no text.
	if alert.Subject != "" {
		blocks = append(blocks, slackBlock("header", truncate(alert.Subject, SlackHeaderLength, false)))
	}
	if phpstr.Trim(body) != "" {
		blocks = append(blocks, slackBlock("section", truncate(body, SlackSectionLength, false)))
	}

	text := truncate(slackEscape(alert.Text()), SlackMaxLength, false)
	if utf8.ValidString(text) {
		// A cut inside an entity ("&am…") would leave half of it.
		text = halfEntity.ReplaceAllString(text, "…")
	} else {
		// PHP's preg_replace() with /u gives up on text that is not UTF-8.
		text = ""
	}
	// Slack may refuse an empty list of blocks; without one it shows the
	// text (blocks stays nil and is left out).
	return SlackMessage{Text: text, Blocks: blocks}
}

func slackBlock(kind, text string) SlackBlock {
	return SlackBlock{Type: kind, Text: SlackText{Type: "plain_text", Text: text}}
}

// slackEscape escapes what Slack reads as markup in the plain "text": <, >
// and &.
var slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
