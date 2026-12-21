# Configuração {#configuration}

[Toda a documentação](README.md)

O Shieldon for Go não tem arquivo de configuração: cada estágio, armazenamento e opção é um argumento de construtor ou uma struct de configuração, de modo que o compilador verifica tudo. Esta página lista as opções e os padrões de cada estágio e, em seguida, as configurações em tempo de execução que uma página de administração sua pode alterar com o site no ar, as ações que banem e permitem endereços, e as páginas exibidas aos visitantes e suas traduções.

## Os estágios {#the-stages}

Todo estágio recebe suas opções no construtor; uma função `Default...Config()` retorna os padrões do projeto PHP, que você altera campo a campo. Um estágio que você não constrói não custa nada.

| Estágio | Construtor | Opções e padrões |
|---|---|---|
| Regra de IP | `checks.NewIPRule(allow, deny, denyAll)` | Endereços e faixas CIDR, IPv4 e IPv6. A lista de permissão vence; `denyAll` nega todos os que não estiverem permitidos. |
| Lista de regras | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` nil: nunca escala; um ponteiro para `rules.DefaultEscalation()` bane em definitivo ao chegar a 10 requisições, cada uma no máximo 5 segundos após a anterior, e uma pausa de 1.800 segundos reinicia a contagem. |
| Rastreadores confiáveis | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook e Twitter, impostores negados, 10 consultas por cliente e 100 no total por minuto, clientes verificados lembrados por uma hora e impostores por 5 minutos. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: um banimento de um dia; requisições entre sites (cross-site) não são banidas. Consulte [Honeypot](honeypot.md). |
| Sondas de scanner | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: um banimento de um dia na terceira sonda em 10 minutos; requisições entre sites (cross-site) não são banidas. Consulte [Sondas de scanner](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Fragmentos de user agents a negar e se um user agent vazio é negado. |
| Cabeçalhos | `checks.NewHeaderRule(deny, require)` | `[]checks.HeaderFragments` a negar e os nomes de cabeçalho que uma requisição deve ter. |
| DNS reverso | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Domínios a negar e se um cliente precisa de um nome de host que resolva de volta. Desativado nos padrões do PHP. |
| Frequência | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` desativa todos os limites; defina `PerSecond`, `PerMinute`, `PerHour` e `PerDay` (`*int`). O PHP vem com 5, 60, 1.000 e 5.000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, 5 requisições sem ele por hora. Consulte [O cookie JavaScript](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: 10 requisições sem `Referer` por hora. |
| Sessões por cliente | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 sessões por hora por cliente. |
| Visitantes on-line | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 visitantes, cada um on-line por 300 segundos após sua última requisição. |

Todos os filtros, os rastreadores confiáveis e os banimentos que aguardam várias requisições contam um cliente IPv6 pela sua rede: `IPv6Prefix` na configuração de cada filtro e dos rastreadores confiáveis, e o último argumento de `rules.NewRequestedBans` para os banimentos que aguardam, `/64` por padrão.

O firewall recebe como opções os banimentos que se seguem a um veredicto:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` adiciona um dispatcher ([Como funciona](how-it-works.md#events)), e `WithClock`, um relógio para testes (`clock.NewFrozenAt`).

## Configurações em tempo de execução {#run-time-settings}

O painel de administração do projeto PHP altera o firewall com o site no ar: banimentos, permissões, limites, a ordem dos estágios. O painel é um recurso do Laravel, mas o que ele chama é o Core, e este módulo porta tudo isso: o pacote `settings` contém o que a página Settings edita, e o pacote `actions` faz o que os botões do painel fazem. Construa sobre eles suas próprias páginas de administração, CLI ou API.

`settings.DefaultSchema()` lista todas as configurações que o painel PHP edita (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, os campos dos provedores de borda, ...), cada uma tipada e com limites. `With` adiciona configurações próprias. `settings.Resolve` sobrepõe os valores armazenados à sua configuração estática, e o resultado é lido com getters tipados:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- Um valor que o schema recusa retorna um `*settings.InvalidSettingError` cujo `Key` indica a configuração, encapsulando `settings.ErrInvalidSetting`.
- Credenciais (os segredos dos provedores de borda) são armazenadas apenas seladas por um `settings.SecretBox`. `settings.NewAESGCMBox` sela com AES-256-GCM sob uma chave de 32 bytes que você mantém fora do banco de dados; `Settings.Secret` abre uma credencial selada. Um valor selado com outra chave é lido como `settings.ErrUnreadableSecret`, nunca como lixo.
- Um serviço PHP e um serviço Go que compartilham a tabela de configurações não conseguem abrir as credenciais um do outro: o PHP sela com o encrypter do Laravel, e o `AESGCMBox`, com `aesgcm1:` + AES-256-GCM. Dê a ambos um `SecretBox` que os dois consigam abrir (um que chame o mesmo KMS, por exemplo) ou mantenha as credenciais na configuração estática; as configurações comuns são compartilhadas como estão.
- `UpdateSettingsConfig.Check` executa sua própria verificação sobre as configurações prestes a serem armazenadas e pode recusá-las.
- Reconstrua os estágios a partir das configurações resolvidas quando elas mudarem; o firewall em si não guarda nenhuma configuração.

## Ações {#actions}

Cada ação recebe seus armazenamentos no construtor, despacha seu evento (dispatcher nil para nenhum) e valida sua entrada (os erros encapsulam `actions.ErrInvalidArgument`):

| Ação | O que faz | Evento |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Bane um endereço, em definitivo ou por um tempo. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Suspende um banimento. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Permite que um endereço passe por todos os estágios. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Retira uma permissão. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Reinicia as contagens de um cliente. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Verifica uma resposta de CAPTCHA e suspende o banimento temporário. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Remove regras expiradas e logs antigos. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Valida e armazena configurações. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Armazena a ordem dos estágios e quais estão ativados, após a verificação de ordem. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Mantém faixas fora das listas da borda. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Executa a sincronização com a borda e a registra. | `EdgeSynced` |

Um banimento manual nunca é suspenso por um CAPTCHA e, com ou sem expiração, é enviado aos [firewalls de borda](edge-firewalls.md).

## Páginas e traduções {#pages-and-translations}

O [middleware](middleware.md#the-pages) escreve a página de bloqueio (403, ou 503 para uma fila) e a página de desafio com `middleware.DefaultRender`, páginas simples em inglês. Para a aparência e os idiomas do seu site:

- `Options.Render` recebe um `middleware.RenderFunc` que escreve as páginas com seus próprios templates, a partir de um `middleware.Page`.
- `Options.FormOptions` retorna, por requisição, o idioma do CAPTCHA (`Locale`, como `zh_TW`), o nonce CSP da página e os textos do CAPTCHA por chave (`image.label`, `pow.working`, `slider.hint`, ...); uma chave ausente recorre ao texto em inglês do driver. O mesmo idioma e o mesmo nonce são passados à página.
- Os [alertas](alerts.md#wording) obtêm sua redação de `alerts.ComposerConfig.Messages` ou `MessagesFunc`.

## Veja também {#see-also}

- [Como funciona](how-it-works.md): o que cada estágio decide.
- [Componentes de regras](rule-components.md): a ordem dos estágios em tempo de execução.
- [Extensão](extending.md#your-own-settings): configurações próprias.
