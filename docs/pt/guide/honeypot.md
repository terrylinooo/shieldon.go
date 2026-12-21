# Honeypot {#honeypot}

[Toda a documentação](README.md)

Scanners extraem endpoints de API dos scripts de um site e os testam. O honeypot oferece alguns para eles encontrarem: URLs chamariz que se parecem com endpoints de pagamento, pedidos e contas, escondidas no seu JavaScript compilado, e que nenhuma pessoa jamais requisita.

![O honeypot: um TrapGenerator grava caminhos chamariz em shieldon-honeypot.json; seu build insere no JavaScript compilado um código chamariz que os referencia; um scanner que requisita um chamariz é negado e banido, enquanto uma requisição cross-site de um navegador é negada e registrada, mas não banida por padrão.](../../images/honeypot.svg)

## Configuração {#setting-it-up}

Gere o arquivo de armadilhas uma única vez com `honeypot.TrapGenerator` e salve-o com `honeypot.TrapFile`. Coloque `checks.HoneypotRule` no pipeline abaixo da regra de IP, das regras armazenadas e dos rastreadores confiáveis, e forneça ao firewall um `rules.RequestedBans` para armazenar os banimentos que o estágio solicita:

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

Seu build precisa inserir os caminhos nos seus scripts: `traps.Load().Traps()` os lista (`Load` retorna nil quando o arquivo está ausente ou inutilizável, e `Problem()` informa o motivo). O terceiro argumento do gerador pode recusar caminhos que sua aplicação atende. Toda requisição precisa chegar ao firewall, roteada ou não; portanto, envolva o roteador inteiro com o [middleware](middleware.md).

## O que uma armadilha faz {#what-a-trap-does}

Uma requisição a uma armadilha, com qualquer método, é negada e o endereço é banido por `BanSeconds` (um dia por padrão; nil para um banimento definitivo, que também é enviado aos [firewalls de borda](edge-firewalls.md)). Ela é registrada com o motivo `honeypot` e gera um [alerta](alerts.md) do tipo `honeypot_ban`.

## Acessos que não resultam em banimento {#hits-that-do-not-ban}

Alguns acessos são negados sem banimento, para que ninguém consiga voltar o honeypot contra os seus próprios visitantes:

- Uma requisição de navegador que não seja o próprio script do site fazendo um fetch: só são banidas as requisições com `Sec-Fetch-Site` `same-origin` (ou `none`), `Sec-Fetch-Dest` `empty`, `Sec-Fetch-Mode` `cors` (ou `same-origin`) e sem `Sec-Purpose`. Uma `<img>` em outro site apontando para uma armadilha, um link para uma, e um `<a ping>` ou `<link rel=prefetch>` em HTML publicado pelos seus usuários não banem ninguém. Uma requisição sem nenhum desses cabeçalhos (scanners, scripts, clientes de linha de comando) é banida, a menos que envie `Sec-Purpose`.

  Os cabeçalhos são declarados pelo próprio cliente: um scanner que envia `Sec-Fetch-Site: cross-site` em toda requisição escapa do banimento (cada requisição a uma armadilha continua sendo negada). `BanCrossSite: true` bane também essas requisições, ao custo do ataque que o padrão evita: qualquer página que seus visitantes abram poderia então colocar uma armadilha em uma `<img>` e fazer com que eles fossem banidos. Consulte [Banir requisições feitas para outros sites](cross-site-bans.md).
- Um endereço interno (loopback, privado, CGNAT). Atrás de um proxy que você não informou ao middleware, todo cliente parece ser o proxy; bani-lo baniria todo mundo. Configure seus proxies confiáveis primeiro.
- Um cliente que alega um user agent de rastreador que o estágio de rastreadores confiáveis não conseguiu verificar é banido por no máximo 10 minutos (passe os rastreadores em `Crawlers`, com esse estágio acima do honeypot).

## Gerenciamento das armadilhas {#managing-the-traps}

Para trocar as armadilhas, grave um novo arquivo, recompile o front-end e implante ambos juntos. O estágio lê um arquivo de armadilhas novo ou editado na requisição seguinte. Mantenha o arquivo junto com o seu deploy, para que todos os servidores tenham as mesmas armadilhas.

## Veja também {#see-also}

- [Sondas de scanner](scanner-probes.md): o outro estágio que bane scanners.
- [Como funciona](how-it-works.md#bans).
