# مسابر الفحص {#scanner-probes}

[كل التوثيق](README.md)

تجرّب ماسحات الثغرات الأمنية المسارات نفسها على كل موقع: `/.env` و`/.git/config` و`/wp-login.php` و`/phpmyadmin/` و`/backup.sql`، أو اسم صدفة ويب (Web Shell). ترفض `checks.ProbeRule` هذه الطلبات، وتحظر العميل الذي يواصل المحاولة.

## الإعداد {#setting-it-up}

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

![كيف يصل مسبار الفحص إلى جدار الحماية: تغلّف البرمجية الوسيطة الموجّه بأكمله، فيُفحص كل طلب قبل التوجيه، سواء كان له مسار معرَّف أم لا؛ ترفض مرحلة مسابر الفحص المسار الموجود في الفهرس بالرمز 403 وتحظر العميل عند المسبار الثالث خلال 10 دقائق، بينما يصل المسار المُدرج في ProbeConfig.Routes إلى المعالِج الخاص بك دائمًا.](../../images/probes.svg)

لا ترى المرحلة إلا الطلبات التي تصل إليها، ومعظم المسابر تستهدف مسارات لا يخدمها أي مسار في تطبيقك؛ لذا غلّف الموجّه بأكمله بـ[البرمجية الوسيطة](middleware.md)، لا مسارات منفردة.

## ما الذي تفعله {#what-it-does}

يُرفض أي طلب لمسار مسبار، أيًّا كانت طريقته (بالسبب `scan_probe`)، ويُحظر العميل بمجرد أن يرسل `BanAfter` طلبًا من هذا النوع خلال `BanWindow` ثانية (3 طلبات خلال 10 دقائق افتراضيًا)، ويستمر الحظر مدة `BanSeconds` (يومًا واحدًا؛ والقيمة nil تجعله دائمًا، وهذا يدفعه أيضًا إلى [جدران الحماية الطرفية](edge-firewalls.md)). ولا يهدف هذا العدّ إلا إلى تجنيب الشخص الذي اتبع رابطًا قديمًا واحدًا، في حين يجرّب الماسح العشرات.

- يُحفظ العدّ في مخزن العدّادات المُمرَّر إلى `RequestedBans`، فتتشاركه خوادمك إذا كان المخزن مشتركًا بينها. ومن دون مخزن عدّادات، يُخزَّن الحظر عند المسبار الأول.
- يجمع العدّ النافذة الحالية والنافذة التي سبقتها، فيظل الماسح الذي يوزّع مسابره على حافة النافذة محسوبًا.
- يُحسب عميل IPv6 بحسب شبكته، كما يفعل مرشّح التكرار.
- يُرسَل [تنبيه](alerts.md) بالحظر باسم `probe_ban`.

## الفهرس {#the-catalogue}

تحتوي `probes.DefaultGroups()` على المجموعات، وتُحدَّث مع الوحدة:

| المجموعة | أمثلة |
|---|---|
| `dotfiles` | `.env` و`.env.*` و`.git/` و`.svn/` و`.aws/` و`.ssh/` و`.htpasswd` و`.DS_Store` و`.idea/`، على أي عمق |
| `wordpress` | `wp-login.php` و`xmlrpc.php` و`wp-config.php*` و`wp-admin/` و`wp-includes/` و`wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/` و`adminer*.php` على أي عمق؛ و`/pma/` و`/adminer/` من الجذر |
| `server_info` | `phpinfo.php` و`info.php` و`server-status` |
| `cms` | مسارات Drupal وJoomla وMagento وTYPO3 وغيرها من أنظمة إدارة المحتوى |
| `frameworks` | `_ignition/` و`telescope/` و`horizon/` و`_debugbar/` و`vendor/phpunit/`؛ و`/actuator/` من الجذر |
| `config_files` | `config.json` و`config.php.bak` و`web.config` و`docker-compose.yml` و`composer.json` |
| `backups` | `*.sql` وأرشيفاته، و`backup.zip` و`site.tar.gz` ونسخ المحررات؛ و`/backup/` و`/backups/` من الجذر |
| `webshells` | `shell*.php` و`c99.php` و`wso*.php` و`alfa*.php` |
| `devices` | مسارات الموجّهات الشبكية، وبوابات VPN، وExchange وTomcat وWebLogic وSolr |
| `php_files` | أي عنوان URL ينتهي بـ`.php` أو `.asp` أو `.aspx` أو `.jsp`؛ معطّلة افتراضيًا (`probes.DefaultOff()`) |

تُرجع `probes.Groups(off)` المجموعات دون تلك التي تسمّيها. ولا يخدم موقع Go أي ملف `.php`، لذا يمكنه عادةً تفعيل `php_files`: مرّر `probes.DefaultGroups()` كاملةً.

## كتابة نمط {#writing-a-pattern}

| النمط | ما يطابقه |
|---|---|
| `/wp-login.php` | هذا المسار، بدءًا من الجذر. |
| `/wp-admin/` | الشرطة `/` في النهاية: المسار وكل ما تحته. |
| `/*.sql` | تمثّل `*` أي أحرف ضمن مقطع واحد. |
| `**/.env` | المقطع الأول `**` يطابق على أي عمق: `/.env` و`/api/.env` على حدّ سواء. |

لا يُفرَّق بين الأحرف الكبيرة والصغيرة. ويحتاج النمط إلى 3 أحرف على الأقل عدا `*` و`/`، وإلى 8 نجوم على الأكثر، حتى لا يستطيع أي نمط أن يطابق كل المسارات. وتُقارن المسارات بعد فك ترميزها وحلّها، لذا فإن `/%2eenv` و`//.env` و`/x/../.env` و`/.ENV` و`/.env.` كلها تُعدّ `/.env`. وتُرجع `probes.NewProbeCatalogue` الخطأ `*probes.InvalidProbePatternError` عند نمط ترفضه.

## مسار تطبيقك يغلب دائمًا {#a-route-of-your-app-always-wins}

المسار الذي يخدمه تطبيقك لا يُعدّ مسبارًا أبدًا، مهما قالت الأنماط. مرّر المسارات في `ProbeConfig.Routes`، وهي من النوع `probes.AppRoutes` (بطريقة واحدة: المسار الذي يجيب عن مسار معيّن، إن وُجد). وتأخذ `probes.NewStaticAppRoutes` قائمة مسارات مكتوبة على هيئة أنماط. أما المسار الذي يجيب عن أي شيء (المسار الشامل في تطبيق الصفحة الواحدة) فيجب ألا يُدرج: وإلا لما كان أي مسار مسبار «تابعًا لك». والمسارات التابعة لك التي لا يجيب عنها أي مسار في التطبيق (صفحة يخدمها خادم ويب أمامه، أو رابط قديم يُبقى عليه) تُوضع في استثناءات الفهرس.

## إصابات لا تؤدي إلى الحظر {#hits-that-do-not-ban}

كما في [مصيدة المخترقين](honeypot.md#hits-that-do-not-ban): يُرفض العنوان الداخلي لكنه لا يُحظر أبدًا؛ ويبقى الحظر اليدوي على حاله؛ والعميل الذي يدّعي وكيل المستخدم الخاص بزاحف موثوق دون أن يُتحقق منه يُحظر 10 دقائق على الأكثر؛ وطلب المتصفح المُرسَل لصالح موقع آخر (وسم `<img>` في صفحة شخص ما يشير إلى `/.env`) يُرفض لكنه لا يُحظر ما لم تكن `BanCrossSite` بالقيمة true ([حظر الطلبات المُرسَلة لصالح مواقع أخرى](cross-site-bans.md)).

أبقِ المرحلة بعد قاعدة IP والقواعد المخزّنة والزواحف الموثوقة؛ واسمح لماسحاتك الأمنية الخاصة قبل أن توجّهها إلى الموقع.
