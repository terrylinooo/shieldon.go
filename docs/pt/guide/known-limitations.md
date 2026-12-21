# Limitações conhecidas {#known-limitations}

[Toda a documentação](README.md)

O que o Shieldon para Go não faz, ou faz com uma concessão que você precisa conhecer antes de depender dele.

- **Banimentos são por endereço, contagens são por rede**. Banimentos temporários e a escalada valem por endereço IP, enquanto os filtros contam clientes IPv6 por `/64` (`IPv6Prefix` na configuração de cada filtro). Como a contagem é compartilhada, um cliente que alterna endereços dentro do seu `/64` aciona os filtros de novo imediatamente, mas cada novo endereço recebe seu próprio banimento. Associar os banimentos à rede baniria também todos que a compartilham, e um banimento permanente sobre um `/64` é drástico demais para ser o padrão.
- **O firewall bloqueia em caso de falha (fail closed)**. Se um armazenamento estiver fora do ar, as requisições que passam pelo middleware recebem um 503 em vez de seguirem sem verificação, a menos que você defina `FailOpen` (consulte [O middleware](middleware.md#when-the-firewall-cannot-decide)).
- **Consultas DNS seguram a requisição**. As regras de rastreador confiável e de DNS reverso aguardam o resolvedor quando o endereço é novo. A regra de rastreador confiável limita suas consultas por cliente e no total; a de DNS reverso, não. Envolva o resolvedor em um `dns.CachedResolver`, mantenha o timeout curto (por exemplo, `options timeout:1 attempts:1` em `/etc/resolv.conf`, ou um resolvedor local com cache) e defina um prazo para as requisições: um contexto encerrado interrompe a consulta.
- **Um cache conta de forma imprecisa**. `cachestore.NewCounterStore` não tem incremento atômico, então dois servidores contando ao mesmo tempo podem perder uma contagem de vez em quando; o armazenamento de contadores SQL é exato.
- **O upsert do MySQL usa `VALUES(column)`**, obsoleto desde o MySQL 8.0.20, mas ainda suportado, para que MariaDB e MySQL 5.7 continuem funcionando.
- **Componentes de regras** não conseguem ler a query string nem o corpo da requisição (um `Visitor` não guarda nenhum dos dois); para isso, escreva um [estágio próprio](extending.md#your-own-stage).
- **Sem painel administrativo, API REST ou servidor MCP**. Eles fazem parte da integração com Laravel do projeto PHP. As ações e configurações que eles utilizam foram portadas ([Configuração](configuration.md#actions)); portanto, construa por cima delas as páginas de que precisar ou execute o painel PHP sobre as mesmas tabelas.
- **Sem log para o fail2ban**. O projeto PHP pode gravar banimentos permanentes em um log lido pelo fail2ban; a versão para Go não faz isso. Use os [firewalls de borda](edge-firewalls.md) ou grave esse log a partir de um listener de `events.IPBanned` e `events.BanEscalated`.
- **O Shieldon nunca altera o firewall do próprio servidor**. nftables e iptables ficam intocados propositalmente: uma aplicação não deve ser executada como root.

## Veja também {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): cada diferença intencional em relação ao PHP.
