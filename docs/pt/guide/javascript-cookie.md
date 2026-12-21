# O cookie JavaScript {#the-javascript-cookie}

[Toda a documentação](README.md)

`filters.CookieFilter` desafia clientes que não executam JavaScript. Esta página explica como ativá-lo, o script que define o cookie, quais requisições o enviam (AJAX, single-page apps, outros hosts, clientes de API) e o que o filtro não impede. Ele vem desativado nos padrões do projeto PHP.

## Como ativar {#turning-it-on}

1. Crie o filtro e coloque-o no pipeline, junto com os demais filtros, depois das regras:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Imprima `cookieFilter.Script(nonce)` no `<head>` de toda página que o filtro protege, antes dos seus próprios scripts. Com `html/template`, passe-o como `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Ele imprime um único script inline, que define o cookie por 30 dias:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

A partir daí, o navegador envia o cookie em toda requisição ao mesmo host, inclusive nas chamadas `fetch` e XHR feitas pela página, que passam normalmente. Uma requisição sem o cookie é contabilizada por cliente: `Limit` delas (5) dentro de `Window` segundos (uma hora) passam, já que uma primeira visita ainda não tem o cookie; a seguinte é desafiada, e o cliente é banido como qualquer outro visitante desafiado. `CookieConfig.Name` e `Value` alteram o cookie (tokens simples compostos de letras, dígitos, `_` e `-`).

## AJAX e APIs {#ajax-and-apis}

O que importa é se o cliente executou o script, e não se a requisição é AJAX:

| Requisição | Envia o cookie? |
|---|---|
| `fetch` / XHR a partir de uma página que imprimiu o script | Sim, no mesmo host. |
| Uma single-page app cujo HTML não é renderizado pelo seu código Go, no mesmo host | Somente se a própria aplicação definir o cookie (veja abaixo). |
| Um front-end em outro host (`app.example.com` chamando `api.example.com`) | Não: o cookie é definido apenas para o host da página. |
| curl, apps móveis, webhooks, outros servidores, clientes de API | Não. |

Clientes sem o cookie são desafiados após `Limit` requisições e recebem a página de desafio, que um cliente de API não consegue resolver. Os estágios se aplicam a toda requisição em que o middleware é executado; portanto, dê às rotas desses clientes um firewall próprio, montado a partir de um pipeline sem o filtro de cookie:

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Um front-end não renderizado pelo Go {#a-front-end-not-rendered-by-go}

Um front-end cujo HTML não é renderizado pelo seu código Go define o mesmo cookie antes da primeira requisição, com o nome e o valor de `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## O que ele não impede {#what-it-does-not-stop}

O cookie não carrega nenhum segredo e não pode ser `HttpOnly`, já que é o JavaScript que o grava. Um bot que o define manualmente passa: o filtro apenas elimina clientes que não executam script algum, e o filtro de frequência continua contabilizando todos.

## Veja também {#see-also}

- [Como funciona](how-it-works.md#filters): os demais filtros.
- [Drivers de CAPTCHA](captcha.md): o que um cliente desafiado vê.
