# Driver CAPTCHA {#captcha-drivers}

[Tutta la documentazione](README.md)

Un visitatore sottoposto a sfida vede una pagina con un CAPTCHA. Risolverlo rimuove il suo ban temporaneo e azzera i conteggi dei filtri, così la richiesta successiva passa. Questa pagina mette a confronto i driver e spiega come quelli self-hosted conservano i propri token. Tratta inoltre il proof of work e il puzzle a scorrimento: cosa dimostra ciascuno, cosa non ferma e quanto costa.

## Scegliere un driver {#choosing-a-driver}

Ogni driver implementa `captcha.Captcha`; passane uno al [middleware](middleware.md) come `Options.Captcha`.

| Driver | Costruttore | Cosa fa il visitatore | Terze parti |
|---|---|---|---|
| Immagine | `captcha.NewImageCaptcha` | Digita i caratteri di un'immagine disegnata sul server. | Nessuna. |
| Proof of work | `captcha.NewProofOfWorkCaptcha` | Nulla: il browser lavora per un istante e invia il modulo da solo. | Nessuna. |
| Puzzle a scorrimento | `captcha.NewSliderCaptcha` | Trascina un tassello nello spazio vuoto di un'immagine (oppure usa i tasti freccia). | Nessuna. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Spunta la casella di Google, oppure nulla (la v3 assegna un punteggio in background). | Google. |
| Turnstile | `captcha.NewTurnstile` | Di solito nulla; decide Cloudflare. | Cloudflare. |

- I driver self-hosted richiedono un secret di almeno 16 byte (tienilo fuori dal codice), lo store dei contatori e un orologio, più opzioni che partono da `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` o `DefaultSliderOptions()`. Le immagini vengono disegnate con la libreria standard; non servono librerie C né file di font.
- reCAPTCHA e Turnstile richiedono la site key e la secret key del tuo sito e un `contracts.FormPoster` che verifica la risposta presso il provider. `captcha.NewHTTPFormPoster(nil)` invia la richiesta con un timeout di 5 secondi e non segue i redirect; per modificare l'uno o l'altro comportamento, passa un tuo `*http.Client`.
- Con reCAPTCHA v3, un visitatore con un punteggio inferiore a `MinScore` (0,5) non ha un puzzle di riserva e continua a fallire finché il ban non scade. Non affidarti quindi solo a questo driver per pagine che le persone devono poter raggiungere.
- Gli script dei provider devono essere consentiti dalla tua Content-Security-Policy; passa il nonce della pagina in `captcha.FormOptions.Nonce` (l'opzione `FormOptions` del middleware).

Un driver personalizzato implementa `captcha.Captcha`: `Form` restituisce i campi da inserire nel modulo, `Verify` controlla quelli inviati. Implementa anche `captcha.HasStyles` se ha bisogno di un foglio di stile.

## Token dei driver self-hosted {#self-hosted-tokens}

I tre driver self-hosted non mantengono alcuna sessione. Il modulo contiene un token legato all'IP del visitatore, firmato con il secret che fornisci, valido per un solo tentativo e consumato nello store dei contatori. Su più server, ciascuno ha bisogno dello stesso secret e dello stesso store dei contatori; consulta [Archiviazione](storage.md). Token e risposte vengono confrontati in tempo costante.

## Proof of work {#proof-of-work}

Il proof of work si ispira ad [ALTCHA](https://altcha.org/). La pagina pubblica lo SHA-256 di un salt casuale e di un numero segreto; uno script nel browser prova un numero dopo l'altro finché non trova quello segreto, poi invia il modulo. Il server verifica la risposta con un solo hash. Lo script è incorporato nella pagina, anche nelle pagine HTTP; non ci sono file esterni, cookie né tracciamento.

- Ciò che dimostra è che il client esegue JavaScript; consumare CPU non è lo scopo. Un risolutore automatico (la stessa ricerca in codice nativo) spende pochi millisecondi per token. Poiché la risoluzione rimuove la sfida e azzera i conteggi, un client del genere viene frenato solo da un limite di frequenza sulle risposte; nemmeno l'escalation lo intercetta. Per fermare gli scraper, usa il CAPTCHA a immagine, Turnstile o reCAPTCHA.
- `MaxNumber` imposta la difficoltà, cioè il numero massimo di valori che il browser prova (da 1.000 a 10.000.000). Nel caso peggiore, con il valore predefinito di 250.000, servono circa 0,3 secondi in Chrome desktop, da 1 a 1,5 secondi su uno smartphone di fascia media e circa 3 su uno vecchio di fascia bassa; in media ne serve la metà. Raddoppiare `MaxNumber` raddoppia tutti i tempi.
- Con una Content-Security-Policy, la pagina deve passare il proprio nonce, altrimenti lo script viene bloccato. Il CAPTCHA a immagine non richiede script.

## Puzzle a scorrimento {#slider-puzzle}

Il puzzle a scorrimento riprende l'interazione di [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha). Da un'immagine viene ritagliato uno spazio vuoto a forma di tessera di puzzle. Il visitatore vi trascina il tassello con il mouse, con un dito o con una penna, oppure lo sposta con i tasti freccia e preme Invio o il pulsante.

### Cosa non ferma {#what-it-does-not-stop}

Il suo unico vantaggio rispetto al CAPTCHA a immagine è l'usabilità sugli schermi touch:

- **Tentativi alla cieca.** Uno script che non guarda mai l'immagine e invia una x qualsiasi entro la portata supera una frazione dei suoi tentativi pari a (2 × tolleranza + 1) / posizioni: circa il 5% con i valori predefiniti. Il costruttore rifiuta opzioni che superano il 6%.
- **Individuare lo spazio vuoto.** È ben visibile nell'immagine. Il template matching, il rilevamento dei bordi o un modello di visione artificiale lo trovano facilmente.
- **Trascinamenti simulati.** I controlli sul trascinamento richiedono una durata di almeno `MinDuration` ms e una traccia del puntatore che non sia una linea perfettamente dritta percorsa a velocità costante. Poiché li esegue il browser del visitatore, un bot può inviare qualunque dato li superi.

### Il limite di errori {#the-miss-limit}

Ciò che frena uno script è il **limite di errori**. Il client viene contato come lo contano i filtri: un indirizzo IPv4 o una rete IPv6 di `IPv6Prefix` bit. Dopo `MaxMisses` risposte sbagliate (3), attende fino a `MissWindow` secondi (600) e il suo modulo indica per quanti minuti. Contano solo le risposte con un token autentico, quindi nessuno può bloccare un altro indirizzo.

Il costo: **tutti quelli dietro un unico indirizzo sono un unico client.** I visitatori dietro il NAT di un operatore, in un ufficio o sul /64 di una scuola condividono lo stesso indirizzo; quando uno di loro sbaglia tre volte, deve attendere ogni visitatore sottoposto a sfida da quell'indirizzo. Puoi aumentare `MaxMisses`, accorciare `MissWindow` o impostare `MaxMisses` a 0 per disattivare il limite. Per un sito con molti visitatori dietro indirizzi condivisi, puoi anche scegliere un altro driver.

### Dimensioni, immagini e costi {#size-pictures-and-cost}

L'immagine misura `Width` per `Height` (320 per 160) e il tassello `PieceSize` (50). Ogni modulo disegna due immagini, incorporate come URI `data:` (una pagina di circa 30 KB). `Backgrounds` accetta immagini tue (percorsi di file JPEG, PNG o GIF), ritagliate per adattarsi. Un'immagine grande viene decodificata al primo utilizzo. Una copia ridimensionata al doppio delle dimensioni del puzzle viene conservata nel processo e, con `CacheDirectory`, anche su disco per gli altri processi.

### Stili e accessibilità {#styles-and-accessibility}

Lo slider implementa `captcha.HasStyles`: il middleware inserisce `Styles()` nell'`<head>` della pagina (`middleware.Page.Styles`); una tua pagina deve fare lo stesso. La maniglia è un elemento `role="slider"` con il proprio valore, e le istruzioni per la tastiera vengono lette quando riceve il focus. Un visitatore che non può vedere l'immagine non può risolvere il puzzle: offri un link di contatto nella tua pagina di sfida, oppure un altro driver.

## Vedi anche {#see-also}

- [Come funziona](how-it-works.md#bans): il ban temporaneo che un CAPTCHA rimuove.
- [Il middleware](middleware.md#the-pages): la pagina di sfida.
