# Sondas de scanner {#scanner-probes}

[Toda a documentação](README.md)

Scanners de vulnerabilidade tentam os mesmos caminhos em todo site: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, o nome de um web shell. `checks.ProbeRule` nega essas requisições e bane o cliente que insiste.

## Configuração {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![Como uma sonda de scanner chega ao firewall: o middleware envolve o roteador inteiro, de modo que toda requisição, roteada ou não, é inspecionada antes do roteamento; o estágio de sondas de scanner nega com um 403 um caminho que está no catálogo e bane na terceira sonda em 10 minutos, enquanto um caminho listado em ProbeConfig.Routes sempre chega ao seu handler.](../../images/probes.svg)

O estágio só vê as requisições que chegam até ele, e a maioria das sondas mira caminhos que nenhuma rota atende: envolva o roteador inteiro com o [middleware](middleware.md), e não rotas isoladas.

## O que ele faz {#what-it-does}

Uma requisição para um caminho de sonda, com qualquer método, é negada (motivo `scan_probe`). Quando o cliente faz `BanAfter` requisições desse tipo em `BanWindow` segundos (3 em 10 minutos, por padrão), ele é banido por `BanSeconds` (um dia; nil bane em definitivo, o que também envia o banimento aos [firewalls de borda](edge-firewalls.md)). A contagem existe só para poupar quem seguiu um único link desatualizado, enquanto um scanner tenta dezenas.

- A contagem é mantida no armazenamento de contadores passado a `RequestedBans`, portanto é compartilhada entre seus servidores quando o armazenamento também é. Sem um armazenamento de contadores, o banimento é gravado já na primeira sonda.
- Ela soma a janela atual e a anterior, de modo que um scanner que espaça suas sondas até o limite da janela continua sendo contado.
- Ela conta um cliente IPv6 pela rede dele, assim como faz o filtro de frequência.
- O banimento gera um [alerta](alerts.md) como `probe_ban`.

## O catálogo {#the-catalogue}

`probes.DefaultGroups()` contém os grupos, que são atualizados junto com o módulo:

| Grupo | Exemplos |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, em qualquer profundidade |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` em qualquer profundidade; `/pma/`, `/adminer/` a partir da raiz |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Caminhos do Drupal, Joomla, Magento, TYPO3 e de outros CMS |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` a partir da raiz |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` e seus arquivos compactados, `backup.zip`, `site.tar.gz`, cópias deixadas por editores; `/backup/`, `/backups/` a partir da raiz |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Caminhos de roteadores, gateways de VPN, Exchange, Tomcat, WebLogic e Solr |
| `php_files` | Qualquer URL `.php`, `.asp`, `.aspx` ou `.jsp`; desativado por padrão (`probes.DefaultOff()`) |

`probes.Groups(off)` retorna os grupos, exceto os que você indicar. Um site em Go não serve nenhum `.php`, então em geral pode ativar `php_files`: basta passar `probes.DefaultGroups()` inteiro.

## Como escrever um padrão {#writing-a-pattern}

| Padrão | Corresponde a |
|---|---|
| `/wp-login.php` | Esse caminho, a partir da raiz. |
| `/wp-admin/` | Uma `/` no final: o caminho e tudo o que está abaixo dele. |
| `/*.sql` | `*` representa quaisquer caracteres dentro de um único segmento. |
| `**/.env` | Um `**` como primeiro segmento corresponde em qualquer profundidade: tanto `/.env` quanto `/api/.env`. |

Maiúsculas e minúsculas são ignoradas. Um padrão precisa ter pelo menos 3 caracteres além de `*` e `/`, e no máximo 8 asteriscos, para que nenhum deles capture todos os caminhos. Os caminhos são comparados já decodificados e resolvidos, então `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` e `/.env.` equivalem todos a `/.env`. `probes.NewProbeCatalogue` retorna um `*probes.InvalidProbePatternError` para um padrão que recusa.

## Uma rota da sua aplicação sempre prevalece {#a-route-of-your-app-always-wins}

Um caminho que sua aplicação atende nunca é uma sonda, digam o que disserem os padrões. Passe as rotas em `ProbeConfig.Routes`, um `probes.AppRoutes` (um único método: a rota que responde a um caminho, se houver). `probes.NewStaticAppRoutes` recebe uma lista de caminhos, escritos como padrões. Uma rota que responde a qualquer coisa (o catch-all de uma single-page app) não deve ser listada: nesse caso, nenhum caminho de sonda seria "seu". Caminhos que são seus, mas aos quais nenhuma rota da aplicação responde (uma página servida por um servidor web à frente, um link antigo mantido no ar), devem ir para as exceções do catálogo.

## Acessos que não geram banimento {#hits-that-do-not-ban}

Assim como no [honeypot](honeypot.md#hits-that-do-not-ban): um endereço interno é negado, mas nunca banido; um banimento manual permanece como está; um cliente que usa o user agent de um rastreador confiável sem ser verificado é banido por no máximo 10 minutos; e uma requisição que um navegador faz para outro site (um `<img>` na página de alguém apontando para `/.env`) é negada, mas não gera banimento, a menos que `BanCrossSite` seja true ([Banir requisições feitas para outros sites](cross-site-bans.md)).

Mantenha o estágio abaixo da regra de IP, das regras armazenadas e dos rastreadores confiáveis; permita seus próprios scanners de segurança antes de apontá-los para o site.
