# Execução em vários servidores {#running-on-several-servers}

[Toda a documentação](README.md)

O Shieldon funciona da mesma forma em um único processo e em vários servidores de aplicação, VMs ou contêineres atrás de um load balancer, desde que eles compartilhem o estado descrito abaixo. Esta página mostra onde fica cada parte do estado, o que precisa ser compartilhado, o que deixa de funcionar quando não é e como executar as tarefas agendadas e confiar nos proxies em vários servidores.

Um único processo não precisa de nada disso: lá, os armazenamentos em memória funcionam ([Armazenamento](storage.md#in-memory)).

## Em resumo {#in-short}

Atrás de um load balancer, todos os servidores devem compartilhar o armazenamento de regras, o armazenamento de contadores, os segredos do CAPTCHA e o arquivo de armadilhas. Caso contrário, cada servidor faz a própria contagem, e um cliente que distribui suas requisições entre eles fica abaixo dos limites. Execute as tarefas agendadas (limpeza, sincronização com a borda, resumos de alertas) em apenas um servidor.

O middleware não inicia nenhuma goroutine nem mantém estado próprio, e os estágios guardam o seu nos armazenamentos que você lhes fornece; portanto, não é preciso compartilhar mais nada.

## Onde fica cada parte do estado {#what-state-lives-where}

| Estado | Onde | Compartilhado por meio de |
|---|---|---|
| Regras (banimentos, permissões, banimentos temporários e suas tentativas de escalada) | o armazenamento de regras, `sqlstore.NewRuleRepository` (`<prefix>rules`) | o banco de dados |
| Logs | o armazenamento de logs, `sqlstore.NewLogRepository` (`<prefix>logs`), se você os gravar | o banco de dados |
| Configurações em tempo de execução, a ordem dos estágios e quais estão ativados | o armazenamento de configurações, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | o banco de dados; cada servidor deve reconstruir seus estágios quando elas mudam |
| Estado da sincronização com a borda (última execução, entradas mantidas) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | o banco de dados |
| Contadores dos filtros (frequência, cookie, referer, sessões), as sondas contadas antes de um banimento, os visitantes on-line, os tokens de CAPTCHA já usados, o limite de erros do quebra-cabeça deslizante, os orçamentos de consultas dos rastreadores confiáveis, a proteção contra inundação de mensagens dos alertas | o armazenamento de contadores (`contracts.CounterStore`): `sqlstore.NewCounterStore` ou `cachestore.NewCounterStore` | o banco de dados ou um cache compartilhado |
| Respostas DNS das regras de rastreadores confiáveis e de DNS reverso | `dns.CachedResolver` sobre qualquer `contracts.Cache` | nada é necessário: um cache por servidor apenas consulta de novo |
| ID de sessão (os filtros de sessão contam com base nele) | seu cookie de sessão; as contagens ficam no armazenamento de contadores | um ID de sessão que todos os servidores leiam da mesma forma |
| Tokens de CAPTCHA | o formulário do visitante, assinado com o segredo do driver | o mesmo segredo em todos os servidores |
| Cópias redimensionadas dos fundos do quebra-cabeça deslizante | no processo e em `SliderOptions.CacheDirectory`, no disco local de cada servidor | nada é necessário: cada servidor decodifica uma imagem uma única vez |
| Arquivo de armadilhas do honeypot | o arquivo que `honeypot.NewTrapFile` lê, implantado junto com a aplicação | a implantação: todos os servidores recebem o mesmo arquivo |

Os CAPTCHAs de imagem, de prova de trabalho e de quebra-cabeça deslizante não guardam nada em sessão: seus tokens são assinados para o IP do visitante e marcados como usados no armazenamento de contadores, de modo que um token emitido por um servidor só é aceito por outro quando todos os servidores têm o mesmo segredo e o mesmo armazenamento de contadores. reCAPTCHA e Turnstile são verificados junto ao provedor.

## O que precisa ser compartilhado {#what-must-be-shared}

- **Um único banco de dados** para as regras, as configurações e o estado da borda. Execute `sqlstore.NewSchema(db).Create(ctx)` uma vez por release, em uma etapa da implantação, em vez de em cada servidor na inicialização.
- **Um único armazenamento de contadores.** `sqlstore.NewCounterStore` no banco de dados compartilhado é exato; `cachestore.NewCounterStore` sobre um Redis ou Memcached compartilhado (com um pequeno adaptador `contracts.Cache`) é mais rápido, mas um cache não tem incremento atômico, então dois servidores contando ao mesmo tempo podem perder uma contagem de vez em quando. `storage/filecache` é compartilhado apenas pelos processos de uma mesma máquina.
- **O mesmo segredo de CAPTCHA** em todos os servidores (`captcha.NewImageCaptcha(secret, ...)` e os demais drivers auto-hospedados), mantido fora do seu código.
- **A mesma chave do `SecretBox`** (`settings.NewAESGCMBox`) quando as credenciais da borda são armazenadas na tabela de configurações.

## O que deixa de funcionar quando não é {#what-breaks-when-it-is-not}

- **Contadores por servidor** (`storage.NewInMemoryCounterStore` ou um cache por servidor). Cada servidor faz a própria contagem. Um atacante que distribui requisições entre N servidores envia N vezes o limite antes que um filtro seja acionado; um token de CAPTCHA já usado em um servidor é aceito de novo em outro, e cada servidor gasta o próprio orçamento de consultas de rastreadores confiáveis.
- **Regras por servidor** (`storage.NewInMemoryRuleRepository`). Um banimento aplicado em um servidor vale apenas nele, e um CAPTCHA resolvido suspende o banimento em apenas um servidor.
- **Um segredo de CAPTCHA diferente em cada servidor.** Um token assinado em um servidor é recusado em outro, então um visitante cuja resposta chega a outro servidor falha no desafio.
- **Configurações alteradas sem reconstrução.** O firewall não guarda configurações: um servidor que não reconstrói seus estágios quando as configurações mudam continua com as antigas. Escute `events.SettingsUpdated` no servidor que fez a alteração e faça os demais recarregarem por um temporizador ou por uma mensagem sua.

## Agendamento {#scheduling}

Execute cada tarefa agendada em um único servidor, via cron, um CronJob do Kubernetes ou um líder implementado por você:

- A limpeza (`actions.PruneExpired`, o `Prune` do armazenamento de contadores SQL), por exemplo, diariamente; consulte [Armazenamento](storage.md#scheduled-clean-up).
- A sincronização com a borda (`edge.Sync` ou `actions.SyncEdge`), por exemplo, a cada cinco minutos. Execute uma sincronização por vez para cada lista; consulte [Firewalls de borda](edge-firewalls.md#running-the-sync).
- Os resumos de alertas (`send.Flush(ctx)`), pelo menos uma vez por janela da proteção contra inundação de mensagens, construídos da mesma forma que as requisições os constroem; consulte [Alertas](alerts.md#the-throttle).

## Proxies confiáveis atrás de um load balancer e de uma borda {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Atrás de um load balancer, toda requisição vem do load balancer: confie nele em `Options.Visitors` com `httpx.NewVisitorFactory` (seus endereços ou sub-redes), ou com `httpx.ForEdge` quando uma borda como a Cloudflare também estiver à frente dele, para que o cliente seja lido do cabeçalho da borda e o load balancer seja ignorado. Um Application Load Balancer da AWS não tem faixas publicadas: liste suas sub-redes. [O middleware](middleware.md#behind-a-cdn-or-a-load-balancer) traz os detalhes.

## Veja também {#see-also}

- [Armazenamento](storage.md): os armazenamentos e seus contratos.
- [Instalação](installation.md#behind-a-cdn-or-a-load-balancer).
