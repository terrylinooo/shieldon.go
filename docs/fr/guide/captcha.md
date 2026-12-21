# Pilotes CAPTCHA {#captcha-drivers}

[Toute la documentation](README.md)

Un visiteur à qui l'on soumet un défi voit une page avec un CAPTCHA. Le résoudre lève son bannissement temporaire et remet à zéro les compteurs des filtres, de sorte que la requête suivante passe. Cette page compare les pilotes, explique comment les pilotes auto-hébergés conservent leurs jetons, et présente la preuve de travail et le puzzle à glissière : ce que chacun prouve, ce qu'il n'arrête pas et ce qu'il coûte.

## Choisir un pilote {#choosing-a-driver}

Chaque pilote implémente `captcha.Captcha` ; transmettez-en un au [middleware](middleware.md) via `Options.Captcha`.

| Pilote | Constructeur | Ce que fait le visiteur | Tiers |
|---|---|---|---|
| Image | `captcha.NewImageCaptcha` | Il saisit les caractères d'une image dessinée sur le serveur. | Aucun. |
| Preuve de travail | `captcha.NewProofOfWorkCaptcha` | Rien : le navigateur calcule un instant puis soumet lui-même le formulaire. | Aucun. |
| Puzzle à glissière | `captcha.NewSliderCaptcha` | Il fait glisser une pièce de puzzle dans l'encoche d'une image (ou utilise les touches fléchées). | Aucun. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Il coche la case de Google, ou rien du tout (v3 attribue un score en arrière-plan). | Google. |
| Turnstile | `captcha.NewTurnstile` | Généralement rien ; Cloudflare décide. | Cloudflare. |

- Les pilotes auto-hébergés prennent un secret d'au moins 16 octets (à tenir hors de votre code), le dépôt de compteurs et une horloge, ainsi que des options qui partent de `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` ou `DefaultSliderOptions()`. Les images sont dessinées avec la bibliothèque standard ; aucune bibliothèque C ni aucun fichier de police n'est nécessaire.
- reCAPTCHA et Turnstile prennent vos clés de site et secrète, ainsi qu'un `contracts.FormPoster` qui vérifie la réponse auprès du fournisseur : `captcha.NewHTTPFormPoster(nil)` envoie la requête avec un délai d'expiration de 5 secondes et ne suit aucune redirection ; transmettez votre propre `*http.Client` pour modifier l'un ou l'autre.
- Avec reCAPTCHA v3, un visiteur dont le score est inférieur à `MinScore` (0,5) n'a aucun puzzle de repli et échoue sans cesse jusqu'à l'expiration du bannissement ; ne vous y fiez donc pas seul pour des pages que les gens doivent pouvoir atteindre.
- Les scripts des fournisseurs doivent être autorisés par votre Content-Security-Policy ; transmettez le nonce de la page dans `captcha.FormOptions.Nonce` (l'option `FormOptions` du middleware).

Un pilote de votre cru implémente `captcha.Captcha` : `Form` renvoie les champs à placer dans le formulaire, `Verify` contrôle ceux qui ont été envoyés. Implémentez aussi `captcha.HasStyles` s'il a besoin d'une feuille de style.

## Jetons auto-hébergés {#self-hosted-tokens}

Les trois pilotes auto-hébergés ne conservent aucune session : le formulaire transporte un jeton lié à l'adresse IP du visiteur, valable pour une seule tentative, consommé dans le dépôt de compteurs et signé avec le secret que vous fournissez. Sur plusieurs serveurs, chacun a besoin du même secret et du même dépôt de compteurs ; voir [Stockage](storage.md). Les jetons et les réponses sont comparés en temps constant.

## Preuve de travail {#proof-of-work}

La preuve de travail s'inspire d'[ALTCHA](https://altcha.org/) : la page publie le SHA-256 d'un sel aléatoire et d'un nombre secret, puis un script dans le navigateur essaie des nombres jusqu'à le trouver avant de soumettre le formulaire ; le serveur vérifie la réponse avec un seul hachage. Le script est intégré à la page, y compris sur les pages HTTP ; il n'y a ni fichier externe, ni cookie, ni pistage.

- Ce qu'elle prouve, c'est que le client exécute du JavaScript ; consommer du CPU n'est pas le but. Un solveur automatisé (la même recherche en code natif) paie quelques millisecondes par jeton, et la résolution lève le défi et remet les compteurs à zéro : un tel client n'est donc freiné que par une limitation de débit sur les réponses ; l'escalade ne l'attrape pas non plus. Pour arrêter les scrapers, utilisez le CAPTCHA image, Turnstile ou reCAPTCHA.
- `MaxNumber` règle la difficulté, c'est-à-dire le nombre maximal de nombres que le navigateur essaie (de 1 000 à 10 000 000). Dans le pire des cas avec la valeur par défaut, 250 000 : environ 0,3 seconde dans Chrome sur ordinateur, 1 à 1,5 seconde sur un téléphone de milieu de gamme et environ 3 sur un vieil appareil d'entrée de gamme ; la moyenne en est la moitié. Doubler `MaxNumber` double chacune de ces durées.
- Avec une Content-Security-Policy, la page doit transmettre son nonce, sans quoi le script est bloqué. Le CAPTCHA image ne nécessite aucun script.

## Puzzle à glissière {#slider-puzzle}

Le puzzle à glissière reprend l'interaction de [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha) : une encoche en forme de pièce de puzzle est découpée dans une image, et le visiteur y fait glisser la pièce avec une souris, un doigt ou un stylet, ou la déplace avec les touches fléchées avant d'appuyer sur Entrée ou sur le bouton.

### Ce qu'il n'arrête pas {#what-it-does-not-stop}

Son avantage sur le CAPTCHA image est son ergonomie sur les écrans tactiles, rien de plus :

- **Les essais à l'aveugle**. Un script qui ne regarde jamais l'image et envoie n'importe quel x à sa portée réussit (2 × tolérance + 1) / positions de ses tentatives : environ 5 % avec les valeurs par défaut. Le constructeur refuse les options au-delà de 6 %.
- **La détection de l'encoche**. Elle est bien visible dans l'image. La correspondance de modèles, la détection de contours ou un modèle de vision la trouvent.
- **Les glissements simulés**. Les vérifications du glissement (au moins `MinDuration` ms ; une trajectoire du pointeur qui n'est pas une ligne parfaitement droite parcourue à vitesse constante) sont effectuées par le navigateur du visiteur : un robot peut donc envoyer tout ce qui passe.

### La limite d'échecs {#the-miss-limit}

Ce qui freine un script, c'est la **limite d'échecs** : après `MaxMisses` mauvaises réponses (3), un client, compté comme le comptent les filtres (une adresse IPv4, ou un réseau IPv6 de `IPv6Prefix` bits), attend jusqu'à `MissWindow` secondes (600) et son formulaire indique combien de minutes. Seules les réponses portant un jeton authentique sont comptées, si bien que personne ne peut bloquer une autre adresse.

Le prix à payer : **tous ceux qui se trouvent derrière une même adresse forment un seul client**. Les visiteurs derrière le NAT d'un opérateur mobile, dans un bureau ou sur le /64 d'une école la partagent ; dès que l'un d'eux échoue trois fois, tous les visiteurs soumis à un défi depuis cette adresse attendent. Augmentez `MaxMisses`, raccourcissez `MissWindow`, réglez `MaxMisses` sur 0 pour désactiver la limite, ou choisissez un autre pilote pour un site dont de nombreux visiteurs se trouvent derrière des adresses partagées.

### Taille, images et coût {#size-pictures-and-cost}

L'image mesure `Width` sur `Height` (320 sur 160) et la pièce `PieceSize` (50). Chaque formulaire dessine deux images, intégrées sous forme d'URI `data:` (une page d'environ 30 Ko). `Backgrounds` accepte vos propres images (chemins vers des fichiers JPEG, PNG ou GIF), recadrées pour s'ajuster. La première utilisation d'une grande image la décode ; une copie mise à l'échelle au double de la taille du puzzle est conservée dans le processus et, avec `CacheDirectory`, sur disque pour les autres processus.

### Styles et accessibilité {#styles-and-accessibility}

Le puzzle à glissière implémente `captcha.HasStyles` : le middleware place `Styles()` dans le `<head>` de la page (`middleware.Page.Styles`) ; une page de votre cru doit faire de même. La poignée est un `role="slider"` doté de sa valeur, et ses instructions clavier sont lues lorsqu'elle reçoit le focus. Un visiteur qui ne peut pas voir l'image ne peut pas résoudre le puzzle : proposez un lien de contact sur votre page de défi, ou un autre pilote.

## Voir aussi {#see-also}

- [Comment ça fonctionne](how-it-works.md#bans) : le bannissement temporaire qu'un CAPTCHA lève.
- [Le middleware](middleware.md#the-pages) : la page de défi.
