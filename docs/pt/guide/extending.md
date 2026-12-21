# Extensão {#extending}

[Toda a documentação](README.md)

O Shieldon foi feito para ser estendido em alguns pontos bem definidos. Esta página aborda como escrever um estágio próprio e descrevê-lo para a verificação de ordem, como solicitar um banimento a partir de um estágio, como adicionar um driver de CAPTCHA, como adicionar configurações e como substituir os armazenamentos e os canais de alerta.

## Seu próprio estágio {#your-own-stage}

Implemente `inspection.Stage` (um único método, `Inspect`) e passe-o para `inspection.NewInspectionPipeline` junto com os demais. Implemente também `inspection.Resettable` se ele fizer contagens por visitante, para que um CAPTCHA resolvido reinicie a contagem. Atribua `enums.ReasonCustomRule` aos veredictos dele e informe no detalhe qual regra correspondeu: seus logs recebem os dois, e os motivos nativos ficam reservados aos estágios nativos.

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

Retorne `nil, nil` para deixar o próximo estágio decidir, e um erro apenas quando algo falhar (um armazenamento, uma consulta, um contexto encerrado): o erro interrompe o pipeline, e o middleware responde 503. Quando nenhum estágio decide, o veredicto do pipeline é `inspection.Undecided()`, cuja ação é permitir: teste um veredicto com `IsAllowed()` ou com sua `Action()`, nunca comparando-o com um veredicto criado por você. Leia o caminho com `NormalizedPath()` (decodificado, com `//`, `.` e `..` resolvidos), para que `/x/../wp-login.php` não passe despercebido.

Um estágio simples aparece com o nome do seu tipo (`inspection.TypeName`) em um [layout](rule-components.md), pode ser movido e desativado ali e nunca é avaliado pela verificação de ordem.

### Descrevendo seu estágio {#describing-your-stage}

Para dar a ele um id, um nome, uma descrição, suas opções e o que ele decide, implemente `inspection.DescribedStage` em vez disso: `Describe` não deve ler seu receiver, de modo que um estágio desativado seja descrito sem ser construído. O id é o que uma ordem armazenada referencia (uma letra minúscula seguida de letras minúsculas, dígitos, `_`, `.` e `-`, com no máximo 64 caracteres); portanto, mantenha-o depois de publicado. A [verificação de ordem](rule-components.md#the-order-check) avalia o estágio pelo seu tipo, veredictos e custo.

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

O que a descrição promete é levado em conta: `Verdicts` lista todas as ações que `Inspect` pode retornar, e `enums.StageCostMemory` garante que `Inspect` apenas lê a requisição e não tem efeitos colaterais (nenhum armazenamento, nenhum contador, nenhuma rede), porque o [dry run (simulação)](rule-components.md#try-a-request) o executa sobre uma requisição fictícia. `Settings` lista os prefixos de chave das configurações que são suas opções (adicione-os ao [seu schema](#your-own-settings)). `inspection.NewStageDescription` valida uma descrição e retorna o erro que uma descrição inválida causaria.

### Solicitando um banimento {#asking-for-a-ban}

Um estágio pode pedir ao firewall que banir o visitante, como fazem o honeypot e as sondas de scanner: retorne uma negação com um `inspection.BanRequest` e descreva o estágio com `Bans: true`, para que a verificação de ordem avise quando ele for executado acima de um estágio que deixa visitantes passarem.

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` bane em definitivo. O firewall armazena o banimento por meio do `rules.RequestedBans` que você passa com `shieldon.WithRequestedBans`; com um armazenamento de contadores, ele conta as requisições que um banimento aguarda. Um endereço interno nunca é banido. O banimento gera um [alerta](alerts.md) como `stage_ban`; um banimento permanente é enviado aos [firewalls de borda](edge-firewalls.md).

## Seu próprio CAPTCHA {#your-own-captcha}

Implemente `captcha.Captcha`: `Form(ctx, visitor, options)` retorna os campos e scripts que vão dentro do formulário de desafio, com todos os valores escapados, e `Verify(ctx, visitor, input)` informa se os campos enviados o resolvem; qualquer erro conta como falha, nunca como aprovação. Não mantenha estado entre as duas chamadas, pois o formulário e a resposta podem chegar a servidores diferentes. Entregue o driver ao middleware como `Options.Captcha`.

Um driver cujo formulário precisa de estilos também implementa `captcha.HasStyles`; o middleware os coloca no `<head>` da página com o nonce de CSP (consulte [O middleware](middleware.md#the-pages)). Use `options.TextOr(key, def)` para os textos dele, com chaves sob um prefixo próprio, para que uma página possa traduzi-los.

## Suas próprias configurações {#your-own-settings}

Adicione suas próprias configurações ao schema para torná-las editáveis em tempo de execução, validadas como as do Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` recebe um mínimo e um máximo para um inteiro, um padrão para strings ou uma lista de opções.

## Outros armazenamentos e canais {#other-stores-and-channels}

- Cada armazenamento é uma interface: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` e `components.Repository`. Implemente uma delas para manter esse estado em outro lugar; [Armazenamento](storage.md) lista os que acompanham o pacote. `cachestore.NewCounterStore` aceita qualquer `contracts.Cache` (`Get`, `Set` com um TTL, `Delete`), o que geralmente dá menos trabalho do que escrever um armazenamento de contadores próprio.
- Para outro canal de alerta, implemente `alerts.Sender` e passe-o para `alerts.NewChannels` como um `alerts.Channel{Name: "...", Sender: ...}`; para enviar por outro cliente HTTP, implemente `alerts.WebhookPoster`. Consulte [Alertas](alerts.md#channels).
- Os eventos (pacote `events`) vão para qualquer `contracts.EventDispatcher`; `dispatch.New` é o que acompanha o pacote. Consulte [Como funciona](how-it-works.md#events).

## Veja também {#see-also}

- [Como funciona](how-it-works.md): o pipeline do qual seu estágio passa a fazer parte.
- [Componentes de regras](rule-components.md): a verificação de ordem e o dry run (simulação).
- [Sem o middleware](without-middleware.md): agindo você mesmo sobre o veredicto.
