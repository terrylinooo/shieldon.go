# التخزين {#storage}

[كل التوثيق](README.md)

يحتفظ Shieldon بأربعة أنواع من الحالة: القواعد (حالات الحظر والسماح)، والعدّادات (إحصاءات المرشّحات، ورموز اختبار CAPTCHA المستخدَمة، والحماية من إغراق التنبيهات)، والسجلات، والإعدادات. ولكل منها عقد (Contract) وعدة مخازن.

| الحالة | العقد | المخازن |
|---|---|---|
| القواعد | `rules.RuleRepository` | `sqlstore.NewRuleRepository`، `storage.NewInMemoryRuleRepository` |
| العدّادات | `contracts.CounterStore` | `sqlstore.NewCounterStore`، و`cachestore.NewCounterStore` فوق أي `contracts.Cache`، و`storage.NewInMemoryCounterStore` |
| السجلات | `logs.Repository` | `sqlstore.NewLogRepository`، `storage.NewInMemoryLogRepository` |
| الإعدادات | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`، `storage.NewInMemorySettingsRepository` |
| حالة المزامنة مع الحافة | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`، `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

تعمل الحزمة `storage/sqlstore` مع MySQL (وMariaDB) وPostgreSQL وSQLite عبر `database/sql`. استورد المشغّل (Driver) الذي تختاره؛ فهذه الوحدة لا تستورد أيًّا منها:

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

الجداول هي نفسها جداول مشروع PHP، بالأسماء والأعمدة ذاتها، لذا يمكن لخدمة PHP وخدمة Go أن تتشاركاها. مع استثناء واحد: بيانات الاعتماد في جدول الإعدادات مختومة بواسطة `SecretBox` الخاص بكل طرف (أداة التشفير في Laravel لدى PHP، و`settings.AESGCMBox` عادةً لدى Go)، ولا يستطيع فتحها إلا الطرف الذي ختمها؛ أما الطرف الآخر فيحصل على `settings.ErrUnreadableSecret`. وعندما يتشارك الطرفان جدول إعدادات واحدًا، فزوّدهما بصندوق مشفّر يستطيع كلاهما فتحه، أو أبقِ بيانات الاعتماد في الإعداد الثابت ([الإعدادات](configuration.md#run-time-settings)). وتُرجع `Schema.Statements()` شيفرة SQL لتستخدمها في أداة الترحيل (Migration) الخاصة بك.

## الذاكرات المؤقتة {#caches}

تحفظ `storage/cachestore` العدّادات في أي ذاكرة مؤقتة (Cache) تطبّق `contracts.Cache` (أي `Get`، و`Set` مع مدة صلاحية TTL، و`Delete`): ويكفي لذلك محوّل (Adapter) صغير فوق Redis أو Memcached. ولا تدعم الذاكرة المؤقتة الزيادة الذرّية، لذا قد يضيع عدٌّ بين حين وآخر حين يَعُدّ خادمان في اللحظة نفسها؛ أما مخزن العدّادات في SQL فدقيق تمامًا. و`storage/filecache` هي `contracts.Cache` في مجلد محلي، تتشاركها عمليات الجهاز الواحد.

## في الذاكرة {#in-memory}

تعيش مخازن `storage.NewInMemory*` داخل العملية: وهي مناسبة للاختبارات ولعملية واحدة. وتضيع القواعد والسجلات عند انتهاء العملية.

## عدة خوادم {#several-servers}

خلف موازِن أحمال، يجب أن تتشارك جميع الخوادم مخزن القواعد ومخزن العدّادات وأسرار اختبار CAPTCHA؛ وإلا فإن كل خادم يَعُدّ وحده، فيتسلّل العميل الذي يوزّع طلباته عليها من تحت الحدود. وتسرد صفحة [التشغيل على عدة خوادم](several-servers.md) أين تُحفظ كل حالة وما الذي يتعطّل حين لا تكون مشتركة.

## التنظيف المجدول {#scheduled-clean-up}

تُزال القواعد المنتهية والسجلات القديمة والعدّادات المنتهية بواسطة مهمة مجدولة، وليس أثناء الطلبات أبدًا: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` للقواعد والسجلات، و`Prune(ctx)` الخاصة بمخزن العدّادات في SQL للعدّادات (أما المخزن في الذاكرة فينظّف نفسه بنفسه، والذاكرة المؤقتة تُنهي صلاحية مدخلاتها). راجع [من دون البرمجية الوسيطة](without-middleware.md#scheduled-clean-up).

## انظر أيضًا {#see-also}

- [التشغيل على عدة خوادم](several-servers.md).
- [الإعدادات](configuration.md#run-time-settings): مخزن الإعدادات.
- [التوسيع](extending.md#other-stores-and-channels): مخازن من إنشائك.
