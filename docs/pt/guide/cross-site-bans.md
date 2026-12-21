# Banir requisições feitas a mando de outros sites {#ban-requests-made-for-other-sites}

[Toda a documentação](README.md)

O [honeypot](honeypot.md) e as [sondas de scanner](scanner-probes.md) banem um cliente que requisita uma URL que nenhum visitante do seu site acessa. Esta página explica por que uma requisição que um navegador fez a mando de outro site é negada, mas não gera banimento por padrão. Explica também o que a opção que passa a banir essas requisições consegue pegar e qual é o custo disso.

## O risco {#the-risk}

As duas URLs são públicas, então qualquer pessoa pode colocá-las em uma página: um `<img src="https://your-site/.env">` em um fórum faz o navegador de cada leitor requisitá-la a partir do endereço desse leitor. Banir essas requisições permitiria que qualquer página banisse os seus visitantes.

## O que os navegadores enviam {#what-browsers-send}

Os navegadores informam de onde vem uma requisição no cabeçalho `Sec-Fetch-Site`:

| Valor | Requisição |
|---|---|
| `same-origin` | Feita pelas suas próprias páginas. |
| `none` | Um endereço digitado ou um favorito. |
| `same-site` | Feita por outra origem do mesmo site (um subdomínio irmão). |
| `cross-site` | Feita por qualquer outro site. |

Por padrão, uma requisição feita a mando de outro site ou de outra origem (`cross-site` ou `same-site`) é negada e registrada, mas ninguém é banido. Cada estágio tem uma opção para banir também essas requisições: `BanCrossSite` em `checks.HoneypotConfig` e em `checks.ProbeConfig` (nas configurações em tempo de execução, `honeypot.ban_cross_site` e `probes.ban_cross_site`). As duas são falsas por padrão:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## A opção {#the-switch}

- **Desativada** (o padrão): ninguém consegue fazer com que seus visitantes sejam banidos incorporando a URL. O cabeçalho, porém, é declarado pelo próprio cliente, então um scanner que envia `Sec-Fetch-Site: cross-site` em todas as requisições é negado todas as vezes e nunca é banido.
- **Ativada**: esses scanners são banidos, e também qualquer visitante cujo navegador tenha sido levado por uma página a requisitar a URL (por uma imagem, um ping de link, um prefetch ou um link seguido), em qualquer site, enquanto essa página continuar no ar.

A opção só pega um scanner ingênuo que falsifica `cross-site`. Um scanner que envia o mesmo que um endereço digitado envia (`Sec-Fetch-Site: none` com `Sec-Fetch-Dest: document`) é negado e registrado todas as vezes, mas nunca é banido, qualquer que seja o valor da opção: uma pessoa que cola a URL no navegador envia os mesmos cabeçalhos.

## Por que existem duas opções {#why-there-are-two-switches}

As opções são separadas porque os riscos também são. Um caminho de sonda é conhecido por todos, então qualquer página pode incorporá-lo. Já uma armadilha do honeypot fica escondida nos seus scripts, e uma página precisa ler o seu bundle para encontrá-la primeiro; por isso, ativar a opção do honeypot custa menos. Deixe a opção das sondas desativada, a menos que esses scanners incomodem você mais do que esse risco.

Um navegador antigo demais para enviar `Sec-Fetch-*` (o Safari anterior a 2023) é banido de qualquer forma, como se fosse um scanner.

## Veja também {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): os outros acessos que o honeypot nega sem banir.
- [Sondas de scanner](scanner-probes.md#hits-that-do-not-ban).
