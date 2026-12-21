# Bloquear peticiones realizadas para otros sitios {#ban-requests-made-for-other-sites}

[Toda la documentación](README.md)

El [honeypot](honeypot.md) y las [sondas de escáneres](scanner-probes.md) bloquean a un cliente por solicitar una URL que ningún visitante de tu sitio pide. Esta página explica por qué una petición que un navegador realizó para otro sitio se deniega pero, por defecto, no se bloquea; qué atrapa el ajuste que también bloquea esas peticiones, y qué coste tiene.

## El riesgo {#the-risk}

Ambas URL son públicas, así que cualquiera puede incluir una en una página: un `<img src="https://your-site/.env">` en un foro hace que el navegador de cada lector la solicite, desde la dirección del lector. Bloquear esas peticiones permitiría que cualquier página bloqueara a tus visitantes.

## Qué envían los navegadores {#what-browsers-send}

Los navegadores indican de dónde procede una petición en `Sec-Fetch-Site`:

| Valor | Petición |
|---|---|
| `same-origin` | Desde tus propias páginas. |
| `none` | Una dirección escrita a mano o un marcador. |
| `same-site` | Desde otro origen del mismo sitio (un subdominio hermano). |
| `cross-site` | Desde cualquier otro sitio. |

Por defecto, una petición realizada para otro sitio u origen (`cross-site` o `same-site`) se deniega y se registra, pero no bloquea a nadie. Cada etapa tiene un ajuste para bloquear también esas peticiones: `BanCrossSite` en `checks.HoneypotConfig` y en `checks.ProbeConfig` (los ajustes en tiempo de ejecución `honeypot.ban_cross_site` y `probes.ban_cross_site`), ambos a false por defecto:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## El ajuste {#the-switch}

- **Desactivado** (el valor por defecto): nadie puede conseguir que se bloquee a tus visitantes incrustando la URL. Sin embargo, la cabecera es lo que declara el cliente, de modo que un escáner que envía `Sec-Fetch-Site: cross-site` en cada petición se deniega cada vez y nunca se bloquea.
- **Activado**: esos escáneres se bloquean, y también cualquier visitante cuyo navegador haya sido inducido por una página a solicitar la URL (una imagen, un ping de enlace, una precarga, un enlace seguido), en cualquier sitio, mientras esa página siga publicada.

El ajuste solo atrapa a un escáner ingenuo que falsifica `cross-site`. Uno que envía lo mismo que una dirección escrita a mano (`Sec-Fetch-Site: none` con `Sec-Fetch-Dest: document`) se deniega y se registra cada vez, pero nunca se bloquea, sea cual sea el valor del ajuste: una persona que pega la URL envía las mismas cabeceras.

## Por qué hay dos ajustes {#why-there-are-two-switches}

Los ajustes son independientes porque lo que está en juego también lo es. La ruta de una sonda la conoce todo el mundo, así que cualquier página puede incrustarla. Una trampa del honeypot está oculta en tus scripts, y una página tendría que leer antes tu bundle para encontrarla; activar el ajuste del honeypot cuesta menos. Deja desactivado el ajuste de las sondas salvo que esos escáneres te preocupen más que ese riesgo.

Un navegador demasiado antiguo para enviar `Sec-Fetch-*` (Safari anterior a 2023) se bloquea en cualquier caso, como un escáner.

## Consulta también {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): los demás accesos que el honeypot deniega sin bloqueo.
- [Sondas de escáneres](scanner-probes.md#hits-that-do-not-ban).
