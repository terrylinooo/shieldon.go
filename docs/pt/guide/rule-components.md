# Componentes de regras {#rule-components}

[Toda a documentação](README.md)

O painel administrativo do projeto PHP tem uma página **Componentes de regras**: ela ordena os estágios de inspeção, ativa e desativa cada um deles, avalia toda ordem antes de salvá-la, cria componentes sem código e testa uma requisição de exemplo. O painel não foi portado, mas tudo aquilo com que ele trabalha foi, no pacote `pipeline` (o layout, a verificação de ordem, o dry run (simulação)) e no pacote `components` (os componentes). Esta página mostra como usá-los a partir de uma página administrativa, de uma CLI ou de uma verificação de deploy própria. Para os estágios em si, consulte [Como funciona](how-it-works.md).

## De onde vem a ordem {#where-the-order-comes-from}

Seu código cria os estágios, por padrão na ordem que você quiser. Um `pipeline.Layout` aplica por cima disso o que estiver armazenado em tempo de execução, em três configurações que guardam apenas o que difere do seu código:

- `pipeline.order` (`pipeline.SettingOrder`): a ordem, armazenada apenas quando difere da padrão.
- `pipeline.enabled` e `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): os estágios ativados ou desativados em relação ao seu padrão. Um estágio que nunca foi alternado continua seguindo o seu código.

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

Isto imprime todos os estágios, com os que o seu código deixa de fora desativados, cada um logo após o estágio embutido que o precede na ordem padrão:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Sem nada armazenado, os estágios configurados são executados na ordem deles.
- Uma ordem armazenada é mantida. Um estágio adicionado depois é posicionado após o estágio que o precede na ordem padrão; um estágio que não existe mais é deixado de fora e listado por `layout.Unknown()`.
- Um estágio em `pipeline.disabled` fica desativado, um em `pipeline.enabled` fica ativado, e qualquer outro fica ativado quando o seu código o configura.

Leia os valores armazenados com o getter `Strings` das suas configurações para um `pipeline.Stored` e monte o pipeline a partir dos estágios ativados:

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

Um estágio ativado que o seu código não criou (um estágio embutido deixado de fora de `configured`) também precisa ser criado ali; `entry.TypeName` indica qual. `layout.Reset()` é o layout que o seu código produz por si só, e `layout.ToSettings()`, as configurações que armazenam um layout.

## A verificação de ordem {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` avalia uma ordem antes de ela ser armazenada. Uma ordem com erro deve ser recusada; um aviso é exibido e a ordem é aceita. Apenas os estágios que declaram o que são ([`inspection.DescribedStage`](extending.md#describing-your-stage)) são avaliados.

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

Algumas regras se aplicam a qualquer estágio, com base no que ele declara fazer:

| Constatação | Tipo | Motivo |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: um estágio que pode permitir é executado abaixo de um filtro | erro para os estágios do próprio Shieldon, aviso para um componente ou um estágio seu | O visitante que ele deixa passar é contabilizado, e pode ser desafiado, antes disso. |
| `deny_after_filter`: um estágio que nega ou desafia (que não é um filtro e não pode permitir) é executado abaixo de um filtro | aviso | A requisição é contabilizada antes, e o filtro pode desafiá-la ou bani-la no lugar dele. |
| `costly_before_cheap`: uma consulta DNS que não pode permitir é executada antes de um estágio mais barato que nega | aviso | A requisição que o estágio barato negaria custa uma consulta. |
| `nothing_enabled`: todos os estágios estão desativados | aviso | Toda requisição é liberada. |

Outras protegem o que um administrador espera dos estágios do próprio Shieldon, pelo id deles:

| Constatação | Tipo | Motivo |
|---|---|---|
| `manual_rules_shadowed`: as regras armazenadas (`rule_list`) são executadas abaixo de um estágio que bloqueia (que não é um filtro), exceto a regra de IP | erro | Um endereço permitido ainda pode ser bloqueado. |
| `bans_skipped`, `custom_bans_skipped`: um estágio que pode permitir, exceto a regra de IP, é executado acima das regras armazenadas | erro para os rastreadores confiáveis, aviso para um componente ou um estágio seu | Quem ele deixa entrar escapa dos banimentos manuais e temporários. |
| `allow_list_shadowed`: a regra de IP (`ip`) é executada abaixo de um estágio que bloqueia, exceto as regras armazenadas | erro | Sua lista de permissão deixa de prevalecer. |
| `bans_over_allow_list`: as regras armazenadas são executadas acima da regra de IP | aviso | Um banimento prevalece sobre a lista de permissão de IP. |
| `custom_allow_before_ip`: um componente ou um estágio seu que pode permitir é executado acima da regra de IP | aviso | Quem ele deixa entrar escapa da lista de negação de IP. |
| `crawlers_blocked`: um estágio que bloqueia (que não é um filtro), exceto a regra de IP, as regras armazenadas e um estágio que solicita banimentos, é executado acima dos rastreadores confiáveis | aviso | Um mecanismo de busca legítimo que ele identifica é bloqueado antes de ser verificado. |
| `ban_before_allow`: um estágio que solicita banimentos (o honeypot, as sondas de scanner) é executado acima de um estágio que pode permitir, exceto a regra de IP e as regras armazenadas | aviso | Quem quer que esse outro estágio deixasse entrar, como um rastreador confiável, acaba banido. |
| `session_limit_unguarded`: o limite de visitantes on-line é executado sem o filtro de frequência acima dele | aviso | Um bot que descarta seu cookie ocupa um novo lugar a cada requisição. |
| `stored_rules_off`: as regras armazenadas estão desativadas enquanto os banimentos temporários estão ativados | aviso | Os banimentos são armazenados, mas nada age sobre eles. |

Os avisos que afrouxam o firewall (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`) retornam `NeedsConfirmation()` no seu `enums.OrderProblem`: o painel PHP pede a senha novamente antes de salvá-los, e uma página administrativa sua também deve pedir uma confirmação.

Portanto, mantenha o [honeypot](honeypot.md) e as [sondas de scanner](scanner-probes.md#hits-that-do-not-ban) abaixo da regra de IP, das regras armazenadas e dos rastreadores confiáveis, como ficam por padrão.

## Salvando uma ordem {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` avalia a nova ordem, armazena-a por meio de um `actions.UpdateSettings` ([Configuração](configuration.md#run-time-settings)) e retorna o layout agora em vigor junto com os avisos. Uma ordem com erro retorna um `*pipeline.RefusedError` listando todas as constatações; uma que não nomeie cada estágio exatamente uma vez retorna um erro que encapsula `pipeline.ErrInvalidArgument`. A ação dispara `events.SettingsUpdated`, de modo que um listener seu possa reconstruir o pipeline.

Duas pessoas salvando ao mesmo tempo poderiam, juntas, armazenar algo que nenhuma das verificações permitiria: execute `Arrange` sob um lock próprio (um lock de banco de dados ou do Redis) quando vários administradores ou servidores puderem salvar ao mesmo tempo.

## Componentes criados sem código {#components-built-without-code}

Um componente é um estágio construído a partir de dados: um nome, sua finalidade, de uma a 20 condições, se a requisição deve atender a todas ou a qualquer uma delas, e o que fazer com ela (permitir, negar ou desafiar). Uma condição lê o caminho, o método, um cabeçalho (é enviado, é igual a, contém), o user agent (contém, é igual a) ou o endereço (dentro de uma faixa IPv4 ou IPv6), e pode ser invertida.

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- `components.FromValues` lê um componente a partir de JSON decodificado, tal como um formulário administrativo o envia, e retorna um `*components.InvalidComponentError` indicando o campo com problema (`conditions.2.value`).
- Mantenha os componentes em um armazenamento seu que implemente `components.Repository`; o módulo não inclui nenhuma tabela para eles. Passe-os para `pipeline.Arrange` como terceiro argumento, como entradas com `Source: enums.StageSourcePanel` e o respectivo `Component`, para que possam ser ordenados e alternados como qualquer estágio. Um componente novo começa desativado.
- Uma requisição bloqueada por um componente é registrada com o motivo `custom_rule` e o nome do componente como detalhe.

### Como um caminho é comparado {#how-a-path-is-matched}

- O caminho de uma requisição é lido de duas formas: como um roteador o compara (`Visitor.RouterPath`) e resolvido (`Visitor.NormalizedPath`), com `//`, `.` e `..` colapsados. Um componente que nega ou desafia corresponde quando suas condições são atendidas em qualquer uma das leituras, de modo que `/x/../admin` continua bloqueado por uma negação em `/admin`; um que permite corresponde apenas quando elas são atendidas em ambas, de modo que `/x/../webhooks` não consegue se aproveitar de uma permissão escrita para `/webhooks`. Uma condição de caminho invertida segue a mesma regra.
- O caminho de uma condição é escrito já resolvido (escapes `%`, `//`, `.`, `..` e uma `/` final são recusados).
- "É igual a" compara o caminho inteiro; "começa com" respeita os limites de segmento, de modo que `/webhooks` corresponde a `/webhooks` e a `/webhooks/github`, mas não a `/webhooksevil`; o `*` de um padrão representa qualquer sequência de caracteres, `/` inclusive.
- Um método `GET` também corresponde a `HEAD`.

Não há expressões regulares, então nenhuma condição pode ser tornada lenta; um padrão contém no máximo 8 `*`.

Componentes não conseguem ler a query string nem o corpo (um `Visitor` não guarda nenhum dos dois). Para qualquer coisa que uma condição não consiga expressar, escreva um [estágio próprio](extending.md#your-own-stage).

## Teste uma requisição {#try-a-request}

`pipeline.NewTrial` executa uma requisição de exemplo por um layout e informa qual estágio a decidiria e por quê:

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

Com uma regra de user agent negando `curl`, isto imprime `user_agent deny [rule_list]`. Apenas os estágios verificados em memória são executados (as regras de IP, de user agent e de cabeçalho, o honeypot, as sondas e os componentes): as regras armazenadas, os rastreadores confiáveis, a regra de DNS reverso e os filtros são ignorados, de modo que um teste não contabiliza, não armazena e não consulta nada. `result.Skipped` lista os estágios ignorados antes da decisão, já que uma requisição real poderia ter sido decidida ali.

## Veja também {#see-also}

- [Como funciona](how-it-works.md): os estágios e seus veredictos.
- [Extensão](extending.md): estágios próprios, que a verificação de ordem avalia assim que eles se descrevem.
