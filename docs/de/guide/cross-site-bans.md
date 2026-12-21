# Für andere Websites gestellte Anfragen sperren {#ban-requests-made-for-other-sites}

[Gesamte Dokumentation](README.md)

Der [Honeypot](honeypot.md) und die [Scanner-Probes](scanner-probes.md) sperren einen Client, wenn er eine URL anfragt, die kein Besucher Ihrer Website aufruft. Diese Seite erklärt, warum eine Anfrage, die ein Browser für eine andere Website gestellt hat, standardmäßig abgelehnt, aber nicht gesperrt wird, was der Schalter erfasst, der auch solche Anfragen sperrt, und welchen Preis er hat.

## Das Risiko {#the-risk}

Beide URLs sind öffentlich, sodass jeder sie in eine Seite einbauen kann: Ein `<img src="https://your-site/.env">` in einem Forum bringt den Browser jedes Lesers dazu, sie anzufragen, und zwar von der Adresse des Lesers aus. Würden solche Anfragen gesperrt, könnte jede beliebige Seite Ihre Besucher sperren lassen.

## Was Browser senden {#what-browsers-send}

Browser geben im Header `Sec-Fetch-Site` an, woher eine Anfrage stammt:

| Wert | Anfrage |
|---|---|
| `same-origin` | Von Ihren eigenen Seiten. |
| `none` | Eine eingetippte Adresse oder ein Lesezeichen. |
| `same-site` | Von einem anderen Origin derselben Website (einer benachbarten Subdomain). |
| `cross-site` | Von einer beliebigen anderen Website. |

Standardmäßig wird eine Anfrage, die für eine andere Website oder einen anderen Origin gestellt wurde (`cross-site` oder `same-site`), abgelehnt und protokolliert, führt aber zu keiner Sperre. Jede der beiden Stufen hat einen Schalter, der auch solche Anfragen sperrt: `BanCrossSite` in `checks.HoneypotConfig` und in `checks.ProbeConfig` (die Laufzeiteinstellungen `honeypot.ban_cross_site` und `probes.ban_cross_site`), beide standardmäßig `false`:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## Der Schalter {#the-switch}

- **Aus** (Standard): Niemand kann Ihre Besucher sperren lassen, indem er die URL einbettet. Der Header ist allerdings nur eine Angabe des Clients, sodass ein Scanner, der bei jeder Anfrage `Sec-Fetch-Site: cross-site` sendet, zwar jedes Mal abgelehnt, aber nie gesperrt wird.
- **An**: Solche Scanner werden gesperrt, ebenso jeder Besucher, dessen Browser von einer Seite dazu gebracht wurde, die URL anzufragen (über ein Bild, einen Link-Ping, ein Prefetch oder einen angeklickten Link), auf jeder beliebigen Website, solange diese Seite online ist.

Der Schalter erfasst nur einen naiven Scanner, der `cross-site` fälscht. Ein Scanner, der dasselbe sendet wie eine eingetippte Adresse (`Sec-Fetch-Site: none` mit `Sec-Fetch-Dest: document`), wird zwar jedes Mal abgelehnt und protokolliert, aber nie gesperrt, unabhängig von der Stellung des Schalters: Ein Mensch, der die URL einfügt, sendet dieselben Header.

## Warum es zwei Schalter gibt {#why-there-are-two-switches}

Die Schalter sind getrennt, weil auch das Risiko unterschiedlich ist. Ein Probe-Pfad ist allgemein bekannt, sodass jede Seite ihn einbetten kann. Eine Honeypot-Falle ist in Ihren Skripten versteckt, und eine Seite müsste erst Ihr Bundle auslesen, um sie zu finden; den Schalter des Honeypots einzuschalten, kostet daher weniger. Lassen Sie den Schalter der Scanner-Probes ausgeschaltet, es sei denn, solche Scanner stören Sie mehr als dieses Risiko.

Ein Browser, der zu alt ist, um `Sec-Fetch-*` zu senden (Safari vor 2023), wird in jedem Fall gesperrt, genau wie ein Scanner.

## Siehe auch {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): die übrigen Treffer, die der Honeypot ohne Sperre ablehnt.
- [Scanner-Probes](scanner-probes.md#hits-that-do-not-ban).
