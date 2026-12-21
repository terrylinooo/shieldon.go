# O middleware {#the-middleware}

[Toda a documentação](README.md)

O pacote `github.com/terrylinooo/shieldon.go/middleware` executa o firewall à frente de qualquer handler `net/http`. `middleware.New` retorna um `func(http.Handler) http.Handler`, o formato aceito por todo roteador Go; consulte [Frameworks](frameworks.md). Esta página explica o que ele faz com cada veredicto, suas opções, o endereço do cliente atrás de um proxy, as sessões, as páginas e sua aparência, e o que acontece quando um armazenamento fica indisponível.

- [O que ele faz](#what-it-does)
- [Opções](#options)
- [Atrás de uma CDN ou load balancer](#behind-a-cdn-or-a-load-balancer)
- [Sessões](#sessions)
- [As páginas](#the-pages)
- [Quando o firewall não consegue decidir](#when-the-firewall-cannot-decide)
- [Alertas após a resposta](#alerts-after-the-response)

## O que ele faz {#what-it-does}

Crie o firewall uma única vez, na inicialização ([Instalação](installation.md#protect-your-routes) mostra um programa completo), e depois envolva seu handler:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

Para cada requisição, o middleware cria o `Visitor`, passa-o pelo firewall e age conforme o veredicto:

| Veredicto | Resposta |
|---|---|
| allow | Seu handler atende a requisição. |
| challenge | 403 e uma página com o formulário do CAPTCHA. O formulário é enviado de volta para a mesma URL; uma resposta correta suspende o banimento temporário do visitante, reinicia suas contagens e o redireciona (303) para a URL que ele solicitou. Uma resposta errada exibe o formulário de novo, informando o erro. |
| deny | 403 e a página de bloqueio, com `Retry-After` quando o bloqueio tem fim. |
| queue | 503 e a página de bloqueio ("o site está ocupado"). |

Sem um CAPTCHA (`Options.Captcha` nil), um visitante desafiado recebe a página de bloqueio. As páginas são enviadas com `Cache-Control: no-store` e `X-Content-Type-Options: nosniff`.

`Retry-After` é enviado sempre que o contexto visível do veredicto contém `retry_after` (`inspection.ContextRetryAfter`, de qualquer tipo inteiro): um banimento com prazo o fornece, portanto ele acompanha também as páginas 403, propositalmente: um banimento temporário termina, e esse é o cabeçalho que os clientes já leem para "volte mais tarde". O limite de visitantes on-line embutido (`filters.SessionLimitFilter`) coloca na fila informando apenas a posição do visitante, então seu 503 não tem `Retry-After`; um estágio próprio seu que coloque na fila pode adicioná-lo. Códigos internos de motivo (como `minutely_limit`) nunca são exibidos: eles informariam a um scraper qual limite ele atingiu.

## Opções {#options}

Apenas o firewall é obrigatório. `New` retorna um erro que envolve `middleware.ErrInvalidOptions` quando o firewall é nil ou quando um CAPTCHA é informado sem `Challenges`.

| Opção | Padrão | O que faz |
|---|---|---|
| `Visitors` | nenhum proxy confiável | Cria o visitante; consulte [abaixo](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | sem sessão | Retorna o id de sessão da requisição, para os filtros de sessão. |
| `Captcha` | nenhum | O CAPTCHA que um visitante desafiado resolve; consulte [Drivers de CAPTCHA](captcha.md). |
| `Challenges` | nenhum | Um `middleware.ChallengeResolver` que verifica as respostas: `actions.NewResolveChallenge(...)` ou um próprio seu que o envolva. Obrigatório com `Captcha`. |
| `FormOptions` | inglês, sem nonce | O idioma do CAPTCHA, o nonce CSP da página e os textos traduzidos, por requisição. |
| `Render` | `middleware.DefaultRender` | Gera as páginas de bloqueio e de desafio. |
| `Alerts` | nenhum | `alerts.DeferredAlerts`: os alertas de banimento da requisição são enviados depois que seu handler retorna e a resposta é descarregada. |
| `Skip` | nenhum | Deixa uma requisição passar sem inspeção quando retorna true (uma verificação de saúde, suas próprias páginas de administração). |
| `FailOpen` | false | Deixa passar uma requisição que não pode ser inspecionada; consulte [abaixo](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | O tamanho máximo lido do corpo da requisição com a resposta do CAPTCHA. |
| `Logger` | `slog.Default()` | Recebe o que der errado: um armazenamento, um CAPTCHA, uma página. |

O middleware não inicia goroutines nem mantém estado próprio: as contagens, os banimentos e os tokens de CAPTCHA já usados ficam nos armazenamentos que você fornece aos estágios; por isso ele é seguro para uso concorrente e funciona da mesma forma em vários servidores que compartilham esses armazenamentos ([Armazenamento](storage.md)).

## Atrás de uma CDN ou load balancer {#behind-a-cdn-or-a-load-balancer}

Por padrão, o cliente é `r.RemoteAddr`. Atrás de um proxy, toda requisição vem do proxy: todo banimento recai sobre ele e, portanto, sobre todos. Informe ao middleware em quais proxies confiar:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Borda | Cabeçalho lido |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (faixas do CloudFront voltadas para a origem) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, descontado o endereço do próprio load balancer |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (nunca o `X-Azure-ClientIP`, que o cliente pode escrever) |

Um cabeçalho só é lido quando a conexão vem de um endereço confiável, de modo que um cliente que acessa o servidor diretamente não consegue definir o próprio endereço. Para usar faixas de borda mais recentes do que as incluídas no pacote, grave-as com `httpx.WriteEdgeRanges` a partir de uma tarefa agendada, leia-as com `ranges := httpx.LoadEdgeRanges(edge, directory)` e passe `&ranges` como segundo argumento de `ForEdge`. [Firewalls de borda](edge-firewalls.md#the-real-client-ip-behind-an-edge) traz os detalhes.

Não coloque o middleware de "IP real" de um roteador (como o `middleware.RealIP` do Chi) à frente do Shieldon: ele reescreve `r.RemoteAddr` a partir de cabeçalhos que qualquer cliente pode enviar.

## Sessões {#sessions}

Os filtros de sessão (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) contam por id de sessão. Forneça ao middleware uma função que o leia, a partir da sua biblioteca de sessão ou de um cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

O middleware de sessão, se for ele quem define o cookie, deve ser executado antes do middleware do Shieldon. Uma requisição sem sessão conta como uma nova a cada vez; por isso, mantenha o filtro de frequência à frente dos filtros de sessão.

## As páginas {#the-pages}

`DefaultRender` gera páginas simples em inglês com `html/template`. Para a aparência e os idiomas do seu site, passe uma `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Uma `Page` contém o status, o veredicto, o visitante, `Retry` (a última resposta falhou), `RetryAfter` (segundos, ou 0), `Lang`, `Nonce` e, na página de desafio, o `Form` e os `Styles` do CAPTCHA:

- `Form` vai dentro de `<form method="post">`, com um input oculto `middleware.ChallengeField` (`shieldon_challenge`) e um botão de envio. É HTML já escapado pelo CAPTCHA; em `html/template`, converta-o com `template.HTML(page.Form)`.
- `Styles` (os do quebra-cabeça deslizante) vão em um `<style>` no `<head>` da página, com o nonce quando houver um (`template.CSS(page.Styles)`).
- Mostre ao visitante apenas `page.Verdict.VisibleContext()` (o tempo de espera, a posição na fila), nunca `Context()` nem `Detail()`, que podem descrever suas regras.

`FormOptions` define o idioma do CAPTCHA (`Locale`, como `zh_TW`), o nonce CSP da página e os textos do CAPTCHA por requisição; o mesmo idioma e o mesmo nonce são repassados à página. Uma renderização que falha é registrada no log e substituída por uma página de texto simples com o mesmo status.

## Quando o firewall não consegue decidir {#when-the-firewall-cannot-decide}

Quando a requisição não pode ser inspecionada (o banco de dados está fora do ar, o visitante não pode ser criado), o erro é registrado no log e o visitante recebe 503: o firewall bloqueia em caso de falha (fail closed), assim como o do PHP deixa o erro interromper a requisição. `FailOpen: true` deixa essas requisições seguirem para o seu handler; isso mantém o site no ar durante uma indisponibilidade dos armazenamentos, ao custo de ficar sem proteção enquanto ela durar.

`FailOpen` não se aplica a um desafio. Um CAPTCHA que não consegue gerar seu formulário, ou um armazenamento de regras que falha enquanto uma resposta é verificada, é registrado no log e respondido com 503, independentemente do valor de `FailOpen`: liberar em caso de falha (fail open) nesse ponto deixaria um visitante desafiado passar pelo desafio. Um provedor de CAPTCHA que não pode ser alcançado enquanto uma resposta é verificada (reCAPTCHA, Turnstile) conta como resposta errada, de modo que o visitante vê o formulário de novo com um 403.

## Alertas após a resposta {#alerts-after-the-response}

Com `Options.Alerts` definido como um `alerts.DeferredAlerts` cujos listeners estão no dispatcher do firewall, os alertas de banimento de uma requisição são retidos e enviados depois que seu handler retorna. Quando uma requisição tem alertas a enviar, o middleware descarrega a resposta primeiro, para que o visitante cuja requisição causou o banimento receba a página antes que o Slack ou o Telegram sejam chamados (o PHP chama `fastcgi_finish_request()` pelo mesmo motivo). Atrás de um `ResponseWriter` que não consegue descarregar (um wrapper que oculta `http.Flusher` e não tem `Unwrap`), o cliente espera pelos canais. Consulte [Alertas](alerts.md).

## Veja também {#see-also}

- [Frameworks](frameworks.md): o middleware no Gin, Echo, Chi e outros.
- [Sem o middleware](without-middleware.md): um handler próprio seu.
- [Como funciona](how-it-works.md): os estágios e os veredictos.
