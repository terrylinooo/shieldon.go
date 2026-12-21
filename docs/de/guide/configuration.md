# Konfiguration {#configuration}

[Gesamte Dokumentation](README.md)

Shieldon for Go kommt ohne Konfigurationsdatei aus: Jede Stufe, jeder Store und jede Option ist ein Konstruktorargument oder eine Konfigurations-Struct, sodass der Compiler sie prüft. Diese Seite listet die Optionen und Standardwerte jeder Stufe auf. Danach folgen die Laufzeiteinstellungen, die eine eigene Admin-Seite im laufenden Betrieb der Website ändern kann, die Aktionen, die Adressen sperren und zulassen, sowie die Seiten, die Besucher zu sehen bekommen, und deren Übersetzungen.

## Die Stufen {#the-stages}

Jede Stufe erhält ihre Optionen im Konstruktor. Eine Funktion `Default...Config()` liefert die Standardwerte des PHP-Projekts, die Sie Feld für Feld anpassen. Eine Stufe, die Sie nicht erzeugen, verursacht keinerlei Kosten.

| Stufe | Konstruktor | Optionen und Standardwerte |
|---|---|---|
| IP-Regel | `checks.NewIPRule(allow, deny, denyAll)` | Adressen und CIDR-Bereiche, IPv4 und IPv6. Die Zulassungsliste hat Vorrang; `denyAll` lehnt jeden ab, der nicht zugelassen ist. |
| Regelliste | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` nil: keine Eskalation. Ein Zeiger auf `rules.DefaultEscalation()` sperrt dauerhaft bei 10 Anfragen, die jeweils höchstens 5 Sekunden nach der vorherigen eintreffen; eine Pause von 1.800 Sekunden setzt die Zählung zurück. |
| Vertrauenswürdige Crawler | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook und Twitter. Nachahmer werden abgelehnt. Pro Minute sind 10 Lookups pro Client und insgesamt 100 erlaubt. Verifizierte Clients werden eine Stunde lang gespeichert, Nachahmer 5 Minuten. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: eine Sperre für einen Tag; websiteübergreifende Anfragen werden nicht gesperrt. Siehe [Honeypot](honeypot.md). |
| Scanner-Probes | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: eine Sperre für einen Tag bei der dritten Probe innerhalb von 10 Minuten; websiteübergreifende Anfragen werden nicht gesperrt. Siehe [Scanner-Probes](scanner-probes.md). |
| User-Agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Teilzeichenketten von abzulehnenden User-Agents sowie die Angabe, ob ein leerer User-Agent abgelehnt wird. |
| Header | `checks.NewHeaderRule(deny, require)` | Abzulehnende `[]checks.HeaderFragments` sowie die Namen der Header, die eine Anfrage enthalten muss. |
| Reverse-DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Abzulehnende Domains sowie die Angabe, ob ein Client einen Hostnamen benötigt, der zurückauflöst. In den PHP-Standardwerten deaktiviert. |
| Frequenz | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` deaktiviert alle Limits. Setzen Sie `PerSecond`, `PerMinute`, `PerHour` und `PerDay` (`*int`). PHP liefert 5, 60, 1.000 und 5.000 aus. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: Cookie `ssjd=1`, 5 Anfragen ohne diesen Cookie pro Stunde. Siehe [Der JavaScript-Cookie](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: 10 Anfragen ohne `Referer` pro Stunde. |
| Sessions pro Client | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 Sessions pro Stunde und Client. |
| Gleichzeitig aktive Besucher | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 Besucher; jeder gilt nach seiner letzten Anfrage 300 Sekunden lang als aktiv. |

Alle Filter, die vertrauenswürdigen Crawler und die Sperren, die erst nach mehreren Anfragen greifen, zählen einen IPv6-Client anhand seines Netzes. Dieses legen Sie mit `IPv6Prefix` in der Konfiguration jedes Filters und der vertrauenswürdigen Crawler fest, für diese Sperren mit dem letzten Argument von `rules.NewRequestedBans`; standardmäßig ist es `/64`.

Die Firewall nimmt die Sperren, die auf eine Entscheidung folgen, als Optionen entgegen:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` fügt einen Dispatcher hinzu ([Funktionsweise](how-it-works.md#events)), `WithClock` eine Uhr für Tests (`clock.NewFrozenAt`).

## Laufzeiteinstellungen {#run-time-settings}

Das Admin-Panel des PHP-Projekts ändert die Firewall, während die Website läuft: Sperren, Freigaben, Limits und die Reihenfolge der Stufen. Das Panel ist eine Laravel-Funktion, doch was es aufruft, gehört zu Core, und dieses Modul portiert all das. Das Paket `settings` enthält, was die Seite „Settings“ bearbeitet, und das Paket `actions` übernimmt, was die Schaltflächen des Panels tun. Darauf bauen Sie Ihre eigenen Admin-Seiten, Ihre CLI oder Ihre API auf.

`settings.DefaultSchema()` listet jede Einstellung auf, die das PHP-Panel bearbeitet (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, die Felder der Edge-Anbieter, ...), jeweils typisiert und mit festem Wertebereich. `With` fügt eigene Einstellungen hinzu. `settings.Resolve` legt die gespeicherten Werte über Ihre statische Konfiguration, und das Ergebnis wird mit typisierten Gettern gelesen:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- Ein Wert, den das Schema ablehnt, liefert einen `*settings.InvalidSettingError`, dessen `Key` die betroffene Einstellung benennt und der `settings.ErrInvalidSetting` umschließt.
- Zugangsdaten (die Secrets der Edge-Anbieter) werden nur versiegelt gespeichert, und zwar durch eine `settings.SecretBox`. `settings.NewAESGCMBox` versiegelt mit AES-256-GCM unter einem 32-Byte-Schlüssel, den Sie außerhalb der Datenbank aufbewahren; `Settings.Secret` öffnet einen solchen Wert. Ein mit einem anderen Schlüssel versiegelter Wert ergibt beim Lesen `settings.ErrUnreadableSecret`, niemals unbrauchbare Daten.
- Ein PHP- und ein Go-Dienst, die sich die Einstellungstabelle teilen, können die Zugangsdaten des jeweils anderen nicht öffnen: PHP versiegelt mit dem Encrypter von Laravel, `AESGCMBox` dagegen mit `aesgcm1:` + AES-256-GCM. Geben Sie beiden eine `SecretBox`, die beide öffnen können (etwa eine, die denselben KMS aufruft), oder belassen Sie die Zugangsdaten in der statischen Konfiguration. Die übrigen, unverschlüsselten Einstellungen werden unverändert geteilt.
- `UpdateSettingsConfig.Check` führt Ihre eigene Prüfung der zu speichernden Einstellungen aus und kann sie ablehnen.
- Erzeugen Sie die Stufen aus den aufgelösten Einstellungen neu, sobald sich diese ändern; die Firewall selbst hält keine Einstellungen.

## Aktionen {#actions}

Jede Aktion erhält ihre Stores im Konstruktor, löst ihr Event aus (nil als Dispatcher, wenn keines ausgelöst werden soll) und validiert ihre Eingabe (Fehler umschließen `actions.ErrInvalidArgument`):

| Aktion | Was sie tut | Event |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Sperrt eine Adresse, dauerhaft oder für eine bestimmte Zeit. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Hebt eine Sperre auf. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Lässt eine Adresse an allen Stufen vorbei zu. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Nimmt eine Freigabe zurück. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Setzt die Zähler eines Clients zurück. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Prüft eine CAPTCHA-Antwort und hebt die temporäre Sperre auf. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Entfernt abgelaufene Regeln und alte Protokolle. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Validiert und speichert Einstellungen. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Speichert nach der Reihenfolgeprüfung die Reihenfolge der Stufen und ihre Schalter. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Hält Adressbereiche von den Edge-Sperrlisten fern. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Führt die Edge-Synchronisation aus und protokolliert sie. | `EdgeSynced` |

Eine manuelle Sperre wird nie durch ein CAPTCHA aufgehoben und wird mit oder ohne Ablaufzeit an die [Edge-Firewalls](edge-firewalls.md) weitergegeben.

## Seiten und Übersetzungen {#pages-and-translations}

Die [Middleware](middleware.md#the-pages) schreibt die Sperrseite (403, bzw. 503 bei einer Warteschlange) und die Herausforderungsseite mit `middleware.DefaultRender` – schlichte englischsprachige Seiten. So passen Sie sie an das Erscheinungsbild und die Sprachen Ihrer Website an:

- `Options.Render` nimmt eine `middleware.RenderFunc` entgegen, die die Seiten auf Grundlage einer `middleware.Page` mit Ihren eigenen Templates schreibt.
- `Options.FormOptions` liefert pro Anfrage die Sprache des CAPTCHAs (`Locale`, etwa `zh_TW`), die CSP-Nonce der Seite und die Texte des CAPTCHAs nach Schlüssel (`image.label`, `pow.working`, `slider.hint`, ...); fehlt ein Schlüssel, wird der englische Text des Treibers verwendet. Dieselbe Sprache und Nonce werden auch an die Seite übergeben.
- [Benachrichtigungen](alerts.md#wording) beziehen ihre Formulierungen aus `alerts.ComposerConfig.Messages` oder `MessagesFunc`.

## Siehe auch {#see-also}

- [Funktionsweise](how-it-works.md): worüber jede Stufe entscheidet.
- [Regelkomponenten](rule-components.md): die Reihenfolge der Stufen zur Laufzeit.
- [Erweiterung](extending.md#your-own-settings): eigene Einstellungen.
