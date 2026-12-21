# Limitazioni note {#known-limitations}

[Tutta la documentazione](README.md)

Cosa non fa Shieldon per Go, oppure cosa fa con un compromesso che dovresti conoscere prima di farvi affidamento.

- **I ban valgono per indirizzo, i conteggi per rete**. I ban temporanei e l'escalation valgono per singolo indirizzo IP, mentre i filtri contano i client IPv6 per `/64` (`IPv6Prefix` nella configurazione di ciascun filtro). Un client che cambia indirizzo all'interno del proprio `/64` fa scattare di nuovo i filtri immediatamente, perché il conteggio è condiviso, ma ogni nuovo indirizzo riceve un ban a sé. Applicare i ban all'intera rete bannerebbe anche chiunque la condivida, e un ban permanente su un `/64` è uno strumento troppo grossolano per essere il comportamento predefinito.
- **Il firewall è fail-closed**. Se uno store non è disponibile, le richieste che passano dal middleware ricevono un 503 invece di proseguire senza controlli, a meno che tu non imposti `FailOpen` (consulta [Il middleware](middleware.md#when-the-firewall-cannot-decide)).
- **Le ricerche DNS trattengono la richiesta**. Le regole dei crawler attendibili e del DNS inverso attendono il resolver quando incontrano un nuovo indirizzo. La regola dei crawler attendibili limita le proprie ricerche per client e complessivamente; la regola del DNS inverso no. Avvolgi il resolver in un `dns.CachedResolver`, mantieni breve il suo timeout (per esempio `options timeout:1 attempts:1` in `/etc/resolv.conf`, oppure un resolver locale con cache) e assegna una scadenza alle richieste: un context concluso interrompe la ricerca.
- **Una cache conta in modo approssimativo**. `cachestore.NewCounterStore` non dispone di un incremento atomico, quindi due server che contano contemporaneamente possono perdere un conteggio di tanto in tanto; lo store dei contatori SQL è invece esatto.
- **L'upsert MySQL usa `VALUES(column)`**, deprecato da MySQL 8.0.20 ma ancora supportato, così MariaDB e MySQL 5.7 continuano a funzionare.
- I **componenti** non possono leggere la query string né il corpo della richiesta (un `Visitor` non contiene né l'una né l'altro); in questi casi scrivi una [tua fase personalizzata](extending.md#your-own-stage).
- **Nessun pannello di amministrazione, API REST o server MCP**. Fanno parte dell'integrazione Laravel del progetto PHP. Le azioni e le impostazioni che richiamano sono state portate ([Configurazione](configuration.md#actions)), quindi puoi costruirci sopra le pagine che ti servono, oppure eseguire il pannello PHP sulle stesse tabelle.
- **Nessun log per fail2ban**. Il progetto PHP può scrivere i ban permanenti in un log letto da fail2ban; questo port no. Usa i [firewall edge](edge-firewalls.md), oppure scrivi tu un log del genere da un listener di `events.IPBanned` e `events.BanEscalated`.
- **Shieldon non modifica mai il firewall del server**. nftables e iptables vengono lasciati intatti per scelta: un'applicazione non dovrebbe essere eseguita come root.

## Vedi anche {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): ogni differenza intenzionale rispetto a PHP.
