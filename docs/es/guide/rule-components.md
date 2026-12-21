# Componentes de reglas {#rule-components}

[Toda la documentación](README.md)

El panel de administración del proyecto PHP tiene una página **Componentes de reglas**: ordena las etapas de inspección, las activa y desactiva, evalúa cada orden antes de guardarlo, crea componentes sin código y prueba una petición de ejemplo. El panel no se ha portado, pero todo aquello con lo que trabaja sí: está en el paquete `pipeline` (la disposición, la comprobación del orden, la ejecución de prueba (dry run)) y en el paquete `components` (los componentes). Esta página muestra cómo usarlos desde tu propia página de administración, tu propia CLI o tu propia comprobación de despliegue. Para las etapas en sí, consulta [Cómo funciona](how-it-works.md).

## De dónde sale el orden {#where-the-order-comes-from}

Tu código construye las etapas, y el orden en que lo hace es el orden predeterminado. Un `pipeline.Layout` aplica encima lo que esté almacenado en tiempo de ejecución, en tres ajustes que solo guardan lo que difiere de tu código:

- `pipeline.order` (`pipeline.SettingOrder`): el orden, que solo se guarda cuando difiere del predeterminado.
- `pipeline.enabled` y `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): las etapas activadas, o desactivadas, en contra de su valor predeterminado. Una etapa que nunca se ha cambiado sigue lo que indique tu código.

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

Esto imprime todas las etapas. Las que tu código omite aparecen desactivadas, cada una justo después de la etapa integrada que la precede en el orden predeterminado:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Si no hay nada almacenado, las etapas configuradas se ejecutan en su orden.
- Un orden almacenado se conserva. Una etapa añadida más tarde se coloca después de la etapa que la precede en el orden predeterminado; una etapa que ya no existe se omite y aparece en `layout.Unknown()`.
- Una etapa que figura en `pipeline.disabled` está desactivada y una que figura en `pipeline.enabled` está activada; cualquier otra está activada si tu código la configura.

Lee los valores almacenados en un `pipeline.Stored` con el getter `Strings` de tus ajustes y construye el pipeline a partir de las etapas activadas:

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

Si hay activada una etapa que tu código no construyó (una integrada que quedó fuera de `configured`), también tienes que construirla ahí; `entry.TypeName` indica cuál es. `layout.Reset()` devuelve la disposición que define tu código por sí solo, y `layout.ToSettings()`, los ajustes que almacenan una disposición.

## La comprobación del orden {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` evalúa un orden antes de que se almacene. Un orden con un error debe rechazarse; una advertencia se muestra y se deja pasar. Solo se evalúan las etapas que declaran lo que son ([`inspection.DescribedStage`](extending.md#describing-your-stage)).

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

Algunas reglas se aplican a cualquier etapa, según lo que esta declara que hace:

| Hallazgo | Tipo | Motivo |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: una etapa que puede permitir se ejecuta por debajo de un filtro | Error para las etapas propias de Shieldon; advertencia para un componente o una etapa tuya | Antes de dejar pasar al visitante, el filtro ya lo ha contado y puede haberlo desafiado. |
| `deny_after_filter`: una etapa que deniega o desafía (que no es un filtro y no puede permitir) se ejecuta por debajo de un filtro | Advertencia | La petición se cuenta primero, y el filtro puede desafiarla o bloquearla antes que la etapa. |
| `costly_before_cheap`: una consulta DNS que no puede permitir se ejecuta antes que una etapa más barata que deniega | Advertencia | La petición que la etapa barata denegaría cuesta una consulta. |
| `nothing_enabled`: todas las etapas están desactivadas | Advertencia | Todas las peticiones pasan. |

Otras protegen, por su id, lo que un administrador espera de las etapas propias de Shieldon:

| Hallazgo | Tipo | Motivo |
|---|---|---|
| `manual_rules_shadowed`: las reglas almacenadas (`rule_list`) se ejecutan por debajo de una etapa que bloquea (que no es un filtro) distinta de la regla de IP | Error | Una dirección permitida puede quedar bloqueada de todos modos. |
| `bans_skipped`, `custom_bans_skipped`: una etapa que puede permitir, distinta de la regla de IP, se ejecuta por encima de las reglas almacenadas | Error para los rastreadores de confianza; advertencia para un componente o una etapa tuya | Quien entra gracias a ella se salta los bloqueos manuales y temporales. |
| `allow_list_shadowed`: la regla de IP (`ip`) se ejecuta por debajo de una etapa que bloquea, distinta de las reglas almacenadas | Error | Su lista de permitidos deja de prevalecer. |
| `bans_over_allow_list`: las reglas almacenadas se ejecutan por encima de la regla de IP | Advertencia | Un bloqueo prevalece sobre la lista de permitidos por IP. |
| `custom_allow_before_ip`: un componente o una etapa tuya que puede permitir se ejecuta por encima de la regla de IP | Advertencia | Quien entra gracias a ella se salta la lista de denegados por IP. |
| `crawlers_blocked`: una etapa que bloquea (que no es un filtro), distinta de la regla de IP, de las reglas almacenadas y de una etapa que solicita bloqueos, se ejecuta por encima de los rastreadores de confianza | Advertencia | Un motor de búsqueda auténtico que coincida con ella queda bloqueado antes de verificarse. |
| `ban_before_allow`: una etapa que solicita bloqueos (el honeypot, las sondas de escáner) se ejecuta por encima de una etapa que puede permitir, distinta de la regla de IP y de las reglas almacenadas | Advertencia | Quien esa otra etapa dejaría entrar, como un rastreador de confianza, queda bloqueado. |
| `session_limit_unguarded`: el límite de visitantes en línea se ejecuta sin el filtro de frecuencia por encima | Advertencia | Un bot que descarta su cookie ocupa una plaza nueva en cada petición. |
| `stored_rules_off`: las reglas almacenadas están desactivadas mientras los bloqueos temporales están activados | Advertencia | Los bloqueos se guardan, pero nada actúa sobre ellos. |

Las advertencias que relajan el firewall (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`) devuelven `NeedsConfirmation()` en su `enums.OrderProblem`: el panel PHP vuelve a pedir la contraseña antes de guardarlas, y tu página de administración también debería pedir una confirmación.

Por tanto, mantén el [honeypot](honeypot.md) y las [sondas de escáner](scanner-probes.md#hits-that-do-not-ban) por debajo de la regla de IP, las reglas almacenadas y los rastreadores de confianza, que es donde están por defecto.

## Guardar un orden {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` evalúa el nuevo orden, lo almacena mediante un `actions.UpdateSettings` ([Configuración](configuration.md#run-time-settings)) y devuelve la disposición que pasa a estar en vigor junto con las advertencias. Un orden con un error devuelve un `*pipeline.RefusedError` que enumera todos los hallazgos; uno que no nombra cada etapa exactamente una vez devuelve un error que envuelve `pipeline.ErrInvalidArgument`. La acción emite `events.SettingsUpdated`, de modo que un listener tuyo puede reconstruir el pipeline.

Si dos personas guardan a la vez, entre las dos podrían almacenar algo que ninguna de las comprobaciones permitiría por separado: ejecuta `Arrange` bajo un cerrojo propio (de base de datos o de Redis) cuando varios administradores o servidores puedan guardar al mismo tiempo.

## Componentes creados sin código {#components-built-without-code}

Un componente es una etapa construida a partir de datos: un nombre, para qué sirve, entre una y 20 condiciones, si una petición debe cumplirlas todas o basta con cualquiera, y qué hacer con ella (permitir, denegar o desafiar). Una condición examina la ruta, el método, una cabecera (se envía, es igual a, contiene), el agente de usuario (contiene, es igual a) o la dirección (dentro de un rango IPv4 o IPv6), y puede negarse.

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

- `components.FromValues` lee un componente a partir de JSON decodificado, tal como lo envía un formulario de administración, y devuelve un `*components.InvalidComponentError` que indica el campo erróneo (`conditions.2.value`).
- Guarda los componentes en un almacén propio que implemente `components.Repository`; el módulo no incluye ninguna tabla para ellos. Pásalos a `pipeline.Arrange` como tercer argumento, en forma de entradas con `Source: enums.StageSourcePanel` y su `Component`, para que puedan ordenarse, activarse y desactivarse como cualquier otra etapa. Un componente nuevo empieza desactivado.
- Una petición bloqueada por un componente se registra con el motivo `custom_rule` y el nombre del componente como detalle.

### Cómo se compara una ruta {#how-a-path-is-matched}

- La ruta de una petición se lee de dos maneras: tal como la compara un router (`Visitor.RouterPath`) y resuelta (`Visitor.NormalizedPath`), con `//`, `.` y `..` colapsados. Un componente que deniega o desafía coincide cuando sus condiciones se cumplen en cualquiera de las dos lecturas, así que `/x/../admin` sigue bloqueado por una denegación sobre `/admin`; uno que permite solo coincide cuando se cumplen en ambas, así que `/x/../webhooks` no puede aprovecharse de un permiso escrito para `/webhooks`. Una condición de ruta negada sigue la misma regla.
- La ruta de una condición se escribe ya resuelta (se rechazan los escapes `%`, `//`, `.`, `..` y una `/` final).
- «Es igual a» compara la ruta completa; «empieza por» se detiene en un límite de segmento, así que `/webhooks` coincide con `/webhooks` y con `/webhooks/github`, pero no con `/webhooksevil`; el `*` de un patrón representa cualquier secuencia de caracteres, `/` incluida.
- Un método `GET` también coincide con `HEAD`.

No hay expresiones regulares, así que ninguna condición puede volverse lenta; un patrón admite como máximo 8 `*`.

Los componentes no pueden leer la cadena de consulta ni el cuerpo (un `Visitor` no contiene ninguno de los dos). Para todo lo que una condición no pueda expresar, escribe una [etapa propia](extending.md#your-own-stage).

## Probar una petición {#try-a-request}

`pipeline.NewTrial` pasa una petición de ejemplo por una disposición e indica qué etapa la decidiría y por qué:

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

Con una regla de agente de usuario que deniega `curl`, esto imprime `user_agent deny [rule_list]`. Solo se ejecutan las etapas que se comprueban en memoria (las reglas de IP, de agente de usuario y de cabeceras, el honeypot, las sondas y los componentes): se omiten las reglas almacenadas, los rastreadores de confianza, la regla de DNS inverso y los filtros, de modo que una prueba no cuenta, no almacena ni consulta nada. `result.Skipped` enumera las etapas omitidas antes de la decisión, ya que una petición real podría haberse decidido en ellas.

## Consulta también {#see-also}

- [Cómo funciona](how-it-works.md): las etapas y sus veredictos.
- [Extensión](extending.md): etapas propias, que la comprobación del orden evalúa en cuanto se describen a sí mismas.
