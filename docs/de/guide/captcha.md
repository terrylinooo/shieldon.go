# CAPTCHA-Treiber {#captcha-drivers}

[Gesamte Dokumentation](README.md)

Ein herausgeforderter Besucher sieht eine Seite mit einem CAPTCHA. Löst er es, wird seine temporäre Sperre aufgehoben und die Zähler der Filter beginnen von vorn, sodass die nächste Anfrage durchkommt. Diese Seite vergleicht die Treiber und erklärt, wie die selbst gehosteten Treiber ihre Tokens verwalten. Außerdem behandelt sie Proof-of-Work und das Slider-Puzzle: was jedes Verfahren nachweist, wovor es nicht schützt und was es kostet.

## Einen Treiber wählen {#choosing-a-driver}

Jeder Treiber implementiert `captcha.Captcha`; übergeben Sie ihn der [Middleware](middleware.md) als `Options.Captcha`.

| Treiber | Konstruktor | Was der Besucher tut | Drittanbieter |
|---|---|---|---|
| Bild | `captcha.NewImageCaptcha` | Tippt die Zeichen eines Bildes ab, das auf dem Server gezeichnet wird. | Keiner. |
| Proof-of-Work | `captcha.NewProofOfWorkCaptcha` | Nichts: Der Browser rechnet einen Moment lang und sendet das Formular selbst ab. | Keiner. |
| Slider-Puzzle | `captcha.NewSliderCaptcha` | Zieht ein Puzzleteil in die Lücke eines Bildes (oder nutzt die Pfeiltasten). | Keiner. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Setzt das Häkchen in Googles Checkbox oder tut nichts (v3 bewertet im Hintergrund). | Google. |
| Turnstile | `captcha.NewTurnstile` | Meist nichts; Cloudflare entscheidet. | Cloudflare. |

- Die selbst gehosteten Treiber erwarten ein Secret von mindestens 16 Bytes (halten Sie es aus Ihrem Code heraus), den Zähler-Store, eine Uhr sowie Optionen, die von `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` oder `DefaultSliderOptions()` ausgehen. Die Bilder werden mit der Standardbibliothek gezeichnet; weder eine C-Bibliothek noch eine Schriftdatei ist nötig.
- reCAPTCHA und Turnstile erwarten Ihren Site-Key und Ihren Secret-Key sowie einen `contracts.FormPoster`, der die Antwort beim Anbieter überprüft: `captcha.NewHTTPFormPoster(nil)` sendet mit einem Timeout von 5 Sekunden und folgt keinen Weiterleitungen; übergeben Sie einen eigenen `*http.Client`, um eines davon zu ändern.
- Bei reCAPTCHA v3 hat ein Besucher mit einer Bewertung unter `MinScore` (0,5) kein Puzzle als Ausweichmöglichkeit und scheitert weiter, bis die Sperre abläuft. Verlassen Sie sich daher bei Seiten, die Menschen unbedingt erreichen müssen, nicht allein darauf.
- Die Skripte der Anbieter müssen von Ihrer Content-Security-Policy zugelassen werden; übergeben Sie die Nonce der Seite in `captcha.FormOptions.Nonce` (der Option `FormOptions` der Middleware).

Ein eigener Treiber implementiert `captcha.Captcha`: `Form` liefert die Felder, die ins Formular gehören, `Verify` prüft die übermittelten Werte. Implementieren Sie zusätzlich `captcha.HasStyles`, wenn er ein Stylesheet benötigt.

## Selbst gehostete Tokens {#self-hosted-tokens}

Die drei selbst gehosteten Treiber führen keine Session: Das Formular trägt ein Token, das an die IP des Besuchers gebunden ist, für genau einen Versuch gilt, im Zähler-Store als verbraucht markiert wird und mit dem von Ihnen übergebenen Secret signiert ist. Bei mehreren Servern braucht jeder dasselbe Secret und denselben Zähler-Store; siehe [Speicher](storage.md). Tokens und Antworten werden in konstanter Zeit verglichen.

## Proof-of-Work {#proof-of-work}

Proof-of-Work folgt dem Ansatz von [ALTCHA](https://altcha.org/): Die Seite veröffentlicht den SHA-256-Hash aus einem zufälligen Salt und einer geheimen Zahl, und ein Skript im Browser probiert Zahlen durch, bis es sie findet, und sendet dann das Formular ab; der Server prüft die Antwort mit einem einzigen Hash. Das Skript ist inline in die Seite eingebettet, auch bei HTTP-Seiten; es gibt keine externe Datei, keinen Cookie und kein Tracking.

- Nachgewiesen wird, dass der Client JavaScript ausführt; CPU-Last zu erzeugen ist nicht der Zweck. Ein skriptgesteuerter Löser (dieselbe Suche in nativem Code) zahlt pro Token ein paar Millisekunden, und das Lösen hebt die Herausforderung auf und setzt die Zähler zurück. Ein solcher Client wird daher nur durch ein Rate-Limit auf die Antworten gebremst; auch die Eskalation erfasst ihn nicht. Um Scraper aufzuhalten, verwenden Sie das Bild-CAPTCHA, Turnstile oder reCAPTCHA.
- `MaxNumber` legt den Schwierigkeitsgrad fest, also wie viele Zahlen der Browser höchstens durchprobiert (1.000 bis 10.000.000). Im ungünstigsten Fall beim Standardwert von 250.000: etwa 0,3 Sekunden in Chrome auf dem Desktop, 1 bis 1,5 Sekunden auf einem Mittelklasse-Smartphone und etwa 3 Sekunden auf einem alten Einsteigergerät; im Durchschnitt ist es die Hälfte. Eine Verdopplung von `MaxNumber` verdoppelt jede dieser Zeiten.
- Mit einer Content-Security-Policy muss die Seite ihre Nonce übergeben, sonst wird das Skript blockiert. Das Bild-CAPTCHA benötigt kein Skript.

## Slider-Puzzle {#slider-puzzle}

Das Slider-Puzzle übernimmt die Bedienung von [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha): Aus einem Bild wird eine Lücke in Form eines Puzzleteils ausgeschnitten, und der Besucher zieht das Teil mit Maus, Finger oder Stift hinein oder bewegt es mit den Pfeiltasten und drückt anschließend die Eingabetaste oder die Schaltfläche.

### Was es nicht verhindert {#what-it-does-not-stop}

Sein Vorteil gegenüber dem Bild-CAPTCHA liegt allein in der Bedienbarkeit auf Touchscreens:

- **Blindes Raten.** Ein Skript, das das Bild nie ansieht und irgendeinen erreichbaren x-Wert sendet, besteht (2 × Toleranz + 1) / Positionen seiner Versuche: bei den Standardwerten etwa 5 %. Der Konstruktor lehnt Optionen über 6 % ab.
- **Die Lücke finden.** Sie ist im Bild deutlich zu sehen. Template-Matching, Kantenerkennung oder ein Vision-Modell finden sie.
- **Gefälschte Ziehbewegungen.** Die Prüfungen der Ziehbewegung (mindestens `MinDuration` ms; eine Zeigerspur, die keine schnurgerade Linie mit gleichmäßiger Geschwindigkeit ist) führt der Browser des Besuchers durch, ein Bot kann also beliebige Werte senden, die sie bestehen.

### Das Fehlversuchslimit {#the-miss-limit}

Was ein Skript bremst, ist das **Fehlversuchslimit**: Nach `MaxMisses` falschen Antworten (3) wartet ein Client – gezählt wie bei den Filtern, also als IPv4-Adresse oder als IPv6-Netz mit `IPv6Prefix` Bits – bis zu `MissWindow` Sekunden (600), und sein Formular gibt an, wie viele Minuten. Nur Antworten mit einem echten Token zählen, sodass niemand eine fremde Adresse aussperren kann.

Der Preis: **Alle hinter einer Adresse sind ein einziger Client.** Besucher hinter dem NAT eines Mobilfunkanbieters, in einem Büro oder im /64-Netz einer Schule teilen sich diese Adresse; liegt einer von ihnen dreimal daneben, wartet jeder Besucher, der dort herausgefordert wird. Erhöhen Sie `MaxMisses`, verkürzen Sie `MissWindow`, setzen Sie `MaxMisses` auf 0, um das Limit abzuschalten, oder wählen Sie für eine Website mit vielen Besuchern hinter geteilten Adressen einen anderen Treiber.

### Größe, Bilder und Kosten {#size-pictures-and-cost}

Das Bild ist `Width` mal `Height` groß (320 mal 160), das Puzzleteil `PieceSize` (50). Jedes Formular zeichnet zwei Bilder, die als `data:`-URIs eingebettet werden (eine Seite von etwa 30 KB). `Backgrounds` nimmt eigene Bilder entgegen (Pfade zu JPEG-, PNG- oder GIF-Dateien), die passend zugeschnitten werden. Ein großes Bild wird bei der ersten Verwendung dekodiert; eine auf die doppelte Puzzlegröße skalierte Kopie wird im Prozess vorgehalten und mit `CacheDirectory` zusätzlich für andere Prozesse auf der Festplatte abgelegt.

### Styles und Barrierefreiheit {#styles-and-accessibility}

Der Slider implementiert `captcha.HasStyles`: Die Middleware fügt `Styles()` in den `<head>` der Seite ein (`middleware.Page.Styles`); eine eigene Seite muss dasselbe tun. Der Griff ist ein `role="slider"` mit seinem Wert, und seine Tastaturanweisungen werden vorgelesen, sobald er den Fokus erhält. Ein Besucher, der das Bild nicht sehen kann, kann das Puzzle nicht lösen: Bieten Sie auf Ihrer Herausforderungsseite einen Kontaktlink an oder verwenden Sie einen anderen Treiber.

## Siehe auch {#see-also}

- [Funktionsweise](how-it-works.md#bans): die temporäre Sperre, die ein CAPTCHA aufhebt.
- [Die Middleware](middleware.md#the-pages): die Herausforderungsseite.
