# Bannare le richieste effettuate per altri siti {#ban-requests-made-for-other-sites}

[Tutta la documentazione](README.md)

L'[honeypot](honeypot.md) e le [sonde degli scanner](scanner-probes.md) bannano un client che richiede un URL che nessun visitatore del tuo sito chiede. Questa pagina spiega perché una richiesta che un browser ha fatto per un altro sito viene negata ma, per impostazione predefinita, non bannata, che cosa intercetta l'opzione che banna anche queste richieste e quanto costa.

## Il rischio {#the-risk}

Entrambi gli URL sono pubblici, quindi chiunque può inserirne uno in una pagina: un `<img src="https://your-site/.env">` su un forum fa sì che il browser di ogni lettore lo richieda, dall'indirizzo del lettore. Bannare queste richieste permetterebbe a qualsiasi pagina di bannare i tuoi visitatori.

## Cosa inviano i browser {#what-browsers-send}

I browser indicano da dove proviene una richiesta in `Sec-Fetch-Site`:

| Valore | Richiesta |
|---|---|
| `same-origin` | Dalle tue pagine. |
| `none` | Un indirizzo digitato o un segnalibro. |
| `same-site` | Da un'altra origine dello stesso sito (un sottodominio fratello). |
| `cross-site` | Da qualsiasi altro sito. |

Per impostazione predefinita, una richiesta fatta per un altro sito o un'altra origine (`cross-site` o `same-site`) viene negata e registrata nei log, ma non banna nessuno. Ciascuna fase ha un'opzione per bannare anche queste: `BanCrossSite` in `checks.HoneypotConfig` e in `checks.ProbeConfig` (le impostazioni di runtime `honeypot.ban_cross_site` e `probes.ban_cross_site`), entrambe false per impostazione predefinita:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## L'opzione {#the-switch}

- **Disattivata** (il valore predefinito): nessuno può far bannare i tuoi visitatori incorporando l'URL. L'header, però, è la parola del client, quindi uno scanner che invia `Sec-Fetch-Site: cross-site` con ogni richiesta viene negato ogni volta e mai bannato.
- **Attivata**: quegli scanner vengono bannati, e con loro qualsiasi visitatore il cui browser sia stato indotto da una pagina a richiedere l'URL (un'immagine, un ping di un link, un prefetch, un link seguito), su qualsiasi sito, finché quella pagina resta online.

L'opzione intercetta solo uno scanner ingenuo che falsifica `cross-site`. Uno che invia ciò che invia un indirizzo digitato (`Sec-Fetch-Site: none` con `Sec-Fetch-Dest: document`) viene negato e registrato nei log ogni volta ma mai bannato, comunque sia impostata l'opzione: una persona che incolla l'URL invia gli stessi header.

## Perché ci sono due opzioni {#why-there-are-two-switches}

Le opzioni sono separate perché lo sono anche i rischi. Un percorso delle sonde è noto a tutti, quindi qualsiasi pagina può incorporarne uno. Una trappola dell'honeypot è nascosta nei tuoi script, e una pagina deve prima leggere il tuo bundle per trovarne una; attivare l'opzione dell'honeypot costa meno. Lascia disattivata l'opzione delle sonde, a meno che scanner del genere non ti diano più fastidio di quel rischio.

Un browser troppo vecchio per inviare `Sec-Fetch-*` (Safari precedente al 2023) viene bannato in ogni caso, come uno scanner.

## Vedi anche {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): gli altri accessi che l'honeypot nega senza ban.
- [Sonde degli scanner](scanner-probes.md#hits-that-do-not-ban).
