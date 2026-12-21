# Firewalls de borda {#edge-firewalls}

[Toda a documentação](README.md)

O Shieldon decide quem é banido; um firewall de borda (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) pode descartar esses clientes antes que eles cheguem ao seu servidor. O pacote `edge` envia os banimentos permanentes para lá. Nenhum SDK de nuvem é necessário: os drivers se comunicam com as APIs REST dos provedores por meio de qualquer `*http.Client` e assinam as próprias requisições (AWS SigV4, o JWT de conta de serviço do Google, as credenciais de cliente do Azure).

- [O que é enviado](#what-is-pushed)
- [Executando a sincronização](#running-the-sync)
- [Provedores](#providers)
- [O IP real do cliente atrás de uma borda](#the-real-client-ip-behind-an-edge)

## O que é enviado {#what-is-pushed}

- **Banimentos permanentes e banimentos manuais**: todo banimento manual (com ou sem expiração), banimentos temporários escalados para permanentes e banimentos definitivos solicitados por um estágio. Um banimento solicitado por um estágio com expiração não é enviado.
- **Banimentos temporários permanecem na aplicação**. O firewall desafia esses visitantes, e resolver o CAPTCHA suspende o banimento, algo que um cliente descartado na borda jamais conseguiria fazer.
- **Primeiro os banimentos manuais, depois os mais recentes, até um teto** (o `maxEntries` de `NewDesiredBlocklist`), de modo que banimentos automáticos nunca tomem o lugar de um banimento manual. Mantenha esse teto dentro do limite do provedor.

Uma entrada nunca é enviada quando compartilha qualquer endereço com uma faixa de uso especial (privada, loopback, link-local, CGNAT, documentação, multicast, reservada), com a lista `neverBlock` que você passa a `edge.NewSafety` (seus servidores, load balancers, escritório), com a lista de permissão de IP (`allowed`) ou com um rastreador que o estágio de rastreadores confiáveis verificou (passe `trustedBotRule.IsVerified` como terceiro argumento de `NewSafety`).

## Executando a sincronização {#running-the-sync}

Cada execução lê a lista do provedor, compara-a com os banimentos que deveriam estar nela e aplica a diferença; assim, banimentos suspensos e expirados saem da lista, e uma execução com falha, uma indisponibilidade ou uma edição manual são corrigidas pela execução seguinte. O Shieldon remove tudo o que não foi ele mesmo que colocou ali; portanto, **dê ao Shieldon uma lista exclusiva**, bloqueada por uma única regra do WAF. Execute-a pelo cron, por exemplo a cada cinco minutos, e nunca no caminho da requisição:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` nunca falha como um todo: o `edge.SyncResult` de cada provedor informa o que mudou e, em caso de falha, o motivo, com as credenciais ocultadas. `dryRun` (simulação) calcula a diferença sem alterar nada.
- Execute uma sincronização por vez para cada lista.
- `actions.SyncEdge` executa a mesma sincronização, registra cada resultado em um armazenamento de estado da borda (`sqlstore.NewEdgeStateRepository`) e despacha `events.EdgeSynced`. `actions.KeepOffEdge` adiciona faixas à configuração armazenada `edge.never_block`.

## Provedores {#providers}

`edge.FromSettings` monta os drivers a partir de configurações planas, tal como vêm do ambiente; um provedor cujas configurações estejam todas vazias é deixado de fora, e um que esteja configurado, mas malformado, é deixado de fora e reportado. As etapas de configuração e os limites abaixo são os de cada provedor; os links correspondentes estão no [guia de firewalls de borda](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) do projeto PHP.

### Cloudflare {#cloudflare}

Uma **lista de IPs** no nível da conta, usada por uma **regra personalizada do WAF** em cada zona.

1. Crie na conta uma lista personalizada do tipo IP, por exemplo `shieldon_bans`. Não a use para mais nada.
2. Adicione à zona uma regra personalizada do WAF com a expressão `ip.src in $shieldon_bans` e a ação Block.
3. Crie um token de API com a única permissão **Account Filter Lists Edit** para essa conta.
4. Defina `cloudflare_api_token`, `cloudflare_account_id` e `cloudflare_list_id`.

Uma lista de IPs aceita faixas IPv4 de /8 a /32 e IPv6 de /12 a /128. Itens somados em todas as listas personalizadas: 10.000 nos planos Free, Pro e Business, 500.000 no Enterprise.

### AWS WAF {#aws-waf}

Dois **conjuntos de IPs** (IP sets), um `IPV4` e um `IPV6`, cada um referenciado por uma regra Block da web ACL.

1. Crie os conjuntos de IPs na região da web ACL (para o CloudFront, escopo `CLOUDFRONT` em `us-east-1`). Não os use para mais nada.
2. Adicione uma regra à web ACL: correspondência "IP set" em cada conjunto, ação Block.
3. Crie para a sincronização uma identidade IAM com permissão apenas para `wafv2:GetIPSet` e `wafv2:UpdateIPSet` nos ARNs dos dois conjuntos.
4. Defina `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` com `aws_ipv4_set_id`, `aws_ipv6_set_name` com `aws_ipv6_set_id` e `aws_scope` (`REGIONAL`, o padrão, ou `CLOUDFRONT`). Com credenciais temporárias, defina também `aws_session_token`.

10.000 endereços por conjunto de IPs: mantenha o teto em até 10.000 por versão de IP. As regiões da China e as regiões isoladas são recusadas.

### Google Cloud Armor {#google-cloud-armor}

**Grupos de endereços** (address groups) do Network Security (um IPv4, um IPv6), referenciados por uma regra de negação de uma política de segurança global de backend. Eles exigem o Cloud Armor Enterprise.

1. Ative a Network Security API.
2. Crie os grupos com `gcloud network-security address-groups create` (`--type IPv4` ou `IPv6`, `--purpose CLOUD_ARMOR`, uma `--capacity`).
3. Adicione uma regra de negação: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Crie uma conta de serviço e uma chave JSON, com um papel personalizado que contenha apenas `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` e `networksecurity.operations.get`.
5. Defina `google_credentials` (a chave JSON ou o caminho do arquivo que a contém), `google_ipv4_group` e/ou `google_ipv6_group` e, opcionalmente, `google_project_id` e `google_location` (`global`).

### Azure WAF {#azure-waf}

Regras personalizadas com uma condição `IPMatch` em uma política de WAF do **Front Door** ou do **Application Gateway**. O driver é dono das regras chamadas `ShieldonBans1`, `ShieldonBans2`, ..., com prioridades a partir de 90, e mantém todas as demais regras da política exatamente como as lê.

1. Mantenha livres na política as prioridades de `azure_first_priority` a `azure_first_priority + azure_max_rules - 1`.
2. Registre um app no Entra ID com um segredo de cliente e conceda à sua entidade de serviço (service principal), apenas na política, as permissões `read` e `write` do tipo de política.
3. Defina `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` e `azure_policy_type` (`front_door`, o padrão, ou `application_gateway`).

No Front Door, o driver faz a correspondência por `SocketAddr`, o endereço que um cliente não consegue forjar; leia o cliente com `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, que lê `X-Azure-SocketIP`, para que a regra e o firewall concordem. O `IPMatch` do Application Gateway aceita apenas IPv4.

## O IP real do cliente atrás de uma borda {#the-real-client-ip-behind-an-edge}

Atrás de uma borda, a conexão vem da própria borda: todo banimento recairia sobre o endereço da borda. Monte os visitantes com `httpx.ForEdge` (consulte [O middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): o cabeçalho da borda só é lido quando a conexão vem das faixas publicadas da borda ou dos proxies que você listar, percorrendo `X-Forwarded-For` da direita para a esquerda.

As faixas acompanham o módulo, junto com a data de publicação. Para usar faixas mais recentes, busque-as em uma tarefa agendada (as da Cloudflare e da AWS são publicadas; `httpx.EdgeSource` fornece a URL e `httpx.ParseEdgeRanges` lê a resposta), grave-as com `httpx.WriteEdgeRanges` em um diretório que todos os servidores leiam e carregue-as com `httpx.LoadEdgeRanges`. Um Application Load Balancer da AWS não tem faixas publicadas: adicione as sub-redes dele aos proxies.
