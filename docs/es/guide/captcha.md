# Drivers de CAPTCHA {#captcha-drivers}

[Toda la documentación](README.md)

Un visitante al que se desafía ve una página con un CAPTCHA. Resolverlo levanta su bloqueo temporal y reinicia los contadores de los filtros, de modo que la siguiente petición pasa. Esta página compara los drivers, explica cómo guardan sus tokens los que se alojan en tu propio servidor y trata la prueba de trabajo y el rompecabezas deslizante: qué demuestra cada uno, qué no detiene y cuánto cuesta.

## Elegir un driver {#choosing-a-driver}

Todos los drivers implementan `captcha.Captcha`; pasa uno al [middleware](middleware.md) como `Options.Captcha`.

| Driver | Constructor | Qué hace el visitante | Terceros |
|---|---|---|---|
| Imagen | `captcha.NewImageCaptcha` | Escribe los caracteres de una imagen generada en el servidor. | Ninguno. |
| Prueba de trabajo | `captcha.NewProofOfWorkCaptcha` | Nada: el navegador trabaja un momento y envía el formulario por sí solo. | Ninguno. |
| Rompecabezas deslizante | `captcha.NewSliderCaptcha` | Arrastra una pieza del rompecabezas hasta el hueco de una imagen (o usa las teclas de flecha). | Ninguno. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Marca la casilla de Google, o nada (v3 puntúa en segundo plano). | Google. |
| Turnstile | `captcha.NewTurnstile` | Normalmente nada; decide Cloudflare. | Cloudflare. |

- Los drivers alojados en tu servidor reciben un secreto de al menos 16 bytes (mantenlo fuera de tu código), el almacén de contadores y un reloj, además de unas opciones que parten de `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` o `DefaultSliderOptions()`. Las imágenes se generan con la biblioteca estándar; no hace falta ninguna biblioteca de C ni archivo de fuente.
- reCAPTCHA y Turnstile reciben tus claves de sitio y secreta, y un `contracts.FormPoster` que verifica la respuesta con el proveedor: `captcha.NewHTTPFormPoster(nil)` envía la petición con un tiempo de espera de 5 segundos y no sigue redirecciones; pasa tu propio `*http.Client` para cambiar cualquiera de las dos cosas.
- Con reCAPTCHA v3, un visitante con una puntuación inferior a `MinScore` (0,5) no tiene ningún rompecabezas al que recurrir y sigue fallando hasta que caduca el bloqueo, así que no confíes solo en él para páginas a las que la gente deba poder llegar.
- Tu Content-Security-Policy debe permitir los scripts de los proveedores; pasa el nonce de la página en `captcha.FormOptions.Nonce` (la opción `FormOptions` del middleware).

Un driver propio implementa `captcha.Captcha`: `Form` devuelve los campos que se insertan en el formulario y `Verify` comprueba los que se envían. Implementa también `captcha.HasStyles` si necesita una hoja de estilos.

## Tokens de los drivers alojados en tu servidor {#self-hosted-tokens}

Los tres drivers alojados en tu servidor no guardan ninguna sesión: el formulario lleva un token vinculado a la IP del visitante, válido para un solo intento, que se consume en el almacén de contadores y se firma con el secreto que proporcionas. Con varios servidores, todos necesitan el mismo secreto y el mismo almacén de contadores; consulta [Almacenamiento](storage.md). Los tokens y las respuestas se comparan en tiempo constante.

## Prueba de trabajo {#proof-of-work}

La prueba de trabajo sigue el espíritu de [ALTCHA](https://altcha.org/): la página publica el SHA-256 de una sal aleatoria y un número secreto, y un script en el navegador prueba números hasta dar con él y después envía el formulario; el servidor comprueba la respuesta con un solo hash. El script va incrustado en la página, también en las páginas HTTP; no hay ningún archivo externo, cookie ni rastreo.

- Lo que demuestra es que el cliente ejecuta JavaScript; consumir CPU no es el objetivo. Un resolvedor automatizado (la misma búsqueda en código nativo) paga unos pocos milisegundos por token, y resolverlo levanta el desafío y reinicia los contadores, de modo que a un cliente así solo lo frena un límite de tasa sobre las respuestas; el escalado tampoco lo detecta. Para detener a los scrapers, usa el CAPTCHA de imagen, Turnstile o reCAPTCHA.
- `MaxNumber` fija la dificultad: la cantidad máxima de números que prueba el navegador (de 1.000 a 10.000.000). En el peor caso con el valor predeterminado, 250.000: unos 0,3 segundos en Chrome de escritorio, de 1 a 1,5 segundos en un móvil de gama media y unos 3 en uno antiguo de gama baja; la media es la mitad. Duplicar `MaxNumber` duplica todos los tiempos.
- Con una Content-Security-Policy, la página debe pasar su nonce o el script queda bloqueado. El CAPTCHA de imagen no necesita ningún script.

## Rompecabezas deslizante {#slider-puzzle}

El rompecabezas deslizante sigue la interacción de [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha): se recorta de una imagen un hueco con forma de pieza de puzle, y el visitante arrastra la pieza hasta él con el ratón, el dedo o un lápiz, o la mueve con las teclas de flecha y pulsa Intro o el botón.

### Qué no detiene {#what-it-does-not-stop}

Su ventaja frente al CAPTCHA de imagen es la facilidad de uso en pantallas táctiles, nada más:

- **Adivinar a ciegas**. Un script que nunca mira la imagen y envía cualquier x a su alcance acierta en (2 × tolerancia + 1) / posiciones de sus intentos: alrededor del 5 % con los valores predeterminados. El constructor rechaza opciones por encima del 6 %.
- **Encontrar el hueco**. Está a la vista en la imagen. La búsqueda por plantillas, la detección de bordes o un modelo de visión lo encuentran.
- **Arrastres simulados**. Las comprobaciones del arrastre (al menos `MinDuration` ms; una trayectoria del puntero que no sea una línea perfectamente recta a velocidad constante) las realiza el navegador del visitante, así que un bot puede enviar lo que sea necesario para superarlas.

### El límite de fallos {#the-miss-limit}

Lo que frena a un script es el **límite de fallos**: tras `MaxMisses` respuestas incorrectas (3), un cliente, contado igual que lo cuentan los filtros (una dirección IPv4 o una red IPv6 de `IPv6Prefix` bits), espera hasta `MissWindow` segundos (600) y su formulario indica cuántos minutos. Solo cuentan las respuestas con un token auténtico, así que nadie puede bloquear a otra dirección.

El coste: **todos los que están detrás de una misma dirección son un único cliente**. Los visitantes detrás del NAT de un operador, en una oficina o en el /64 de un centro educativo la comparten; cuando uno de ellos falla tres veces, todos los visitantes desafiados allí tienen que esperar. Aumenta `MaxMisses`, acorta `MissWindow`, pon `MaxMisses` a 0 para desactivar el límite o elige otro driver para un sitio con muchos visitantes detrás de direcciones compartidas.

### Tamaño, imágenes y coste {#size-pictures-and-cost}

La imagen mide `Width` por `Height` (320 por 160) y la pieza `PieceSize` (50). Cada formulario genera dos imágenes, incrustadas como URI `data:` (una página de unos 30 KB). `Backgrounds` admite imágenes propias (rutas a archivos JPEG, PNG o GIF), que se recortan para ajustarse. El primer uso de una imagen grande la decodifica; se guarda una copia escalada al doble del tamaño del rompecabezas en el proceso y, con `CacheDirectory`, en disco para otros procesos.

### Estilos y accesibilidad {#styles-and-accessibility}

El rompecabezas deslizante implementa `captcha.HasStyles`: el middleware inserta `Styles()` en el `<head>` de la página (`middleware.Page.Styles`); una página propia debe hacer lo mismo. El tirador es un `role="slider"` con su valor, y sus instrucciones de teclado se leen en voz alta cuando recibe el foco. Un visitante que no puede ver la imagen no puede resolverlo: ofrece un enlace de contacto en tu página de desafío, u otro driver.

## Consulta también {#see-also}

- [Cómo funciona](how-it-works.md#bans): el bloqueo temporal que levanta un CAPTCHA.
- [El middleware](middleware.md#the-pages): la página de desafío.
