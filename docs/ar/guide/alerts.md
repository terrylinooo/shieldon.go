# التنبيهات {#alerts}

[كل التوثيق](README.md)

ترسل الحزمة `alerts` تنبيهات الحظر إلى Slack وDiscord وTelegram عبر أي `contracts.HTTPClient` (و`*http.Client` واحد منها)، مع الحماية من إغراق التنبيهات، ويمكنها تأجيلها إلى أن يعود المعالِج (Handler) الخاص بك.

## الإعداد {#setting-it-up}

```go
clk := clock.System{}
var ruleStore rules.RuleRepository // your rule store
var counters *sqlstore.CounterStore // your counter store
var pipeline *inspection.InspectionPipeline

// nil: an http.Client with a short timeout that follows no redirects.
poster := alerts.NewHTTPWebhookPoster(nil)
// Only the channels you configured; a malformed one is logged and left out.
channels := alerts.FromSettings(poster, map[string]string{
	"slack_webhook_url":   os.Getenv("SHIELDON_SLACK_WEBHOOK_URL"),
	"discord_webhook_url": os.Getenv("SHIELDON_DISCORD_WEBHOOK_URL"),
	"telegram_bot_token":  os.Getenv("SHIELDON_TELEGRAM_BOT_TOKEN"),
	"telegram_chat_id":    os.Getenv("SHIELDON_TELEGRAM_CHAT_ID"),
}, nil, nil)

throttleConfig := alerts.DefaultThrottleConfig() // one alert per kind every 10 minutes
throttle, err := alerts.NewThrottle(counters, clk, throttleConfig)
if err != nil {
	log.Fatal(err)
}
composer, err := alerts.NewComposer(alerts.ComposerConfig{Site: "example.com", TimeZone: "Asia/Taipei"})
if err != nil {
	log.Fatal(err)
}
send, err := alerts.Throttled(channels, throttle, alerts.BanAlertsConfig{
	Writer: composer,
	Kinds:  []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindManualBan},
})
if err != nil {
	log.Fatal(err)
}
deferred := alerts.NewDeferredAlerts(send)

// The alerts' listeners and your own, such as a log of blocked visitors.
logBlocked := dispatch.On(func(_ context.Context, e *events.VisitorBlocked) error {
	slog.Info("shieldon blocked a visitor", "ip", e.Visitor.IP())
	return nil
})
dispatcher := dispatch.New(append(deferred.Listeners(), logBlocked)...)

bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatcher), shieldon.WithTemporaryBans(bans))
ban := actions.NewBanIP(ruleStore, clk, dispatcher) // manual bans alert too
_, _ = firewall, ban
// Pass deferred as middleware.Options.Alerts; from a scheduled job,
// send.Flush(ctx) sends the summaries no later ban brings.
```

ثم مرّر `deferred` إلى [البرمجية الوسيطة (Middleware)](middleware.md) بوصفه `Options.Alerts`: فتنبيهات الطلب تُرسل بعد أن يعود المعالِج الخاص بك، وبعد أن تكون البرمجية الوسيطة قد دفعت الاستجابة، فيتسلّم الزائر الصفحة قبل الاتصال بالقنوات. ومن دون البرمجية الوسيطة، استدعِ `deferred.Begin(ctx)` قبل جدار الحماية، وبعد كتابة الاستجابة استدعِ `http.NewResponseController(w).Flush()` ثم `deferred.Send(ctx)`: إذ تحتفظ net/http بالاستجابة الصغيرة في مخزنها المؤقت إلى أن يعود المعالِج، فإن لم تدفعها بقي العميل ينتظر القنوات.

## القنوات {#channels}

- لا تبني `alerts.FromSettings` إلا القنوات التي أعددتها: فالإعداد الفارغ أو المفقود يُسقط قناته. وكذلك يُسقط الإعداد المشوّه (عنوان URL يبدأ بـ `http://`، أو رمز فيه خطأ مطبعي)، ويُبلَّغ عنه عبر وسيطه `report` أو يُسجَّل في السجل؛ وتمضي القنوات الأخرى والطلب في طريقها. يحتاج Telegram إلى الرمز ومعرّف المحادثة كليهما؛ ويوجّهه `telegram_api_base` إلى خادم Bot API الخاص بك.
- أبقِ عناوين Webhook ورمز البوت خارج كودك: فهي أسرار. يحفظها المرسِلون في `alerts.Secret` الذي لا يطبعها أبدًا (إذ يعرض `fmt` و`slog` قيمة بديلة، ويرفض الترميز بصيغ JSON والنص وgob ترميزها)، ولا تقتبسها الأخطاء التي يُرجعونها أبدًا.
- لخدمة أخرى، نفّذ الواجهة `alerts.Sender` ومرّرها إلى `alerts.NewChannels`. وللنشر عبر عميل HTTP آخر، نفّذ `alerts.WebhookPoster`.
- لفحص القنوات، أرسل رسالة اختبار: اكتبها باستخدام `composer.Test(time.Now())`، ثم تُرجع `channels.Send(ctx, alert)` قيمة `Delivery` لكل قناة، مع خطئها إن أخفقت.
- لا ينبّه Discord أحدًا، مهما قال النص. أما Telegram فلا يملك مفتاحًا كهذا: فوجود `@username` في اسم موقعك ينبّه ذلك العضو.

## الأنواع {#kinds}

تقتصر القيمة الافتراضية لـ `BanAlertsConfig.Kinds` على حالات الحظر الدائم (`enums.AlertKindBanEscalated`)، كما في PHP. أما الأنواع الأخرى فهي `AlertKindTemporaryBan` و`AlertKindManualBan` و`AlertKindHoneypotBan` و`AlertKindProbeBan` و`AlertKindStageBan`.

ترسل `alerts.Unthrottled` تنبيه كل حظر، لذا فإن سيلًا من حالات الحظر سيُغرق القنوات. لا تستخدمها إلا للأنواع التي لا يمكن أن يتسبب فيها سيل كهذا، مثل الحظر اليدوي وحده.

## الحماية من إغراق التنبيهات {#the-throttle}

- مع `alerts.Throttled`، يرسل كل نوع تنبيهًا واحدًا على الأكثر في كل نافذة زمنية (10 دقائق افتراضيًا)، ثم رسالة «N حالات حظر أخرى خلال هذه الفترة» مع أول تنبيه في نافذة لاحقة.
- تُجري الحماية العدّ في مخزن العدّادات، فيتشارك كل خادم يستخدمه الحدّ نفسه. والنوافذ ثابتة وتتبع الساعة (10:00، 10:10، ...)، لا أول حظر. وإذا عملت حمايتان على مخزن واحد تشاركتا في عدّهما: فأعطِ كلًّا منهما `Scope` خاصًا بها.
- يُرسل ملخص النافذة مع أول تنبيه في نافذة لاحقة؛ ولإرساله حتى إن لم يتبعه حظر، استدعِ `send.Flush(ctx)` من مهمة مجدولة مرة واحدة على الأقل في كل نافذة، مبنيًّا كما تبنيه الطلبات (المخزن نفسه، و`Window` و`Scope` والأنواع ذاتها). ينتظر الملخص لذلك ست نوافذ (ساعة واحدة)؛ ارفع `Lookback` للاحتفاظ به مدة أطول.
- عند إخفاق المخزن، لا يُرسل أي تنبيه (فالإرسال دون العدّ قد يُغرق القنوات)؛ ويُبلَّغ عن الإخفاق.
- لا تُعاد أي محاولة. يذهب الإخفاق إلى `BanAlertsConfig.Report` أو إلى المسجِّل، مع ذكر القناة وما أجابت به الخدمة، دون أي سرّ أبدًا.

## الصياغة {#wording}

تأخذ `alerts.ComposerConfig` اسم الموقع وعنوانه، والمنطقة الزمنية، و`Messages` (بمفاتيح مطابقة لـ `alerts.DefaultMessages()`) أو `MessagesFunc` تُستدعى عند كتابة التنبيه، لأغراض الترجمة. الرسائل نص عادي في كل مكان: يتلقى Slack كتلًا من النص العادي، ويتلقى Discord نصًّا تُهرَّب فيه رموز Markdown، ويتلقى Telegram نصًّا دون أي تنسيق. ولصياغة خاصة بك، نفّذ `alerts.Writer`.

## انظر أيضًا {#see-also}

- [البرمجية الوسيطة](middleware.md#alerts-after-the-response).
- [كيف يعمل](how-it-works.md#events): الأحداث التي تقف وراء التنبيهات.
