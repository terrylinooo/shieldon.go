# Ejecución en varios servidores {#running-on-several-servers}

[Toda la documentación](README.md)

Shieldon funciona igual en un solo proceso que en varios servidores de aplicaciones, máquinas virtuales o contenedores detrás de un balanceador de carga, siempre que compartan el estado que se describe a continuación. Esta página indica dónde reside cada parte del estado, qué debe compartirse y qué falla cuando no se comparte. También explica cómo ejecutar las tareas programadas y cómo confiar en los proxies cuando hay varios servidores.

Un solo proceso no necesita nada de esto, porque allí funcionan los almacenes en memoria ([Almacenamiento](storage.md#in-memory)).

## En resumen {#in-short}

Detrás de un balanceador de carga, todos los servidores deben compartir el almacén de reglas, el almacén de contadores, los secretos del CAPTCHA y el archivo trampa. De lo contrario, cada servidor lleva sus propias cuentas, y un cliente que reparte sus peticiones entre ellos se queda por debajo de los límites. Ejecuta las tareas programadas (limpieza, sincronización perimetral y resúmenes de alertas) en un único servidor.

El middleware no inicia goroutines ni guarda estado propio, y las etapas guardan el suyo en los almacenes que les proporcionas, así que no hace falta compartir nada más.

## Dónde reside cada parte del estado {#what-state-lives-where}

| Estado | Dónde | Compartido mediante |
|---|---|---|
| Reglas (bloqueos, autorizaciones, bloqueos temporales y sus intentos de escalado) | el almacén de reglas, `sqlstore.NewRuleRepository` (`<prefix>rules`) | la base de datos |
| Registros | el almacén de registros, `sqlstore.NewLogRepository` (`<prefix>logs`), si los escribes | la base de datos |
| Ajustes en tiempo de ejecución, el orden de las etapas y sus interruptores | el almacén de ajustes, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | la base de datos; cada servidor debe reconstruir sus etapas cuando cambian |
| Estado de la sincronización perimetral (última ejecución, entradas mantenidas) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | la base de datos |
| Contadores de los filtros (frecuencia, cookie, referer, sesiones), las sondas contadas antes de un bloqueo, los visitantes en línea, los tokens de CAPTCHA usados, el límite de fallos del rompecabezas deslizante, los presupuestos de consultas de los rastreadores de confianza, la protección contra inundaciones de las alertas | el almacén de contadores (`contracts.CounterStore`): `sqlstore.NewCounterStore` o `cachestore.NewCounterStore` | la base de datos o una caché compartida |
| Respuestas DNS de las reglas de rastreadores de confianza y de DNS inverso | `dns.CachedResolver` sobre cualquier `contracts.Cache` | no hace falta nada: con una caché por servidor, simplemente se vuelve a consultar |
| ID de sesión (los filtros de sesión cuentan a partir de él) | tu cookie de sesión; los recuentos están en el almacén de contadores | un ID de sesión que todos los servidores leen de la misma forma |
| Tokens de CAPTCHA | el formulario del visitante, firmado con el secreto del driver | el mismo secreto en todos los servidores |
| Copias escaladas de los fondos del rompecabezas deslizante | en el proceso, y en `SliderOptions.CacheDirectory`, en el disco propio de cada servidor | no hace falta nada: cada servidor decodifica cada imagen una sola vez |
| Archivo trampa del honeypot | el archivo que lee `honeypot.NewTrapFile`, desplegado con la aplicación | el despliegue: todos los servidores reciben el mismo archivo |

Los CAPTCHA de imagen, de prueba de trabajo y de rompecabezas deslizante no guardan nada en una sesión. Sus tokens se firman para la IP del visitante y se marcan como usados en el almacén de contadores, de modo que un servidor solo acepta un token emitido por otro cuando todos los servidores tienen el mismo secreto y el mismo almacén de contadores. reCAPTCHA y Turnstile se verifican con el proveedor.

## Qué debe compartirse {#what-must-be-shared}

- **Una única base de datos** para las reglas, los ajustes y el estado perimetral. Ejecuta `sqlstore.NewSchema(db).Create(ctx)` una vez por versión, desde un paso del despliegue, en lugar de hacerlo desde cada servidor al arrancar.
- **Un único almacén de contadores.** `sqlstore.NewCounterStore` sobre la base de datos compartida es exacto. `cachestore.NewCounterStore` sobre un Redis o un Memcached compartido (mediante un pequeño adaptador de `contracts.Cache`) es más rápido, pero una caché no tiene incremento atómico, así que dos servidores que cuentan a la vez pueden perder alguna cuenta de vez en cuando. `storage/filecache` solo lo comparten los procesos de una misma máquina.
- **El mismo secreto de CAPTCHA** en todos los servidores (`captcha.NewImageCaptcha(secret, ...)` y los demás drivers autoalojados), guardado fuera de tu código.
- **La misma clave de `SecretBox`** (`settings.NewAESGCMBox`) cuando las credenciales perimetrales se guardan en la tabla de ajustes.

## Qué falla cuando no se comparte {#what-breaks-when-it-is-not}

- **Contadores por servidor** (`storage.NewInMemoryCounterStore`, o una caché por servidor). Cada servidor lleva sus propias cuentas. Un atacante que reparte sus peticiones entre N servidores puede enviar N veces el límite antes de que salte un filtro. Además, un token de CAPTCHA ya usado en un servidor se vuelve a aceptar en otro, y cada servidor gasta su propio presupuesto de consultas de rastreadores de confianza.
- **Reglas por servidor** (`storage.NewInMemoryRuleRepository`). Un bloqueo creado en un servidor solo se aplica en ese servidor, y un CAPTCHA resuelto levanta el bloqueo en un único servidor.
- **Un secreto de CAPTCHA distinto en cada servidor.** Un token firmado en un servidor se rechaza en otro, así que un visitante cuya respuesta llega a otro servidor no supera el desafío.
- **Ajustes cambiados sin reconstruir las etapas.** El firewall no guarda ajustes: un servidor que no reconstruye sus etapas cuando cambian los ajustes sigue usando los antiguos. Escucha `events.SettingsUpdated` en el servidor que hizo el cambio y haz que los demás recarguen los ajustes con un temporizador o mediante un mensaje propio.

## Programación de tareas {#scheduling}

Ejecuta cada tarea programada en un único servidor, desde cron, un CronJob de Kubernetes o un mecanismo de elección de líder propio:

- La limpieza (`actions.PruneExpired` y el `Prune` del almacén de contadores SQL), por ejemplo a diario; consulta [Almacenamiento](storage.md#scheduled-clean-up).
- La sincronización perimetral (`edge.Sync` o `actions.SyncEdge`), por ejemplo cada cinco minutos. Ejecuta una sola sincronización a la vez por lista; consulta [Firewalls perimetrales](edge-firewalls.md#running-the-sync).
- Los resúmenes de alertas (`send.Flush(ctx)`), al menos una vez por cada ventana de protección contra inundaciones, construidos de la misma forma que los construyen las peticiones; consulta [Alertas](alerts.md#the-throttle).

## Proxies de confianza detrás de un balanceador de carga y un servicio perimetral {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Detrás de un balanceador de carga, todas las peticiones llegan desde el propio balanceador. Confía en él en `Options.Visitors` con `httpx.NewVisitorFactory` (indicando sus direcciones o subredes). Si además hay delante un servicio perimetral como Cloudflare, usa `httpx.ForEdge`: así el cliente se lee de la cabecera del servicio perimetral y el balanceador de carga se omite al recorrer la cadena de proxies. Un AWS Application Load Balancer no tiene rangos publicados, así que enumera sus subredes. Encontrarás los detalles en [El middleware](middleware.md#behind-a-cdn-or-a-load-balancer).

## Consulta también {#see-also}

- [Almacenamiento](storage.md): los almacenes y sus contratos.
- [Instalación](installation.md#behind-a-cdn-or-a-load-balancer).
