# Instalação {#installation}

[Toda a documentação](README.md)

Esta página instala o Shieldon em uma aplicação Go: os requisitos, o módulo, suas tabelas, o middleware em volta do seu roteador, o endereço do cliente atrás de uma CDN ou load balancer, a limpeza agendada, uma verificação rápida de que tudo funciona e o que fazer após uma atualização.

## Requisitos {#requirements}

- Go 1.24 ou mais recente.
- Nenhum módulo de terceiros: o Shieldon depende apenas da biblioteca padrão.
- Um banco de dados para as regras (banimentos e permissões), os contadores e os logs: MySQL (ou MariaDB), PostgreSQL ou SQLite, por meio de `database/sql` e de um driver que você mesmo importa, por exemplo `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` ou `github.com/jackc/pgx/v5/stdlib`. Um único processo pode, em vez disso, manter tudo em memória ([Armazenamento](storage.md#in-memory)).
- Em vários servidores, armazenamentos compartilhados por todos eles; consulte [Execução em vários servidores](several-servers.md).

## Instale o módulo {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

O caminho de importação é `github.com/terrylinooo/shieldon.go`; seu pacote raiz se chama `shieldon`. A referência da API está no [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Crie as tabelas {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` cria as tabelas com o prefixo de tabela que você passa para `sqlstore.NewDatabase`. Execute-o na instalação e novamente após cada atualização: ele adiciona o que estiver faltando e não mexe no resto. As tabelas são as do projeto PHP, com os mesmos nomes e colunas, de modo que um serviço PHP e um serviço Go podem compartilhá-las. `Schema.Statements()` retorna o SQL, para uma ferramenta de migração própria.

## Proteja suas rotas {#protect-your-routes}

Crie os armazenamentos, os estágios e o firewall uma única vez, na inicialização, e envolva todo o seu roteador com o middleware:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

- O pipeline executa os estágios na ordem em que você os fornece: primeiro as regras, depois os filtros. [Como funciona](how-it-works.md#the-inspection-pipeline) lista todos os estágios na ordem em que o projeto PHP os disponibiliza, e [Configuração](configuration.md), as opções de cada um.
- Aqui, `127.0.0.1` está na lista de permissão de IP, então as requisições enviadas da própria máquina nunca passam por inspeção adicional. Remova-o para testar os limites localmente.
- Envolva o roteador inteiro, não rotas isoladas: as [sondas de scanner](scanner-probes.md) e o [honeypot](honeypot.md) capturam requisições para caminhos que nenhuma rota atende. [Frameworks](frameworks.md) mostra Chi, Gorilla, Echo, Gin e Fiber.
- O firewall bloqueia em caso de falha (fail closed): quando um armazenamento está indisponível, o visitante recebe um 503 ([O middleware](middleware.md#when-the-firewall-cannot-decide)).

## Atrás de uma CDN ou load balancer {#behind-a-cdn-or-a-load-balancer}

Por padrão, o cliente é `r.RemoteAddr`. Atrás de um proxy, toda requisição vem do proxy, então todo banimento recai sobre ele e, portanto, sobre todo mundo. Antes de entrar em produção atrás de um, passe `Options.Visitors` criado com `httpx.NewVisitorFactory` (seus próprios proxies) ou `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[O middleware](middleware.md#behind-a-cdn-or-a-load-balancer) lista cada borda e o cabeçalho que ela lê.

## Agende a limpeza {#schedule-the-clean-up}

Banimentos expirados, logs antigos e contadores expirados nunca são removidos durante as requisições. Execute a limpeza em uma tarefa agendada, em um único servidor, por exemplo diariamente:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` é `sqlstore.NewLogRepository(db)`; consulte [Armazenamento](storage.md#scheduled-clean-up).

## Verifique a configuração {#check-the-setup}

Inicie o programa sem `127.0.0.1` na lista de permissão e com um segredo em `SHIELDON_CAPTCHA_SECRET`; em seguida, envie seis requisições em um intervalo de um segundo:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

As cinco primeiras respondem `200`; a sexta recebe `403` e a página do CAPTCHA, assim como todas as requisições da hora seguinte, até que o CAPTCHA seja resolvido em um navegador. O endereço aparece na tabela de regras como um banimento temporário.

## Após atualizar o Shieldon {#after-updating-shieldon}

Leia o [CHANGELOG.md](../../../CHANGELOG.md) da versão e execute `sqlstore.NewSchema(db).Create(ctx)` novamente (ele adiciona o que a nova versão precisar). Todos os servidores devem executar a mesma versão: eles compartilham as tabelas e os contadores.

## Veja também {#see-also}

- [Como funciona](how-it-works.md): os estágios, os veredictos e os banimentos.
- [O middleware](middleware.md): suas opções, sessões e páginas.
- [Configuração](configuration.md): as opções de cada estágio e as configurações em tempo de execução.
