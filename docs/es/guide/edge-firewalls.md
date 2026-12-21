# Firewalls perimetrales {#edge-firewalls}

[Toda la documentación](README.md)

Shieldon decide quién queda bloqueado; un firewall perimetral (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) puede descartar a esos clientes antes de que lleguen a tu servidor. El paquete `edge` envía allí los bloqueos permanentes. No hace falta ningún SDK de la nube: los drivers se comunican con las API REST de los proveedores a través de cualquier `*http.Client` y firman ellos mismos sus peticiones (AWS SigV4, el JWT de cuenta de servicio de Google y las credenciales de cliente de Azure).

- [Qué se envía](#what-is-pushed)
- [Ejecutar la sincronización](#running-the-sync)
- [Proveedores](#providers)
- [La IP real del cliente detrás de un servicio perimetral](#the-real-client-ip-behind-an-edge)

## Qué se envía {#what-is-pushed}

- **Bloqueos permanentes y bloqueos manuales**: todos los bloqueos manuales (con o sin caducidad), los bloqueos temporales escalados a permanentes y los bloqueos definitivos que haya solicitado una etapa. Un bloqueo solicitado por una etapa con caducidad no se envía.
- **Los bloqueos temporales permanecen en la aplicación**. El firewall desafía a esos visitantes, y resolver el CAPTCHA levanta el bloqueo, algo que un cliente descartado en el perímetro nunca podría hacer.
- **Primero los bloqueos manuales, después los más recientes, hasta un tope** (el `maxEntries` de `NewDesiredBlocklist`), de modo que los bloqueos automáticos nunca ocupan el lugar de un bloqueo manual. Mantén el tope dentro del límite del proveedor.

Nunca se envía una entrada que comparta alguna dirección con un rango de uso especial (privado, loopback, link-local, CGNAT, documentación, multicast, reservado), con la lista `neverBlock` que pasas a `edge.NewSafety` (tus servidores, balanceadores de carga, oficina), con la lista de permitidos por IP (`allowed`) o con un rastreador que haya verificado la etapa de rastreadores de confianza (pasa `trustedBotRule.IsVerified` como tercer argumento de `NewSafety`).

## Ejecutar la sincronización {#running-the-sync}

Cada ejecución lee la lista del proveedor, la compara con los bloqueos que deberían estar en ella y aplica la diferencia, de modo que los bloqueos levantados y caducados salen de la lista, y la siguiente ejecución corrige una ejecución fallida, una caída del servicio o una edición manual. Shieldon elimina todo lo que no haya puesto él, así que **dale a Shieldon una lista propia**, bloqueada por una única regla del WAF. Ejecútala desde cron, por ejemplo cada cinco minutos, y nunca durante el procesamiento de las peticiones:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` nunca falla en su conjunto: el `edge.SyncResult` de cada proveedor indica qué ha cambiado y, en caso de error, por qué, con las credenciales ocultas. `dryRun` calcula la diferencia sin cambiar nada.
- Ejecuta una sola sincronización a la vez por lista.
- `actions.SyncEdge` ejecuta la misma sincronización, registra cada resultado en un almacén de estado perimetral (`sqlstore.NewEdgeStateRepository`) y despacha `events.EdgeSynced`. `actions.KeepOffEdge` añade rangos al ajuste almacenado `edge.never_block`.

## Proveedores {#providers}

`edge.FromSettings` construye los drivers a partir de ajustes planos, tal como llegan del entorno; un proveedor cuyos ajustes estén todos vacíos se omite, y uno configurado pero con ajustes mal formados se omite y se notifica. Los pasos de configuración y los límites que siguen son los de cada proveedor; sus enlaces están en la [guía de firewalls perimetrales](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) del proyecto PHP.

### Cloudflare {#cloudflare}

Una **lista de IP** a nivel de cuenta, utilizada por una **regla personalizada del WAF** en cada zona.

1. Crea en la cuenta una lista personalizada de tipo IP, por ejemplo `shieldon_bans`. No la uses para nada más.
2. Añade a la zona una regla personalizada del WAF con la expresión `ip.src in $shieldon_bans` y la acción Block.
3. Crea un token de API con el único permiso **Account Filter Lists Edit** para esa cuenta.
4. Establece `cloudflare_api_token`, `cloudflare_account_id` y `cloudflare_list_id`.

Una lista de IP admite rangos IPv4 de /8 a /32 e IPv6 de /12 a /128. Elementos entre todas las listas personalizadas: 10.000 en Free, Pro y Business, y 500.000 en Enterprise.

### AWS WAF {#aws-waf}

Dos **conjuntos de IP** (IP sets), uno `IPV4` y otro `IPV6`, cada uno referenciado por una regla Block de la web ACL.

1. Crea los conjuntos de IP en la región de la web ACL (para CloudFront, con el ámbito `CLOUDFRONT` en `us-east-1`). No los uses para nada más.
2. Añade una regla a la web ACL: coincidencia «IP set» con cada conjunto y acción Block.
3. Crea para la sincronización una identidad de IAM a la que solo se permitan `wafv2:GetIPSet` y `wafv2:UpdateIPSet` sobre los ARN de los dos conjuntos.
4. Establece `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` junto con `aws_ipv4_set_id`, `aws_ipv6_set_name` junto con `aws_ipv6_set_id`, y `aws_scope` (`REGIONAL`, el valor predeterminado, o `CLOUDFRONT`). Con credenciales temporales, también `aws_session_token`.

10.000 direcciones por conjunto de IP: mantén el tope dentro de 10.000 por versión. Se rechazan las regiones de China y las regiones aisladas.

### Google Cloud Armor {#google-cloud-armor}

**Grupos de direcciones** (address groups) de Network Security (uno IPv4 y otro IPv6), referenciados por una regla de denegación de una política de seguridad de backend global. Requieren Cloud Armor Enterprise.

1. Habilita la API de Network Security.
2. Crea los grupos con `gcloud network-security address-groups create` (`--type IPv4` o `IPv6`, `--purpose CLOUD_ARMOR` y una `--capacity`).
3. Añade una regla de denegación: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Crea una cuenta de servicio y una clave JSON, con un rol personalizado que solo incluya `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` y `networksecurity.operations.get`.
5. Establece `google_credentials` (la clave JSON o la ruta del archivo que la contiene), `google_ipv4_group` y/o `google_ipv6_group` y, opcionalmente, `google_project_id` y `google_location` (`global`).

### Azure WAF {#azure-waf}

Reglas personalizadas con una condición `IPMatch` en una política de WAF de **Front Door** o de **Application Gateway**. El driver gestiona las reglas llamadas `ShieldonBans1`, `ShieldonBans2`, ... con las prioridades a partir de 90, y deja intactas el resto de reglas de la política tal como las lee.

1. Mantén libres en la política las prioridades de `azure_first_priority` a `azure_first_priority + azure_max_rules - 1`.
2. Registra una aplicación en Entra ID con un secreto de cliente y concede a su entidad de servicio, solo sobre la política, los permisos `read` y `write` del tipo de política.
3. Establece `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` y `azure_policy_type` (`front_door`, el valor predeterminado, o `application_gateway`).

En Front Door, el driver compara con `SocketAddr`, la dirección que un cliente no puede falsificar; obtén el cliente con `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, que lee `X-Azure-SocketIP`, para que la regla y el firewall coincidan. El `IPMatch` de Application Gateway solo admite IPv4.

## La IP real del cliente detrás de un servicio perimetral {#the-real-client-ip-behind-an-edge}

Detrás de un servicio perimetral, la conexión procede de dicho servicio: todos los bloqueos recaerían sobre su dirección. Construye los visitantes con `httpx.ForEdge` (consulta [El middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): la cabecera del servicio perimetral solo se lee cuando la conexión procede de sus rangos publicados o de los proxies que indiques, recorriendo `X-Forwarded-For` desde la derecha.

Los rangos se incluyen en el módulo, junto con su fecha de publicación. Para usar unos más recientes, descárgalos desde una tarea programada (los de Cloudflare y AWS están publicados; `httpx.EdgeSource` proporciona la URL y `httpx.ParseEdgeRanges` lee la respuesta), escríbelos con `httpx.WriteEdgeRanges` en un directorio que lean todos los servidores y cárgalos con `httpx.LoadEdgeRanges`. Un Application Load Balancer de AWS no tiene rangos publicados: añade sus subredes a los proxies.
