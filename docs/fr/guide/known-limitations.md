# Limitations connues {#known-limitations}

[Toute la documentation](README.md)

Ce que Shieldon for Go ne fait pas, ou fait au prix d'un compromis qu'il vaut mieux connaître avant de s'y fier.

- **Les bannissements portent sur une adresse, les compteurs sur un réseau**. Les bannissements temporaires et l'escalade s'appliquent par adresse IP, tandis que les filtres comptent les clients IPv6 par `/64` (`IPv6Prefix` dans la configuration de chaque filtre). Un client qui change d'adresse au sein de son `/64` déclenche aussitôt de nouveau les filtres, puisque le décompte est partagé, mais chaque nouvelle adresse reçoit son propre bannissement. Indexer les bannissements sur le réseau bannirait aussi tous ceux qui le partagent, et un bannissement permanent sur tout un `/64` est une mesure trop brutale pour être le comportement par défaut.
- **Le pare-feu échoue en mode fermé**. Si un dépôt est indisponible, les requêtes qui traversent le middleware reçoivent une réponse 503 au lieu de passer sans contrôle, sauf si vous définissez `FailOpen` (voir [Le middleware](middleware.md#when-the-firewall-cannot-decide)).
- **Les résolutions DNS retiennent la requête**. Les règles des robots de confiance et du DNS inverse attendent la réponse du résolveur pour toute nouvelle adresse. La règle des robots de confiance plafonne ses résolutions par client et au total ; celle du DNS inverse, non. Enveloppez le résolveur dans un `dns.CachedResolver`, gardez un délai d'attente court (par exemple `options timeout:1 attempts:1` dans `/etc/resolv.conf`, ou un résolveur local avec cache) et fixez une échéance à vos requêtes : un contexte terminé interrompt une résolution en cours.
- **Un cache compte de manière approximative**. `cachestore.NewCounterStore` ne dispose d'aucune incrémentation atomique : deux serveurs qui comptent simultanément peuvent donc perdre un incrément de temps à autre ; le dépôt de compteurs SQL, lui, est exact.
- **L'upsert MySQL utilise `VALUES(column)`**, obsolète depuis MySQL 8.0.20 mais toujours pris en charge, afin que MariaDB et MySQL 5.7 continuent de fonctionner.
- Les **composants** ne peuvent lire ni la chaîne de requête ni le corps (un `Visitor` ne contient ni l'un ni l'autre) ; pour cela, écrivez votre [propre étape](extending.md#your-own-stage).
- **Ni panneau d'administration, ni API REST, ni serveur MCP**. Ils font partie de l'intégration Laravel du projet PHP. Les actions et paramètres qu'ils appellent sont bien portés ([Configuration](configuration.md#actions)) : construisez donc par-dessus les pages dont vous avez besoin, ou exécutez le panneau PHP sur les mêmes tables.
- **Pas de journal fail2ban**. Le projet PHP peut écrire les bannissements permanents dans un journal que fail2ban surveille ; ce portage, non. Utilisez les [pare-feux en périphérie](edge-firewalls.md), ou écrivez vous-même un tel journal depuis un écouteur de `events.IPBanned` et `events.BanEscalated`.
- **Shieldon ne modifie jamais le pare-feu du serveur lui-même**. nftables et iptables sont laissés intacts, à dessein : une application ne devrait pas s'exécuter en tant que root.

## Voir aussi {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md) : chaque différence intentionnelle par rapport à PHP.
