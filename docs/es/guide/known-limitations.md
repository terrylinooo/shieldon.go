# Limitaciones conocidas {#known-limitations}

[Toda la documentación](README.md)

Lo que Shieldon for Go no hace, o lo que hace con una contrapartida que conviene conocer antes de confiar en él.

- **Los bloqueos son por dirección y los recuentos, por red**. Los bloqueos temporales y el escalado se aplican por dirección IP, mientras que los filtros cuentan los clientes IPv6 por bloque `/64` (`IPv6Prefix` en la configuración de cada filtro). Un cliente que rota de dirección dentro de su `/64` vuelve a disparar los filtros de inmediato, porque el recuento es compartido, pero cada dirección nueva recibe su propio bloqueo. Aplicar los bloqueos a toda la red bloquearía también a todos los que la comparten, y un bloqueo permanente sobre un `/64` es una medida demasiado drástica para ser el comportamiento predeterminado.
- **El firewall falla de forma segura (fail-closed)**. Si un almacén no está disponible, las peticiones que pasan por el middleware reciben un 503 en lugar de pasar sin comprobar, salvo que actives `FailOpen` (consulta [El middleware](middleware.md#when-the-firewall-cannot-decide)).
- **Las consultas DNS retienen la petición**. Las reglas de rastreadores de confianza y de DNS inverso esperan al resolver cuando llega una dirección nueva. La regla de rastreadores de confianza limita sus consultas por cliente y en total; la de DNS inverso, no. Envuelve el resolver en un `dns.CachedResolver`, mantén corto su tiempo de espera (por ejemplo, `options timeout:1 attempts:1` en `/etc/resolv.conf`, o un resolver local con caché) y asigna un plazo límite a las peticiones: un contexto finalizado detiene la consulta.
- **Una caché cuenta de forma aproximada**. `cachestore.NewCounterStore` no tiene incremento atómico, así que dos servidores que cuentan a la vez pueden perder algún recuento de vez en cuando; el almacén de contadores SQL es exacto.
- **El upsert de MySQL usa `VALUES(column)`**, obsoleto desde MySQL 8.0.20 pero todavía admitido, de modo que MariaDB y MySQL 5.7 siguen funcionando.
- **Los componentes** no pueden leer la cadena de consulta ni el cuerpo (un `Visitor` no contiene ninguno de los dos); para eso, escribe una [etapa propia](extending.md#your-own-stage).
- **Sin panel de administración, API REST ni servidor MCP**. Forman parte de la integración con Laravel del proyecto PHP. Las acciones y los ajustes a los que recurren sí están portados ([Configuración](configuration.md#actions)), así que puedes construir sobre ellos las páginas que necesites o ejecutar el panel de PHP sobre las mismas tablas.
- **Sin registro para fail2ban**. El proyecto PHP puede escribir los bloqueos permanentes en un registro que lee fail2ban; la versión para Go no. Usa los [firewalls perimetrales](edge-firewalls.md) o escribe ese registro desde un listener de `events.IPBanned` y `events.BanEscalated`.
- **Shieldon nunca modifica el firewall propio del servidor**. nftables e iptables quedan intactos por diseño: una aplicación no debería ejecutarse como root.

## Consulta también {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): cada diferencia intencionada respecto a PHP.
