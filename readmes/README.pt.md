<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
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
- **[Alertas](https://terrylinooo.github.io/shieldon.go/pt/guide/alerts.html)**: Slack, Discord e Telegram, com limitação de envio, enviados após a resposta.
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

Atrás de uma CDN ou load balancer, passe `Options.Visitors` criado com `httpx.NewVisitorFactory` (seus proxies) ou `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), ou, com `setup`, o `Shieldon.Visitors` que `trusted_proxies` constrói; caso contrário, todo visitante parecerá ter o endereço do proxy, e o próprio proxy acabará banido. Consulte [Instalação](https://terrylinooo.github.io/shieldon.go/pt/guide/installation.html#behind-a-cdn-or-a-load-balancer). Agende a limpeza de banimentos e contadores expirados em uma tarefa; consulte [Armazenamento](https://terrylinooo.github.io/shieldon.go/pt/guide/storage.html#scheduled-clean-up).

## Escolhendo o armazenamento

O Início rápido cria cada armazenamento com seu construtor e o conecta à mão, e esse continua sendo o caminho para qualquer caso fora do comum. Já o pacote `setup` constrói os mesmos objetos a partir de uma única configuração, como faz o `config/shieldon.php` do pacote PHP (`database.connection`, `counters.cache_store`): onde ficam as tabelas, onde ficam os contadores e onde o painel administrativo guarda suas sessões.

| Chave | Valores | O que guarda |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | as regras, os logs, as configurações e o estado de borda do firewall, e as contas e a política de autenticação em dois fatores do painel |
| `database.path` | um diretório | os arquivos do driver `file` |
| `database.connection` | o `*sql.DB` da aplicação (somente em código) | obrigatório para `sqlite`, `mysql` e `pgsql`: o módulo não inclui nenhum driver SQL, então a aplicação abre o banco de dados com o driver que ela mesma importa |
| `database.prefix` | `shieldon_` por padrão | o prefixo das tabelas SQL |
| `counters.driver` | `database` (padrão), `cache`, `memory` | os contadores dos filtros, do CAPTCHA e dos logins do painel; `cache` recebe `counters.cache`, um `contracts.Cache` (somente em código) |
| `panel.sessions.driver` | `database` (padrão), `cache`, `memory` | as sessões do painel; `cache` recebe `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | as opções do painel |

`memory` mantém tudo no processo: apenas para testes e demonstrações, pois uma reinicialização esquece todos os banimentos, logs e contas (com ele, os contadores e as sessões também passam a usar `memory` por padrão). `file` não precisa de driver: as contas e a política de autenticação em dois fatores do painel são arquivos JSON no diretório, e os contadores e as sessões, um cache em arquivos dentro dele; as regras, os logs, as configurações e o estado de borda do firewall não têm armazenamento em arquivo e ficam em memória, portanto use um banco de dados SQL para eles quando os banimentos precisarem sobreviver a uma reinicialização.

Qual driver combina com qual implantação:

| Implantação | `database.driver` | Contadores e sessões |
| --- | --- | --- |
| testes, demonstrações | `memory` | `memory` (o padrão com ele) |
| um servidor | `file` (banimentos e logs em memória) ou `sqlite` | `database` (o padrão) |
| vários servidores atrás de um load balancer | `mysql` ou `pgsql`, acessível por todos os servidores | `database`, ou `cache` sobre um Redis compartilhado por todos os servidores |

`file` e `sqlite` pertencem a um único host: com vários servidores, cada um manteria seus próprios banimentos, logs, configurações, contadores e sessões (e, com `file`, suas próprias contas). [Execução em vários servidores](https://terrylinooo.github.io/shieldon.go/pt/guide/several-servers.html) explica o que mais precisa ser compartilhado.

A configuração vem de JSON (`setup.LoadConfig`, chaves em snake_case), do código (`setup.Config`, a única forma de fornecer uma conexão ou um cache) ou do ambiente: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` e `SHIELDON_PANEL_SESSION_MINUTES`. Uma chave definida na configuração prevalece sobre a sua variável, e a variável sobre o padrão (`cfg.WithEnv(os.Getenv)`): o código diz o que diz, e a implantação diz o resto. `setup.Build` a valida, apontando a chave com problema (`database.connection is required for driver mysql: ...`), e retorna os armazenamentos, o Firewall e o painel construídos sobre eles; nada é global. `Migrate` cria todas as tabelas de que eles precisam, incluindo as do painel, e pode rodar a cada implantação. `database.prefix` nomeia apenas as tabelas SQL, por isso é recusado com `memory` e `file`; um `SHIELDON_DB_PREFIX` vazio conta como não definido, então a ausência total de prefixo é indicada em JSON (`"prefix": ""`) ou em código. `panel.session_minutes` igual a 0 (ou não definido) é o padrão, 30.

Um arquivo SQLite, aberto com o driver da aplicação:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### Os estágios que o firewall executa

`Shieldon.Firewall()` executa os estágios de `Config.Firewall.Stages` (somente em código), assim como o pacote PHP executa `shieldon.stages`: na ordem dada e ativados, com todos os outros estágios embutidos oferecidos desativados e os componentes criados no painel também desativados, e com a ordem e os interruptores que a página Componentes de regras do painel armazena aplicados por cima. Nada é construído antecipadamente:

- `pipeline.Builtin(pipeline.IDIP)` e os demais ids embutidos são construídos pelo Shieldon a partir das configurações em vigor (`rules.ip.deny`, `filters.frequency.per_minute`, ...) e dos armazenamentos configurados, de modo que um estágio embutido ativado no painel funciona sem nenhum código da aplicação. Estágios `nil` equivalem a `pipeline.DefaultStages()`, os do pacote PHP: a regra de IP, as regras armazenadas, os crawlers confiáveis, o honeypot, as sondas de scanner, as regras de user agent e de cabeçalhos e o filtro de frequência.
- `pipeline.Instance(stage)` é um estágio que a aplicação construiu; `pipeline.Lazy((*GeoRule)(nil), factory)` é um que `factory` constrói apenas enquanto ele está ativado, descrito nesse meio-tempo pelo seu tipo. `Overrides` (por id) constrói um estágio embutido do jeito da aplicação.
- `Traps` (o arquivo de armadilhas do honeypot), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (as consultas DNS por minuto dos crawlers confiáveis e por quanto tempo um resultado é lembrado), `HeaderDeny` e `Resolver` são o que os estágios embutidos precisam além das configurações.

O firewall lê o layout e as configurações armazenadas a cada requisição (uma leitura da tabela de configurações; as configurações não ficam em cache) e reconstrói os estágios ativados somente quando uma configuração ou um componente ativado mudou: um interruptor alterado no painel vale a partir da próxima requisição, em todos os processos que compartilham o banco de dados, sem reinicialização, e um estágio desativado nunca é construído. Cada requisição custa essa leitura, uma leitura dos componentes ativados (quando houver algum) e um SHA-256 das configurações como carimbo de versão; uma requisição que encontra os estágios em vigor não adquire nenhum lock, e as requisições que se deparam com uma nova versão aguardam a sua única construção (uma factory lenta da aplicação as segura enquanto roda). O dry run da página Componentes de regras constrói os estágios que testa da mesma forma que o firewall, então chama uma factory de `pipeline.Lazy` a cada tentativa: uma factory não deve ter efeitos no mundo externo.

O painel e o firewall compartilham seus armazenamentos: os `Rules`, `Logs`, `Settings` e `EdgeState` de `Config.Panel.Firewall`, quando informados, substituem os configurados em todos os lugares (os campos de `Shieldon`, o catálogo, o firewall), e `setup.Build` recusa um `Panel.Firewall.Catalog` ou um `Panel.Firewall.Pipeline` (passe os estágios da própria aplicação em `Config.Firewall.Stages`, com `pipeline.Instance` para um já construído). Da mesma forma, `panel.New` lê as configurações pelo loader do seu `Firewall.Catalog` e recusa um `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` ou `Firewall.Schema` diferente do catálogo. (Nesta prévia, a página Componentes de regras mostra, verifica e testa o layout; o salvamento chega com as alterações pelo painel e, até lá, `actions.ArrangePipeline` armazena um layout como a página fará.) Por enquanto, os componentes criados no painel ficam em memória (`Config.Firewall.Components`, qualquer `components.Repository`): o armazenamento compartilhado por todos os servidores chega com o editor de componentes do painel.

Um pipeline construído à mão (`inspection.NewInspectionPipeline`, o Início rápido) continua funcionando como foi construído (com `shieldon.NewFirewall`, não com `Shieldon.Firewall`): a ordem e os interruptores do painel não o alcançam, e a página Sistema avisa isso quando ele é passado para `panel.New` (`panel.Firewall.Pipeline`, sem as `PanelOptions` do `setup`, que o recusam). O pipeline de um catálogo (`Shieldon.Pipeline()`) não é esse caso: passe ao painel o seu catálogo (`panel.Firewall.Catalog`), que é o que `Shieldon.PanelOptions` faz.

MySQL com a conexão da aplicação, e o restante em um arquivo JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Os contadores e as sessões do painel em um Redis compartilhado por todos os servidores (qualquer `contracts.Cache`: Get, Set com TTL, Delete), e as tabelas no PostgreSQL:

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

Sem nenhum driver SQL, o driver `file` apenas pelo ambiente: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

A linha de comando lê a mesma configuração (`--config <file.json>` e as variáveis): `shieldon migrate` cria as tabelas, e `shieldon admin` gerencia as contas do painel onde a configuração as guarda. Ela não linka nenhum driver SQL, por isso abre apenas os drivers `memory` e `file`; para um banco de dados SQL, rode `setup.Command` a partir de um pequeno programa da aplicação, que linka o seu driver e fornece a conexão:

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

Com `Config`, o comando não lê nenhuma variável de ambiente por conta própria: passe a ele aquilo a partir do qual o servidor é construído. Em um terminal (`os.Stdin`), a senha é pedida duas vezes sem eco, como no `shieldon admin`; vinda de um pipe, ela é a primeira linha.

## Painel administrativo (prévia)

O pacote `panel` serve o painel administrativo do pacote PHP: o mesmo frontend React (construído e compilado dentro do pacote, então você nunca precisa do Node) e, estágio a estágio, a mesma API, conforme descrita em [contracts/panel](../contracts/panel/README.md). Esta prévia serve as páginas, o login (uma senha e, em seguida, um código TOTP ou um código de recuperação quando a autenticação em dois fatores está ativada, com a limitação de tentativas de login do contrato), o modo sudo, a página Conta (a senha, a configuração da autenticação em dois fatores e os códigos de recuperação) e, para leitura, as páginas Dashboard, Regras, Logs, Log de auditoria, Usuários, Configurações, Sistema, Firewalls de borda (com a blocklist de cada provedor, o teste de conexão e as faixas de endereços das redes de borda) e Componentes de regras (o pipeline, a verificação de ordem, um dry run de uma requisição de exemplo, as sondas de scanner e o seu testador). Alterar regras, configurações, componentes e contas pelo painel, assim como as demais páginas, virá nas próximas etapas. As páginas falam desta versão para Go, não do pacote PHP: a sua configuração e o seu código, as suas variáveis `SHIELDON_*` e `shieldon migrate`, nos 15 idiomas ([PANEL.md](../PANEL.md), "The frontend's own words"); o servidor MCP e a API REST ainda não fazem parte desta versão, e as páginas avisam isso.

A página de login, enquanto o primeiro Owner não existe, ainda mostra o comando do pacote PHP (`php artisan shieldon:admin create`), que o próprio frontend escreve; o desta versão é `shieldon admin create`, mostrado abaixo.

O painel tem contas próprias, guardadas em um arquivo (`panel.FileAccountStore`), no banco de dados SQL da aplicação (`panel.SQLAccountStore`, a tabela `shieldon_panel_users`) ou em qualquer `panel.AccountStore`. Crie o primeiro Owner pela linha de comando, nunca pela web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` define uma nova senha, `reset-2fa` desativa a autenticação em dois fatores e `list` mostra as contas; as contas ficam onde a configuração as guarda ("Escolhendo o armazenamento") ou no arquivo de `--accounts`, cujo padrão é `$SHIELDON_PANEL_ACCOUNTS`.) O método `Panel` do que `setup.Build` retorna constrói o painel sobre os armazenamentos configurados; à mão:

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

As páginas leem o firewall a partir de `panel.Options.Firewall`: passe a ele os mesmos `Rules`, `Logs`, `Settings` e `EdgeState` que o middleware usa, e o `Catalog` dos estágios que o firewall executa, para que o painel mostre o que o firewall faz e a sua ordem e os seus interruptores estejam em vigor. As `PanelOptions` de `setup.Build` preenchem, a partir da configuração, os quatro armazenamentos, o `Catalog` (`Shieldon.Catalog`, o que `Shieldon.Firewall` executa) e o `Environment` (cada campo que a aplicação deixa vazio; os `Environment.Checks` da própria aplicação rodam depois dos da configuração). `TrustedEdge` e as faixas de endereços da borda vêm da fábrica de visitantes (`trusted_proxies`, `Shieldon.Visitors`), e `TrustedBots` vem do estágio de crawlers confiáveis que o catálogo executa. O restante cabe à aplicação definir, já que só ela os conhece: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

A página Sistema descreve a instalação nos termos do Go: a versão do Go e a plataforma, as variáveis de ambiente `SHIELDON_*`, onde cada tipo de dado é guardado e verificações de saúde (o banco de dados responde, cada armazenamento pode ser lido, as credenciais armazenadas abrem, a ordem do pipeline, os firewalls de borda, um Owner consegue fazer login). O log de auditoria registra cada login e cada alteração de conta, em memória (as 10000 entradas mais recentes) ou na tabela `shieldon_panel_audit` (`panel.SQLAuditStore`, para um painel acessível pela internet); `Prune(ctx, before)` apaga as entradas mais antigas.

Atrás de um proxy ou load balancer, passe ao painel a fábrica de visitantes do middleware (`Options.Visitors`), para que a limitação de login e o último login enxerguem o endereço do cliente. Com vários servidores, guarde as contas e as sessões onde todos os servidores as vejam, no banco de dados da aplicação, e compartilhe os contadores (`Options.Counters`):

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` abre os drivers `file` e `memory` e arquivos de contas; para contas em SQL, rode `setup.Command` (acima) ou `panel.AdminCommand` sobre `SQLAccountStore` a partir de um programa que linke o seu driver. O [PANEL.md](../PANEL.md) explica como o frontend é copiado do repositório PHP, construído e verificado, o que difere do PHP e como os casos e as capturas de tela do contrato são reproduzidos.

## Documentação

O [índice da documentação](https://terrylinooo.github.io/shieldon.go/pt/guide/) descreve cada guia. A referência da API está no [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Primeiros passos**: [Instalação](https://terrylinooo.github.io/shieldon.go/pt/guide/installation.html), [Como funciona](https://terrylinooo.github.io/shieldon.go/pt/guide/how-it-works.html), [Configuração](https://terrylinooo.github.io/shieldon.go/pt/guide/configuration.html), [O middleware](https://terrylinooo.github.io/shieldon.go/pt/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/pt/guide/frameworks.html).
- **Proteção**: [Componentes de regras](https://terrylinooo.github.io/shieldon.go/pt/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/pt/guide/honeypot.html), [Sondas de scanner](https://terrylinooo.github.io/shieldon.go/pt/guide/scanner-probes.html), [Banir requisições feitas para outros sites](https://terrylinooo.github.io/shieldon.go/pt/guide/cross-site-bans.html), [O cookie JavaScript](https://terrylinooo.github.io/shieldon.go/pt/guide/javascript-cookie.html), [Drivers de CAPTCHA](https://terrylinooo.github.io/shieldon.go/pt/guide/captcha.html).
- **Operação**: [Alertas](https://terrylinooo.github.io/shieldon.go/pt/guide/alerts.html), [Firewalls de borda](https://terrylinooo.github.io/shieldon.go/pt/guide/edge-firewalls.html), [Armazenamento](https://terrylinooo.github.io/shieldon.go/pt/guide/storage.html), [Execução em vários servidores](https://terrylinooo.github.io/shieldon.go/pt/guide/several-servers.html), [Limitações conhecidas](https://terrylinooo.github.io/shieldon.go/pt/guide/known-limitations.html).
- **Além do middleware**: [Extensão](https://terrylinooo.github.io/shieldon.go/pt/guide/extending.html), [Sem o middleware](https://terrylinooo.github.io/shieldon.go/pt/guide/without-middleware.html).
- **A versão para Go**: [PORTING.md](../PORTING.md) associa cada arquivo PHP ao seu equivalente em Go e lista todas as diferenças intencionais em relação ao PHP; o [PANEL.md](../PANEL.md) faz o mesmo para o painel administrativo.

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
