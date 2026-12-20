package alerts

import (
	"context"
	"regexp"
	"strings"
)

const (
	// TelegramMaxLength is the longest message, in UTF-16 code units:
	// Telegram refuses longer ones.
	TelegramMaxLength = 4096
	// TelegramAPI is Telegram's Bot API server.
	TelegramAPI = "https://api.telegram.org"
)

// TelegramMessage is the JSON body of the Bot API's sendMessage.
type TelegramMessage struct {
	ChatID             string                     `json:"chat_id"`
	Text               string                     `json:"text"`
	LinkPreviewOptions TelegramLinkPreviewOptions `json:"link_preview_options"`
}

// TelegramLinkPreviewOptions turns the link previews of a TelegramMessage
// off.
type TelegramLinkPreviewOptions struct {
	IsDisabled bool `json:"is_disabled"`
}

var (
	telegramToken = regexp.MustCompile(`^\d+:[A-Za-z0-9_-]+$`)
	// Usernames have at least five characters.
	telegramChat = regexp.MustCompile(`^(-?\d+|@[A-Za-z][A-Za-z0-9_]{4,})$`)
)

// TelegramBotSender sends alerts to a Telegram chat through a bot, as
// plain text (PHP TelegramBotSender).
//
// Create the bot with @BotFather, add it to the chat (or start a private
// chat with it), and give its token and the chat's id.
//
// Unlike Discord, Telegram has no switch to keep a message from pinging:
// an "@username" in the text (in your site's name or your own messages;
// the rest is IP addresses, times and this package's words) notifies that
// member of the chat. Leave "@" out of them if that matters to you.
type TelegramBotSender struct {
	poster  WebhookPoster
	token   Secret
	chatID  string
	apiBase string
}

var _ Sender = (*TelegramBotSender)(nil)

// NewTelegramBotSender returns a sender posting through poster. token is
// the bot token, "123456:ABC..."; keep it in your configuration, it is a
// secret. chatID is the chat's numeric id ("-100..." for groups and
// channels) or a public channel's "@name". apiBase is the Bot API server:
// Telegram's (TelegramAPI, also when ""), or your own (telegram-bot-api)
// or a proxy, over https.
//
// It returns an *InvalidSettingError when the token, the chat id or the
// API URL is malformed; the message leaves the token out.
func NewTelegramBotSender(poster WebhookPoster, token, chatID, apiBase string) (*TelegramBotSender, error) {
	if !telegramToken.MatchString(token) {
		return nil, invalidSetting("telegram_bot_token", `The Telegram bot token must look like "123456:ABC-DEF...".`)
	}
	if !telegramChat.MatchString(chatID) {
		return nil, invalidSetting("telegram_chat_id", `The Telegram chat id must be a number or a public channel's "@name".`)
	}
	if apiBase == "" {
		apiBase = TelegramAPI
	}
	if err := assertHTTPS("The Telegram Bot API URL", "telegram_api_base", apiBase); err != nil {
		return nil, err
	}
	return &TelegramBotSender{poster: poster, token: NewSecret(token), chatID: chatID, apiBase: strings.TrimRight(apiBase, "/")}, nil
}

// ChatID returns the chat the alerts go to; it is no secret.
func (s *TelegramBotSender) ChatID() string { return s.chatID }

// Send posts alert to the chat.
func (s *TelegramBotSender) Send(ctx context.Context, alert Alert) error {
	return s.poster.Post(ctx, "Telegram", s.apiBase+"/bot"+s.token.Reveal()+"/sendMessage", TelegramPayload(alert, s.chatID))
}

// TelegramPayload returns the sendMessage JSON body of alert, for the chat
// chatID.
//
// Previews are turned off with link_preview_options (Bot API 7.0 and
// later). The older disable_web_page_preview is not sent alongside it: a
// server that predates 7.0 ignores the field it does not know and shows
// previews, which is harmless, while sending both depends on how each
// server treats the deprecated one.
func TelegramPayload(alert Alert, chatID string) TelegramMessage {
	return TelegramMessage{
		ChatID:             chatID,
		Text:               truncate(alert.Text(), TelegramMaxLength, true),
		LinkPreviewOptions: TelegramLinkPreviewOptions{IsDisabled: true},
	}
}
