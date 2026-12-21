# Almacenamiento {#storage}

[Toda la documentación](README.md)

Shieldon guarda cuatro tipos de estado: reglas (bloqueos y autorizaciones), contadores (los recuentos de los filtros, los tokens de CAPTCHA ya usados y la protección contra inundaciones de las alertas), registros y ajustes. Cada uno tiene un contrato y varios almacenes.

| Estado | Contrato | Almacenes |
|---|---|---|
| Reglas | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Contadores | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` sobre cualquier `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Registros | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Ajustes | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Estado de la sincronización perimetral | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

El paquete `storage/sqlstore` funciona con MySQL (y MariaDB), PostgreSQL y SQLite a través de `database/sql`. Importa el driver que prefieras; este módulo no importa ninguno:

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

Las tablas son las del proyecto PHP, con los mismos nombres y columnas, de modo que un servicio PHP y uno Go pueden compartirlas. Hay una excepción: las credenciales de la tabla de ajustes las sella el `SecretBox` de cada lado (el encrypter de Laravel en PHP, normalmente `settings.AESGCMBox` en Go), y solo el lado que selló una credencial puede abrirla; el otro obtiene `settings.ErrUnreadableSecret`. Si ambos comparten una tabla de ajustes, dales una secret box que los dos puedan abrir, o guarda las credenciales en la configuración estática ([Configuración](configuration.md#run-time-settings)). `Schema.Statements()` devuelve el SQL, para que lo uses con tu propia herramienta de migraciones.

## Cachés {#caches}

`storage/cachestore` guarda los contadores en cualquier caché que implemente `contracts.Cache` (`Get`, `Set` con un TTL, `Delete`): basta con un pequeño adaptador sobre Redis o Memcached. Una caché no ofrece incrementos atómicos, así que dos servidores que cuenten a la vez pueden perder alguna cuenta de vez en cuando; el almacén de contadores SQL es exacto. `storage/filecache` es una `contracts.Cache` en un directorio local, compartida por los procesos de una misma máquina.

## En memoria {#in-memory}

Los almacenes `storage.NewInMemory*` viven dentro del proceso: sirven para pruebas y para un único proceso. Las reglas y los registros se pierden cuando el proceso termina.

## Varios servidores {#several-servers}

Detrás de un balanceador de carga, todos los servidores deben compartir el almacén de reglas, el almacén de contadores y los secretos del CAPTCHA; de lo contrario, cada servidor cuenta por su cuenta y un cliente que reparte sus peticiones entre ellos se queda por debajo de los límites. [Ejecución en varios servidores](several-servers.md) indica dónde vive cada estado y qué falla cuando no se comparte.

## Limpieza programada {#scheduled-clean-up}

Las reglas caducadas, los registros antiguos y los contadores caducados los elimina una tarea programada, nunca durante las peticiones: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` para las reglas y los registros, y `Prune(ctx)` del almacén de contadores SQL para los contadores (el almacén en memoria se limpia solo; una caché hace caducar sus propias entradas). Consulta [Sin el middleware](without-middleware.md#scheduled-clean-up).

## Consulta también {#see-also}

- [Ejecución en varios servidores](several-servers.md).
- [Configuración](configuration.md#run-time-settings): el almacén de ajustes.
- [Extensión](extending.md#other-stores-and-channels): almacenes propios.
