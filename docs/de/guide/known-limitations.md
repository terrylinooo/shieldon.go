# Bekannte Einschränkungen {#known-limitations}

[Gesamte Dokumentation](README.md)

Was Shieldon for Go nicht leistet oder nur mit einem Kompromiss leistet, den Sie kennen sollten, bevor Sie sich darauf verlassen.

- **Sperren gelten pro Adresse, Zähler pro Netz.** Temporäre Sperren und die Eskalation gelten pro IP-Adresse, während die Filter IPv6-Clients pro `/64` zählen (`IPv6Prefix` in der Konfiguration jedes Filters). Ein Client, der seine Adressen innerhalb seines `/64` wechselt, löst die Filter sofort erneut aus, da der Zähler geteilt wird, doch jede neue Adresse erhält ihre eigene Sperre. Würden Sperren am Netz festgemacht, träfen sie auch alle anderen, die dieses Netz teilen, und eine dauerhafte Sperre auf ein ganzes `/64` ist zu grob, um als Standard zu taugen.
- **Die Firewall arbeitet nach Fail Closed (im Zweifel blockieren).** Ist ein Store nicht erreichbar, erhalten Anfragen über die Middleware eine 503, statt ungeprüft durchgelassen zu werden, es sei denn, Sie setzen `FailOpen` (siehe [Die Middleware](middleware.md#when-the-firewall-cannot-decide)).
- **DNS-Lookups halten eine Anfrage auf.** Die Regeln für vertrauenswürdige Crawler und Reverse-DNS warten bei einer neuen Adresse auf den Resolver. Die Regel für vertrauenswürdige Crawler begrenzt ihre Lookups pro Client und insgesamt, die Reverse-DNS-Regel dagegen nicht. Kapseln Sie den Resolver in einen `dns.CachedResolver`, halten Sie dessen Timeout kurz (zum Beispiel `options timeout:1 attempts:1` in `/etc/resolv.conf` oder mit einem lokalen cachenden Resolver) und geben Sie Anfragen eine Deadline: Ein beendeter Context bricht einen Lookup ab.
- **Ein Cache zählt ungenau.** `cachestore.NewCounterStore` hat kein atomares Inkrement, sodass zwei Server, die gleichzeitig zählen, hin und wieder einen Zählschritt verlieren können; der SQL-Zähler-Store zählt exakt.
- **Der MySQL-Upsert verwendet `VALUES(column)`**, das seit MySQL 8.0.20 als veraltet gilt, aber weiterhin unterstützt wird; so funktionieren MariaDB und MySQL 5.7 weiterhin.
- **Komponenten** können weder den Query-String noch den Body lesen (ein `Visitor` enthält keines von beiden); schreiben Sie dafür eine [eigene Stufe](extending.md#your-own-stage).
- **Kein Admin-Panel, keine REST-API und kein MCP-Server.** Sie gehören zur Laravel-Integration des PHP-Projekts. Die Aktionen und Einstellungen, die sie aufrufen, sind portiert ([Konfiguration](configuration.md#actions)); bauen Sie also die benötigten Seiten darauf auf oder betreiben Sie das PHP-Panel auf denselben Tabellen.
- **Kein fail2ban-Protokoll.** Das PHP-Projekt kann dauerhafte Sperren in ein Protokoll schreiben, das fail2ban einliest; diese Portierung kann das nicht. Nutzen Sie die [Edge-Firewalls](edge-firewalls.md) oder schreiben Sie ein solches Protokoll selbst aus einem Listener für `events.IPBanned` und `events.BanEscalated`.
- **Shieldon verändert niemals die Firewall des Servers selbst.** nftables und iptables bleiben bewusst unangetastet: Eine Anwendung sollte nicht als root laufen.

## Siehe auch {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): jeder beabsichtigte Unterschied zu PHP.
