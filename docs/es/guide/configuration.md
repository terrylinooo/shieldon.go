# Configuración {#configuration}

[Toda la documentación](README.md)

Shieldon for Go no tiene archivo de configuración: cada etapa, almacén y opción es un argumento de un constructor o una struct de configuración, así que el compilador los comprueba. Esta página enumera las opciones y los valores predeterminados de cada etapa; después, los ajustes en tiempo de ejecución que una página de administración propia puede cambiar mientras el sitio funciona, las acciones que bloquean y permiten direcciones, y las páginas que ven los visitantes y sus traducciones.

## Las etapas {#the-stages}

Cada etapa recibe sus opciones en su constructor; una función `Default...Config()` devuelve los valores predeterminados del proyecto PHP, que puedes cambiar campo a campo. Una etapa que no construyes no tiene ningún coste.

| Etapa | Constructor | Opciones y valores predeterminados |
|---|---|---|
| Regla de IP | `checks.NewIPRule(allow, deny, denyAll)` | Direcciones y rangos CIDR, IPv4 e IPv6. Prevalece la lista de permitidos; `denyAll` deniega a todo el que no esté permitido. |
| Lista de reglas | `checks.NewRuleListRule(ruleStore, clk, escalation)` | Con `escalation` a nil, nunca hay escalado; un puntero a `rules.DefaultEscalation()` bloquea de forma permanente a las 10 peticiones, cada una como máximo 5 segundos después de la anterior; una pausa de 1.800 segundos reinicia la cuenta. |
| Rastreadores de confianza | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook y Twitter; se deniega a los impostores; 10 consultas por cliente y 100 en total por minuto; los clientes verificados se recuerdan durante una hora y los impostores durante 5 minutos. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: un bloqueo de un día; las peticiones entre sitios no se bloquean. Consulta [Honeypot](honeypot.md). |
| Sondas de escáneres | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: un bloqueo de un día a la tercera sonda en 10 minutos; las peticiones entre sitios no se bloquean. Consulta [Sondas de escáneres](scanner-probes.md). |
| Agente de usuario | `checks.NewUserAgentRule(deny, denyEmpty)` | Fragmentos de agentes de usuario a denegar y si se deniega un agente de usuario vacío. |
| Cabeceras | `checks.NewHeaderRule(deny, require)` | Los `[]checks.HeaderFragments` a denegar y los nombres de las cabeceras que debe incluir una petición. |
| DNS inverso | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Dominios a denegar y si un cliente necesita un nombre de host que resuelva de vuelta. Desactivada en los valores predeterminados de PHP. |
| Frecuencia | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` desactiva todos los límites; define `PerSecond`, `PerMinute`, `PerHour` y `PerDay` (`*int`). PHP trae 5, 60, 1.000 y 5.000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, 5 peticiones sin ella por hora. Consulta [La cookie de JavaScript](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: 10 peticiones sin `Referer` por hora. |
| Sesiones por cliente | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 sesiones por hora y cliente. |
| Visitantes en línea | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 visitantes, cada uno en línea durante 300 segundos tras su última petición. |

Todos los filtros, los rastreadores de confianza y los bloqueos que esperan a varias peticiones cuentan a un cliente IPv6 por su red: `IPv6Prefix` en la configuración de cada filtro y de los rastreadores de confianza, y el último argumento de `rules.NewRequestedBans` para los bloqueos que esperan; `/64` por defecto.

El firewall recibe como opciones los bloqueos que siguen a un veredicto:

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

`WithEvents` añade un dispatcher ([Cómo funciona](how-it-works.md#events)) y `WithClock`, un reloj para pruebas (`clock.NewFrozenAt`).

## Ajustes en tiempo de ejecución {#run-time-settings}

El panel de administración del proyecto PHP modifica el firewall mientras el sitio funciona: bloqueos, autorizaciones, límites y el orden de las etapas. El panel es una funcionalidad de Laravel, pero lo que invoca pertenece a Core, y este módulo lo porta todo: el paquete `settings` contiene lo que edita la página de ajustes, y el paquete `actions` hace lo que hacen los botones del panel. Construye encima tus propias páginas de administración, CLI o API.

`settings.DefaultSchema()` enumera todos los ajustes que edita el panel de PHP (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, los campos de los proveedores perimetrales, ...), cada uno con su tipo y sus límites. `With` añade ajustes propios. `settings.Resolve` superpone los valores almacenados a tu configuración estática, y el resultado se lee con getters tipados:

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

- Un valor que el esquema rechaza devuelve un `*settings.InvalidSettingError` cuyo `Key` indica el ajuste y que envuelve `settings.ErrInvalidSetting`.
- Las credenciales (los secretos de los proveedores perimetrales) solo se almacenan selladas por un `settings.SecretBox`. `settings.NewAESGCMBox` sella con AES-256-GCM con una clave de 32 bytes que guardas fuera de la base de datos; `Settings.Secret` abre una. Un valor sellado con otra clave se lee como `settings.ErrUnreadableSecret`, nunca como datos basura.
- Un servicio PHP y otro en Go que comparten la tabla de ajustes no pueden abrir las credenciales del otro: PHP sella con el encrypter de Laravel, y `AESGCMBox` con `aesgcm1:` + AES-256-GCM. Proporciona a ambos un `SecretBox` que los dos puedan abrir (por ejemplo, uno que llame al mismo KMS) o guarda las credenciales en la configuración estática; los ajustes sin cifrar se comparten tal cual.
- `UpdateSettingsConfig.Check` ejecuta tu propia comprobación sobre los ajustes que se van a almacenar y puede rechazarlos.
- Reconstruye las etapas a partir de los ajustes resueltos cuando cambien; el firewall en sí no guarda ningún ajuste.

## Acciones {#actions}

Cada acción recibe sus almacenes en su constructor, despacha su evento (un dispatcher nil para ninguno) y valida su entrada (los errores envuelven `actions.ErrInvalidArgument`):

| Acción | Qué hace | Evento |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Bloquea una dirección, de forma permanente o durante un tiempo. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Levanta un bloqueo. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Permite que una dirección se salte todas las etapas. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Retira una autorización. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Reinicia los contadores de un cliente. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Comprueba una respuesta al CAPTCHA y levanta el bloqueo temporal. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Elimina las reglas caducadas y los registros antiguos. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Valida y almacena los ajustes. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Almacena el orden de las etapas y sus interruptores, tras la comprobación del orden. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Mantiene rangos fuera de las listas perimetrales. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Ejecuta la sincronización perimetral y la registra. | `EdgeSynced` |

Un CAPTCHA nunca levanta un bloqueo manual, y, tenga o no caducidad, se envía a los [firewalls perimetrales](edge-firewalls.md).

## Páginas y traducciones {#pages-and-translations}

El [middleware](middleware.md#the-pages) escribe la página de bloqueo (403, o 503 para la cola) y la página de desafío con `middleware.DefaultRender`, páginas sencillas en inglés. Para adaptarlas al aspecto y los idiomas de tu sitio:

- `Options.Render` recibe una `middleware.RenderFunc` que escribe las páginas con tus propias plantillas a partir de una `middleware.Page`.
- `Options.FormOptions` devuelve, para cada petición, el idioma del CAPTCHA (`Locale`, como `zh_TW`), el nonce CSP de la página y los textos del CAPTCHA por clave (`image.label`, `pow.working`, `slider.hint`, ...); una clave que falte recurre al texto en inglés del driver. El mismo idioma y el mismo nonce se pasan a la página.
- Las [alertas](alerts.md#wording) toman su redacción de `alerts.ComposerConfig.Messages` o de `MessagesFunc`.

## Consulta también {#see-also}

- [Cómo funciona](how-it-works.md): qué decide cada etapa.
- [Componentes de reglas](rule-components.md): el orden de las etapas en tiempo de ejecución.
- [Extensión](extending.md#your-own-settings): ajustes propios.
