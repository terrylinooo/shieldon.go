package alerts_test

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

func body(t *testing.T, client *fakes.HTTPClient) string {
	t.Helper()
	if len(client.Bodies) == 0 {
		t.Fatal("no request")
	}
	return string(client.Bodies[len(client.Bodies)-1])
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func slackSender(t *testing.T, poster alerts.WebhookPoster) *alerts.SlackWebhookSender {
	t.Helper()
	return must[*alerts.SlackWebhookSender](t)(alerts.NewSlackWebhookSender(poster, slackURL))
}

func discordSender(t *testing.T, poster alerts.WebhookPoster) *alerts.DiscordWebhookSender {
	t.Helper()
	return must[*alerts.DiscordWebhookSender](t)(alerts.NewDiscordWebhookSender(poster, discordURL))
}

func telegramSender(t *testing.T, poster alerts.WebhookPoster, chatID, apiBase string) *alerts.TelegramBotSender {
	t.Helper()
	return must[*alerts.TelegramBotSender](t)(alerts.NewTelegramBotSender(poster, telegramToken, chatID, apiBase))
}

// PHP SendersTest: "posts a Slack message in plain text blocks, with markup escaped in the notification text"
func TestPostsASlackMessageInPlainTextBlocksWithMarkupEscaped(t *testing.T) {
	client := fakes.NewHTTPClient()
	if err := slackSender(t, webhookClient(client)).Send(t.Context(), sampleAlert()); err != nil {
		t.Fatal(err)
	}
	request := client.Requests[0]
	equal(t, "method", request.Method, "POST")
	equal(t, "url", request.URL.String(), slackURL)
	equal(t, "content type", request.Header.Get("Content-Type"), "application/json")
	equal(t, "accept", request.Header.Get("Accept"), "application/json")
	equal(t, "body", body(t, client), `{"text":"Site: 192.0.2.1 is now banned for good\nA &lt;b&gt;visitor&lt;/b&gt; &amp; *friends* @everyone\nIP address: 192.0.2.1",`+
		`"blocks":[{"type":"header","text":{"type":"plain_text","text":"Site: 192.0.2.1 is now banned for good","emoji":false}},`+
		`{"type":"section","text":{"type":"plain_text","text":"A <b>visitor</b> & *friends* @everyone\nIP address: 192.0.2.1","emoji":false}}],`+
		`"unfurl_links":false,"unfurl_media":false}`)
}

// PHP SendersTest: "leaves out the Slack blocks that would have no text and keeps the rest within Slack's limits"
func TestLeavesOutTheSlackBlocksThatWouldHaveNoText(t *testing.T) {
	equal(t, "empty", jsonOf(t, alerts.SlackPayload(alerts.Alert{})), `{"text":"\n","unfurl_links":false,"unfurl_media":false}`)
	equal(t, "blank body", len(alerts.SlackPayload(alerts.Alert{Subject: "S", Intro: " \n"}).Blocks), 1)

	blocks := alerts.SlackPayload(alerts.Alert{Subject: strings.Repeat("s", 200), Intro: strings.Repeat("i", 4000)}).Blocks
	equal(t, "header", utf8.RuneCountInString(blocks[0].Text.Text), alerts.SlackHeaderLength)
	equal(t, "section", utf8.RuneCountInString(blocks[1].Text.Text), alerts.SlackSectionLength)
}

// PHP SendersTest: "posts a Discord message that pings no one and previews no links, with Markdown escaped"
func TestPostsADiscordMessageThatPingsNoOneAndPreviewsNoLinks(t *testing.T) {
	client := fakes.NewHTTPClient()
	if err := discordSender(t, webhookClient(client)).Send(t.Context(), sampleAlert()); err != nil {
		t.Fatal(err)
	}
	equal(t, "url", client.Requests[0].URL.String(), discordURL)
	equal(t, "body", body(t, client), `{"content":"**Site: 192.0.2.1 is now banned for good**\nA \\<b\\>visitor\\</b\\> & \\*friends\\* @everyone\nIP address: 192.0.2.1",`+
		`"allowed_mentions":{"parse":[]},"flags":4}`)
}

// PHP SendersTest: "escapes Discord headings, lists and tags"
func TestEscapesDiscordHeadingsListsAndTags(t *testing.T) {
	for name, c := range map[string]struct{ intro, escaped string }{
		"heading":                    {"# Big", `\# Big`},
		"small text":                 {"-# small", `\-# small`},
		"list":                       {"- one\n  + two", "\\- one\n  \\+ two"},
		"ordered list":               {"12. twelve", `12\. twelve`},
		"mention and timestamp":      {"hi <@123> at <t:1700000000>", `hi \<@123\> at \<t:1700000000\>`},
		"not at the start of a line": {"a - b # c 1. d", "a - b # c 1. d"},
		"links left whole":           {"Site: https://my_site.example/a*b and http://x.example/_y_ *z*", `Site: https://my_site.example/a*b and http://x.example/_y_ \*z\*`},
		"a link ends at a tag":       {"see https://a_b.example<@1>", `see https://a_b.example\<@1\>`},
		// Go only: the scheme is matched in any case, as PHP's /i does.
		"an upper-case link": {"HTTPS://a_b.example", "HTTPS://a_b.example"},
	} {
		equal(t, name, alerts.DiscordPayload(alerts.Alert{Subject: "S", Intro: c.intro}).Content, "**S**\n"+c.escaped)
	}
}

// PHP SendersTest: "cuts a long Discord subject before setting it in bold, so it stays bold"
func TestCutsALongDiscordSubjectBeforeSettingItInBold(t *testing.T) {
	content := alerts.DiscordPayload(alerts.Alert{Subject: strings.Repeat("s", 3000), Intro: "intro"}).Content
	equal(t, "content", content, "**"+strings.Repeat("s", alerts.DiscordSubjectLength-1)+"…**\nintro")
}

// PHP SendersTest: "keeps Slack, Discord and Telegram messages within their limits"
func TestKeepsSlackDiscordAndTelegramMessagesWithinTheirLimits(t *testing.T) {
	long := alerts.Alert{Subject: "S", Intro: strings.Repeat("x", 50000)}
	equal(t, "slack", utf8.RuneCountInString(alerts.SlackPayload(long).Text), alerts.SlackMaxLength)
	equal(t, "discord", utf8.RuneCountInString(alerts.DiscordPayload(long).Content), alerts.DiscordMaxLength)
	equal(t, "telegram", utf8.RuneCountInString(alerts.TelegramPayload(long, "-1001").Text), alerts.TelegramMaxLength)
}

// PHP SendersTest: "sends a Telegram message as plain text through the bot API"
func TestSendsATelegramMessageAsPlainTextThroughTheBotAPI(t *testing.T) {
	client := fakes.NewHTTPClient()
	sender := telegramSender(t, webhookClient(client), "-100123", "")
	if err := sender.Send(t.Context(), sampleAlert()); err != nil {
		t.Fatal(err)
	}
	equal(t, "url", client.Requests[0].URL.String(), "https://api.telegram.org/bot"+telegramToken+"/sendMessage")
	equal(t, "body", body(t, client), `{"chat_id":"-100123","text":`+jsonOf(t, sampleAlert().Text())+`,"link_preview_options":{"is_disabled":true}}`)
	equal(t, "chat", sender.ChatID(), "-100123")
}

// PHP SendersTest: "accepts a public channel name as the Telegram chat"
func TestAcceptsAPublicChannelNameAsTheTelegramChat(t *testing.T) {
	client := fakes.NewHTTPClient()
	if err := telegramSender(t, webhookClient(client), "@shieldon_alerts", alerts.TelegramAPI).Send(t.Context(), sampleAlert()); err != nil {
		t.Fatal(err)
	}
	equal(t, "chat_id", client.LastJSON()["chat_id"], any("@shieldon_alerts"))
}

// PHP SendersTest: "refuses malformed settings without quoting them, naming the setting"
func TestRefusesMalformedSettingsWithoutQuotingThemNamingTheSetting(t *testing.T) {
	poster := webhookClient(fakes.NewHTTPClient())
	slack := func(u string) func() error {
		return func() error { _, err := alerts.NewSlackWebhookSender(poster, u); return err }
	}
	telegram := func(token, chat, api string) func() error {
		return func() error { _, err := alerts.NewTelegramBotSender(poster, token, chat, api); return err }
	}
	for name, c := range map[string]struct {
		build        func() error
		message, key string
	}{
		"slack over http":    {slack("http://hooks.slack.com/secret"), "The Slack webhook URL must be an https URL.", "slack_webhook_url"},
		"slack without host": {slack("https:///secret"), "The Slack webhook URL must be an https URL.", "slack_webhook_url"},
		"discord not a URL": {func() error { _, err := alerts.NewDiscordWebhookSender(poster, "secret"); return err },
			"The Discord webhook URL must be an https URL.", "discord_webhook_url"},
		"telegram token":          {telegram("secret token", "1", ""), `The Telegram bot token must look like "123456:ABC-DEF...".`, "telegram_bot_token"},
		"telegram chat":           {telegram(telegramToken, "secret chat", ""), `The Telegram chat id must be a number or a public channel's "@name".`, "telegram_chat_id"},
		"telegram name too short": {telegram(telegramToken, "@abcd", ""), `The Telegram chat id must be a number or a public channel's "@name".`, "telegram_chat_id"},
		"telegram API over http":  {telegram(telegramToken, "1", "http://secret.example"), "The Telegram Bot API URL must be an https URL.", "telegram_api_base"},
		"telegram API with credentials": {telegram(telegramToken, "1", "https://user:secret@proxy.example"),
			"The Telegram Bot API URL must not carry a user name or password; put the credentials in the HTTP client instead.", "telegram_api_base"},
		"slack with a user name": {slack("https://secret@hooks.slack.com/services/T0/B0/x"),
			"The Slack webhook URL must not carry a user name or password; put the credentials in the HTTP client instead.", "slack_webhook_url"},
		// Go only: a URL Go cannot parse.
		"slack unparsable": {slack("https://hooks.slack.com/secret\x00"), "The Slack webhook URL must be an https URL.", "slack_webhook_url"},
	} {
		err := c.build()
		var invalid *alerts.InvalidSettingError
		if !errors.As(err, &invalid) || !errors.Is(err, alerts.ErrInvalidSetting) || err.Error() != c.message || invalid.Key != c.key || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A client error of an unexported type (PHP: an anonymous class).
type clientError struct{ message string }

func (e clientError) Error() string { return e.message }

// UnexpectedValueError is a client error of an exported type (PHP
// UnexpectedValueException).
type UnexpectedValueError struct{ Message string }

func (e *UnexpectedValueError) Error() string { return e.Message }

// PHP SendersTest: "reports failures without the URL or token"
func TestReportsFailuresWithoutTheURLOrToken(t *testing.T) {
	slack := func(p alerts.WebhookPoster) error { return slackSender(t, p).Send(t.Context(), sampleAlert()) }
	discord := func(p alerts.WebhookPoster) error { return discordSender(t, p).Send(t.Context(), sampleAlert()) }
	telegram := func(p alerts.WebhookPoster) error {
		return telegramSender(t, p, "1", "").Send(t.Context(), sampleAlert())
	}
	telegramURL := "https://api.telegram.org/bot" + telegramToken
	for name, c := range map[string]struct {
		send    func(alerts.WebhookPoster) error
		client  *fakes.HTTPClient
		message string
	}{
		"slack status":     {slack, fakes.NewHTTPClientAnswering(404, ""), "Slack answered with HTTP 404."},
		"discord redirect": {discord, fakes.NewHTTPClientAnswering(302, ""), "Discord answered with HTTP 302."},
		"telegram network": {telegram, fakes.NewHTTPClientFailing(clientError{"Could not reach " + telegramURL}), "Telegram could not be reached."},
		"network error": {slack, fakes.NewHTTPClientFailing(&url.Error{Op: "Post", URL: slackURL, Err: &net.DNSError{Err: "no such host", Name: "hooks.slack.com"}}),
			"Slack could not be reached (network error)."},
		"request refused": {discord, fakes.NewHTTPClientFailing(&url.Error{Op: "Post", URL: discordURL, Err: errors.New("unsupported protocol scheme")}),
			"Discord could not be reached (request refused by the HTTP client)."},
		"named exception": {telegram, fakes.NewHTTPClientFailing(&UnexpectedValueError{"TLS failed for " + telegramURL}),
			"Telegram could not be reached (alerts_test.UnexpectedValueError)."},
		// Go only: a timeout, and a network error a client of your own returns bare.
		"timeout": {slack, fakes.NewHTTPClientFailing(&url.Error{Op: "Post", URL: slackURL, Err: context.DeadlineExceeded}), "Slack could not be reached (network error)."},
		"bare network error": {slack, fakes.NewHTTPClientFailing(&net.OpError{Op: "dial", Net: "tcp", Err: errors.New(slackURL)}),
			"Slack could not be reached (network error)."},
	} {
		err := c.send(webhookClient(c.client))
		var failed *alerts.FailedError
		if !errors.As(err, &failed) || err.Error() != c.message || errors.Unwrap(err) != alerts.ErrFailed || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// chunkReader hands out its chunks one per read, then ends with err (nil:
// empty reads), recording the size of each read asked for.
type chunkReader struct {
	chunks []string
	err    error
	asked  []int
}

func (r *chunkReader) Read(p []byte) (int, error) {
	r.asked = append(r.asked, len(p))
	if len(r.chunks) == 0 {
		return 0, r.err
	}
	n := copy(p, r.chunks[0])
	r.chunks = r.chunks[1:]
	return n, nil
}

func answering(status int, body io.Reader) *fakes.HTTPClient {
	return fakes.NewHTTPClientWith(func() (*http.Response, error) {
		var rc io.ReadCloser
		if body != nil {
			rc = io.NopCloser(body)
		}
		return &http.Response{StatusCode: status, Body: rc}, nil
	})
}

func postFailure(t *testing.T, client *fakes.HTTPClient, channel, rawURL string, payload any) string {
	t.Helper()
	err := webhookClient(client).Post(t.Context(), channel, rawURL, payload)
	if !errors.Is(err, alerts.ErrFailed) {
		t.Fatalf("Post = %v", err)
	}
	return err.Error()
}

// PHP SendersTest: "reads only the start of an error answer"
func TestReadsOnlyTheStartOfAnErrorAnswer(t *testing.T) {
	// Read whole, the second line would make it a page rather than a one-line explanation.
	body := strings.Repeat("y", alerts.MaxErrorBodyBytes) + "\nsecond line"
	equal(t, "message", postFailure(t, fakes.NewHTTPClientAnswering(502, body), "Slack", slackURL, map[string]any{}),
		"Slack answered with HTTP 502: "+strings.Repeat("y", alerts.FailedErrorMaxDetail-1)+"…")
}

// PHP SendersTest: "reports a refusal whose answer cannot be read"
func TestReportsARefusalWhoseAnswerCannotBeRead(t *testing.T) {
	for name, body := range map[string]io.Reader{
		"not readable": nil,
		"failing":      &chunkReader{err: errors.New("stream is detached")},
		"failing late": &chunkReader{chunks: []string{"partial"}, err: errors.New("stream is detached")},
	} {
		equal(t, name, postFailure(t, answering(500, body), "Slack", slackURL, nil), "Slack answered with HTTP 500.")
	}
}

// PHP SendersTest: "reads an error answer that arrives in pieces"
func TestReadsAnErrorAnswerThatArrivesInPieces(t *testing.T) {
	for name, c := range map[string]struct {
		body    *chunkReader
		message string
	}{
		"until the end":       {&chunkReader{chunks: []string{`{"description":"Bad `, `Request: chat not found"}`}, err: io.EOF}, "Telegram answered with HTTP 400: Bad Request: chat not found"},
		"until an empty read": {&chunkReader{chunks: []string{"invalid", "_token"}}, "Telegram answered with HTTP 400: invalid_token"},
	} {
		equal(t, name, postFailure(t, answering(400, c.body), "Telegram", slackURL, nil), c.message)
	}
}

// PHP SendersTest: "stops reading an error answer at its limit"
func TestStopsReadingAnErrorAnswerAtItsLimit(t *testing.T) {
	body := &chunkReader{chunks: []string{strings.Repeat("a", 4000), strings.Repeat("b", alerts.MaxErrorBodyBytes-4000), "c"}}
	message := postFailure(t, answering(500, body), "Slack", slackURL, nil)
	if !strings.HasPrefix(message, "Slack answered with HTTP 500: aaa") {
		t.Error(message)
	}
	if !reflect.DeepEqual(body.asked, []int{alerts.MaxErrorBodyBytes, alerts.MaxErrorBodyBytes - 4000}) {
		t.Errorf("asked = %v", body.asked)
	}
}

// PHP SendersTest: "names the channel of a failure"
func TestNamesTheChannelOfAFailure(t *testing.T) {
	equal(t, "channel", alerts.RefusedWithStatus("Slack", 500, "", "").Channel, "Slack")
}

// PHP SendersTest: "reports a request that cannot be built without the URL"
func TestReportsARequestThatCannotBeBuiltWithoutTheURL(t *testing.T) {
	client := fakes.NewHTTPClient()
	equal(t, "message", postFailure(t, client, "Slack", "https://hooks.slack.com/services/secret\x00", nil),
		"Slack: the request could not be built; check the webhook URL or token.")
	equal(t, "requests", len(client.Requests), 0)
}

// PHP SendersTest: "posts to a Telegram Bot API server of your own"
func TestPostsToATelegramBotAPIServerOfYourOwn(t *testing.T) {
	client := fakes.NewHTTPClient()
	if err := telegramSender(t, webhookClient(client), "@abcde", "https://tg.example.com/").Send(t.Context(), sampleAlert()); err != nil {
		t.Fatal(err)
	}
	equal(t, "url", client.Requests[0].URL.String(), "https://tg.example.com/bot"+telegramToken+"/sendMessage")
}

// PHP SendersTest: "counts the Telegram limit in UTF-16 code units, as Telegram does"
func TestCountsTheTelegramLimitInUTF16CodeUnits(t *testing.T) {
	text := alerts.TelegramPayload(alerts.Alert{Subject: "S", Intro: strings.Repeat("🔥", 3000)}, "1").Text
	if units := len(utf16.Encode([]rune(text))); units > alerts.TelegramMaxLength {
		t.Errorf("%d UTF-16 code units", units)
	}
	if !strings.HasSuffix(text, "🔥…") {
		t.Error(text[len(text)-10:])
	}
}

// PHP SendersTest: "leaves no half entity where Slack's limit cuts the notification text"
func TestLeavesNoHalfEntityWhereSlacksLimitCutsTheNotificationText(t *testing.T) {
	// "S" and its newline take 2 characters; 39,999 are kept before the "…".
	for name, c := range map[string]struct {
		xs  int
		end string
	}{
		"inside an entity":     {alerts.SlackMaxLength - 6, "x…"},
		"after a whole entity": {alerts.SlackMaxLength - 8, "x&amp;…"},
	} {
		text := alerts.SlackPayload(alerts.Alert{Subject: "S", Intro: strings.Repeat("x", c.xs) + "&&&"}).Text
		if !strings.HasSuffix(text, c.end) || utf8.RuneCountInString(text) > alerts.SlackMaxLength {
			t.Errorf("%s: ends %q", name, text[len(text)-12:])
		}
	}
}

// PHP SendersTest: "leaves no lone backslash where Discord's limit cuts an escape"
func TestLeavesNoLoneBackslashWhereDiscordsLimitCutsAnEscape(t *testing.T) {
	// "**S**" and its newline take 6 characters; the cut falls inside the first escaped "*".
	intro := strings.Repeat("x", alerts.DiscordMaxLength-8) + "*****"
	content := alerts.DiscordPayload(alerts.Alert{Subject: "S", Intro: intro}).Content
	if !strings.HasSuffix(content, "x…") || utf8.RuneCountInString(content) > alerts.DiscordMaxLength {
		t.Errorf("ends %q", content[len(content)-12:])
	}
}

// PHP SendersTest: "keeps an escaped backslash whole where Discord's limit cuts after it"
func TestKeepsAnEscapedBackslashWholeWhereDiscordsLimitCutsAfterIt(t *testing.T) {
	intro := strings.Repeat("x", alerts.DiscordMaxLength-9) + `\\\`
	content := alerts.DiscordPayload(alerts.Alert{Subject: "S", Intro: intro}).Content
	if !strings.HasSuffix(content, `x\\…`) {
		t.Errorf("ends %q", content[len(content)-12:])
	}
}

// PHP SendersTest: "reports a payload that cannot be encoded as a request that cannot be built"
func TestReportsAPayloadThatCannotBeEncodedAsARequestThatCannotBeBuilt(t *testing.T) {
	equal(t, "message", postFailure(t, fakes.NewHTTPClient(), "Slack", slackURL, map[string]any{"text": math.NaN()}),
		"Slack: the request could not be built; check the webhook URL or token.")
}

// PHP SendersTest: "keeps the service's explanation of a refusal, without the secrets"
func TestKeepsTheServicesExplanationOfARefusalWithoutTheSecrets(t *testing.T) {
	telegramURL := "https://api.telegram.org/bot" + telegramToken + "/sendMessage"
	for name, c := range map[string]struct {
		channel, url, body, message string
	}{
		"telegram": {"Telegram", telegramURL, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, "Telegram answered with HTTP 400: Bad Request: chat not found"},
		"telegram quoting the token": {"Telegram", telegramURL, `{"description":"Unauthorized: bot` + telegramToken + ` or secret-telegram_TOKEN"}`,
			"Telegram answered with HTTP 400: Unauthorized: [redacted]:[redacted] or [redacted]"},
		"discord": {"Discord", discordURL, `{"message":"Cannot send an empty message\nat https://discord.com/api/webhooks/123/secret-discord","code":50006}`,
			"Discord answered with HTTP 400: Cannot send an empty message at [redacted]"},
		"slack plain text":            {"Slack", slackURL, "invalid_payload\n", "Slack answered with HTTP 400: invalid_payload"},
		"html error page":             {"Slack", slackURL, "<html>\n<body>secret</body></html>", "Slack answered with HTTP 400."},
		"json without an explanation": {"Discord", discordURL, `{"code":0}`, "Discord answered with HTTP 400."},
		"long explanation": {"Telegram", "https://api.telegram.org/bot1:x/sendMessage", `{"description":"` + strings.Repeat("y", 300) + `"}`,
			"Telegram answered with HTTP 400: " + strings.Repeat("y", alerts.FailedErrorMaxDetail-1) + "…"},
		// Go only: a JSON list, a JSON scalar, and a URL Go cannot parse.
		"json list":       {"Discord", discordURL, `["secret"]`, "Discord answered with HTTP 400."},
		"json scalar":     {"Slack", slackURL, `404`, "Slack answered with HTTP 400: 404"},
		"unparsable url":  {"Slack", "https://hooks.slack.com/%zz/secret-x", "bad https://hooks.slack.com/%zz/secret-x", "Slack answered with HTTP 400: bad [redacted]"},
		"message instead": {"Discord", discordURL, `{"description":5,"message":"Unknown Webhook"}`, "Discord answered with HTTP 400: Unknown Webhook"},
		// The pieces of the URL are those of parse_url() (internal/phpurl):
		// the path as written, not re-escaped ("secret piece" stays one
		// piece, not "secret%20piece"), and a URL net/url refuses (the
		// port "8x") still has its pieces hidden.
		"path with a space":    {"Slack", "https://hooks.slack.com/T0/secret piece", "no hook secret piece", "Slack answered with HTTP 400: no hook [redacted]"},
		"port net/url refuses": {"Slack", "https://hooks.slack.com:8x/T0/secret-piece", "no hook secret-piece", "Slack answered with HTTP 400: no hook [redacted]"},
	} {
		message := alerts.RefusedWithStatus(c.channel, 400, c.body, c.url).Error()
		if via := postFailure(t, fakes.NewHTTPClientAnswering(400, c.body), c.channel, c.url, nil); c.url == telegramURL || c.url == discordURL || c.url == slackURL {
			equal(t, name+" posted", via, message)
		}
		if message != c.message || strings.Contains(message, "secret") {
			t.Errorf("%s: %s", name, message)
		}
	}
}

// PHP SendersTest: "keeps an explanation as it is when there is no URL to hide"
func TestKeepsAnExplanationAsItIsWhenThereIsNoURLToHide(t *testing.T) {
	equal(t, "message", alerts.RefusedWithStatus("Custom", 503, "down for maintenance", "").Error(), "Custom answered with HTTP 503: down for maintenance")
	equal(t, "unreachable", alerts.Unreachable("Custom", "").Error(), "Custom could not be reached.")
}

// PHP SendersTest: "hides the secrets from var_dump and print_r"
func TestHidesTheSecretsFromPrinting(t *testing.T) {
	poster := webhookClient(fakes.NewHTTPClient())
	senders := []any{slackSender(t, poster), discordSender(t, poster), telegramSender(t, poster, "-1001", "")}
	dump := fmt.Sprintf("%v %+v %#v %s", senders, senders, senders, senders)
	for _, s := range senders {
		dump += fmt.Sprintf("%v %+v %#v", s, s, s)
	}
	if strings.Contains(dump, "secret") || !strings.Contains(dump, "-1001") {
		t.Error(dump)
	}
}

// PHP SendersTest: "refuses to be serialized, which would write the secret out"
func TestRefusesToBeSerializedWhichWouldWriteTheSecretOut(t *testing.T) {
	poster := webhookClient(fakes.NewHTTPClient())
	for name, sender := range map[string]any{
		"slack":    slackSender(t, poster),
		"discord":  discordSender(t, poster),
		"telegram": telegramSender(t, poster, "-1001", ""),
	} {
		if encoded, err := json.Marshal(sender); err == nil && strings.Contains(string(encoded), "secret") {
			t.Errorf("%s: json %s", name, encoded)
		}
		if err := gob.NewEncoder(io.Discard).Encode(sender); err == nil {
			t.Errorf("%s: gob encoded it", name)
		}
	}
}

// PHP SendersTest: "keeps a secret out of print_r and serialize, and hands it over when asked"
func TestKeepsASecretOutOfPrintingAndEncodingAndHandsItOverWhenAsked(t *testing.T) {
	secret := alerts.NewSecret(slackURL)
	equal(t, "reveal", secret.Reveal(), slackURL)
	equal(t, "zero", alerts.Secret{}.Reveal(), "")

	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "secret", secret)
	dump := fmt.Sprintf("%v %+v %#v %s %q %x", secret, secret, secret, secret, secret, secret) + logged.String()
	if !strings.Contains(dump, "secret=[redacted]") || strings.Contains(strings.ReplaceAll(dump, "secret=", ""), "secret") {
		t.Error(dump)
	}
	if _, err := json.Marshal(secret); !errors.Is(err, alerts.ErrNotSerialized) {
		t.Errorf("json: %v", err)
	}
	if _, err := secret.MarshalText(); !errors.Is(err, alerts.ErrNotSerialized) {
		t.Errorf("text: %v", err)
	}
	if err := gob.NewEncoder(io.Discard).Encode(secret); err == nil || !strings.Contains(err.Error(), alerts.ErrNotSerialized.Error()) {
		t.Errorf("gob: %v", err)
	}
	equal(t, "message", alerts.ErrNotSerialized.Error(), "A secret (a webhook URL, bot token or API token) is not serialized; build its owner again from the configuration.")
}

// Go only: the default client follows no redirects and has a timeout.
func TestTheDefaultHTTPClientFollowsNoRedirects(t *testing.T) {
	poster := alerts.NewHTTPWebhookPoster(nil)
	var redirects atomic.Int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener:", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		redirects.Add(1)
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	err = poster.Post(t.Context(), "Slack", "http://"+ln.Addr().String()+"/hook", map[string]string{})
	equal(t, "message", fmt.Sprint(err), "Slack answered with HTTP 302.")
	equal(t, "requests", redirects.Load(), int32(1))
}

// Go only: like PHP's preg_replace() with /u, the Slack and Discord
// senders give up on a message that is not UTF-8 and send its text empty.
func TestGivesUpOnAMessageThatIsNotUTF8(t *testing.T) {
	broken := alerts.Alert{Subject: "S", Intro: "bad \xFF byte"}
	equal(t, "slack", alerts.SlackPayload(broken).Text, "")
	equal(t, "discord", alerts.DiscordPayload(broken).Content, "")
	equal(t, "telegram", alerts.TelegramPayload(broken, "1").Text, "S\nbad \xFF byte")
}
