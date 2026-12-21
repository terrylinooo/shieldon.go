# Cómo funciona {#how-it-works}

[Toda la documentación](README.md)

Esta página explica qué hace Shieldon con una petición: los términos que utiliza, las capas, el pipeline de inspección por el que pasa cada petición, los veredictos a los que puede llegar, las reglas y filtros que los emiten y los bloqueos resultantes.

## Términos {#terms}

| Término | Significado |
|---|---|
| Etapa | Un paso del pipeline de inspección: una regla o un filtro (`inspection.Stage`). |
| Regla | Una etapa que decide a partir de la apariencia de la petición (su dirección, agente de usuario, cabeceras, ruta). Paquete `inspection/checks`. |
| Filtro | Una etapa que decide a partir de cómo se comporta el cliente a lo largo del tiempo (sus contadores). Paquete `inspection/filters`. |
| Veredicto | Lo que decide una etapa: permitir, denegar, desafiar o poner en cola (`inspection.Verdict`). |
| Bloqueada | Una petición que recibió cualquier veredicto distinto de permitir. |
| Rastreador de confianza | Un rastreador de buscadores (Google, Bing y otros) verificado mediante DNS. |
| Bloqueo temporal | Un bloqueo que comienza cuando una etapa (normalmente un filtro) desafía a un visitante; termina al cabo de un tiempo o cuando el visitante resuelve el CAPTCHA. |
| Bloqueo permanente | Un bloqueo que nunca termina por sí solo y que un CAPTCHA no puede levantar: un bloqueo escalado, un bloqueo manual sin caducidad o un bloqueo solicitado por una etapa sin caducidad. Estos, junto con los bloqueos manuales con caducidad, se envían a los [firewalls perimetrales](edge-firewalls.md). |
| Bloqueo manual | Un bloqueo creado con `actions.BanIP`, con o sin caducidad. Un CAPTCHA no puede levantarlo. |
| Bloqueo solicitado por una etapa | Un bloqueo que una etapa pide al denegar, como el del honeypot: durante un día por defecto, o sin caducidad. |

## Las capas {#the-layers}

![Capas de Shieldon: las peticiones pasan por la lista de bloqueo perimetral (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) que descarta a los clientes bloqueados, y después por el middleware de firewall y el pipeline de inspección de tu aplicación Go, que devuelve allow, deny 403, challenge CAPTCHA o queue 503; los bloqueos que caducan permanecen en la aplicación, mientras que los bloqueos permanentes (por escalado, desactivado por defecto) y los bloqueos manuales se envían al perímetro.](../../images/layers.svg)

Shieldon se ejecuta dentro de tu aplicación, delante de tus handlers. Un cliente sospechoso recibe un CAPTCHA y un bloqueo temporal; uno que insiste puede ser bloqueado de forma definitiva, y los bloqueos permanentes pueden enviarse a tu [firewall perimetral](edge-firewalls.md), de modo que el cliente se descarta antes de llegar a tus servidores.

## El pipeline de inspección {#the-inspection-pipeline}

![Cómo avanza una petición por el pipeline de inspección: las etapas se ejecutan en orden, primero la regla de IP y las reglas almacenadas, luego los rastreadores de confianza, el honeypot, las sondas de escáneres y el resto de reglas, y después los filtros; la primera etapa que devuelve un veredicto decide; allow deja pasar la petición a la aplicación, deny responde 403, challenge muestra un CAPTCHA e inicia un bloqueo temporal, queue responde 503; una petición que ninguna etapa decide queda permitida.](../../images/pipeline.svg)

Cada petición se convierte en un `inspection.Visitor` (dirección, agente de usuario, cabeceras, sesión, método, ruta), construido por `httpx.VisitorFactory`. El `shieldon.Firewall` lo pasa por el `inspection.InspectionPipeline`: las etapas que hayas construido, en el orden en que las indicaste. La primera etapa que devuelve un veredicto decide; un visitante que supera todas las etapas queda permitido (`Verdict.Undecided()` indica ese caso).

El orden que incluye el proyecto PHP, que es un buen punto de partida:

| Etapa | Constructor | A partir de qué decide |
|---|---|---|
| Regla de IP | `checks.NewIPRule` | Listas de permitidos y denegados por IP (direcciones y rangos CIDR). |
| Lista de reglas | `checks.NewRuleListRule` | Las autorizaciones y bloqueos guardados en el almacén de reglas. |
| Rastreadores de confianza | `checks.NewTrustedBotRule` | Motores de búsqueda, verificados mediante DNS inverso y directo. |
| Honeypot | `checks.NewHoneypotRule` | Una petición a una [URL señuelo](honeypot.md). |
| Sondas de escáneres | `checks.NewProbeRule` | Una ruta que prueban los [escáneres de vulnerabilidades](scanner-probes.md). |
| Agente de usuario | `checks.NewUserAgentRule` | Fragmentos de agentes de usuario a denegar. |
| Cabeceras | `checks.NewHeaderRule` | Valores de cabeceras a denegar y cabeceras que una petición debe incluir. |
| DNS inverso | `checks.NewRDNSRule` | El nombre DNS inverso del cliente. Desactivada en los valores predeterminados de PHP. |
| Frecuencia | `filters.NewFrequencyFilter` | Peticiones por segundo, minuto, hora y día. |
| Cookie | `filters.NewCookieFilter` | Si el cliente ejecutó un script que establece una cookie. |
| Referer | `filters.NewRefererFilter` | Peticiones sin cabecera `Referer`. |
| Sesiones por cliente | `filters.NewMultiSessionFilter` | Sesiones distintas por cliente. |
| Visitantes en línea | `filters.NewSessionLimitFilter` | Visitantes en línea simultáneos. |

Mantén las reglas antes que los filtros: una IP permitida o un rastreador de confianza se salta todas las etapas posteriores a su regla. Una etapa que no construyes no tiene ningún coste. `pipeline.Judge` comprueba una disposición y advierte de los mismos errores de los que advierte el panel de PHP (por ejemplo, una etapa que bloquea colocada por encima de una que permite); consulta [Componentes de reglas](rule-components.md).

## Veredictos {#verdicts}

| Veredicto | Constructor | Qué recibe el visitante del [middleware](middleware.md) |
|---|---|---|
| permitir | `inspection.Allow` | Tu handler. |
| denegar | `inspection.Deny` | Una página 403. |
| desafiar | `inspection.Challenge` | Una página 403 con un [CAPTCHA](captcha.md). Resolverlo levanta el bloqueo temporal del visitante, reinicia sus contadores y lo devuelve a la página que solicitó. |
| poner en cola | `inspection.Queue` | Una página 503 que indica que el sitio está ocupado (el límite de usuarios en línea). |

`Verdict.VisibleContext()` es lo que un visitante puede ver (`retry_after`, una `position` en la cola); `Context()` y `Detail()` pueden describir tus reglas y son solo para tus registros. Comprueba un veredicto con `IsAllowed()`, no comparándolo con un valor propio: una petición que ninguna etapa decide es un permitir cuyo motivo está vacío.

## Reglas {#rules}

- **Regla de IP**: direcciones IPv4 e IPv6 y rangos CIDR. Prevalece la lista de permitidos; `denyAll` deniega a todo el que no esté permitido.
- **Lista de reglas**: las autorizaciones y bloqueos del almacén de reglas (autorizaciones y bloqueos manuales, bloqueos temporales y los bloqueos solicitados por etapas).
- **Rastreadores de confianza**: Google, Bing, Yahoo, Yandex, Facebook y Twitter (`checks.DefaultTrustedBots()`), además de cualquier rastreador que añadas, verificados mediante DNS inverso y directo. Se permite a los rastreadores de confianza; se deniega a los impostores que usan su agente de usuario. Cada resultado se recuerda por dirección, y las direcciones nuevas se verifican dentro de un presupuesto de consultas por cliente y en total, de modo que una avalancha de rastreadores falsos no pueda retener todas las peticiones en consultas DNS. Pásale un `dns.CachedResolver` sobre `dns.SystemResolver`.
- **Honeypot**: bloquea a un cliente que solicita una URL señuelo; consulta [Honeypot](honeypot.md).
- **Sondas de escáneres**: deniega las rutas que prueban los escáneres, como `/.env` o `/wp-login.php`, y bloquea al cliente que insiste; consulta [Sondas de escáneres](scanner-probes.md).
- **Agente de usuario**: fragmentos de agentes de usuario a denegar (por ejemplo, rastreadores de SEO y archivadores) y, opcionalmente, un agente de usuario vacío.
- **Cabeceras**: valores de cabeceras a denegar y cabeceras que todo navegador envía y que una petición debe incluir.
- **DNS inverso**: deniega nombres de host bajo los dominios que indiques y, opcionalmente, clientes sin nombre de host o cuyo nombre de host no resuelve de vuelta. Realiza una consulta DNS por cada dirección nueva sin presupuesto de consultas, así que úsala solo detrás de algo que lo limite, como un CDN o un límite de tasa en el proxy.

## Filtros {#filters}

Los filtros cuentan lo que hace cada cliente y desafían a quien supera un límite:

- **Frecuencia**: peticiones por segundo, minuto, hora y día. Cada límite es un `*int` en `filters.FrequencyConfig`; nil lo desactiva, y `DefaultFrequencyConfig()` no establece ninguno, así que define los que quieras. Los valores predeterminados del proyecto PHP son 5, 60, 1.000 y 5.000.
- **Cookie**: una cookie establecida mediante JavaScript. Imprime `CookieFilter.Script(nonce)` en el `<head>` de tus páginas; se desafía a un cliente que nunca lo ejecuta. Consulta [La cookie de JavaScript](javascript-cookie.md).
- **Referer**: peticiones sin cabecera `Referer`.
- **Sesiones por cliente**: sesiones distintas por cliente (la opción `SessionID` del middleware).
- **Visitantes en línea**: visitantes en línea a la vez. En lugar de un desafío, el visitante que supera el límite se pone en cola (un 503). Los visitantes se cuentan por sesión, por lo que un bot que descarta su cookie de sesión ocupa una plaza nueva en cada petición: mantén el filtro de frecuencia delante.

Un cliente es una dirección IPv4 o una red IPv6 (`/64` por defecto, `IPv6Prefix` en la configuración de cada filtro). Los contadores se guardan en el almacén de contadores, que todos los servidores deben compartir ([Almacenamiento](storage.md)).

## Bloqueos {#bans}

- **Bloqueos temporales** (`rules.NewTemporaryBans`, que se pasa con `shieldon.WithTemporaryBans`). Un visitante al que una etapa desafía queda bloqueado durante los segundos que indiques (una hora en los valores predeterminados de PHP) y ve el CAPTCHA en cada petición hasta que lo resuelve o termina el bloqueo. Sin ellos, el desafío dura solo lo que dure la ventana que se disparó.
- **Escalado** (desactivado por defecto, como en PHP). Pasa `rules.DefaultEscalation()` (o `rules.NewEscalation`) a `checks.NewRuleListRule`: un visitante bloqueado que sigue enviando peticiones en rápida sucesión (10 peticiones, cada una como máximo 5 segundos después de la anterior; una pausa de 1.800 segundos reinicia la cuenta) queda bloqueado de forma permanente. Cuesta una escritura por cada petición de un visitante bloqueado. Actívalo con precaución: las personas reales también lo disparan (alguien que recarga la página del desafío, una aplicación de una sola página que lanza varias peticiones por vista, muchos usuarios detrás de una misma dirección).
- **Bloqueos manuales**: se crean con `actions.BanIP`; un CAPTCHA no puede levantarlos. `actions.UnbanIP` levanta uno y `actions.AllowIP` permite una dirección.
- **Bloqueos solicitados por una etapa**. El [honeypot](honeypot.md) y las [sondas de escáneres](scanner-probes.md) bloquean al cliente por sí mismos; una etapa propia también puede hacerlo devolviendo `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (o `inspection.BanForGood()`). Los guarda el `rules.RequestedBans` que pases con `shieldon.WithRequestedBans`.

Los bloqueos los lee la etapa de lista de reglas. Sin ella, los bloqueos temporales se siguen guardando, pero nada actúa sobre ellos. Los bloqueos permanentes pueden enviarse a los [firewalls perimetrales](edge-firewalls.md).

## Eventos {#events}

El firewall y las acciones emiten eventos (paquete `events`): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` y `EdgeSynced`. Pasa un `dispatch.EventDispatcher` con `shieldon.WithEvents` y escucha con `dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Para llevar un registro de las peticiones bloqueadas como hace el panel de PHP, escríbelas con un `logs.Repository` (el de SQL es `sqlstore.NewLogRepository`) desde un listener como ese.

## Consulta también {#see-also}

- [El middleware](middleware.md) y [Frameworks](frameworks.md).
- [Configuración](configuration.md): ajustes en tiempo de ejecución y acciones.
