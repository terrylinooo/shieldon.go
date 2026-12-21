<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <strong>Português</strong> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Um firewall de aplicação web (WAF) para Go: middleware `net/http` sem dependências além da biblioteca padrão.

O Shieldon examina cada requisição antes do seu handler. Ele nega endereços e rastreadores indesejados, verifica mecanismos de busca por DNS, contabiliza com que rapidez e de que forma incomum cada cliente navega e exibe um CAPTCHA aos que parecem scripts. Um visitante que o resolve continua navegando; um script que insiste em martelar o site pode ser banido em definitivo, e os banimentos permanentes podem ser enviados ao seu firewall de borda.

Este módulo é a versão para Go do [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, a parte do projeto PHP independente de framework. Ele traz as mesmas regras de detecção, padrões e limites, e as mesmas tabelas de banco de dados, de modo que um serviço PHP e um serviço Go podem compartilhá-las. O middleware funciona diretamente com `net/http`, Chi e Gorilla, e com Gin, Echo e Fiber por meio de seus adaptadores.

## Como ele defende

![Camadas do Shieldon: as requisições passam pela lista de bloqueio de borda (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), que descarta clientes banidos, e depois pelo middleware de firewall e pelo pipeline de inspeção da sua aplicação Go, que retornam allow, deny 403, challenge CAPTCHA ou queue 503; banimentos que expiram permanecem na aplicação, enquanto banimentos permanentes (por escalada, desativada por padrão) e banimentos manuais são enviados à borda.](../docs/images/layers.svg)

Cada requisição percorre um pipeline de estágios dentro da sua aplicação. As regras decidem com base na aparência da requisição; os filtros, com base no comportamento do cliente. Um cliente suspeito recebe um CAPTCHA e um banimento temporário; aquele que insiste pode ser banido em definitivo, e os banimentos permanentes são enviados ao seu firewall de borda, de modo que o cliente é descartado antes de chegar aos seus servidores. Consulte [Como funciona](https://terrylinooo.github.io/shieldon.go/pt/guide/how-it-works.html).

## Recursos

- **[Regras](https://terrylinooo.github.io/shieldon.go/pt/guide/how-it-works.html#rules)**: listas de permissão e de negação de IP, banimentos armazenados, user agents, cabeçalhos e DNS reverso.
- **[Rastreadores confiáveis](https://terrylinooo.github.io/shieldon.go/pt/guide/how-it-works.html#rules)**: Google, Bing e outros, verificados por DNS; impostores são negados.
- **[Filtros de comportamento](https://terrylinooo.github.io/shieldon.go/pt/guide/how-it-works.html#filters)**: taxa de requisições, um cookie JavaScript, o referer, sessões por cliente e visitantes on-line.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/pt/guide/captcha.html)**: imagem, prova de trabalho ou quebra-cabeça deslizante sem depender de terceiros, ou então reCAPTCHA e Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/pt/guide/honeypot.html)**: URLs chamariz escondidas no seu JavaScript banem os scanners que as requisitam.
- **[Sondas de scanner](https://terrylinooo.github.io/shieldon.go/pt/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` e os demais caminhos que scanners tentam acessar são negados, e um scanner que insiste é banido.
- **[Componentes de regras](https://terrylinooo.github.io/shieldon.go/pt/guide/rule-components.html)**: reordene e ative ou desative os estágios em tempo de execução, com verificação de ordem, e crie regras sem escrever código.
- **[Firewalls de borda](https://terrylinooo.github.io/shieldon.go/pt/guide/edge-firewalls.html)**: banimentos permanentes enviados ao Cloudflare, AWS WAF, Google Cloud Armor ou Azure WAF, sem nenhum SDK de nuvem.
- **[Alertas](https://terrylinooo.github.io/shieldon.go/pt/guide/alerts.html)**: Slack, Discord e Telegram, com proteção contra inundação de mensagens, enviados após a resposta.
- **[Configurações e ações em tempo de execução](https://terrylinooo.github.io/shieldon.go/pt/guide/configuration.html)**: bana, permita e desbana endereços, altere limites e reordene os estágios com o site em funcionamento.
- **[Armazenamento](https://terrylinooo.github.io/shieldon.go/pt/guide/storage.html)**: MySQL, PostgreSQL ou SQLite via `database/sql`, qualquer cache para os contadores, ou memória para um único processo; [vários servidores](https://terrylinooo.github.io/shieldon.go/pt/guide/several-servers.html) podem compartilhá-los.
- **[Frameworks](https://terrylinooo.github.io/shieldon.go/pt/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin e Fiber.

## Requisitos

- Go 1.24 ou mais recente.
- Nenhum módulo de terceiros. Os armazenamentos SQL precisam de um driver `database/sql` que você mesmo importa (por exemplo, `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` ou `github.com/jackc/pgx/v5/stdlib`).

A página [Instalação](https://terrylinooo.github.io/shieldon.go/pt/guide/installation.html#requirements) traz os detalhes.

## Início rápido

Instale o módulo:

```sh
go get github.com/terrylinooo/shieldon.go
```

Crie os estágios e o firewall uma única vez, na inicialização, e envolva todo o seu roteador com o middleware:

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

Atrás de uma CDN ou load balancer, passe `Options.Visitors` criado com `httpx.NewVisitorFactory` (seus proxies) ou `httpx.ForEdge` (Cloudflare, AWS, Google, Azure); caso contrário, todo visitante parecerá ter o endereço do proxy, e o próprio proxy acabará banido. Consulte [Instalação](https://terrylinooo.github.io/shieldon.go/pt/guide/installation.html#behind-a-cdn-or-a-load-balancer). Agende a limpeza de banimentos e contadores expirados em uma tarefa; consulte [Armazenamento](https://terrylinooo.github.io/shieldon.go/pt/guide/storage.html#scheduled-clean-up).

## Documentação

O [índice da documentação](https://terrylinooo.github.io/shieldon.go/pt/guide/) descreve cada guia. A referência da API está no [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Primeiros passos**: [Instalação](https://terrylinooo.github.io/shieldon.go/pt/guide/installation.html), [Como funciona](https://terrylinooo.github.io/shieldon.go/pt/guide/how-it-works.html), [Configuração](https://terrylinooo.github.io/shieldon.go/pt/guide/configuration.html), [O middleware](https://terrylinooo.github.io/shieldon.go/pt/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/pt/guide/frameworks.html).
- **Proteção**: [Componentes de regras](https://terrylinooo.github.io/shieldon.go/pt/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/pt/guide/honeypot.html), [Sondas de scanner](https://terrylinooo.github.io/shieldon.go/pt/guide/scanner-probes.html), [Banir requisições feitas para outros sites](https://terrylinooo.github.io/shieldon.go/pt/guide/cross-site-bans.html), [O cookie JavaScript](https://terrylinooo.github.io/shieldon.go/pt/guide/javascript-cookie.html), [Drivers de CAPTCHA](https://terrylinooo.github.io/shieldon.go/pt/guide/captcha.html).
- **Operação**: [Alertas](https://terrylinooo.github.io/shieldon.go/pt/guide/alerts.html), [Firewalls de borda](https://terrylinooo.github.io/shieldon.go/pt/guide/edge-firewalls.html), [Armazenamento](https://terrylinooo.github.io/shieldon.go/pt/guide/storage.html), [Execução em vários servidores](https://terrylinooo.github.io/shieldon.go/pt/guide/several-servers.html), [Limitações conhecidas](https://terrylinooo.github.io/shieldon.go/pt/guide/known-limitations.html).
- **Além do middleware**: [Extensão](https://terrylinooo.github.io/shieldon.go/pt/guide/extending.html), [Sem o middleware](https://terrylinooo.github.io/shieldon.go/pt/guide/without-middleware.html).
- **A versão para Go**: [PORTING.md](../PORTING.md) associa cada arquivo PHP ao seu equivalente em Go e lista todas as diferenças intencionais em relação ao PHP.

## Também disponível para

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), o original, com integração ao Laravel e um painel administrativo ([documentação](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Desenvolvimento

```sh
scripts/check.sh
```

executa todas as verificações: gofmt, go vet, staticcheck, o teste de arquitetura, a suíte de testes com `-race` e uma checagem de 100,0% de cobertura de instruções. Ele precisa passar antes que qualquer alteração seja incorporada. A versão do toolchain está fixada em `mise.toml`. O [CHANGELOG.md](../CHANGELOG.md) lista as alterações de cada versão.

## Autor

Criado por **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Português)](https://terryl.in/pt/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Licença

MIT
