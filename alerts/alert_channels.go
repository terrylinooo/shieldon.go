package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// Channel is a Sender under a name of your choice, such as "slack".
type Channel struct {
	Name   string
	Sender Sender
}

// ChannelFactory builds the Sender of a channel, for BuildChannels.
type ChannelFactory struct {
	Name string
	New  func() (Sender, error)
}

// Delivery says how sending an alert through one channel went: Err is nil
// when it was delivered, otherwise what the sender returned (a
// *FailedError for the built-in senders).
type Delivery struct {
	Channel string
	Err     error
}

// Channels are the channels an alert goes to, by name, in order (PHP
// AlertChannels). A channel that fails does not keep the alert from the
// others.
//
// A name may be any string but an empty one, one that starts with "@" or
// a decimal integer such as "123": SendBanAlerts reports its own failures
// as "@throttle" and "@writer", so a channel must never be mistaken for
// them, and PHP keys a numeric name by the integer; the names are kept
// interchangeable with PHP's configuration. A name is given once.
type Channels struct {
	channels []Channel
}

// NewChannels returns the channels. It returns an *InvalidSettingError
// (with an empty Key) when a name is empty, a number, starts with "@" or
// is given twice, or a channel has no Sender: refused here, a nil Sender
// would fail later, inside the request that caused a ban.
func NewChannels(channels ...Channel) (*Channels, error) {
	seen := map[string]bool{}
	for _, c := range channels {
		if err := checkChannelName(c.Name, seen); err != nil {
			return nil, err
		}
		if c.Sender == nil {
			return nil, noSender(c.Name)
		}
		seen[c.Name] = true
	}
	return &Channels{channels: append([]Channel(nil), channels...)}, nil
}

// BuildChannels returns the channels whose senders could be built,
// leaving out the others (PHP AlertChannels::build).
//
// The senders' constructors refuse a malformed URL, token or chat id.
// Built here, such a setting, or a reserved or repeated name, costs its
// own channel, not the request: the error goes to report with the
// channel's name, or to logger without one (nil means slog.Default()), and
// the other channels are kept. A factory whose name is refused is not
// called. A factory without New, or whose New returns a nil Sender and no
// error, is refused with an *InvalidSettingError (empty Key) the same way.
func BuildChannels(factories []ChannelFactory, report ReportFunc, logger *slog.Logger) *Channels {
	built := &Channels{}
	seen := map[string]bool{}
	for _, f := range factories {
		sender, err := buildChannel(f, seen)
		if err != nil {
			reportFailure(logger, report, err, f.Name, fmt.Sprintf(`set up the alert channel "%s"`, f.Name))
			continue
		}
		seen[f.Name] = true
		built.channels = append(built.channels, Channel{Name: f.Name, Sender: sender})
	}
	return built
}

func buildChannel(f ChannelFactory, seen map[string]bool) (Sender, error) {
	if err := checkChannelName(f.Name, seen); err != nil {
		return nil, err
	}
	if f.New == nil {
		return nil, noSender(f.Name)
	}
	sender, err := f.New()
	if err == nil && sender == nil {
		err = noSender(f.Name)
	}
	return sender, err
}

func noSender(name string) *InvalidSettingError {
	return invalidSetting("", `The alert channel "%s" has no sender.`, name)
}

// FromSettings returns the built-in channels, from settings as they come
// from a configuration file or the environment:
//
//   - "slack_webhook_url": the "slack" channel;
//   - "discord_webhook_url": the "discord" channel;
//   - "telegram_bot_token" and "telegram_chat_id", both needed, with
//     "telegram_api_base" for your own Bot API server: the "telegram"
//     channel.
//
// Values are trimmed. A channel whose settings are empty or missing is
// left out, quietly; one that is set but malformed, or a Telegram channel
// with only one of its two settings, is left out and reported as
// BuildChannels does, to report or else logger. Other keys are ignored.
func FromSettings(poster WebhookPoster, settings map[string]string, report ReportFunc, logger *slog.Logger) *Channels {
	setting := func(key string) string { return phpstr.Trim(settings[key]) }
	slack := setting("slack_webhook_url")
	discord := setting("discord_webhook_url")
	token := setting("telegram_bot_token")
	chatID := setting("telegram_chat_id")
	apiBase := setting("telegram_api_base")

	var factories []ChannelFactory
	if slack != "" {
		factories = append(factories, ChannelFactory{Name: "slack", New: func() (Sender, error) {
			return NewSlackWebhookSender(poster, slack)
		}})
	}
	if discord != "" {
		factories = append(factories, ChannelFactory{Name: "discord", New: func() (Sender, error) {
			return NewDiscordWebhookSender(poster, discord)
		}})
	}
	if token != "" || chatID != "" {
		factories = append(factories, ChannelFactory{Name: "telegram", New: func() (Sender, error) {
			if token == "" || chatID == "" {
				key := "telegram_chat_id"
				if token == "" {
					key = "telegram_bot_token"
				}
				return nil, invalidSetting(key, "The Telegram channel needs both telegram_bot_token and telegram_chat_id.")
			}
			if apiBase == "" {
				apiBase = TelegramAPI
			}
			return NewTelegramBotSender(poster, token, chatID, apiBase)
		}})
	}
	return BuildChannels(factories, report, logger)
}

// Names returns the channels' names, in order.
func (c *Channels) Names() []string {
	names := []string{}
	if c == nil {
		return names
	}
	for _, channel := range c.channels {
		names = append(names, channel.Name)
	}
	return names
}

// IsEmpty reports whether there are no channels; a nil *Channels has none.
func (c *Channels) IsEmpty() bool { return c == nil || len(c.channels) == 0 }

// Send sends alert through every channel, in order, and says how each
// went.
func (c *Channels) Send(ctx context.Context, alert Alert) []Delivery {
	if c == nil {
		return nil
	}
	deliveries := make([]Delivery, 0, len(c.channels))
	for _, channel := range c.channels {
		deliveries = append(deliveries, Delivery{Channel: channel.Name, Err: channel.Sender.Send(ctx, alert)})
	}
	return deliveries
}

// phpIntKey matches the strings PHP turns into an integer array key.
var phpIntKey = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

func checkChannelName(name string, seen map[string]bool) error {
	if name == "" || strings.HasPrefix(name, "@") || isIntKey(name) {
		return invalidSetting("", `An alert channel's name must not be empty, a number or start with "@", which SendBanAlerts keeps for its own reports.`)
	}
	if seen[name] {
		return invalidSetting("", `An alert channel's name must be unique; "%s" is given twice.`, name)
	}
	return nil
}

// isIntKey reports whether PHP keys an array by name as an integer: a
// decimal integer without leading zeros or "+", within int64.
func isIntKey(name string) bool {
	if !phpIntKey.MatchString(name) {
		return false
	}
	_, err := strconv.ParseInt(name, 10, 64)
	return err == nil
}
