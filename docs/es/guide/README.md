# Documentación de Shieldon for Go {#shieldon-for-go-documentation}

Las guías para instalar, configurar y poner en marcha Shieldon for Go, un firewall de aplicaciones web para aplicaciones Go: un middleware de `net/http` sin dependencias fuera de la biblioteca estándar. Empieza por [Instalación](installation.md) y [Cómo funciona](how-it-works.md); el resto puede leerse en cualquier orden. La portada del proyecto es el [README](../../../readmes/README.es.md), y la referencia de la API está en [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Este módulo es la versión para Go del Core del proyecto PHP, la parte de Shieldon 3.x independiente del framework. El panel de administración, la API REST, el servidor MCP y los comandos de Artisan del proyecto PHP pertenecen a su integración con Laravel y no se han portado; las acciones y los ajustes a los que llaman, sí.

## Primeros pasos {#getting-started}

| Documento | Qué cubre |
|---|---|
| [Instalación](installation.md) | Requisitos, el módulo, las tablas, cómo envolver tu router, la dirección del cliente detrás de un CDN o un balanceador de carga, la limpieza programada y la actualización. |
| [Cómo funciona](how-it-works.md) | Los términos, el pipeline de inspección, los veredictos, las reglas, los filtros, los bloqueos y los eventos. |
| [Configuración](configuration.md) | Las opciones de cada etapa y sus valores predeterminados, los ajustes en tiempo de ejecución, las acciones, y las páginas y sus traducciones. |
| [El middleware](middleware.md) | Sus opciones, las sesiones, las páginas, fallar de forma segura (fail-closed) o permisiva (fail-open) y las alertas después de la respuesta. |
| [Frameworks](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin y Fiber. |

## Protección {#protection}

| Documento | Qué cubre |
|---|---|
| [Componentes de reglas](rule-components.md) | Ordenar las etapas y activarlas o desactivarlas en tiempo de ejecución, la comprobación del orden, los componentes creados sin código y cómo probar una petición. |
| [Honeypot](honeypot.md) | URL señuelo ocultas en tu JavaScript que bloquean a quien solicite alguna. |
| [Sondas de escáneres](scanner-probes.md) | Denegar las rutas que prueban los escáneres de vulnerabilidades y bloquear a quienes insisten. |
| [Bloquear peticiones hechas para otros sitios](cross-site-bans.md) | Por qué no se bloquea por defecto una petición que un navegador hizo para otro sitio, y la opción que permite bloquearla. |
| [La cookie de JavaScript](javascript-cookie.md) | Desafiar a los clientes que no ejecutan JavaScript sin romper los clientes AJAX y de API. |
| [Drivers de CAPTCHA](captcha.md) | Imagen, prueba de trabajo, rompecabezas deslizante, reCAPTCHA y Turnstile: qué demuestra y qué cuesta cada uno. |

## Operación {#operations}

| Documento | Qué cubre |
|---|---|
| [Alertas](alerts.md) | Alertas de bloqueo a Slack, Discord y Telegram, la protección contra inundaciones y el envío después de la respuesta. |
| [Firewalls perimetrales](edge-firewalls.md) | Enviar los bloqueos permanentes a Cloudflare, AWS WAF, Google Cloud Armor o Azure WAF, y leer la dirección del cliente detrás de un servicio perimetral. |
| [Almacenamiento](storage.md) | Los almacenes SQL, en caché y en memoria, y la limpieza programada. |
| [Ejecución en varios servidores](several-servers.md) | Qué estado se guarda en cada sitio y qué deben compartir todos los servidores. |
| [Limitaciones conocidas](known-limitations.md) | Compromisos que conviene conocer. |

## Más allá del middleware {#beyond-the-middleware}

| Documento | Qué cubre |
|---|---|
| [Extensión](extending.md) | Etapas, drivers de CAPTCHA, ajustes y almacenes propios. |
| [Sin el middleware](without-middleware.md) | Actuar tú mismo según el veredicto, en un handler propio, con las alertas, la sincronización perimetral y la limpieza conectadas a mano. |

## La versión para Go {#the-port}

[PORTING.md](../../../PORTING.md) relaciona cada archivo del Core del proyecto PHP con su equivalente en Go y enumera todas las diferencias intencionadas respecto a PHP; [CHANGELOG.md](../../../CHANGELOG.md) enumera los cambios de cada versión. La documentación propia del proyecto PHP, sobre la integración con Laravel y su panel de administración, está en <https://terrylinooo.github.io/shieldon/3.x/>.
