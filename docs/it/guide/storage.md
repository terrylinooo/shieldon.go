# Archiviazione {#storage}

[Tutta la documentazione](README.md)

Shieldon conserva quattro tipi di stato: regole (ban e autorizzazioni), contatori (i conteggi dei filtri, i token CAPTCHA già usati, la protezione dai flood degli avvisi), log e impostazioni. Ognuno ha un contratto e diversi store.

| Stato | Contratto | Store |
|---|---|---|
| Regole | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Contatori | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` su qualsiasi `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Log | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Impostazioni | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Stato della sincronizzazione edge | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

Il package `storage/sqlstore` funziona con MySQL (e MariaDB), PostgreSQL e SQLite tramite `database/sql`. Importa il driver che preferisci; questo modulo non ne importa nessuno:

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

Le tabelle sono quelle del progetto PHP, con gli stessi nomi e le stesse colonne, quindi un servizio PHP e uno Go possono condividerle. Con un'eccezione: le credenziali nella tabella delle impostazioni sono sigillate dal `SecretBox` di ciascuna parte (l'encrypter di Laravel in PHP, di solito `settings.AESGCMBox` in Go) e solo la parte che le ha sigillate può aprirle; l'altra ottiene `settings.ErrUnreadableSecret`. Se entrambe condividono una tabella delle impostazioni, fornisci loro una secret box che entrambe possano aprire, oppure tieni le credenziali nella configurazione statica ([Configurazione](configuration.md#run-time-settings)). `Schema.Statements()` restituisce l'SQL, da usare con un tuo strumento di migrazione.

## Cache {#caches}

`storage/cachestore` conserva i contatori in qualsiasi cache che implementi `contracts.Cache` (`Get`, `Set` con un TTL, `Delete`): basta un piccolo adapter per Redis o Memcached. Una cache non dispone di un incremento atomico, quindi due server che contano nello stesso momento possono occasionalmente perdere un conteggio; lo store dei contatori SQL è invece esatto. `storage/filecache` è una `contracts.Cache` in una directory locale, condivisa dai processi di una stessa macchina.

## In memoria {#in-memory}

Gli store `storage.NewInMemory*` vivono all'interno del processo: sono adatti ai test e a un singolo processo. Regole e log vanno persi quando il processo termina.

## Più server {#several-servers}

Dietro un load balancer, ogni server deve condividere lo store delle regole, lo store dei contatori e i segreti del CAPTCHA; altrimenti ogni server conta per conto proprio e un client che distribuisce le sue richieste tra di essi resta sotto i limiti. [Esecuzione su più server](several-servers.md) elenca dove risiede ciascuno stato e cosa si rompe quando non è condiviso.

## Pulizia pianificata {#scheduled-clean-up}

Le regole scadute, i log vecchi e i contatori scaduti vengono rimossi da un job pianificato, mai durante le richieste: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` per le regole e i log, e il metodo `Prune(ctx)` dello store dei contatori SQL per i contatori (lo store in memoria si ripulisce da solo; una cache fa scadere autonomamente le proprie voci). Consulta [Senza il middleware](without-middleware.md#scheduled-clean-up).

## Vedi anche {#see-also}

- [Esecuzione su più server](several-servers.md).
- [Configurazione](configuration.md#run-time-settings): lo store delle impostazioni.
- [Estensione](extending.md#other-stores-and-channels): store personalizzati.
