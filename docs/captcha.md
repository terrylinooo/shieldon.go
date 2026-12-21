# CAPTCHA drivers

[All documentation](README.md)

A challenged visitor sees a page with a CAPTCHA. Solving it lifts their
temporary ban and starts the filter counts over, so the next request goes
through. This page compares the drivers, explains how the self-hosted
ones keep their tokens, and covers proof of work and the slider puzzle:
what each proves, what it does not stop, and what it costs.

## Choosing a driver

Every driver implements `captcha.Captcha`; give one to the
[middleware](middleware.md) as `Options.Captcha`.

| Driver | Constructor | What the visitor does | Third party |
|---|---|---|---|
| Image | `captcha.NewImageCaptcha` | Types the characters of an image drawn on the server. | None. |
| Proof of work | `captcha.NewProofOfWorkCaptcha` | Nothing: the browser works for a moment and submits the form itself. | None. |
| Slider puzzle | `captcha.NewSliderCaptcha` | Drags a puzzle piece into the gap of a picture (or uses the arrow keys). | None. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Ticks Google's checkbox, or nothing (v3 scores in the background). | Google. |
| Turnstile | `captcha.NewTurnstile` | Usually nothing; Cloudflare decides. | Cloudflare. |

- The self-hosted drivers take a secret of at least 16 bytes (keep it out
  of your code), the counter store and a clock, and options that start
  from `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` or
  `DefaultSliderOptions()`. The images are drawn with the standard
  library; no C library or font file is needed.
- reCAPTCHA and Turnstile take your site and secret keys and a
  `contracts.FormPoster` that verifies the answer with the provider:
  `captcha.NewHTTPFormPoster(nil)` posts with a 5-second timeout and
  follows no redirects; pass your own `*http.Client` to change either.
- With reCAPTCHA v3, a visitor scored under `MinScore` (0.5) has no
  puzzle to fall back on and keeps failing until the ban expires, so do
  not rely on it alone for pages people must reach.
- The providers' scripts must be allowed by your
  Content-Security-Policy; pass the page's nonce in
  `captcha.FormOptions.Nonce` (the middleware's `FormOptions` option).

A driver of your own implements `captcha.Captcha`: `Form` returns the
fields to put in the form, `Verify` checks the posted ones. Implement
`captcha.HasStyles` too if it needs a stylesheet.

## Self-hosted tokens

The three self-hosted drivers keep no session: the form carries a token
bound to the visitor's IP, good for one try and spent in the counter
store, signed with the secret you give. On several servers, each needs
the same secret and the same counter store; see [Storage](storage.md).
Tokens and answers are compared in constant time.

## Proof of work

Proof of work is in the spirit of [ALTCHA](https://altcha.org/): the page
publishes the SHA-256 of a random salt and a secret number, and a script
in the browser tries numbers until it finds it, then submits the form;
the server checks the answer with one hash. The script is inlined in the
page, on HTTP pages too; there is no external file, cookie or tracking.

- What it proves is that the client runs JavaScript; burning CPU is not
  the point. A scripted solver (the same search in native code) pays a
  few milliseconds per token, and solving lifts the challenge and starts
  the counts over, so such a client is held back only by a rate limit on
  the answers; escalation does not catch it either. To stop scrapers,
  use the image CAPTCHA, Turnstile or reCAPTCHA.
- `MaxNumber` sets the difficulty, the most numbers the browser tries
  (1,000 to 10,000,000). Worst case at the default, 250,000: about 0.3
  seconds in desktop Chrome, 1 to 1.5 seconds on a mid-range phone and
  about 3 on an old low-end one; the average is half of that. Doubling
  `MaxNumber` doubles every time.
- With a Content-Security-Policy, the page must pass its nonce or the
  script is blocked. The image CAPTCHA needs no script.

## Slider puzzle

The slider puzzle follows the interaction of
[rc-slider-captcha](https://github.com/caijf/rc-slider-captcha): a
jigsaw-shaped gap is cut out of a picture, and the visitor drags the
piece into it with a mouse, a finger or a pen, or moves it with the arrow
keys and presses Enter or the button.

### What it does not stop

Its upside over the image CAPTCHA is usability on touch screens, nothing
more:

- **Blind guessing.** A script that never looks at the picture, posting
  any x within reach, passes (2 × tolerance + 1) / positions of its
  tries: about 5% at the defaults. The constructor refuses options above
  6%.
- **Finding the gap.** It is plainly visible in the picture. Template
  matching, edge detection or a vision model find it.
- **Faked drags.** The drag checks (at least `MinDuration` ms; a pointer
  trail that is not a ruler-straight line at an even speed) are made by
  the visitor's browser, so a bot can send whatever passes.

### The miss limit

What holds a script back is the **miss limit**: after `MaxMisses` wrong
answers (3) a client, counted as the filters count it (an IPv4 address,
or an IPv6 network of `IPv6Prefix` bits), waits up to `MissWindow`
seconds (600) and its form says how many minutes. Only answers with an
authentic token count, so nobody can lock out another address.

The cost: **everyone behind one address is one client.** Visitors on a
carrier's NAT, in an office or on a school's /64 share it; when one of
them misses three times, every visitor challenged there waits. Raise
`MaxMisses`, shorten `MissWindow`, set `MaxMisses` to 0 to turn the limit
off, or choose another driver for a site with many visitors behind
shared addresses.

### Size, pictures and cost

The picture is `Width` by `Height` (320 by 160) and the piece
`PieceSize` (50). Each form draws two images, inlined as `data:` URIs
(a page of about 30 KB). `Backgrounds` takes pictures of your own
(paths to JPEG, PNG or GIF files), cropped to fit. The first use of a
large one decodes it; a copy scaled to twice the puzzle is kept in the
process and, with `CacheDirectory`, on disk for other processes.

### Styles and accessibility

The slider implements `captcha.HasStyles`: the middleware puts
`Styles()` in the page's `<head>` (`middleware.Page.Styles`); a page of
your own must do the same. The handle is a `role="slider"` with its
value, and its keyboard instructions are read out when it gets focus. A
visitor who cannot see the picture cannot solve it: offer a contact link
on your challenge page, or another driver.

## See also

- [How it works](how-it-works.md#bans): the temporary ban a CAPTCHA lifts.
- [The middleware](middleware.md#the-pages): the challenge page.
