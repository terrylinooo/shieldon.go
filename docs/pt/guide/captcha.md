# Drivers de CAPTCHA {#captcha-drivers}

[Toda a documentação](README.md)

Um visitante desafiado vê uma página com um CAPTCHA. Resolvê-lo suspende o banimento temporário e zera as contagens dos filtros, de modo que a próxima requisição passa. Esta página compara os drivers, explica como os auto-hospedados guardam seus tokens e trata da prova de trabalho e do quebra-cabeça deslizante: o que cada um comprova, o que não impede e quanto custa.

## Escolhendo um driver {#choosing-a-driver}

Todo driver implementa `captcha.Captcha`; passe um deles ao [middleware](middleware.md) como `Options.Captcha`.

| Driver | Construtor | O que o visitante faz | Terceiros |
|---|---|---|---|
| Imagem | `captcha.NewImageCaptcha` | Digita os caracteres de uma imagem desenhada no servidor. | Nenhum. |
| Prova de trabalho | `captcha.NewProofOfWorkCaptcha` | Nada: o navegador trabalha por um instante e envia o formulário sozinho. | Nenhum. |
| Quebra-cabeça deslizante | `captcha.NewSliderCaptcha` | Arrasta uma peça de quebra-cabeça até a lacuna de uma imagem (ou usa as setas do teclado). | Nenhum. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Marca a caixa de seleção do Google, ou nada (a v3 atribui uma pontuação em segundo plano). | Google. |
| Turnstile | `captcha.NewTurnstile` | Geralmente nada; a Cloudflare decide. | Cloudflare. |

- Os drivers auto-hospedados recebem um segredo de pelo menos 16 bytes (mantenha-o fora do seu código), o armazenamento de contadores e um relógio, além de opções que partem de `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` ou `DefaultSliderOptions()`. As imagens são desenhadas com a biblioteca padrão; não é preciso nenhuma biblioteca C nem arquivo de fonte.
- O reCAPTCHA e o Turnstile recebem suas chaves de site e secreta e um `contracts.FormPoster` que verifica a resposta com o provedor: `captcha.NewHTTPFormPoster(nil)` faz o envio com um timeout de 5 segundos e não segue redirecionamentos; passe seu próprio `*http.Client` para alterar qualquer um dos dois.
- Com o reCAPTCHA v3, um visitante com pontuação abaixo de `MinScore` (0,5) não tem um quebra-cabeça como alternativa e continua falhando até o banimento expirar; portanto, não dependa apenas dele em páginas que as pessoas precisam acessar.
- Os scripts dos provedores precisam ser permitidos pela sua Content-Security-Policy; passe o nonce da página em `captcha.FormOptions.Nonce` (a opção `FormOptions` do middleware).

Um driver próprio implementa `captcha.Captcha`: `Form` retorna os campos a incluir no formulário e `Verify` confere os que foram enviados. Implemente também `captcha.HasStyles` se ele precisar de uma folha de estilos.

## Tokens dos drivers auto-hospedados {#self-hosted-tokens}

Os três drivers auto-hospedados não mantêm sessão: o formulário carrega um token vinculado ao IP do visitante, válido para uma única tentativa e consumido no armazenamento de contadores, assinado com o segredo que você fornecer. Com vários servidores, todos precisam do mesmo segredo e do mesmo armazenamento de contadores; consulte [Armazenamento](storage.md). Tokens e respostas são comparados em tempo constante.

## Prova de trabalho {#proof-of-work}

A prova de trabalho segue o espírito do [ALTCHA](https://altcha.org/): a página publica o SHA-256 de um salt aleatório e de um número secreto, e um script no navegador testa números até encontrá-lo e então envia o formulário; o servidor confere a resposta com um único hash. O script vem embutido na página, inclusive em páginas HTTP; não há arquivo externo, cookie nem rastreamento.

- O que ela comprova é que o cliente executa JavaScript; gastar CPU não é o objetivo. Um solucionador automatizado (a mesma busca em código nativo) gasta alguns milissegundos por token, e resolver suspende o desafio e zera as contagens; assim, um cliente desses só é contido por um limite de taxa sobre as respostas, e a escalada também não o pega. Para barrar scrapers, use o CAPTCHA de imagem, o Turnstile ou o reCAPTCHA.
- `MaxNumber` define a dificuldade, ou seja, o máximo de números que o navegador testa (de 1.000 a 10.000.000). No pior caso com o padrão, 250.000: cerca de 0,3 segundo no Chrome para desktop, de 1 a 1,5 segundo em um celular intermediário e cerca de 3 em um aparelho de entrada antigo; a média é metade disso. Dobrar `MaxNumber` dobra todos esses tempos.
- Com uma Content-Security-Policy, a página precisa passar seu nonce, senão o script é bloqueado. O CAPTCHA de imagem não precisa de script.

## Quebra-cabeça deslizante {#slider-puzzle}

O quebra-cabeça deslizante segue a interação do [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha): uma lacuna em formato de peça de quebra-cabeça é recortada de uma imagem, e o visitante arrasta a peça até ela com o mouse, o dedo ou uma caneta, ou a move com as setas do teclado e pressiona Enter ou o botão.

### O que ele não impede {#what-it-does-not-stop}

Sua vantagem sobre o CAPTCHA de imagem é a usabilidade em telas sensíveis ao toque, nada mais:

- **Chute às cegas.** Um script que nunca olha a imagem e envia qualquer x ao alcance acerta (2 × tolerância + 1) / posições das suas tentativas: cerca de 5% com os padrões. O construtor recusa opções acima de 6%.
- **Encontrar a lacuna.** Ela é claramente visível na imagem. Correspondência de modelos (template matching), detecção de bordas ou um modelo de visão a encontram.
- **Arrastos forjados.** As verificações do arrasto (no mínimo `MinDuration` ms; um rastro do ponteiro que não seja uma linha perfeitamente reta em velocidade constante) são feitas pelo navegador do visitante, então um bot pode enviar o que quer que passe.

### O limite de erros {#the-miss-limit}

O que contém um script é o **limite de erros**: após `MaxMisses` respostas erradas (3), um cliente, contado da mesma forma que os filtros o contam (um endereço IPv4 ou uma rede IPv6 de `IPv6Prefix` bits), espera até `MissWindow` segundos (600), e seu formulário informa quantos minutos faltam. Só contam respostas com um token autêntico, de modo que ninguém consegue bloquear outro endereço.

O custo: **todos atrás de um mesmo endereço são um único cliente.** Visitantes atrás do NAT de uma operadora, em um escritório ou no /64 de uma escola compartilham esse endereço; quando um deles erra três vezes, todos os visitantes desafiados ali esperam. Aumente `MaxMisses`, encurte `MissWindow`, defina `MaxMisses` como 0 para desativar o limite ou escolha outro driver para um site com muitos visitantes atrás de endereços compartilhados.

### Tamanho, imagens e custo {#size-pictures-and-cost}

A imagem tem `Width` por `Height` (320 por 160) e a peça, `PieceSize` (50). Cada formulário desenha duas imagens, embutidas como URIs `data:` (uma página de cerca de 30 KB). `Backgrounds` aceita imagens suas (caminhos para arquivos JPEG, PNG ou GIF), recortadas para caber. O primeiro uso de uma imagem grande a decodifica; uma cópia redimensionada para o dobro do tamanho do quebra-cabeça é mantida no processo e, com `CacheDirectory`, em disco para outros processos.

### Estilos e acessibilidade {#styles-and-accessibility}

O quebra-cabeça deslizante implementa `captcha.HasStyles`: o middleware coloca `Styles()` no `<head>` da página (`middleware.Page.Styles`); uma página própria deve fazer o mesmo. A alça é um `role="slider"` com seu valor, e suas instruções de teclado são lidas em voz alta quando ela recebe o foco. Um visitante que não consegue ver a imagem não consegue resolvê-lo: ofereça um link de contato na sua página de desafio, ou outro driver.

## Veja também {#see-also}

- [Como funciona](how-it-works.md#bans): o banimento temporário que um CAPTCHA suspende.
- [O middleware](middleware.md#the-pages): a página de desafio.
