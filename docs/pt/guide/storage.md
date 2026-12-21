# Armazenamento {#storage}

[Toda a documentação](README.md)

O Shieldon mantém quatro tipos de estado: regras (banimentos e permissões), contadores (as contagens dos filtros, os tokens de CAPTCHA já utilizados, a limitação de envio dos alertas), logs e configurações. Cada um tem um contrato e vários armazenamentos.

| Estado | Contrato | Armazenamentos |
|---|---|---|
| Regras | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Contadores | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` sobre qualquer `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Logs | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Configurações | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Estado da sincronização com a borda | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

O pacote `storage/sqlstore` funciona com MySQL (e MariaDB), PostgreSQL e SQLite por meio de `database/sql`. Importe o driver de sua preferência; este módulo não importa nenhum:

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

As tabelas são as do projeto PHP, com os mesmos nomes e colunas, de modo que um serviço PHP e um serviço Go podem compartilhá-las. Uma exceção: as credenciais na tabela de configurações são seladas pelo `SecretBox` de cada lado (o encrypter do Laravel no PHP, geralmente `settings.AESGCMBox` no Go), e apenas o lado que selou uma credencial consegue abri-la; o outro recebe `settings.ErrUnreadableSecret`. Quando ambos compartilham uma tabela de configurações, forneça a eles uma secret box que os dois consigam abrir, ou mantenha as credenciais na configuração estática ([Configuração](configuration.md#run-time-settings)). `Schema.Statements()` retorna o SQL, para uma ferramenta de migração própria.

## Caches {#caches}

`storage/cachestore` mantém os contadores em qualquer cache que implemente `contracts.Cache` (`Get`, `Set` com um TTL, `Delete`): um pequeno adaptador sobre Redis ou Memcached é suficiente. Um cache não tem incremento atômico, então dois servidores contando ao mesmo tempo podem perder uma contagem de vez em quando; o armazenamento de contadores SQL é exato. `storage/filecache` é um `contracts.Cache` em um diretório local, compartilhado pelos processos de uma mesma máquina.

## Em memória {#in-memory}

Os armazenamentos `storage.NewInMemory*` vivem no processo: bons para testes e para um único processo. Regras e logs se perdem quando ele termina.

## Vários servidores {#several-servers}

Atrás de um load balancer, todos os servidores devem compartilhar o armazenamento de regras, o armazenamento de contadores e os segredos do CAPTCHA; caso contrário, cada servidor conta por conta própria, e um cliente que distribui suas requisições entre eles escapa dos limites. [Execução em vários servidores](several-servers.md) lista onde fica cada estado e o que deixa de funcionar quando ele não é compartilhado.

## Limpeza agendada {#scheduled-clean-up}

Regras expiradas, logs antigos e contadores expirados são removidos por uma tarefa agendada, nunca durante as requisições: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` para as regras e os logs, e o `Prune(ctx)` do armazenamento de contadores SQL para os contadores (o armazenamento em memória faz a própria limpeza; um cache expira suas entradas). Consulte [Sem o middleware](without-middleware.md#scheduled-clean-up).

## Veja também {#see-also}

- [Execução em vários servidores](several-servers.md).
- [Configuração](configuration.md#run-time-settings): o armazenamento de configurações.
- [Extensão](extending.md#other-stores-and-channels): armazenamentos próprios.
