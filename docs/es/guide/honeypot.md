# Honeypot {#honeypot}

[Toda la documentación](README.md)

Los escáneres extraen endpoints de API de los scripts de un sitio y los prueban. El honeypot les da algunos que encontrar: URL señuelo que parecen endpoints de pagos, pedidos y cuentas, ocultas en tu JavaScript compilado, y que ninguna persona solicita jamás.

![El honeypot: un TrapGenerator escribe rutas señuelo en shieldon-honeypot.json; tu compilación incluye en tu JavaScript compilado código señuelo que las nombra; a un escáner que solicita un señuelo se le deniega la petición y se le bloquea, mientras que a una petición de navegador entre sitios se le deniega y se registra, pero por defecto no se le bloquea.](../../images/honeypot.svg)

## Configuración {#setting-it-up}

Crea el archivo de trampas una sola vez con `honeypot.TrapGenerator` y guárdalo con `honeypot.TrapFile`. Coloca `checks.HoneypotRule` en el pipeline por debajo de la regla de IP, las reglas almacenadas y los rastreadores de confianza, y proporciona al firewall un `rules.RequestedBans` para almacenar los bloqueos que solicita la etapa:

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

Tu compilación debe incluir las rutas en tus scripts: `traps.Load().Traps()` las enumera (`Load` devuelve nil cuando el archivo falta o no se puede usar, y `Problem()` indica el motivo). El tercer argumento del generador permite rechazar rutas que sirve tu aplicación. Todas las peticiones deben llegar al firewall, tengan ruta definida o no, así que envuelve todo tu router con el [middleware](middleware.md).

## Qué hace una trampa {#what-a-trap-does}

A una petición a una trampa, con cualquier método, se le deniega el acceso y la dirección queda bloqueada durante `BanSeconds` (un día por defecto; nil para un bloqueo permanente, que además se envía a los [firewalls perimetrales](edge-firewalls.md)). Se registra con el motivo `honeypot` y genera una [alerta](alerts.md) `honeypot_ban`.

## Accesos que no bloquean {#hits-that-do-not-ban}

Algunos accesos se deniegan sin bloqueo, para que nadie pueda volver el honeypot contra tus propios visitantes:

- Una petición de navegador que no sea una descarga hecha por el propio script del sitio: solo se bloquean las que llevan `Sec-Fetch-Site` `same-origin` (o `none`), `Sec-Fetch-Dest` `empty`, `Sec-Fetch-Mode` `cors` (o `same-origin`) y no llevan `Sec-Purpose`. Una `<img>` en otro sitio que apunte a una trampa, un enlace a una, y un `<a ping>` o un `<link rel=prefetch>` en el HTML que publican tus usuarios no bloquean a nadie. Una petición sin ninguna de estas cabeceras (escáneres, scripts, clientes de línea de comandos) se bloquea, salvo que envíe `Sec-Purpose`.

  Las cabeceras son la palabra del cliente: un escáner que envía `Sec-Fetch-Site: cross-site` en cada petición se libra del bloqueo (aunque cada petición a una trampa se sigue denegando). `BanCrossSite: true` bloquea también esas peticiones, a costa de exponerse al ataque que evita el comportamiento predeterminado: cualquier página que abran tus visitantes podría poner una trampa en una `<img>` y hacer que los bloqueen. Consulta [Bloquear peticiones hechas para otros sitios](cross-site-bans.md).
- Una dirección interna (loopback, privada, CGNAT). Detrás de un proxy del que no hayas informado al middleware, todos los clientes parecen el proxy; bloquearlo supondría bloquear a todo el mundo. Configura primero tus proxies de confianza.
- Un cliente que se presenta con el agente de usuario de un rastreador que la etapa de rastreadores de confianza no pudo verificar queda bloqueado como máximo 10 minutos (pasa los rastreadores en `Crawlers`, con esa etapa por encima del honeypot).

## Gestión de las trampas {#managing-the-traps}

Para rotar las trampas, escribe un archivo nuevo, vuelve a compilar tu front end y despliega ambos a la vez. La etapa lee un archivo de trampas nuevo o modificado en la siguiente petición. Mantén el archivo junto con tu despliegue, para que todos los servidores tengan las mismas trampas.

## Consulta también {#see-also}

- [Sondas de escáneres](scanner-probes.md): la otra etapa que bloquea a los escáneres.
- [Cómo funciona](how-it-works.md#bans).
