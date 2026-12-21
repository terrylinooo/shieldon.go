# Documentação do Shieldon for Go {#shieldon-for-go-documentation}

Os guias para instalar, configurar e executar o Shieldon for Go, um firewall de aplicação web para aplicações Go: um middleware `net/http` sem dependências além da biblioteca padrão. Comece por [Instalação](installation.md) e [Como funciona](how-it-works.md); o restante pode ser lido em qualquer ordem. A página inicial do projeto é o [README](../../../readmes/README.pt.md), e a referência da API está em [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Este módulo é a versão para Go do Core do projeto PHP, a parte do Shieldon 3.x independente de framework. O painel de administração, a API REST, o servidor MCP e os comandos Artisan do projeto PHP pertencem à sua integração com o Laravel e não foram portados; as ações e configurações que eles chamam, sim.

## Primeiros passos {#getting-started}

| Documento | O que aborda |
|---|---|
| [Instalação](installation.md) | Requisitos, o módulo, as tabelas, como envolver seu roteador, o endereço do cliente atrás de uma CDN ou load balancer, a limpeza agendada, atualizações. |
| [Como funciona](how-it-works.md) | Os termos, o pipeline de inspeção, veredictos, regras, filtros, banimentos e eventos. |
| [Configuração](configuration.md) | As opções e os padrões de cada estágio, as configurações em tempo de execução, as ações, e as páginas e suas traduções. |
| [O middleware](middleware.md) | Suas opções, sessões, as páginas, bloquear em caso de falha (fail closed) ou liberar em caso de falha (fail open), alertas após a resposta. |
| [Frameworks](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin e Fiber. |

## Proteção {#protection}

| Documento | O que aborda |
|---|---|
| [Componentes de regras](rule-components.md) | Como ordenar e alternar os estágios em tempo de execução, a verificação de ordem, componentes criados sem código, como testar uma requisição. |
| [Honeypot](honeypot.md) | URLs chamariz escondidas no seu JavaScript que banem quem requisitar alguma delas. |
| [Sondas de scanner](scanner-probes.md) | Como negar os caminhos que scanners de vulnerabilidade tentam acessar e banir quem insiste. |
| [Banir requisições feitas para outros sites](cross-site-bans.md) | Por que uma requisição que um navegador fez para outro site não é banida por padrão, e a opção que passa a bani-la. |
| [O cookie JavaScript](javascript-cookie.md) | Como desafiar clientes que não executam JavaScript e manter funcionando os clientes AJAX e de API. |
| [Drivers de CAPTCHA](captcha.md) | Imagem, prova de trabalho, quebra-cabeça deslizante, reCAPTCHA e Turnstile: o que cada um comprova e quanto custa. |

## Operação {#operations}

| Documento | O que aborda |
|---|---|
| [Alertas](alerts.md) | Alertas de banimento para Slack, Discord e Telegram, a proteção contra inundação de mensagens, o envio após a resposta. |
| [Firewalls de borda](edge-firewalls.md) | Como enviar banimentos permanentes ao Cloudflare, AWS WAF, Google Cloud Armor ou Azure WAF, e como ler o endereço do cliente atrás de uma borda. |
| [Armazenamento](storage.md) | Os armazenamentos SQL, em cache e em memória, e a limpeza agendada. |
| [Execução em vários servidores](several-servers.md) | Onde fica cada estado e o que todos os servidores devem compartilhar. |
| [Limitações conhecidas](known-limitations.md) | Concessões que você deve conhecer. |

## Além do middleware {#beyond-the-middleware}

| Documento | O que aborda |
|---|---|
| [Extensão](extending.md) | Estágios, drivers de CAPTCHA, configurações e armazenamentos próprios. |
| [Sem o middleware](without-middleware.md) | Como agir sobre o veredicto por conta própria, em um handler seu, com os alertas, a sincronização com a borda e a limpeza conectados manualmente. |

## A versão para Go {#the-port}

[PORTING.md](../../../PORTING.md) associa cada arquivo do Core do projeto PHP ao seu equivalente em Go e lista todas as diferenças intencionais em relação ao PHP; [CHANGELOG.md](../../../CHANGELOG.md) lista as mudanças de cada versão. A documentação do próprio projeto PHP, referente à integração com o Laravel e ao seu painel de administração, está em <https://terrylinooo.github.io/shieldon/3.x/>.
