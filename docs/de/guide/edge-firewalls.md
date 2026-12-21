# Edge-Firewalls {#edge-firewalls}

[Gesamte Dokumentation](README.md)

Shieldon entscheidet, wer gesperrt wird; eine Edge-Firewall (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) kann diese Clients verwerfen, bevor sie Ihren Server erreichen. Das Paket `edge` überträgt die dauerhaften Sperren dorthin. Ein Cloud-SDK ist nicht nötig: Die Treiber sprechen über einen beliebigen `*http.Client` mit den REST-APIs der Anbieter und signieren ihre Anfragen selbst (AWS SigV4, das JWT eines Google-Dienstkontos, die Client-Anmeldedaten von Azure).

- [Was übertragen wird](#what-is-pushed)
- [Die Synchronisation ausführen](#running-the-sync)
- [Anbieter](#providers)
- [Die echte Client-IP hinter einem Edge](#the-real-client-ip-behind-an-edge)

## Was übertragen wird {#what-is-pushed}

- **Dauerhafte und manuelle Sperren**: jede manuelle Sperre (mit oder ohne Ablaufzeit), zu dauerhaften Sperren eskalierte temporäre Sperren sowie von einer Stufe angeforderte Sperren ohne Ablaufzeit. Eine von einer Stufe angeforderte Sperre mit Ablaufzeit wird nicht übertragen.
- **Temporäre Sperren bleiben in der Anwendung**. Die Firewall stellt diesen Besuchern eine Herausforderung, und das Lösen des CAPTCHAs hebt die Sperre auf – was einem am Edge verworfenen Client nie gelingen könnte.
- **Zuerst manuelle Sperren, dann die neuesten, bis zu einer Obergrenze** (`maxEntries` von `NewDesiredBlocklist`), sodass automatische Sperren niemals den Platz einer manuellen Sperre einnehmen. Halten Sie die Obergrenze innerhalb des Limits des Anbieters.

Ein Eintrag wird nie übertragen, wenn er sich auch nur eine Adresse mit einem der folgenden Bereiche teilt: einem Bereich für besondere Zwecke (privat, Loopback, Link-Local, CGNAT, Dokumentation, Multicast, reserviert), der `neverBlock`-Liste, die Sie an `edge.NewSafety` übergeben (Ihre Server, Load Balancer, Ihr Büro), der IP-Zulassungsliste (`allowed`) oder einem Crawler, den die Stufe für vertrauenswürdige Crawler verifiziert hat (übergeben Sie dazu `trustedBotRule.IsVerified` als drittes Argument von `NewSafety`).

## Die Synchronisation ausführen {#running-the-sync}

Jeder Durchlauf liest die Liste des Anbieters, vergleicht sie mit den Sperren, die dort stehen sollten, und wendet die Differenz an. So verschwinden aufgehobene und abgelaufene Sperren aus der Liste, und ein fehlgeschlagener Durchlauf, ein Ausfall oder eine manuelle Änderung wird beim nächsten Durchlauf korrigiert. Shieldon entfernt alles, was es nicht selbst eingetragen hat; **geben Sie Shieldon daher eine eigene Liste**, die von einer einzigen WAF-Regel blockiert wird. Führen Sie die Synchronisation per Cron aus, zum Beispiel alle fünf Minuten, niemals im Anfragepfad:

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

- `Run` schlägt nie als Ganzes fehl: Das `edge.SyncResult` jedes Anbieters gibt an, was sich geändert hat, und im Fehlerfall den Grund – mit unkenntlich gemachten Zugangsdaten. `dryRun` berechnet die Differenz, ohne etwas zu ändern.
- Führen Sie pro Liste immer nur eine Synchronisation gleichzeitig aus.
- `actions.SyncEdge` führt dieselbe Synchronisation aus, hält jedes Ergebnis in einem Edge-Zustands-Store (`sqlstore.NewEdgeStateRepository`) fest und löst `events.EdgeSynced` aus. `actions.KeepOffEdge` ergänzt die gespeicherte Einstellung `edge.never_block` um weitere Bereiche.

## Anbieter {#providers}

`edge.FromSettings` erstellt die Treiber aus flachen Einstellungen, wie sie aus der Umgebung kommen; ein Anbieter, dessen Einstellungen alle leer sind, wird ausgelassen, ein gesetzter, aber fehlerhaft konfigurierter Anbieter wird ausgelassen und gemeldet. Die folgenden Einrichtungsschritte und Limits stammen vom jeweiligen Anbieter; die zugehörigen Links finden Sie in der [Anleitung zu Edge-Firewalls](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) des PHP-Projekts.

### Cloudflare {#cloudflare}

Eine **IP-Liste** auf Kontoebene, die von einer **benutzerdefinierten WAF-Regel** in jeder Zone verwendet wird.

1. Legen Sie im Konto eine benutzerdefinierte Liste vom Typ IP an, zum Beispiel `shieldon_bans`. Verwenden Sie sie für nichts anderes.
2. Fügen Sie der Zone eine benutzerdefinierte WAF-Regel mit dem Ausdruck `ip.src in $shieldon_bans` und der Aktion Block hinzu.
3. Erstellen Sie für dieses Konto ein API-Token mit der einzigen Berechtigung **Account Filter Lists Edit**.
4. Setzen Sie `cloudflare_api_token`, `cloudflare_account_id` und `cloudflare_list_id`.

Eine IP-Liste akzeptiert IPv4-Bereiche von /8 bis /32 und IPv6-Bereiche von /12 bis /128. Listeneinträge über alle benutzerdefinierten Listen hinweg: 10.000 bei Free, Pro und Business, 500.000 bei Enterprise.

### AWS WAF {#aws-waf}

Zwei **IP-Sets**, eines für `IPV4` und eines für `IPV6`, die jeweils von einer Block-Regel der Web-ACL referenziert werden.

1. Legen Sie die IP-Sets in der Region der Web-ACL an (für CloudFront mit dem Scope `CLOUDFRONT` in `us-east-1`). Verwenden Sie sie für nichts anderes.
2. Fügen Sie der Web-ACL eine Regel hinzu: eine „IP set“-Übereinstimmung für jedes Set, Aktion Block.
3. Erstellen Sie für die Synchronisation eine IAM-Identität, die ausschließlich `wafv2:GetIPSet` und `wafv2:UpdateIPSet` auf den ARNs der beiden Sets ausführen darf.
4. Setzen Sie `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` mit `aws_ipv4_set_id`, `aws_ipv6_set_name` mit `aws_ipv6_set_id` sowie `aws_scope` (`REGIONAL`, der Standard, oder `CLOUDFRONT`). Bei temporären Zugangsdaten zusätzlich `aws_session_token`.

10.000 Adressen pro IP-Set: Halten Sie die Obergrenze pro IP-Version unter 10.000. Regionen in China sowie isolierte Regionen werden abgelehnt.

### Google Cloud Armor {#google-cloud-armor}

**Adressgruppen** von Network Security (eine für IPv4, eine für IPv6), die von einer Ablehnungsregel einer globalen Backend-Sicherheitsrichtlinie referenziert werden. Sie setzen Cloud Armor Enterprise voraus.

1. Aktivieren Sie die Network Security API.
2. Legen Sie die Gruppen mit `gcloud network-security address-groups create` an (`--type IPv4` oder `IPv6`, `--purpose CLOUD_ARMOR`, eine `--capacity`).
3. Fügen Sie eine Ablehnungsregel hinzu: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Erstellen Sie ein Dienstkonto und einen JSON-Schlüssel, mit einer benutzerdefinierten Rolle, die nur `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` und `networksecurity.operations.get` enthält.
5. Setzen Sie `google_credentials` (den JSON-Schlüssel oder den Pfad der Datei, die ihn enthält), `google_ipv4_group` und/oder `google_ipv6_group` sowie optional `google_project_id` und `google_location` (`global`).

### Azure WAF {#azure-waf}

Benutzerdefinierte Regeln mit einer `IPMatch`-Bedingung in einer WAF-Richtlinie für **Front Door** oder **Application Gateway**. Der Treiber verwaltet die Regeln mit den Namen `ShieldonBans1`, `ShieldonBans2`, ... und den Prioritäten ab 90 aufwärts; alle anderen Regeln der Richtlinie lässt er so, wie er sie vorfindet.

1. Halten Sie in der Richtlinie die Prioritäten `azure_first_priority` bis `azure_first_priority + azure_max_rules - 1` frei.
2. Registrieren Sie in Entra ID eine App mit einem Client-Secret und erteilen Sie deren Service Principal, ausschließlich für diese Richtlinie, die Berechtigungen `read` und `write` des jeweiligen Richtlinientyps.
3. Setzen Sie `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` und `azure_policy_type` (`front_door`, der Standard, oder `application_gateway`).

Bei Front Door prüft der Treiber `SocketAddr`, also die Adresse, die ein Client nicht fälschen kann; ermitteln Sie den Client mit `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, das `X-Azure-SocketIP` ausliest, damit Regel und Firewall übereinstimmen. Das `IPMatch` von Application Gateway akzeptiert nur IPv4.

## Die echte Client-IP hinter einem Edge {#the-real-client-ip-behind-an-edge}

Hinter einem Edge kommt die Verbindung vom Edge: Jede Sperre würde die Adresse des Edge treffen. Erzeugen Sie die Besucher mit `httpx.ForEdge` (siehe [Die Middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): Der Header des Edge wird nur ausgelesen, wenn die Verbindung aus den veröffentlichten Bereichen des Edge oder von den von Ihnen aufgeführten Proxys kommt, wobei `X-Forwarded-For` von rechts durchlaufen wird.

Die Bereiche werden mit dem Modul ausgeliefert, zusammen mit ihrem Veröffentlichungsdatum. Um aktuellere zu verwenden, rufen Sie sie in einem geplanten Job ab (die von Cloudflare und AWS werden veröffentlicht; `httpx.EdgeSource` liefert die URL, `httpx.ParseEdgeRanges` liest die Antwort aus), schreiben Sie sie mit `httpx.WriteEdgeRanges` in ein Verzeichnis, das jeder Server liest, und laden Sie sie mit `httpx.LoadEdgeRanges`. Ein AWS Application Load Balancer hat keine veröffentlichten Bereiche: Fügen Sie seine Subnetze zu den Proxys hinzu.
