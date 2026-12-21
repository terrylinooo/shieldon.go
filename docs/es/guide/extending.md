# Extensión {#extending}

[Toda la documentación](README.md)

Shieldon está pensado para extenderse en unos pocos puntos bien definidos. Esta página explica cómo escribir una etapa propia y describirla para la comprobación del orden, cómo pedir un bloqueo desde una etapa, cómo añadir un driver de CAPTCHA, cómo añadir ajustes y cómo sustituir los almacenes y los canales de alertas.

## Tu propia etapa {#your-own-stage}

Implementa `inspection.Stage` (un único método, `Inspect`) y pásala a `inspection.NewInspectionPipeline` junto con las demás. Implementa también `inspection.Resettable` si cuenta por visitante, para que un CAPTCHA resuelto reinicie su cuenta. Asigna a sus veredictos `enums.ReasonCustomRule` e indica en el detalle qué regla coincidió: tus registros reciben ambos datos, y los motivos integrados quedan reservados para las etapas integradas.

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

Devuelve `nil, nil` para dejar que decida la siguiente etapa, y un error solo cuando algo haya fallado (un almacén, una consulta, un contexto finalizado): el error detiene el pipeline y el middleware responde con un 503. Cuando ninguna etapa decide, el veredicto del pipeline es `inspection.Undecided()`, cuya acción es permitir: comprueba un veredicto con `IsAllowed()` o con su `Action()`, nunca comparándolo con un veredicto propio. Lee la ruta con `NormalizedPath()` (decodificada y con `//`, `.` y `..` resueltos) para que `/x/../wp-login.php` no pueda colarse.

Una etapa simple aparece con su nombre de tipo (`inspection.TypeName`) en un [layout](rule-components.md), donde puede moverse y desactivarse, y la comprobación del orden nunca la evalúa.

### Describir tu etapa {#describing-your-stage}

Para darle un id, un nombre, una descripción, sus opciones y lo que decide, implementa en su lugar `inspection.DescribedStage`: `Describe` no debe leer su receptor, de modo que una etapa desactivada pueda describirse sin construirla. El id es el nombre que usa un orden guardado (una letra minúscula seguida de letras minúsculas, dígitos, `_`, `.` y `-`, con un máximo de 64 caracteres), así que no lo cambies una vez publicado; la [comprobación del orden](rule-components.md#the-order-check) evalúa la etapa según su tipo, sus veredictos y su coste.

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

Lo que promete la descripción se da por cierto: `Verdicts` enumera todas las acciones que puede devolver `Inspect`, y `enums.StageCostMemory` garantiza que `Inspect` solo lee la petición y no tiene efectos secundarios (ni almacén, ni contador, ni red), porque la [ejecución de prueba (dry run)](rule-components.md#try-a-request) la ejecuta entonces sobre una petición inventada. `Settings` enumera los prefijos de clave de los ajustes que forman sus opciones (añádelos a [tu esquema](#your-own-settings)). `inspection.NewStageDescription` valida una descripción y devuelve el error que provocaría una incorrecta.

### Pedir un bloqueo {#asking-for-a-ban}

Una etapa puede pedir al firewall que bloquee al visitante, como hacen el honeypot y las sondas de escáner: devuelve una denegación con un `inspection.BanRequest` y describe la etapa con `Bans: true` para que la comprobación del orden avise cuando se ejecute por encima de una etapa que deja pasar a los visitantes.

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

`inspection.BanForGood()` aplica un bloqueo permanente. El firewall guarda el bloqueo a través del `rules.RequestedBans` que pasas con `shieldon.WithRequestedBans`; con un almacén de contadores, cuenta las peticiones que espera un bloqueo. Nunca se bloquea una dirección interna. El bloqueo genera una [alerta](alerts.md) como `stage_ban`; un bloqueo permanente se envía a los [firewalls perimetrales](edge-firewalls.md).

## Tu propio CAPTCHA {#your-own-captcha}

Implementa `captcha.Captcha`: `Form(ctx, visitor, options)` devuelve los campos y scripts que van dentro del formulario del desafío, con todos los valores escapados, y `Verify(ctx, visitor, input)` indica si los campos enviados lo resuelven; cualquier error cuenta como fallo, nunca como acierto. No guardes estado entre ambas llamadas, ya que el formulario y la respuesta pueden llegar a servidores distintos. Entrega el driver al middleware como `Options.Captcha`.

Un driver cuyo formulario necesita estilos implementa también `captcha.HasStyles`; el middleware los coloca en el `<head>` de la página con el nonce de CSP (consulta [El middleware](middleware.md#the-pages)). Usa `options.TextOr(key, def)` para sus textos, con claves bajo un prefijo propio, para que una página pueda traducirlos.

## Tus propios ajustes {#your-own-settings}

Añade tus propios ajustes al esquema para que puedan editarse en tiempo de ejecución, validados igual que los de Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` admite un mínimo y un máximo para un entero, un patrón para las cadenas o una lista de opciones.

## Otros almacenes y canales {#other-stores-and-channels}

- Cada almacén es una interfaz: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` y `components.Repository`. Implementa una para guardar ese estado en otro lugar; [Almacenamiento](storage.md) enumera las que se incluyen. `cachestore.NewCounterStore` acepta cualquier `contracts.Cache` (`Get`, `Set` con un TTL, `Delete`), lo que suele dar menos trabajo que un almacén de contadores propio.
- Para otro canal de alertas, implementa `alerts.Sender` y pásalo a `alerts.NewChannels` como un `alerts.Channel{Name: "...", Sender: ...}`; para publicar mediante otro cliente HTTP, implementa `alerts.WebhookPoster`. Consulta [Alertas](alerts.md#channels).
- Los eventos (paquete `events`) se envían a cualquier `contracts.EventDispatcher`; `dispatch.New` es el que se incluye. Consulta [Cómo funciona](how-it-works.md#events).

## Consulta también {#see-also}

- [Cómo funciona](how-it-works.md): el pipeline al que se incorpora tu etapa.
- [Componentes de reglas](rule-components.md): la comprobación del orden y la ejecución de prueba (dry run).
- [Sin el middleware](without-middleware.md): actuar tú mismo según el veredicto.
