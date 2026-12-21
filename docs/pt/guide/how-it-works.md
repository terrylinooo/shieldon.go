# Como funciona {#how-it-works}

[Toda a documentação](README.md)

Esta página explica o que o Shieldon faz com uma requisição: os termos que utiliza, as camadas, o pipeline de inspeção pelo qual toda requisição passa, os veredictos que pode alcançar, as regras e filtros que chegam a eles e os banimentos que vêm em seguida.

## Termos {#terms}

| Termo | Significado |
|---|---|
| Estágio | Uma etapa do pipeline de inspeção: uma regra ou um filtro (`inspection.Stage`). |
| Regra | Um estágio que decide com base na aparência da requisição (seu endereço, user agent, cabeçalhos, caminho). Pacote `inspection/checks`. |
| Filtro | Um estágio que decide com base em como o cliente se comporta ao longo do tempo (suas contagens). Pacote `inspection/filters`. |
| Veredicto | O que um estágio decide: `allow` (permitir), `deny` (negar), `challenge` (desafiar) ou `queue` (enfileirar) (`inspection.Verdict`). |
| Bloqueada | Uma requisição que recebeu qualquer veredicto diferente de `allow`. |
| Rastreador confiável | Um rastreador de mecanismo de busca (Google, Bing e outros) verificado por DNS. |
| Banimento temporário | Um banimento que começa quando um estágio (geralmente um filtro) desafia um visitante; ele termina após algum tempo ou quando o visitante resolve o CAPTCHA. |
| Banimento permanente | Um banimento que nunca expira sozinho e que um CAPTCHA não pode suspender: um banimento escalado, um banimento manual sem expiração ou um banimento solicitado por estágio sem expiração. Estes, assim como banimentos manuais com expiração, são enviados aos [firewalls de borda](edge-firewalls.md). |
| Banimento manual | Um banimento criado com `actions.BanIP`, com ou sem expiração. Um CAPTCHA não pode suspendê-lo. |
| Banimento solicitado por estágio | Um banimento que um estágio solicita ao negar, como o do honeypot: por um dia por padrão, ou sem expiração. |

## As camadas {#the-layers}

![Camadas do Shieldon: as requisições passam pela lista de bloqueio de borda (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), que descarta clientes banidos, e depois pelo middleware de firewall e pipeline de inspeção da sua aplicação Go, que retorna allow, deny 403, challenge CAPTCHA ou queue 503; banimentos que expiram permanecem na aplicação, enquanto banimentos permanentes (por escalada, desativada por padrão) e banimentos manuais são enviados à borda.](../../images/layers.svg)

O Shieldon é executado dentro da sua aplicação, à frente dos seus handlers. Um cliente suspeito recebe um CAPTCHA e um banimento temporário; aquele que insiste pode ser banido em definitivo, e banimentos permanentes podem ser enviados ao seu [firewall de borda](edge-firewalls.md), de modo que o cliente seja descartado antes de alcançar seus servidores.

## O pipeline de inspeção {#the-inspection-pipeline}

![Como uma requisição percorre o pipeline de inspeção: os estágios são executados em ordem, primeiro a regra de IP e as regras armazenadas, depois os rastreadores confiáveis, o honeypot, as sondas de scanner e as demais regras, e em seguida os filtros; o primeiro estágio que retornar um veredicto decide; allow deixa a requisição passar para a aplicação, deny responde 403, challenge exibe um CAPTCHA e inicia um banimento temporário, queue responde 503; uma requisição que nenhum estágio decide é permitida.](../../images/pipeline.svg)

Cada requisição torna-se um `inspection.Visitor` (endereço, user agent, cabeçalhos, sessão, método, caminho), construído por `httpx.VisitorFactory`. O `shieldon.Firewall` a executa pelo `inspection.InspectionPipeline`: os estágios que você construiu, na ordem em que os forneceu. O primeiro estágio que retornar um veredicto decide; um visitante que passa por todos os estágios é permitido (`Verdict.Undecided()` indica esse caso).

A ordem adotada pelo projeto PHP, que é um bom ponto de partida:

| Estágio | Construtor | A partir do que decide |
|---|---|---|
| Regra de IP | `checks.NewIPRule` | Listas de permissão e negação de IP (endereços e faixas CIDR). |
| Lista de regras | `checks.NewRuleListRule` | As permissões e banimentos guardados no armazenamento de regras. |
| Rastreadores confiáveis | `checks.NewTrustedBotRule` | Mecanismos de busca, verificados por DNS reverso e direto. |
| Honeypot | `checks.NewHoneypotRule` | Uma requisição para uma [URL chamariz](honeypot.md). |
| Sondas de scanner | `checks.NewProbeRule` | Um caminho que [scanners de vulnerabilidade](scanner-probes.md) tentam acessar. |
| User agent | `checks.NewUserAgentRule` | Fragmentos de user agents a negar. |
| Cabeçalhos | `checks.NewHeaderRule` | Valores de cabeçalho a negar e cabeçalhos que uma requisição deve possuir. |
| DNS reverso | `checks.NewRDNSRule` | O nome de DNS reverso do cliente. Desativado nos padrões do PHP. |
| Frequência | `filters.NewFrequencyFilter` | Requisições por segundo, minuto, hora e dia. |
| Cookie | `filters.NewCookieFilter` | Se o cliente executou um script que define um cookie. |
| Referer | `filters.NewRefererFilter` | Requisições sem `Referer`. |
| Sessões por cliente | `filters.NewMultiSessionFilter` | Sessões distintas por cliente. |
| Visitantes on-line | `filters.NewSessionLimitFilter` | Visitantes on-line simultaneamente. |

Mantenha as regras antes dos filtros: um IP permitido ou um rastreador confiável pula todos os estágios posteriores à sua regra. Um estágio que você não constrói não custa nada. `pipeline.Judge` verifica uma disposição de estágios e alerta sobre os mesmos erros que o painel do PHP aponta (por exemplo, um estágio que bane posicionado acima de um que permite); consulte [Componentes de regras](rule-components.md).

## Veredictos {#verdicts}

| Veredicto | Construtor | O que o visitante recebe do [middleware](middleware.md) |
|---|---|---|
| allow | `inspection.Allow` | Seu handler. |
| deny | `inspection.Deny` | Uma página 403. |
| challenge | `inspection.Challenge` | Uma página 403 com um [CAPTCHA](captcha.md). Resolvê-lo suspende o banimento temporário do visitante, reinicia suas contagens e o envia de volta à página solicitada. |
| queue | `inspection.Queue` | Uma página 503 informando que o site está ocupado (o limite de visitantes on-line). |

`Verdict.VisibleContext()` é o que um visitante pode ver (`retry_after`, uma `position` na fila); `Context()` e `Detail()` podem descrever suas regras e servem apenas para os seus logs. Teste um veredicto com `IsAllowed()`, e não comparando-o com um valor próprio: uma requisição que nenhum estágio decide é uma permissão cujo motivo está vazio.

## Regras {#rules}

- **Regra de IP**: endereços IPv4 e IPv6 e faixas CIDR. A lista de permissão vence; `denyAll` nega todos os que não estiverem permitidos.
- **Lista de regras**: as permissões e banimentos no armazenamento de regras (permissões e banimentos manuais, banimentos temporários, banimentos solicitados pelos estágios).
- **Rastreadores confiáveis**: Google, Bing, Yahoo, Yandex, Facebook e Twitter (`checks.DefaultTrustedBots()`), além de qualquer rastreador que você adicionar, verificados por DNS reverso e direto. Um rastreador confiável é permitido; impostores que usam seu user agent são negados. Cada resultado é lembrado por endereço, e novos endereços são verificados dentro de um orçamento de consultas por cliente e no total, de modo que uma enxurrada de rastreadores falsos não consiga prender todas as requisições em consultas DNS. Forneça a ela um `dns.CachedResolver` sobre um `dns.SystemResolver`.
- **Honeypot**: bane um cliente que requisita uma URL chamariz; consulte [Honeypot](honeypot.md).
- **Sondas de scanner**: nega os caminhos que scanners tentam acessar, como `/.env` ou `/wp-login.php`, e bane um cliente que insiste; consulte [Sondas de scanner](scanner-probes.md).
- **User agent**: fragmentos de user agents a negar (rastreadores de SEO e arquivadores, por exemplo) e, opcionalmente, um user agent vazio.
- **Cabeçalhos**: valores de cabeçalho a negar e cabeçalhos que todo navegador envia e que uma requisição deve possuir.
- **DNS reverso**: nega nomes de host sob os domínios que você listar e, opcionalmente, clientes sem nome de host ou cujo nome de host não resolva de volta. Ela consulta o DNS para todo endereço novo, sem orçamento de consultas; portanto, use-a apenas atrás de algo que limite isso, como uma CDN ou um limite de taxa no proxy.

## Filtros {#filters}

Filtros contabilizam o que cada cliente faz e desafiam um cliente que ultrapassa um limite:

- **Frequência**: requisições por segundo, minuto, hora e dia. Cada limite é um `*int` em `filters.FrequencyConfig`; nil o desativa, e `DefaultFrequencyConfig()` não define nenhum, então defina os que desejar. Os padrões do projeto PHP são 5, 60, 1.000 e 5.000.
- **Cookie**: um cookie definido por JavaScript. Imprima `CookieFilter.Script(nonce)` no `<head>` das suas páginas; um cliente que nunca o executa é desafiado. Consulte [O cookie JavaScript](javascript-cookie.md).
- **Referer**: requisições sem `Referer`.
- **Sessões por cliente**: sessões distintas por cliente (a opção `SessionID` do middleware).
- **Visitantes on-line**: visitantes on-line simultaneamente. Em vez de um desafio, um visitante acima do limite entra na fila (um 503). Visitantes são contados por sessão, de modo que um bot que descarta seu cookie de sessão ocupa um novo lugar a cada requisição: mantenha o filtro de frequência à frente.

Um cliente é um endereço IPv4 ou uma rede IPv6 (`/64` por padrão, `IPv6Prefix` na configuração de cada filtro). As contagens são mantidas no armazenamento de contadores, que todos os servidores devem compartilhar ([Armazenamento](storage.md)).

## Banimentos {#bans}

- **Banimentos temporários** (`rules.NewTemporaryBans`, passado com `shieldon.WithTemporaryBans`). Um visitante que um estágio desafia é banido pelos segundos que você definir (uma hora nos padrões do PHP) e vê o CAPTCHA em todas as requisições até resolvê-lo ou até o banimento terminar. Sem isso, o desafio dura apenas enquanto a janela que o disparou estiver ativa.
- **Escalada** (desativada por padrão, como no PHP). Passe `rules.DefaultEscalation()` (ou `rules.NewEscalation`) para `checks.NewRuleListRule`: um visitante banido que continua enviando requisições em rápida sucessão (10 requisições, cada uma no máximo 5 segundos após a anterior; uma pausa de 1.800 segundos reinicia a contagem) é banido em definitivo. Isso custa uma gravação por requisição de um visitante banido. Ative com cautela: pessoas também acabam acionando isso (alguém recarregando a página de desafio, uma single-page app que dispara várias requisições por visualização, muitos usuários atrás de um único endereço).
- **Banimentos manuais** são criados com `actions.BanIP`; um CAPTCHA não pode suspendê-los. `actions.UnbanIP` remove um banimento, e `actions.AllowIP` permite um endereço.
- **Banimentos solicitados por estágio.** O [honeypot](honeypot.md) e as [sondas de scanner](scanner-probes.md) banem o cliente por conta própria; um estágio seu também pode fazê-lo, retornando `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (ou `inspection.BanForGood()`). Eles são armazenados pelo `rules.RequestedBans` que você passa com `shieldon.WithRequestedBans`.

Os banimentos são lidos pelo estágio de lista de regras. Sem ele, banimentos temporários ainda são armazenados, mas nada age sobre eles. Banimentos permanentes podem ser enviados aos [firewalls de borda](edge-firewalls.md).

## Eventos {#events}

O firewall e as ações disparam eventos (pacote `events`): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` e `EdgeSynced`. Passe um `dispatch.EventDispatcher` com `shieldon.WithEvents` e escute-os com `dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Para manter um log das requisições bloqueadas, como faz o painel do PHP, grave-as com um `logs.Repository` (o de SQL é `sqlstore.NewLogRepository`) a partir de um listener como esse.

## Veja também {#see-also}

- [O middleware](middleware.md) e [Frameworks](frameworks.md).
- [Configuração](configuration.md): configurações em tempo de execução e ações.
