# Запросы сканеров {#scanner-probes}

[Вся документация](README.md)

Сканеры уязвимостей проверяют одни и те же пути на каждом сайте: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, имя веб-шелла. `checks.ProbeRule` отклоняет такие запросы и блокирует клиента, который продолжает попытки.

## Настройка {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![Как запрос сканера доходит до файрвола: middleware оборачивает весь роутер, поэтому каждый запрос проверяется до маршрутизации, даже если для него нет маршрута; этап запросов сканеров отклоняет путь из каталога с кодом 403 и блокирует клиента на третьем таком запросе в течение 10 минут, а путь, указанный в ProbeConfig.Routes, всегда доходит до вашего обработчика.](../../images/probes.svg)

Этап видит только те запросы, которые до него доходят, а большинство запросов сканеров направлено на пути, которые не обслуживает ни один маршрут. Поэтому оборачивайте [middleware](middleware.md) весь роутер, а не отдельные маршруты.

## Что делает этап {#what-it-does}

Запрос к пути из каталога отклоняется при любом методе (причина `scan_probe`). Клиент, сделавший `BanAfter` таких запросов за `BanWindow` секунд (по умолчанию 3 за 10 минут), блокируется на `BanSeconds`. По умолчанию это сутки; значение nil означает блокировку навсегда, и тогда она также отправляется на [пограничные файрволы](edge-firewalls.md). Порог щадит только человека, перешедшего по одной устаревшей ссылке, тогда как сканер перебирает десятки путей.

- Счётчик хранится в хранилище счётчиков, переданном в `RequestedBans`, поэтому он общий для всех ваших серверов, если общее само хранилище. Без хранилища счётчиков блокировка сохраняется уже при первом запросе сканера.
- Учитываются текущее и предыдущее окна, поэтому сканер, который растягивает запросы до границы окна, всё равно попадает в подсчёт.
- Клиент IPv6 учитывается по своей сети, как и в фильтре частоты.
- О блокировке отправляется [уведомление](alerts.md) с типом `probe_ban`.

## Каталог {#the-catalogue}

`probes.DefaultGroups()` содержит группы путей, которые обновляются вместе с модулем:

| Группа | Примеры |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/` на любой глубине |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` на любой глубине; `/pma/`, `/adminer/` от корня |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Пути Drupal, Joomla, Magento, TYPO3 и других CMS |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` от корня |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` и архивы с ним, `backup.zip`, `site.tar.gz`, резервные копии редакторов; `/backup/`, `/backups/` от корня |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Пути роутеров, VPN-шлюзов, Exchange, Tomcat, WebLogic и Solr |
| `php_files` | Любой URL с `.php`, `.asp`, `.aspx` или `.jsp`; по умолчанию выключена (`probes.DefaultOff()`) |

`probes.Groups(off)` возвращает группы без указанных вами. Сайт на Go не отдаёт файлы `.php`, поэтому обычно может включить и `php_files`: для этого передайте `probes.DefaultGroups()` целиком.

## Составление шаблона {#writing-a-pattern}

| Шаблон | С чем совпадает |
|---|---|
| `/wp-login.php` | С этим путём от корня. |
| `/wp-admin/` | Завершающий `/` означает сам путь и всё, что под ним. |
| `/*.sql` | `*` обозначает любые символы в пределах одного сегмента. |
| `**/.env` | Первый сегмент `**` совпадает на любой глубине: и с `/.env`, и с `/api/.env`. |

Регистр букв не учитывается. Шаблон должен содержать не менее 3 символов помимо `*` и `/` и не более 8 звёздочек, чтобы ни один шаблон не мог охватить все пути. Пути сравниваются после декодирования и нормализации, поэтому `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` и `/.env.` считаются одним и тем же путём `/.env`. Для недопустимого шаблона `probes.NewProbeCatalogue` возвращает `*probes.InvalidProbePatternError`.

## Маршрут вашего приложения всегда в приоритете {#a-route-of-your-app-always-wins}

Путь, который обслуживает ваше приложение, никогда не считается запросом сканера, что бы ни говорили шаблоны. Передайте маршруты в `ProbeConfig.Routes` в виде `probes.AppRoutes` (у этого интерфейса один метод: он возвращает маршрут, отвечающий на путь, если такой есть). `probes.NewStaticAppRoutes` принимает список путей, записанных в виде шаблонов. Маршрут, отвечающий на любой путь (catch-all одностраничного приложения), указывать нельзя: иначе «вашим» оказался бы любой путь из каталога. Пути, которые принадлежат вам, но на которые не отвечает ни один маршрут приложения (страница, которую отдаёт стоящий перед ним веб-сервер, или старая ссылка, оставленная рабочей), добавляются в исключения каталога.

## Срабатывания без блокировки {#hits-that-do-not-ban}

Как и в случае с [ханипотом (honeypot)](honeypot.md#hits-that-do-not-ban), запрос с внутреннего адреса отклоняется, но адрес никогда не блокируется; ручная блокировка остаётся без изменений; клиент, использующий User-Agent доверенного краулера без подтверждения, блокируется не более чем на 10 минут; а запрос, отправленный браузером по инициативе другого сайта (например, `<img>` на чужой странице, указывающий на `/.env`), отклоняется, но не приводит к блокировке, если `BanCrossSite` не равно true ([Блокировка запросов, отправленных по инициативе других сайтов](cross-site-bans.md)).

Размещайте этот этап после правила IP, сохранённых правил и доверенных краулеров. Прежде чем направлять на сайт собственные сканеры безопасности, добавьте их в список разрешённых.
