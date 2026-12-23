/**
 * This port's own words (shieldon.go), merged over the dictionaries
 * copied from the PHP package: the messages of the pages this port serves
 * that speak of PHP (php artisan, .env, config/shieldon.php), reworded
 * for Go, and the labels of the System page's rows only this port has.
 * Every language has every key (PANEL.md, "Differences").
 */

const en = {
  'edge.unreadable': 'The sync state cannot be read. Run "shieldon migrate".',
  'secret.hintConfig': 'Comes from the app\'s configuration, not stored here. A value entered here is stored encrypted and never shown again.',
  'logo.configured': 'Set in the app\'s configuration',
  'system.intro': 'How this install is set up and whether it is healthy, without opening the configuration or running a command. Read only: nothing on this page changes a setting.',
  'system.healthIntro': 'The panel\'s health checks, run each time this page loads, without network calls.',
  'system.healthNetworkIntro': 'The panel\'s health checks with the network checks: each edge firewall was asked for its list.',
  'system.envVar': 'Environment variable:',
  'system.storageIntro': 'Where the short-lived counters, the rules, the firewall log and the settings are kept, as the app\'s configuration chooses. Starting the counters over lifts no ban.',
  'system.storage.settings.what': 'What was changed on the Settings page, over the app\'s configuration.',
  'system.storage.hint.sqlite': 'Kept on this server only: an sqlite file, or this process\'s memory. Fine on a single server. On several, each keeps its own rules, log and settings: use a database server such as MySQL or PostgreSQL.',
  'system.storage.hint.single_server': 'Fine on a single server. Behind a load balancer each server counts on its own, and requests spread over the servers slip under the limits: set counters.driver to database on MySQL or PostgreSQL, or to cache over a Redis every server shares.',
  'system.storage.hint.cacheSqlite': 'The counters are in an sqlite file, which no other server reads. Fine on a single server. Behind a load balancer each server counts on its own: keep them in MySQL or PostgreSQL, or set counters.driver to cache over a Redis every server shares.',
  'system.row.go': 'Go',
  'system.row.platform': 'Platform',
  'system.row.secret_key': 'Panel secret key',
  'system.row.secure_cookie': 'HTTPS-only session cookie',
  'system.row.database': 'Database driver',
};

/** A key of this port's words. */
export type PortKey = keyof typeof en;

type PortMessages = Record<PortKey, string>;

const zh_TW: PortMessages = {
  'edge.unreadable': '無法讀取同步狀態。請執行「shieldon migrate」。',
  'secret.hintConfig': '來自應用程式的設定，沒有存在這裡。在這裡輸入的新值會加密儲存，之後不會再顯示。',
  'logo.configured': '在應用程式的設定中設定',
  'system.intro': '這套網站怎麼設定、運作是否正常，不用打開設定檔或執行指令就看得到。這一頁只能看：不會改動任何設定。',
  'system.healthIntro': '後台的健康檢查，每次開這一頁都會跑，不會連外部網路。',
  'system.healthNetworkIntro': '後台的健康檢查加上網路檢查：已向每個邊緣防火牆讀取它的清單。',
  'system.envVar': '環境變數：',
  'system.storageIntro': '短期的計數器、規則、防火牆紀錄和設定各存在哪裡，由應用程式的設定決定。計數器歸零不會解除任何封鎖。',
  'system.storage.settings.what': '在「設定」頁改過的值，優先於應用程式的設定。',
  'system.storage.hint.sqlite': '只存在這台主機上：一個 sqlite 檔案，或這個行程的記憶體。單台主機沒問題；多台主機時每台各有自己的規則、紀錄和設定，請改用 MySQL、PostgreSQL 這類資料庫伺服器。',
  'system.storage.hint.single_server': '單台主機沒問題。放在負載平衡後面時，每台主機各數各的，請求分散到不同主機就能躲過上限：請把 counters.driver 設為 database 並使用 MySQL 或 PostgreSQL，或設為 cache 並使用所有主機共用的 Redis。',
  'system.storage.hint.cacheSqlite': '計數器存在 sqlite 檔案裡，其他主機讀不到。單台主機沒問題；放在負載平衡後面時每台主機各數各的，請改存到 MySQL 或 PostgreSQL，或把 counters.driver 設為 cache 並使用所有主機共用的 Redis。',
  'system.row.go': 'Go',
  'system.row.platform': '平台',
  'system.row.secret_key': '後台金鑰',
  'system.row.secure_cookie': '只透過 HTTPS 傳送的 session cookie',
  'system.row.database': '資料庫驅動',
};

const zh_CN: PortMessages = {
  'edge.unreadable': '无法读取同步状态。请运行“shieldon migrate”。',
  'secret.hintConfig': '来自应用的配置，未保存在这里。在这里输入的新值会加密保存，之后不会再显示。',
  'logo.configured': '在应用的配置中设置',
  'system.intro': '这个安装是如何配置的、运行是否正常，无需打开配置文件或运行命令即可查看。此页面只读：不会更改任何设置。',
  'system.healthIntro': '后台的健康检查，每次打开此页面时运行，不会访问外部网络。',
  'system.healthNetworkIntro': '后台的健康检查加上网络检查：已向每个边缘防火墙读取其列表。',
  'system.envVar': '环境变量：',
  'system.storageIntro': '短期计数器、规则、防火墙日志和设置分别保存在哪里，由应用的配置决定。计数器清零不会解除任何封禁。',
  'system.storage.settings.what': '在“设置”页更改过的值，优先于应用的配置。',
  'system.storage.hint.sqlite': '只保存在这台服务器上：一个 sqlite 文件，或本进程的内存。单台服务器没问题；多台服务器时每台各有自己的规则、日志和设置，请改用 MySQL、PostgreSQL 这类数据库服务器。',
  'system.storage.hint.single_server': '单台服务器没有问题。部署在负载均衡后面时，每台服务器各自计数，请求分散到不同服务器就能绕过限制：请将 counters.driver 设为 database 并使用 MySQL 或 PostgreSQL，或设为 cache 并使用所有服务器共享的 Redis。',
  'system.storage.hint.cacheSqlite': '计数器保存在 sqlite 文件中，其他服务器读不到。单台服务器没有问题；放在负载均衡后面时每台服务器各自计数，请改存到 MySQL 或 PostgreSQL，或将 counters.driver 设为 cache 并使用所有服务器共享的 Redis。',
  'system.row.go': 'Go',
  'system.row.platform': '平台',
  'system.row.secret_key': '后台密钥',
  'system.row.secure_cookie': '仅通过 HTTPS 发送的会话 Cookie',
  'system.row.database': '数据库驱动',
};

const ja: PortMessages = {
  'edge.unreadable': '同期状態を読み取れません。「shieldon migrate」を実行してください。',
  'secret.hintConfig': 'アプリの設定の値で、ここには保存されていません。ここで入力した値は暗号化して保存され、二度と表示されません。',
  'logo.configured': 'アプリの設定で設定',
  'system.intro': 'このインストールの設定と正常に動いているかを、設定ファイルを開いたりコマンドを実行したりせずに確認できます。閲覧専用で、このページから設定は変わりません。',
  'system.healthIntro': '管理画面のヘルスチェックです。このページを開くたびに、外部ネットワークへの接続なしで実行されます。',
  'system.healthNetworkIntro': '管理画面のヘルスチェックとネットワークチェックです。各エッジファイアウォールにリストを問い合わせました。',
  'system.envVar': '環境変数：',
  'system.storageIntro': '短期間のカウンター、ルール、ファイアウォールのログ、設定の保存先は、アプリの設定で決まります。カウンターをリセットしてもブロックは解除されません。',
  'system.storage.settings.what': '設定ページで変更した値。アプリの設定より優先されます。',
  'system.storage.hint.sqlite': 'このサーバー上だけに保存されます（sqlite ファイル、またはこのプロセスのメモリ）。単一サーバーなら問題ありません。複数台の場合は各サーバーがそれぞれ別のルール・ログ・設定を持つことになるため、MySQL や PostgreSQL などのデータベースサーバーを使ってください。',
  'system.storage.hint.single_server': '単一サーバーなら問題ありません。ロードバランサー配下では各サーバーが別々に数えるため、リクエストを分散させると上限をすり抜けられます。counters.driver を database にして MySQL か PostgreSQL を使うか、cache にして全サーバーで共有する Redis を使ってください。',
  'system.storage.hint.cacheSqlite': 'カウンターは sqlite ファイルにあり、他のサーバーからは読めません。単一サーバーなら問題ありません。ロードバランサーの背後では各サーバーが別々に数えるため、MySQL か PostgreSQL に保存するか、counters.driver を cache にして全サーバーで共有する Redis を使ってください。',
  'system.row.go': 'Go',
  'system.row.platform': 'プラットフォーム',
  'system.row.secret_key': '管理画面の秘密鍵',
  'system.row.secure_cookie': 'HTTPS 限定のセッション Cookie',
  'system.row.database': 'データベースドライバー',
};

const ko: PortMessages = {
  'edge.unreadable': '동기화 상태를 읽을 수 없습니다. "shieldon migrate"를 실행하세요.',
  'secret.hintConfig': '앱 설정에서 오는 값으로, 여기에 저장되어 있지 않습니다. 여기에 입력한 값은 암호화되어 저장되며 다시 표시되지 않습니다.',
  'logo.configured': '앱 설정에서 지정',
  'system.intro': '이 설치가 어떻게 설정되어 있고 정상인지, 설정 파일을 열거나 명령을 실행하지 않고 확인합니다. 읽기 전용: 이 페이지에서는 어떤 설정도 바뀌지 않습니다.',
  'system.healthIntro': '관리자 패널의 상태 점검으로, 이 페이지를 열 때마다 네트워크 호출 없이 실행됩니다.',
  'system.healthNetworkIntro': '관리자 패널의 상태 점검과 네트워크 점검: 각 엣지 방화벽에 목록을 요청했습니다.',
  'system.envVar': '환경 변수:',
  'system.storageIntro': '단기 카운터, 규칙, 방화벽 로그, 설정을 어디에 보관할지는 앱 설정이 정합니다. 카운터를 초기화해도 차단은 해제되지 않습니다.',
  'system.storage.settings.what': '설정 페이지에서 변경한 값으로, 앱 설정보다 우선합니다.',
  'system.storage.hint.sqlite': '이 서버에만 보관됩니다: sqlite 파일 또는 이 프로세스의 메모리. 서버 한 대라면 괜찮습니다. 여러 대라면 서버마다 규칙, 로그, 설정을 따로 갖게 되므로 MySQL이나 PostgreSQL 같은 데이터베이스 서버를 사용하세요.',
  'system.storage.hint.single_server': '서버가 하나라면 문제없습니다. 부하 분산기 뒤에서는 서버마다 따로 집계하므로, 여러 서버로 분산된 요청은 한도에 걸리지 않습니다. counters.driver를 database로 설정해 MySQL이나 PostgreSQL을 사용하거나, cache로 설정해 모든 서버가 공유하는 Redis를 사용하세요.',
  'system.storage.hint.cacheSqlite': '카운터가 sqlite 파일에 있어 다른 서버는 읽지 못합니다. 서버가 하나라면 문제없지만, 부하 분산기 뒤에서는 서버마다 따로 집계합니다. MySQL이나 PostgreSQL에 보관하거나, counters.driver를 cache로 설정해 모든 서버가 공유하는 Redis를 사용하세요.',
  'system.row.go': 'Go',
  'system.row.platform': '플랫폼',
  'system.row.secret_key': '패널 비밀 키',
  'system.row.secure_cookie': 'HTTPS 전용 세션 쿠키',
  'system.row.database': '데이터베이스 드라이버',
};

const fr: PortMessages = {
  'edge.unreadable': 'Impossible de lire l\'état de synchronisation. Exécutez « shieldon migrate ».',
  'secret.hintConfig': 'Provient de la configuration de l\'application, non stocké ici. Une valeur saisie ici est stockée chiffrée et jamais réaffichée.',
  'logo.configured': 'Défini dans la configuration de l\'application',
  'system.intro': 'Comment cette installation est configurée et si elle est saine, sans ouvrir la configuration ni exécuter de commande. Lecture seule : rien sur cette page ne modifie de paramètre.',
  'system.healthIntro': 'Les vérifications de santé du panneau, exécutées à chaque chargement de cette page, sans appels réseau.',
  'system.healthNetworkIntro': 'Les vérifications de santé du panneau, avec les vérifications réseau : chaque pare-feu périphérique a été interrogé pour sa liste.',
  'system.envVar': 'Variable d\'environnement :',
  'system.storageIntro': 'Où sont conservés les compteurs éphémères, les règles, le journal du pare-feu et les paramètres, selon la configuration de l\'application. Remettre les compteurs à zéro ne lève aucun blocage.',
  'system.storage.settings.what': 'Ce qui a été modifié sur la page Paramètres par-dessus la configuration de l\'application.',
  'system.storage.hint.sqlite': 'Conservé sur ce serveur seulement : un fichier sqlite, ou la mémoire de ce processus. Convient sur un seul serveur. Sur plusieurs, chacun conserve ses propres règles, journaux et paramètres : utilisez un serveur de base de données comme MySQL ou PostgreSQL.',
  'system.storage.hint.single_server': 'Convient sur un seul serveur. Derrière un équilibreur de charge, chaque serveur compte séparément et les requêtes réparties passent sous les limites : réglez counters.driver sur database avec MySQL ou PostgreSQL, ou sur cache avec un Redis partagé par tous les serveurs.',
  'system.storage.hint.cacheSqlite': 'Les compteurs sont dans un fichier sqlite, qu\'aucun autre serveur ne lit. Convient sur un seul serveur. Derrière un équilibreur de charge, chaque serveur compte séparément : conservez-les dans MySQL ou PostgreSQL, ou réglez counters.driver sur cache avec un Redis partagé par tous les serveurs.',
  'system.row.go': 'Go',
  'system.row.platform': 'Plateforme',
  'system.row.secret_key': 'Clé secrète du panneau',
  'system.row.secure_cookie': 'Cookie de session HTTPS uniquement',
  'system.row.database': 'Pilote de base de données',
};

const de: PortMessages = {
  'edge.unreadable': 'Der Synchronisierungsstatus kann nicht gelesen werden. Führen Sie „shieldon migrate“ aus.',
  'secret.hintConfig': 'Stammt aus der Konfiguration der App und wird hier nicht gespeichert. Ein hier eingegebener Wert wird verschlüsselt gespeichert und nie wieder angezeigt.',
  'logo.configured': 'In der Konfiguration der App festgelegt',
  'system.intro': 'Wie diese Installation eingerichtet ist und ob sie fehlerfrei läuft – ohne die Konfiguration zu öffnen oder einen Befehl auszuführen. Nur lesend: Nichts auf dieser Seite ändert eine Einstellung.',
  'system.healthIntro': 'Die Zustandsprüfungen des Panels, bei jedem Laden dieser Seite ausgeführt, ohne Netzwerkaufrufe.',
  'system.healthNetworkIntro': 'Die Zustandsprüfungen des Panels mit den Netzwerkprüfungen: Jede Edge-Firewall wurde nach ihrer Liste gefragt.',
  'system.envVar': 'Umgebungsvariable:',
  'system.storageIntro': 'Wo die kurzlebigen Zähler, die Regeln, das Firewall-Protokoll und die Einstellungen liegen, legt die Konfiguration der App fest. Das Zurücksetzen der Zähler hebt keine Sperre auf.',
  'system.storage.settings.what': 'Was auf der Seite „Einstellungen“ geändert wurde, über der Konfiguration der App.',
  'system.storage.hint.sqlite': 'Nur auf diesem Server gespeichert: in einer sqlite-Datei oder im Speicher dieses Prozesses. Auf einem einzelnen Server in Ordnung. Bei mehreren hat jeder seine eigenen Regeln, Protokolle und Einstellungen: Verwenden Sie einen Datenbankserver wie MySQL oder PostgreSQL.',
  'system.storage.hint.single_server': 'Auf einem einzelnen Server in Ordnung. Hinter einem Load Balancer zählt jeder Server für sich, und auf mehrere Server verteilte Anfragen bleiben unter den Limits: Setzen Sie counters.driver auf database mit MySQL oder PostgreSQL oder auf cache mit einem Redis, den alle Server teilen.',
  'system.storage.hint.cacheSqlite': 'Die Zähler liegen in einer sqlite-Datei, die kein anderer Server liest. Auf einem einzelnen Server in Ordnung. Hinter einem Load Balancer zählt jeder Server für sich: Speichern Sie sie in MySQL oder PostgreSQL, oder setzen Sie counters.driver auf cache mit einem Redis, den alle Server teilen.',
  'system.row.go': 'Go',
  'system.row.platform': 'Plattform',
  'system.row.secret_key': 'Geheimer Schlüssel des Panels',
  'system.row.secure_cookie': 'Sitzungscookie nur über HTTPS',
  'system.row.database': 'Datenbanktreiber',
};

const es: PortMessages = {
  'edge.unreadable': 'No se puede leer el estado de sincronización. Ejecuta «shieldon migrate».',
  'secret.hintConfig': 'Viene de la configuración de la aplicación, no se guarda aquí. Un valor introducido aquí se guarda cifrado y no se vuelve a mostrar.',
  'logo.configured': 'Definido en la configuración de la aplicación',
  'system.intro': 'Cómo está configurada esta instalación y si funciona bien, sin abrir la configuración ni ejecutar comandos. Solo lectura: nada en esta página cambia un ajuste.',
  'system.healthIntro': 'Las comprobaciones de estado del panel, que se ejecutan cada vez que se carga esta página, sin llamadas de red.',
  'system.healthNetworkIntro': 'Las comprobaciones de estado del panel con las comprobaciones de red: se pidió su lista a cada cortafuegos perimetral.',
  'system.envVar': 'Variable de entorno:',
  'system.storageIntro': 'Dónde se guardan los contadores de corta duración, las reglas, el registro del cortafuegos y los ajustes, según la configuración de la aplicación. Reiniciar los contadores no levanta ningún bloqueo.',
  'system.storage.settings.what': 'Lo que se cambió en la página Ajustes, por encima de la configuración de la aplicación.',
  'system.storage.hint.sqlite': 'Se guarda solo en este servidor: un archivo sqlite o la memoria de este proceso. Sirve con un solo servidor. Con varios, cada uno tiene sus propias reglas, registro y ajustes: usa un servidor de bases de datos como MySQL o PostgreSQL.',
  'system.storage.hint.single_server': 'Válido en un solo servidor. Detrás de un balanceador de carga, cada servidor cuenta por su cuenta y las solicitudes repartidas entre los servidores quedan por debajo de los límites: ponga counters.driver en database con MySQL o PostgreSQL, o en cache con un Redis que compartan todos los servidores.',
  'system.storage.hint.cacheSqlite': 'Los contadores están en un archivo sqlite que ningún otro servidor lee. Válido en un solo servidor. Detrás de un balanceador de carga, cada servidor cuenta por su cuenta: guárdelos en MySQL o PostgreSQL, o ponga counters.driver en cache con un Redis que compartan todos los servidores.',
  'system.row.go': 'Go',
  'system.row.platform': 'Plataforma',
  'system.row.secret_key': 'Clave secreta del panel',
  'system.row.secure_cookie': 'Cookie de sesión solo por HTTPS',
  'system.row.database': 'Controlador de base de datos',
};

const pt_BR: PortMessages = {
  'edge.unreadable': 'Não é possível ler o estado da sincronização. Execute "shieldon migrate".',
  'secret.hintConfig': 'Vem da configuração do aplicativo, não fica armazenado aqui. Um valor digitado aqui é armazenado criptografado e nunca mais exibido.',
  'logo.configured': 'Definido na configuração do aplicativo',
  'system.intro': 'Como esta instalação está configurada e se está saudável, sem abrir a configuração nem executar comandos. Somente leitura: nada nesta página altera uma configuração.',
  'system.healthIntro': 'As verificações de saúde do painel, executadas sempre que esta página carrega, sem chamadas de rede.',
  'system.healthNetworkIntro': 'As verificações de saúde do painel com as verificações de rede: cada firewall de borda foi consultado sobre sua lista.',
  'system.envVar': 'Variável de ambiente:',
  'system.storageIntro': 'Onde ficam os contadores de curta duração, as regras, o log do firewall e as configurações, conforme a configuração do aplicativo. Zerar os contadores não remove nenhum bloqueio.',
  'system.storage.settings.what': 'O que foi alterado na página Configurações, acima da configuração do aplicativo.',
  'system.storage.hint.sqlite': 'Fica só neste servidor: um arquivo sqlite ou a memória deste processo. Funciona com um único servidor. Com vários, cada um tem suas próprias regras, log e configurações: use um servidor de banco de dados como MySQL ou PostgreSQL.',
  'system.storage.hint.single_server': 'Funciona bem em um único servidor. Atrás de um balanceador de carga, cada servidor conta por conta própria, e requisições distribuídas entre eles escapam dos limites: defina counters.driver como database com MySQL ou PostgreSQL, ou como cache com um Redis compartilhado por todos os servidores.',
  'system.storage.hint.cacheSqlite': 'Os contadores estão em um arquivo sqlite, que nenhum outro servidor lê. Funciona bem em um único servidor. Atrás de um balanceador de carga, cada servidor conta por conta própria: guarde-os em MySQL ou PostgreSQL, ou defina counters.driver como cache com um Redis compartilhado por todos os servidores.',
  'system.row.go': 'Go',
  'system.row.platform': 'Plataforma',
  'system.row.secret_key': 'Chave secreta do painel',
  'system.row.secure_cookie': 'Cookie de sessão só por HTTPS',
  'system.row.database': 'Driver do banco de dados',
};

const it: PortMessages = {
  'edge.unreadable': 'Impossibile leggere lo stato della sincronizzazione. Esegui "shieldon migrate".',
  'secret.hintConfig': 'Proviene dalla configurazione dell\'app, non è salvato qui. Un valore inserito qui viene salvato cifrato e non viene più mostrato.',
  'logo.configured': 'Impostato nella configurazione dell\'app',
  'system.intro': 'Come è configurata questa installazione e se funziona bene, senza aprire la configurazione né eseguire comandi. Sola lettura: niente in questa pagina modifica un\'impostazione.',
  'system.healthIntro': 'I controlli di stato del pannello, eseguiti a ogni caricamento di questa pagina, senza chiamate di rete.',
  'system.healthNetworkIntro': 'I controlli di stato del pannello con i controlli di rete: a ogni firewall perimetrale è stato chiesto il suo elenco.',
  'system.envVar': 'Variabile d\'ambiente:',
  'system.storageIntro': 'Dove sono conservati i contatori a breve termine, le regole, il registro del firewall e le impostazioni, come stabilisce la configurazione dell\'app. Azzerare i contatori non revoca alcun blocco.',
  'system.storage.settings.what': 'Ciò che è stato modificato nella pagina Impostazioni, sopra la configurazione dell\'app.',
  'system.storage.hint.sqlite': 'Conservato solo su questo server: un file sqlite o la memoria di questo processo. Va bene con un solo server. Con più server, ognuno ha regole, registro e impostazioni propri: usa un server di database come MySQL o PostgreSQL.',
  'system.storage.hint.single_server': 'Va bene con un solo server. Dietro un bilanciatore del carico ogni server conta per conto proprio e le richieste distribuite tra i server sfuggono ai limiti: imposta counters.driver su database con MySQL o PostgreSQL, oppure su cache con un Redis condiviso da tutti i server.',
  'system.storage.hint.cacheSqlite': 'I contatori si trovano in un file sqlite, che nessun altro server legge. Va bene con un solo server. Dietro un bilanciatore del carico ogni server conta per conto proprio: tienili in MySQL o PostgreSQL, oppure imposta counters.driver su cache con un Redis condiviso da tutti i server.',
  'system.row.go': 'Go',
  'system.row.platform': 'Piattaforma',
  'system.row.secret_key': 'Chiave segreta del pannello',
  'system.row.secure_cookie': 'Cookie di sessione solo HTTPS',
  'system.row.database': 'Driver del database',
};

const ru: PortMessages = {
  'edge.unreadable': 'Не удаётся прочитать состояние синхронизации. Выполните «shieldon migrate».',
  'secret.hintConfig': 'Берётся из конфигурации приложения и здесь не хранится. Введённое здесь значение сохраняется в зашифрованном виде и больше не показывается.',
  'logo.configured': 'Задан в конфигурации приложения',
  'system.intro': 'Как настроена эта установка и всё ли с ней в порядке — без открытия конфигурации и запуска команд. Только просмотр: ничто на этой странице не меняет настройки.',
  'system.healthIntro': 'Проверки состояния панели, выполняются при каждой загрузке этой страницы, без сетевых запросов.',
  'system.healthNetworkIntro': 'Проверки состояния панели вместе с сетевыми проверками: у каждого пограничного файрвола был запрошен его список.',
  'system.envVar': 'Переменная окружения:',
  'system.storageIntro': 'Где хранятся краткосрочные счётчики, правила, журнал файрвола и настройки, определяет конфигурация приложения. Сброс счётчиков не снимает ни одной блокировки.',
  'system.storage.settings.what': 'То, что изменено на странице «Настройки», поверх конфигурации приложения.',
  'system.storage.hint.sqlite': 'Хранится только на этом сервере: в файле sqlite или в памяти этого процесса. Подходит для одного сервера. При нескольких у каждого будут свои правила, журнал и настройки: используйте сервер баз данных, например MySQL или PostgreSQL.',
  'system.storage.hint.single_server': 'Подходит для одного сервера. За балансировщиком нагрузки каждый сервер считает сам по себе, и запросы, распределённые по серверам, проходят ниже лимитов: задайте counters.driver значение database с MySQL или PostgreSQL либо cache с Redis, общим для всех серверов.',
  'system.storage.hint.cacheSqlite': 'Счётчики хранятся в файле sqlite, который другие серверы не читают. Подходит для одного сервера. За балансировщиком нагрузки каждый сервер считает сам по себе: храните их в MySQL или PostgreSQL либо задайте counters.driver значение cache с Redis, общим для всех серверов.',
  'system.row.go': 'Go',
  'system.row.platform': 'Платформа',
  'system.row.secret_key': 'Секретный ключ панели',
  'system.row.secure_cookie': 'Cookie сеанса только по HTTPS',
  'system.row.database': 'Драйвер базы данных',
};

const tr: PortMessages = {
  'edge.unreadable': 'Senkronizasyon durumu okunamıyor. "shieldon migrate" komutunu çalıştırın.',
  'secret.hintConfig': 'Uygulamanın yapılandırmasından gelir, burada saklanmaz. Buraya girilen değer şifrelenerek saklanır ve bir daha gösterilmez.',
  'logo.configured': 'Uygulamanın yapılandırmasında ayarlandı',
  'system.intro': 'Bu kurulumun nasıl yapılandırıldığı ve sağlıklı olup olmadığı; yapılandırmayı açmadan veya komut çalıştırmadan. Salt okunur: bu sayfadaki hiçbir şey bir ayarı değiştirmez.',
  'system.healthIntro': 'Panelin sağlık kontrolleri; bu sayfa her yüklendiğinde, ağ çağrısı yapmadan çalışır.',
  'system.healthNetworkIntro': 'Panelin sağlık kontrolleri ve ağ kontrolleri: her uç güvenlik duvarından listesi istendi.',
  'system.envVar': 'Ortam değişkeni:',
  'system.storageIntro': 'Kısa ömürlü sayaçların, kuralların, güvenlik duvarı günlüğünün ve ayarların nerede tutulduğunu uygulamanın yapılandırması belirler. Sayaçları sıfırlamak hiçbir engeli kaldırmaz.',
  'system.storage.settings.what': 'Ayarlar sayfasında değiştirilenler; uygulamanın yapılandırmasının önüne geçer.',
  'system.storage.hint.sqlite': 'Yalnızca bu sunucuda tutulur: bir sqlite dosyasında ya da bu işlemin belleğinde. Tek sunucuda sorun yok. Birden fazla sunucuda her biri kendi kurallarını, günlüğünü ve ayarlarını tutar: MySQL veya PostgreSQL gibi bir veritabanı sunucusu kullanın.',
  'system.storage.hint.single_server': 'Tek sunucuda sorun yok. Bir yük dengeleyicinin arkasında her sunucu kendi başına sayar ve sunuculara dağılan istekler sınırların altında kalır: counters.driver değerini MySQL veya PostgreSQL ile database ya da tüm sunucuların paylaştığı bir Redis ile cache yapın.',
  'system.storage.hint.cacheSqlite': 'Sayaçlar, başka hiçbir sunucunun okumadığı bir sqlite dosyasında. Tek sunucuda sorun yok. Bir yük dengeleyicinin arkasında her sunucu kendi başına sayar: onları MySQL veya PostgreSQL\'de tutun ya da counters.driver değerini tüm sunucuların paylaştığı bir Redis ile cache yapın.',
  'system.row.go': 'Go',
  'system.row.platform': 'Platform',
  'system.row.secret_key': 'Panel gizli anahtarı',
  'system.row.secure_cookie': 'Yalnızca HTTPS oturum çerezi',
  'system.row.database': 'Veritabanı sürücüsü',
};

const vi: PortMessages = {
  'edge.unreadable': 'Không đọc được trạng thái đồng bộ. Hãy chạy "shieldon migrate".',
  'secret.hintConfig': 'Lấy từ cấu hình của ứng dụng, không lưu ở đây. Giá trị nhập ở đây được lưu mã hóa và không bao giờ hiển thị lại.',
  'logo.configured': 'Đặt trong cấu hình của ứng dụng',
  'system.intro': 'Bản cài đặt này được thiết lập thế nào và có hoạt động tốt không, mà không cần mở cấu hình hay chạy lệnh. Chỉ xem: không gì trên trang này thay đổi cài đặt.',
  'system.healthIntro': 'Các kiểm tra tình trạng của bảng quản trị, chạy mỗi lần trang này tải, không gọi mạng.',
  'system.healthNetworkIntro': 'Các kiểm tra tình trạng của bảng quản trị cùng kiểm tra mạng: đã hỏi danh sách của từng tường lửa biên.',
  'system.envVar': 'Biến môi trường:',
  'system.storageIntro': 'Bộ đếm ngắn hạn, quy tắc, nhật ký tường lửa và cài đặt được lưu ở đâu là do cấu hình của ứng dụng quyết định. Đặt lại bộ đếm không gỡ lệnh chặn nào.',
  'system.storage.settings.what': 'Những gì đã thay đổi trên trang Cài đặt, ưu tiên hơn cấu hình của ứng dụng.',
  'system.storage.hint.sqlite': 'Chỉ lưu trên máy chủ này: một tệp sqlite, hoặc bộ nhớ của tiến trình này. Ổn với một máy chủ. Với nhiều máy chủ, mỗi máy giữ quy tắc, nhật ký và cài đặt riêng: hãy dùng máy chủ cơ sở dữ liệu như MySQL hoặc PostgreSQL.',
  'system.storage.hint.single_server': 'Ổn khi chỉ có một máy chủ. Khi đứng sau bộ cân bằng tải, mỗi máy chủ đếm riêng, và các yêu cầu rải ra nhiều máy chủ sẽ lọt dưới giới hạn: hãy đặt counters.driver thành database với MySQL hoặc PostgreSQL, hoặc thành cache với một Redis mà mọi máy chủ dùng chung.',
  'system.storage.hint.cacheSqlite': 'Bộ đếm đang nằm trong một tệp sqlite, không máy chủ nào khác đọc được. Ổn khi chỉ có một máy chủ. Khi đứng sau bộ cân bằng tải, mỗi máy chủ đếm riêng: hãy lưu chúng trong MySQL hoặc PostgreSQL, hoặc đặt counters.driver thành cache với một Redis mà mọi máy chủ dùng chung.',
  'system.row.go': 'Go',
  'system.row.platform': 'Nền tảng',
  'system.row.secret_key': 'Khóa bí mật của bảng quản trị',
  'system.row.secure_cookie': 'Cookie phiên chỉ qua HTTPS',
  'system.row.database': 'Trình điều khiển cơ sở dữ liệu',
};

const id: PortMessages = {
  'edge.unreadable': 'Status sinkronisasi tidak dapat dibaca. Jalankan "shieldon migrate".',
  'secret.hintConfig': 'Berasal dari konfigurasi aplikasi, tidak disimpan di sini. Nilai yang dimasukkan di sini disimpan terenkripsi dan tidak pernah ditampilkan lagi.',
  'logo.configured': 'Diatur di konfigurasi aplikasi',
  'system.intro': 'Bagaimana instalasi ini disiapkan dan apakah sehat, tanpa membuka konfigurasi atau menjalankan perintah. Hanya baca: tidak ada apa pun di halaman ini yang mengubah pengaturan.',
  'system.healthIntro': 'Pemeriksaan kesehatan panel, dijalankan setiap kali halaman ini dimuat, tanpa panggilan jaringan.',
  'system.healthNetworkIntro': 'Pemeriksaan kesehatan panel beserta pemeriksaan jaringan: setiap firewall edge dimintai daftarnya.',
  'system.envVar': 'Variabel lingkungan:',
  'system.storageIntro': 'Tempat penyimpanan penghitung jangka pendek, aturan, log firewall, dan pengaturan ditentukan oleh konfigurasi aplikasi. Mengulang penghitung dari awal tidak mencabut blokir apa pun.',
  'system.storage.settings.what': 'Apa yang diubah di halaman Pengaturan, menimpa konfigurasi aplikasi.',
  'system.storage.hint.sqlite': 'Hanya disimpan di server ini: sebuah berkas sqlite, atau memori proses ini. Cukup untuk satu server. Dengan beberapa server, masing-masing menyimpan aturan, log, dan pengaturannya sendiri: gunakan server basis data seperti MySQL atau PostgreSQL.',
  'system.storage.hint.single_server': 'Aman untuk satu server. Di belakang load balancer, setiap server menghitung sendiri-sendiri, dan permintaan yang tersebar ke beberapa server bisa lolos dari batas: atur counters.driver ke database dengan MySQL atau PostgreSQL, atau ke cache dengan Redis yang dipakai bersama oleh semua server.',
  'system.storage.hint.cacheSqlite': 'Penghitung berada di file sqlite, yang tidak dibaca server lain. Aman untuk satu server. Di belakang load balancer, setiap server menghitung sendiri-sendiri: simpan di MySQL atau PostgreSQL, atau atur counters.driver ke cache dengan Redis yang dipakai bersama oleh semua server.',
  'system.row.go': 'Go',
  'system.row.platform': 'Platform',
  'system.row.secret_key': 'Kunci rahasia panel',
  'system.row.secure_cookie': 'Cookie sesi khusus HTTPS',
  'system.row.database': 'Driver basis data',
};

const ar: PortMessages = {
  'edge.unreadable': 'تتعذّر قراءة حالة المزامنة. شغّل الأمر "shieldon migrate".',
  'secret.hintConfig': 'مصدره إعداد التطبيق، ولا يُحفظ هنا. أي قيمة تُدخلها هنا تُحفظ مشفَّرة ولا تُعرض مرة أخرى أبدًا.',
  'logo.configured': 'مضبوط في إعداد التطبيق',
  'system.intro': 'كيف أُعِدّ هذا التثبيت وهل هو سليم، دون فتح الإعداد أو تشغيل أي أمر. للقراءة فقط: لا شيء في هذه الصفحة يغيّر أي إعداد.',
  'system.healthIntro': 'فحوصات سلامة لوحة التحكم، تُشغَّل في كل مرة تُحمَّل فيها هذه الصفحة، دون أي اتصالات بالشبكة.',
  'system.healthNetworkIntro': 'فحوصات سلامة لوحة التحكم مع فحوصات الشبكة: طُلبت من كل جدار حماية حافة قائمته.',
  'system.envVar': 'متغيّر البيئة:',
  'system.storageIntro': 'إعداد التطبيق هو ما يحدّد أين تُحفظ العدّادات قصيرة الأجل والقواعد وسجل جدار الحماية والإعدادات. إعادة العدّادات إلى الصفر لا ترفع أي حظر.',
  'system.storage.settings.what': 'ما تم تغييره في صفحة الإعدادات، متقدّمًا على إعداد التطبيق.',
  'system.storage.hint.sqlite': 'تُحفظ على هذا الخادم فقط: في ملف sqlite أو في ذاكرة هذه العملية. مناسبة لخادم واحد. أما مع عدة خوادم، فيحتفظ كلٌّ منها بقواعده وسجله وإعداداته الخاصة: استخدم خادم قاعدة بيانات مثل MySQL أو PostgreSQL.',
  'system.storage.hint.single_server': 'مناسب لخادم واحد. أما خلف موازن أحمال فيعدّ كل خادم بمفرده، وتفلت الطلبات الموزَّعة على الخوادم من الحدود: اضبط counters.driver على database مع MySQL أو PostgreSQL، أو على cache مع Redis تتشاركه كل الخوادم.',
  'system.storage.hint.cacheSqlite': 'العدّادات موجودة في ملف sqlite لا يقرؤه أي خادم آخر. مناسب لخادم واحد. أما خلف موازن أحمال فيعدّ كل خادم بمفرده: احفظها في MySQL أو PostgreSQL، أو اضبط counters.driver على cache مع Redis تتشاركه كل الخوادم.',
  'system.row.go': 'Go',
  'system.row.platform': 'المنصّة',
  'system.row.secret_key': 'المفتاح السري للوحة التحكم',
  'system.row.secure_cookie': 'ملف تعريف ارتباط الجلسة عبر HTTPS فقط',
  'system.row.database': 'برنامج تشغيل قاعدة البيانات',
};

/** This port's words, by locale. */
export const PORT = { en, zh_TW, zh_CN, ja, ko, fr, de, es, pt_BR, it, ru, tr, vi, id, ar } satisfies Record<string, PortMessages>;

/** The dictionaries with this port's words over them, by locale. */
export function withPort<T extends Record<keyof typeof PORT, Record<string, string>>>(dictionaries: T): T {
  const merged = { ...dictionaries };

  for (const locale of Object.keys(PORT) as (keyof typeof PORT)[]) {
    merged[locale] = { ...dictionaries[locale], ...PORT[locale] };
  }

  return merged;
}
