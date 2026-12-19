# Changelog

## [1.2.10] — 2026-12-19 — og:site_name на страницах (pagetree v0.5.11)

### Добавлено

- Open Graph: `<meta property="og:site_name">` на всех публичных страницах —
  из `pagetree.Config.SiteName` («MCP IS»; fallback — хост `SiteURL`).
  Раньше тема выводила `og:*` без имени сайта.

### Изменено

- Зависимость: `github.com/chubuk/pagetree` v0.5.10 → **v0.5.11**
  (MCP-сервер модуля отдаёт `serverInfo.version = 0.5.11`).

## [1.2.9] — 2026-12-19 — публичный markdown по alternate-ссылкам (pagetree v0.5.10)

### Исправлено

- PageTree v0.5.10: `.md`-адреса страниц и новостей открываются публично —
  `GET /pages/<path>.md` и `GET /news/<path>.md` отдают сырой markdown
  (`text/markdown; charset=utf-8`, `Cache-Control: max-age=60`, draft → 404).
  Это цель `<link rel="alternate" type="text/markdown">`, которая раньше вела
  на 404.
- Alternate-ссылка главной теперь ведёт на `/pages/index.md` (было битое `/.md`);
  у листингов разделов и служебных страниц alternate-ссылка не выводится.

### Изменено

- Зависимость: `github.com/chubuk/pagetree` v0.5.9 → **v0.5.10**
  (MCP-сервер модуля отдаёт `serverInfo.version = 0.5.10`).

## [1.2.8] — 2026-12-19 — SEO-редактор и агентский инструментарий (pagetree v0.5.9)

### Добавлено

- PageTree v0.5.8–v0.5.9: UI-редактор SEO-файлов `/content/admin/seo.html`
  (robots.txt, llms.txt — override в DataDir, бейджи источника, Сохранить/Сбросить)
  и Admin SEO API `/api/admin/content/seo/` (super_admin, тело до 1 МБ);
  в шапке mcp-is — ссылка «SEO-файлы».
- Agent API и MCP pagetree: SEO-файлы (`/api/agent/v1/seo/{name}`, инструменты
  `get_seo_file`/`save_seo_file`/`reset_seo_file`, новая область политики `seo`),
  секции (`GET/PUT /section/{path}`, `get_section`/`save_section`), media-parity
  (`GET /media?path=`, `DELETE /media`), unified read страницы без расширения
  (`{path, url, markdown, meta}`), 18 MCP-инструментов (было 13).
- Ключи ptk: 4-я область `seo` в редакторе ключей; старые ключи без `seo`
  остаются валидными (fail-closed к SEO-файлам).

### Изменено

- Зависимость: `github.com/chubuk/pagetree` v0.5.8 → **v0.5.9** (MCP-сервер
  модуля отдаёт `serverInfo.version = 0.5.9`; в mcp-is — только обвязка:
  go.mod, маунт SeoAPI, nav-ссылка).
- DeletePage/RenamePage: обязательный суффикс `.md` + честные ошибки удаления
  (молчаливые `ok:true` при живых файлах устранены, идемпотентность сохранена).
- Лимит загрузок медиа: 20/мин burst 20 (было 2/мин burst 2); лимит размера
  файла 20 МБ не меняется.
- JSON-роуты Agent API: тело до 2 МБ, переполнение → явный `413`.
- Тулчейн сборки: Go 1.27.5 (закрыты CVE stdlib; Dockerfile — golang:1.27.5-alpine).
- Документация: README, `docs/mcp-is.md`, `docs/setup/API.md`,
  `docs/setup/ARCHITECTURE.md` — PageTree Admin/Agent API, MCP-инструменты, лимиты,
  версия тулчейна.

### Исправлено

- nginx: `location ^~ /api/` — regex-локейшены статики больше не перехватывают
  API-пути с расширением (напр. `DELETE /api/agent/v1/media/media/foo.png` → 200
  вместо 405).
- Agent REST: `DELETE /pages?path=…` и `/news?path=…` без завершающего слэша
  больше не отдают `307` (pagetree v0.5.9, маршруты `DELETE /pages` и `/news`).

## [1.2.7] — 2026-12-18 — наблюдаемость триального периода (live-форензика InSales)

### Изменено

- Биллинг: ошибки `DELETE` recurring-charge больше не глушатся — логируются
  (`charge delete failed` в SwitchPlan/EnsureTrial/ResetTrial). Форензика 18.12
  показала: InSales хранит биллинг-состояние per app+shop поверх DELETE
  (GET после DELETE возвращает пусто, но POST реактивирует charge со старыми
  датами), и молчаливый фейл DELETE оставлял старый charge незамеченным.
- `EnsureTrial`: лог «trial charge created» теперь содержит **фактические** даты
  returned-charge (monthly/paid_till/trial_expired_at), а не только наш запрос —
  InSales может переопределить `trial_expired_at` для магазинов с историей.
- Новый WARN `trial override by InSales` при расхождении запрошенного и
  фактического триала >24ч (incl. отсутствующая дата / пустое тело) —
  `trialDivergence` с unit-покрытием (7 кейсов).

### Эмпирика (документация)

- `docs/setup/INSALES-APP.md`: paid_till ставится InSales **на CREATE**;
  `trial_expired_at` при POST recurring **игнорируется** (и RFC3339, и bare date)
  для магазинов с историей — наш «+7д» не применяется (follow-up: fresh-shop
  проверка / тикет InSales); POST на занятый singleton = обновление
  существующего; `add_free_days` двигает paid_till и снимает blocked;
  refusal-ветка ResetTrial верифицирована live (400 при paid_till в будущем).

## [1.2.6] — 2026-12-18 — семантика «магазин оплачен» в ResetTrial/EnsureTrial

### Исправлено

- Биллинг: «оплачен» теперь определяется как **`paid_till` в будущем**, а не
  «paid_till непуст» — истёкший paid-charge периодом больше не считается.
  `ResetTrial`: истёкший charge → DELETE + сброс триала (раньше — ложный отказ
  «магазин оплачен»); `EnsureTrial`: истёкший charge → DELETE + новый
  триал-charge (раньше — mark-used без выдачи триала). Guard составной
  (`ClassifyCharge == chargeLive && paidTillActive`) — blocked/pending/
  живой триал байт-в-байт прежнее поведение; `ClassifyCharge` не менялся
  (SwitchPlan требует chargeLive для истёкшего — PUT-семантика singleton).
- Текст отказа уточнён: «магазин в активном платном/триальном периоде…»
  (для триал-charge с `paid_till` «оплачен» был неточен).
- Тесты: integration-покрытие 9 кейсов — добавлены истёкший paid-charge в
  ResetTrial (DELETE + сброс) и EnsureTrial (DELETE + POST нового триала,
  живой paid → mark-used без обращений к InSales).

### Документация

- `docs/setup/INSALES-APP.md`: staging-протокол — семантика отказа (paid_till
  в будущем), правило истёкшего charge в ResetTrial/EnsureTrial, примечание
  про игнорирование ошибки DELETE (окно «флаги сброшены, InSales ещё держит
  charge»).

## [1.2.5] — 2026-12-18 — fail-closed ResetTrial

### Исправлено

- Биллинг: сброс триала (`POST /api/admin/trials/reset`) больше не мутирует
  триал-флаги, когда состояние подписки InSales **неизвестно** — ошибка чтения
  charge (`fetchCharge`), недоступный магазин или непривязанная установка
  теперь дают 400 с явной ошибкой (fail-closed). Раньше при неизвестном
  состоянии guard «магазин оплачен» молча превращался в «разрешено» и флаги
  `trial_used`/`trial_until` стирались при живом paid-charge (инверсия guard'а,
  риск выдачи повторного триала). Отказ при живом/истёкшем paid-charge
  (`paid_till` непуст) и intended-сброс для chargeNone/pending/blocked —
  без изменений. Инвариант «один триал навсегда» per `insales_id` защищён
  и при сбоях InSales.
- Тесты: integration-покрытие `ResetTrial` (6 кейсов: три fail-closed пути,
  chargeNone/pending — pin intended-поведения, живой paid-charge — отказ).

### Документация

- `docs/setup/INSALES-APP.md`: staging-протокол дополнен — повторное
  подтверждение негативных кейсов 2026-12-18 (price=0 → 400, DELETE
  используемого тарифа → 409, не-владелец → 403), точная семантика сброса
  триала (paid vs триал-charge, fail-closed), proration-уточнение
  (`deferred`/`immediate` синтезирует наш API; `PUT` не делает пересчёт
  за остаток периода).

## [1.2.4] — 2026-12-07 — CSP-хеш иконок vditor

### Исправлено

- CSP: в `script-src` добавлен хеш inline-скрипта с SVG-иконками, который
  вендорский vditor вставляет в рантайме на `/content/admin/` (текст =
  pagetree `assets/vditor/dist/js/icons/ant.js`) — раньше он блокировался,
  в консоли панели управления была CSP-ошибка (иконки редактора не отрисовывались).
  Хеш сверён с sha256 файла и хешем из консоли Firefox. При обновлении
  вендора пересчитать (инструкция в комментарии
  `web/nginx/snippets/security-headers.conf`).
- Документация: `docs/setup/ARCHITECTURE.md` — описание CSP приведено к текущему
  виду (script-src с хешем vditor, script-src-attr).

## [1.2.3] — 2026-12-07 — CSP-исправление публичной темы PageTree

### Исправлено

- Зависимость `github.com/chubuk/pagetree` → v0.5.5: переключатель темы
  публичного сайта вынесен из инлайн-скрипта `layouts/layout-head.html` во
  внешний `theme-init.js` — CSP (`script-src 'self'`) блокировал его, и тема
  (светлая/тёмная) не переключалась у посетителей. `ThemeHandler` теперь
  отдаёт `.js`-ассеты темы. **Для установок с дисковой темой**: обновите
  `content/theme/layouts/layout-head.html` — замените инлайн-скрипт на
  `<script src="{{.ThemeAssets}}/js/theme-init.js?v={{.ThemeVersion}}"></script>`.

## [1.2.2] — 2026-12-07 — CSP-исправление страниц панели управления PageTree

### Исправлено

- Зависимость `github.com/chubuk/pagetree` → v0.5.4: role-gate вынесен из
  инлайн-скриптов в внешний `role-gate.js`. CSP прод-nginx (`script-src 'self'`,
  v1.2.0) блокировал инлайн-`<script>` в `admin.html`/`keys.html`/`theme.html`:
  gate не выполнялся — пользователь без роли администратора не редиректился на `/dashboard`, ссылки панели управления-навигации
  и ник пользователя не показывались. Регрессионный тест на инлайн-скрипты —
  в модуле pagetree.

## [1.2.1] — 2026-12-07 — исправление создания PageTree-ключей

### Исправлено

- **Ключи PageTree не создавались** («Ключи и доступы» под admin/super_admin):
  каталог runtime-данных `/opt/mcp-is/data` на VDS принадлежал root (docker compose
  авто-создаёт отсутствующие bind-mount каталоги под root, приложение работает
  под uid 1001) → запись `keys.json` падала с EACCES. `packaging/DEBIAN/postinst`
  теперь создаёт `data/`, `content/`, `backups/` с `chown 1001:1001` — свежие
  установки больше не воспроизводят проблему.
- Зависимость `github.com/chubuk/pagetree` → v0.5.3: `UpdateKey`/`RevokeKey`/
  `DeleteKey` откатывают мутацию в памяти при ошибке flush — раньше неудачная
  запись `keys.json` приводила к расхождению памяти и диска (ключ «удалялся»
  из UI, но оставался в файле и пропадал после рестарта).

## [1.2.0] — 2026-12-05 — закрытие уязвимостей security-аудита

### Безопасность (breaking change для существующих развёртываний)

- **JWT_SECRET обязателен**: сервер не стартует, если секрет не задан или короче
  32 байт (раньше работал на известном дефолте с предупреждением в лог — любой
  мог подделать токен с role=super_admin). Обновите `.env` на сервере перед
  апгрейдом: `openssl rand -hex 32`. ENCRYPTION_KEY (ровно 32 байта) валидировался и раньше.
- **Отзыв JWT через `users.token_version`**: каждый JWT несёт версию пользователя
  и сверяется с БД в middleware; смена пароля (свой/форсированный/через reset-ссылку/
  при верификации e-mail) инкрементирует версию — все прежние токены мгновенно
  недействительны вместо жизни до 24ч. Заблокированный пользователь теряет доступ
  и по JWT, и по AI-ключам (is_active проверяется в обоих middleware).
  Смена пароля через `/api/change-password` теперь возвращает свежий токен —
  текущая сессия не разлогинивается.
- **Reset-токены пароля хранятся только как SHA-256 хеш** (`password_resets.token_hash`):
  утечка дампа БД больше не даёт действующие ссылки сброса. Старые plaintext-токены
  при миграции удаляются — активные reset-ссылки потребуется запросить заново.
- **Rate-limit не обманывается поддельным X-Forwarded-For**: реальный IP клиента
  берётся из XFF только если запрос пришёл с доверенного прокси (`TRUSTED_PROXIES`,
  CIDR-список; по умолчанию loopback + приватные сети — типовой развёртывание nginx
  на той же машине/в docker-сети работает без настроек).
- **X-Request-ID валидируется** (`[A-Za-z0-9-]{1,64}`): мусор/инъекции из заголовка
  клиента заменяются сгенерированным ID (логи и заголовок ответа больше не портятся).
- **XSS-харденинг фронтенда**: экранирование `esc()` в admin.js (настройки сервера);
  CSP ужесточён пошагово — инлайн-`<script>` запрещён (`script-src 'self'`),
  атрибутные обработчики пока разрешены отдельной директивой (`script-src-attr
  'unsafe-inline'`), ~80 onclick в innerHTML-разметке SPA переведены на делегирование
  отдельной задачей. Статические страницы (index.html, test.html) инлайн-кода не содержат.

### Изменено
- Версия → 1.2.0.
- Миграции: `users.token_version`, `password_resets.token_hash` (+ пересоздание
  индекса, удаление старой колонки `token`) — идемпотентны, апгрейд существующей БД
  проверен на копии «до-аудитной» схемы.

## [1.1.1] — 2026-12-04

### Исправлено
- Панель управления тарифов: не работали пресеты «Только чтение / Классика / Всё» при правке тарифа (матрица инструментов пересобирается живо), колонка «Инструменты» в списке — читаемая сводка с пробелами, пояснение семантики галок.
- Версия → 1.1.1.

## [1.1.0] — 2026-12-04 (настройка функционала тарифов + освобождённые от оплаты пользователи)

### Добавлено
- **Наборы инструментов на тариф**: грамматика `class:read|write|delete` и `group:<группа>[:<класс>]` поверх точных имён/префиксов (`mcp.PlanAllowsTool`, группа `service` — поиск/call_insales_tool/store_info — доступна всегда; неизвестное имя fail-closed). В панели управления — матрица чекбоксов 19 групп × классы с пресетами («Только чтение / Классика / Всё») и доп. токенами; валидация токенов в API. Единый предикат `visibilityReason`: enforcement в tools/list, вызовах, nested `call_insales_tool` и `search_insales_tools` — то, что скрыто тарифом, не видит агент нигде.
- **SEO — отдельная группа инструментов**: `get_seo`/`update_seo` вынесены из группы catalog; SEO-запись — явная настройка тарифа (на Старт скрыта, включается админом в матрице).
- **Лимит ИИ-ключей на тариф** (`plans.max_ai_keys`, 0 = безлимит): проверка при создании ключа по тарифу магазина (403 с текстом «Достигнут лимит ИИ-ключей тарифа…»), счётчик «X из N» в модалке тарифа магазина.
- **ПДн-замок тарифа** (`plans.pdn_lock`): защита персональных данных включена принудительно — effective-PDN = `shops.pdn_enabled || plans.pdn_lock` считается одной точкой в APIKeyMiddleware; тумблер магазина заблокирован (Update с false → 409, Create форсирует true); действует и на триале.
- **Освобождённые от оплаты пользователи** (`users.billing_exempt`, `PUT /api/admin/users/{id}/billing-exempt`, admin+super_admin): магазины пользователя проходят биллинг-гейт без оплаты, счёт в InSales **не создаётся** (EnsureTrial/SwitchPlan/ensureRecurringCharge/syncBilling пропускают), reconcile-процесс их не проверяет; **тариф и лимиты сохраняются**, смена тарифа владельцем — сразу. Включение сбрасывает статусы магазинов и зависшие `next_plan_id` (аудит в лог); бейдж «Без оплаты 🟢» + фильтр `?exempt=1` в списке пользователей.
- **Fail-fast миграций**: отсутствующие колонки планов после миграций = сервер не стартует (вместо тихого отказа всех MCP-ключей).
- Integration-тесты: GetClient-bypass для освобождённых от оплаты, сервис-сиды (ноль charge-вызовов), сброс `next_plan_id`, SQL-паритет `authSelectSQL` (max_ai_keys/pdn_lock/billing_exempt).

### Исправлено
- `search_insales_tools` не фильтровал по allowed_tools/command_policy/capabilities — скрытые тарифом тулы были видны в поиске, хотя nested-вызов их отклонял.
- `make test-integration`: добавлены пакеты service/core и `-p 1` (параллельный прогон пакетов стирал общий тестовый данные cleanup'ами).

### Изменено
- Документировано: триал обходит лимит вызовов и наборы инструментов, но **не** обходит ПДн-замок; `DEFAULT 0` у `max_ai_keys` = безлимит (планы админов до ручной правки безлимитны).
- Версия → 1.1.0.

## [1.0.0] — 2026-12-03 (тарифы и оплата через InSales Recurring Application Charge)

### Добавлено
- **Тарифная сетка** (`plans`, Админ → Тарифы): цена ₽/мес, месячный лимит вызовов инструментов, allowed_tools (CSV имён/префиксов `*`), флаг «по умолчанию»; CRUD в UI и API. Seed «Старт» 990₽/3000, «Профи» 2490₽/10000, «Безлимит» 4990₽/безлимит (`DO NOTHING` — правки админа переживают рестарты; Старт дешевле «+1 ключ API» InSales — 1299₽/мес).
- **Счётчик вызовов MCP-инструментов** (`usage_counters`, якорь `insales_id` — переживает переустановку магазина): hot path — in-memory буфер с bulk-flush раз в 10с; счёт только прошедших проверку оплаты вызовов; `call_insales_tool` бесплатен, тарифицируется вложенный инструмент.
- **Soft-limit +20% переполоса**: после исчерпания лимита доступ «в кредит» в том же периоде (`paid_till` не сдвигается); использовал переполосу — следующий период без неё, восстановление после 1 чистого оплаченного месяца (rollover в reconcile-процессе).
- **Триал 7 дней с полным функционалом**: один на `insales_id` навсегда (переживает переустановку), дубляж `trial_expired_at` InSales + своя дата; сброс только админом и только для неоплаченных.
- **Смена тарифа в любой день**: полный переход (цена+лимиты+инструменты) с даты следующего платежа (`shops.next_plan_id` → reconcile-процесс при `paid_till`); переход на price=0 запрещён; живой charge никогда не DELETE. Staging-протокол подтверждён: InSales меняет `monthly` сразу, `paid_till` не сдвигает, proration нет.
- **Reconcile-процесс** (`internal/service/reconcile.go`): порционная суточная сверка подписок (50×2мин ≈ 36k/сутки на 8000 магазинов, ≤5 параллельно), применение `next_plan_id`, rollover переполосы, чистка счётчиков старше 2 месяцев.
- **API**: `GET /api/plans` (публичный), `GET/POST /api/shops/{id}/plan` (владелец, `confirmation_url`), `GET/POST/PUT/DELETE /api/admin/plans`, `POST /api/admin/trials/reset`, `GET /api/admin/billing/stale`. SPA: вкладка «Тарифы» в панели управления, кнопка «💳 Тариф» в «Магазинах» (usage-бар, выбор тарифа, prominently `confirmation_url`).
- **allowed_tools enforcement** в `toolHiddenReason` (единая точка — закрывает обход через вложенный `call_insales_tool`); на активном триале ограничения не применяются.
- **Environments**: `BILLING_RECONCILE_SECONDS` (120), `BILLING_RECONCILE_BATCH` (50); `BILLING_MONTHLY` теперь seed дефолтного тарифа + kill-switch.

### Изменено
- `core.BillingMonthly` — консолидация трёх дублированных чтений цены.
- SQL авторизации MCP-ключа вынесен в константу `authSelectSQL` и покрыт integration-тестом (JOIN plans/app_installs — все ветки).

## [Unreleased]

## [0.20.0] — 2026-12-03 (обратная ссылка на БО InSales, выход в магазин)

### Добавлено
- **Постоянная ссылка «Магазин InSales» в подвале SPA** (`https://<shop_host>/admin`) — только для пользователей, привязанных к магазину InSales через `app_installs`. Закрывает пункт приёмки InSales «Кнопка перехода в БО магазина» (GAP из compliance-отчёта).
- **`GET /api/me`** — возвращает `insales_shop_host` текущего пользователя (JWT); при выключенном app-mode — пусто.
- **`app_installs.last_autologin_at`** — магазин последнего autologin-входа: при нескольких магазинах ссылка ведёт в магазин, из которого пользователь входил последний раз; при имперсонации — последний связанный.

### Изменено
- **«Выйти» insales-пользователя возвращает в БО магазина** (тот же URL, что ссылка в подвале); нет привязки — прежнее поведение (публичная главная). При имперсонации «Выйти» возвращает админа в его собственный вход.
- **nginx: админские `js/css` — `Cache-Control: no-cache` + ETag** вместо часового кэша: новые версии кода подхватываются сразу после развёртывания (304 без перекачки). Vendor (Vditor/Quill) и картинки/шрифты — час, как раньше.

## [0.19.3] — 2026-12-01 (логотип и выход ведут на главную)

### Изменено
- **Логотип «MCP IS» в панели управления — ссылка на главную** (`/`) вместо `/dashboard`: в SPA mcp-is и в трёх страницах панели управления pagetree (редактор, ключи, дизайн).
- **Явный выход — на публичную главную** (`/`), где теперь находится вход; раньше вёл на `/login`. Истёкшая/невалидная сессия по-прежнему уходит на `/login` — там показывается сообщение о причине, а не молчаливая переадресация на главную.


## [0.19.2] — 2026-12-01 (вход с публичных страниц)

### Исправлено
- **Ссылка «Войти» пропала с публичных страниц**: после переезда главной на `content/pages/index.md` вход остался только в тексте главной, а в шапке/подвале темы его не было — на `/pages/*` и `/news/` попасть в кабинет было нечем. Добавлена кнопка «Войти» (`/login`) в шапку сайта на всех публичных страницах (контурная, 4.98:1 в светлой и 4.5:1 в тёмной теме — заливка бренда давала бы 4.32:1).


## [0.19.1] — 2026-12-01 (переключатель темы: авто / светлая / тёмная)

### Добавлено
- **Переключатель темы** в подвале публичного сайта и SPA, в шапке панели управления pagetree (рядом с «Выйти»): `Авто` → `Светлая` → `Тёмная`, выбор хранится в `localStorage("theme")` и применяется до первой отрисовки (без мигания).
- `tokens.css`: тёмная палитра теперь применяется и по `data-theme="dark"` (ручной выбор), а не только через `prefers-color-scheme`; `Авто` продолжает следовать системной схеме, включая смену на лету.


## [0.19.0] — 2026-12-01 (главная = content/pages/index.md, страницы ошибок, гигиена контента)

### Добавлено
- **Главная сайта из контента** (pagetree v0.5.0): `GET /` рендерит `content/pages/index.md` через page-шаблон темы; canonical/og:url/JSON-LD = `/`; «Главная» — первый пункт меню (сам `index.md` из навигации исключён); все формы `/pages/index*` → `301 /`.
- **Страницы ошибок из контента**: 404/500 — `content/pages/404.md`/`500.md` (`noindex`, status = код, fallback на встроенные страницы темы); 502/504 — статические `errors/*.html` в nginx-образе (приложение лежит → не дефолтная страница nginx).
- `GET /` в nginx: `location = /` → app + `error_page 404 502 504 = @spa_root` — нет `index.md` или app недоступен → SPA-shell (сайт не «умирает»).

### Изменено
- Системные страницы (`index.md`, `<NNN>.md`) скрыты из меню и листингов, но остаются редактируемыми в админ-дереве.
- Гигиена: `.dockerignore`/`.gitattributes`/`.gitignore` + `rm -rf`-guard в `build-deb.sh` для `content/`, `data/`, `tmp/`, `web/node_modules/` (контент и runtime-данные не попадают в git/.deb/образ).


## [0.18.0] — 2026-12-01 (дизайн-система: токены, светлая/тёмная тема, единый shell)

### Добавлено
- **Дизайн-система на токенах**: единый источник `tokens.css` (`:root` + `prefers-color-scheme: dark`) для сайта и панели управления. Светлая «студийная» тема, автоматическая тёмная.
- **Единый shell-каркас** (`shell.css`): общий header/nav для панели управления pagetree и mcp-is SPA.
- **Тема pagetree** (v0.5.0): файловые шаблоны `content/theme/`, редактор «Дизайн», `GET /theme/assets/` с `ETag` + `revalidate`, запись темы — только super_admin.

### Изменено
- `style.css` переведён на токены (fallback `var(--t, #hex)`), убраны дублирующие shell-стили и жёстко заданные значения-цвета; инлайн-цвета в JS/HTML → токены.
- Доступность: `aria-live` в toast, `aria-current` в навигации, `aria-expanded` у гамбургера, skip-link, `:focus-visible`, touch-target ≥44px, `prefers-reduced-motion`.
- nginx: `location ^~ /theme/` (иначе `.css` перехватывался статик-regex).

## [0.17.0] — 2026-11-30 (MCP 2026-07-28, RFC 9728, курсорная пагинация, честные описания)

### Добавлено
- **MCP 2026-07-28 (stateless)**: апгрейд mcp-go **v0.56 → v1.7.0**. Клиенты получают ревизию через `server/discover` (`MCP-Protocol-Version` + `Mcp-Method` + `_meta`), `resultType` и прочие modern-поля поддерживаются SDK; legacy `initialize` продолжает работать и отдаёт 2025-11-25.
- **OAuth 2.0 Protected Resource Metadata (RFC 9728)**: `GET /.well-known/oauth-protected-resource` и `/.well-known/oauth-protected-resource/mcp`; `401` несёт `WWW-Authenticate: Bearer realm="mcp-is", resource_metadata="<url>"`. Authorization Server не публикуется — аутентификация по API-ключу (private hosting).
- **Курсорная пагинация `tools/list`** (`WithPaginationLimit(100)`): core (49) отдаётся одним ответом, `MCP_TOOLS_MODE=all` (282) — страницами с `nextCursor`.
- **outputSchema** ещё для шести core-инструментов: `list_variants`, `list_blogs` (типизированные) и `list_categories`, `list_collections`, `list_images`, `list_product_fields` (общий конверт object-items). Покрытие core 26/49 → **32/49**.

### Исправлено
- **Описания больше не обещают несуществующие параметры**: 12 core-инструментов использовали общий шаблон «…Use page/per_page», причём у семи из них (`list_variants`, `list_images`, `list_blogs`, `list_product_fields`, `list_delivery_variants`, `list_payment_gateways`, `get_orders_count`) пагинации нет. Все переписаны по факту; `get_orders_count`/`get_products_count` теперь явно возвращают `{count}`.
- Core `tools/list` остался в бюджете: 61 093 B (тест `TestCoreSurfaceTokenBudget`).

## [0.16.2] — 2026-11-30 (добиваем токены: превью вместо дубля, пагинация блога, сжатие схем)

### Исправлено
- **F2 — payload больше не дублируется в text**: крупные list-ответы (>1500 B с массивом `items`) отдают в `content[0].text` короткое превью `N items (total=…): первые id/title`, полный JSON — в `structuredContent`. Мелкие ответы, мутации и `get_*` остаются полным JSON. Скриптам нужно парсить `structuredContent`.
- **F1 — пагинация `list_blog_posts`**: `page`/`per_page` (по умолчанию 1/25), нарезка серверная, `total` — все записи блога, а не размер страницы.
- **F4 — `list_products` default `per_page` 25 → 10** (схема и серверная нормализация); массовые выгрузки — `export_products`.
- **F5 — core-контекст снова дешевле, чем в 0.15.2**: сжаты общие outputSchema (`MutationResult`, created-object) и `CollectionProductsOut`, укорочены описания изменённых инструментов. `tools/list` core: 69 691 B → **61 089 B** (0.15.2 — 68 187 B). Добавлен тест-бюджет `TestCoreSurfaceTokenBudget`.

### Добавлено
- **F8 — outputSchema для `list_blog_posts` и `list_pages`** (типизированные `BlogPostsPage`/`PagesPage`); покрытие core 25/49 → 26/49.
- Тесты: `TestToolResult_LargeListPreview`, `TestToolResultTextNotDuplicated`, `TestListBlogPosts_Pagination`, `TestListProducts_DefaultPerPage`, `TestCoreSurfaceTokenBudget`.

## [0.16.1] — 2026-11-30 (документация под 0.16.0, точность инструкций сервера)

### Исправлено
- **`InitializeResult.instructions` больше не обещают несуществующий конверт**: было «List results: {items, total, page, per_page}» — теперь `{items, total, page, per_page[, summary]}` с пояснением, что `summary: true` означает урезанный список и где взять полный объект (`include_full`/`include_content`/`include_body` или `get_*`).

### Документация
- `README.md`, `docs/setup/API.md`, `docs/setup/ARCHITECTURE.md`, `docs/mcp-is.md`, `docs/setup/FAQ.md`, `docs/mcp-acceptance-checklist.md`, `docs/setup/mcp-standards-compliance.md`, `docs/api/openapi-mcp-is.yaml`, `.mimocode/skills/insales-data/SKILL.md` приведены к поведению 0.16.0: компактный JSON text, summary-режимы list-инструментов, `limit` у поиска, компактный `store_info` (`include_details`), 401 с `WWW-Authenticate`.
- OpenAPI: у `/mcp` описаны ответы `401` (заголовок `WWW-Authenticate`) и `403`.
- Снята устаревшая запись «Blog/pages tools — не делаем, сломано на стороне InSales API»: инструменты работают, открытым остаётся только пагинация `list_blog_posts`.

## [0.16.0] — 2026-11-30 (экономия токенов: summary list-инструментов, компактный ответ, 401-заголовки)

### Исправлено
- **Компактный JSON в TextContent**: `toolResult` больше не отдаёт pretty-printed дубль `structuredContent` — один и тот же payload уходит компактным JSON (экономия ~8% text-части на каждом вызове; данные не дублируются по объёму отступов).
- **`list_blog_posts` больше не обещает несуществующую пагинацию**: в описании не было ни `page`, ни `per_page`, но оно их обещало; конверт теперь `{items, total, summary}`, а тяжёлый `body_html` по умолчанию не включается.
- **401 отдаёт `WWW-Authenticate` и `Content-Type: application/json`**: раньше `http.Error` давал `text/plain` без challenge (HTTP-auth интероп). 403 — JSON без challenge.
- **`store_info` по умолчанию компактный**: `capabilities`, `domain_index`, `catalog_changes`, `direct_rest` — только за `include_details=true`; лёгкая идентификация и `catalog_version`/`catalog_date` остаются всегда.

### Добавлено
- **Summary-режим list-инструментов** (экономия до ~90% на тяжёлых списках): `list_products` (без `description`/`short_description`/`images`/`field_values`/`properties`/`characteristics`/`option_names`, `variants` и цены остаются), `list_pages` (без `content`), `list_blog_posts` (без `body_html`). В конверте `summary: true`; полный объект — `include_full` / `include_content` / `include_body` или `get_*`.
- **`search_insales_tools`**: параметр `limit` (по умолчанию 20, макс 100); `total` — число совпадений до обрезки.
- **`store_info`**: параметр `include_details`.

### Изменено
- **Форма ответа `list_pages`**: в конверте появились `page`/`per_page` (раньше их не было, хотя пагинация работала) и `summary`.

## [0.15.2] — 2026-11-30 (исправление часового цикла обновления сертификата, сторож диска)

### Исправлено
- **Планировщик сертификатов больше не считает нечитаемый серт «истёкшим 106751 день назад»**: `GetCertInfo` возвращал `CertInfo{}` с nil-ошибкой при `Permission denied`, `time.Until(нулевое время)` сатурировался в `math.MinInt64`, и `certbot renew` вызывался каждый час (no-op, но с записью в лог и сбросом счётчика повторов). Теперь ошибка чтения возвращается как ошибка, а нулевой `ExpiresAt` отсекается в `CheckRenewal`.
- **Реальная дата истечения в панели управления**: `cert_expires_at` берётся из `NotAfter` сертификата, а не из выдуманного `now+90d` внутри `RenewCert` (в UI показывалось 21.02.2027 при реальном 14.01.2027). Там же обновляется `cert_issuer`.
- **Права на каталог сертификатов**: после обновления выставляется `chmod 755 /etc/letsencrypt/archive` — приложение (`uid 1001`) читает серт через симлинки `live → archive`, а certbot создаёт `archive` с `0700 root`. Приватный ключ по-прежнему `600 root`.

### Добавлено
- **`scripts/disk-guard.sh` — сторож диска**: ежечасный cron от root. При занятости выше `DISK_GUARD_THRESHOLD` (по умолчанию 85%) сначала сам чистит `dangling`-образы, build-cache старше 168 ч, journald, apt и apport/btmp, и только если не помогло — отправляет письмо на `ALERT_EMAIL`. Сообщает также о не `healthy` состоянии `mcp_is_db`. Антиспам 6 часов через файл-отметку, а не через БД: работает при мёртвом Postgres. Устанавливается из `scripts/deploy.sh` (`install_disk_guard`) вместе с `/etc/logrotate.d/mcp-is-guard`.
- **`docker image prune -f` в ритуале развёртывания** (`.mimocode/skills/mcp-is-deploy/SKILL.md`) — развёртывание убирает образ, который сам осиротил.
- **Runbook «Диск заполнен»** в `docs/setup/TROUBLESHOOTING.md`.

### Удалено
- Мёртвый cron `docker run --rm certbot/certbot renew` из `scripts/deploy.sh`: смотрел в `${PROJECT_DIR}/certbot/conf` (том не тот, что у compose), дублировал планировщик приложения и не мог обновить серт.

## [0.15.1] — 2026-11-15 (доступ админам к PageTree-страницам, пункт «Ключи и доступы», документация)

### Безопасность
- **Страницы PageTree «Страницы» и «Ключи и доступы» — только admin/super_admin**: inline-гейт ролей (localStorage → фолбэк JWT-клейма), не-админ → redirect `/dashboard`; данные и так закрыты серверно (JWT+adminMW).

### Добавлено
- **Пункт меню «Ключи и доступы»** в основной навигации mcp-is (сразу после «Страницы», admin-only, `target="_self"`).
- **Документация**: `docs/mcp-is.md` (карта доков и возможностей mcp-is); в составе pagetree v0.4.0 — `api-pagetree.md` и `mcp-pagetree.md` (полные REST/MCP API контент-движка), опубликованы в разделе «Документация» сайта.
- pagetree v0.4.0: гейт ролей + полные документация API/MCP.

## [0.15.0] — 2026-11-15 (контент-движок PageTree: разделы, крошки, кэш; критический 404-исправление админ-API)

### Безопасность
- **CSP усилен: `object-src 'none'; frame-src 'none'; font-src 'self' data:`** — блокирует XSS через `<object>`/`<iframe>` (plantuml-вектор в Vditor) и утечки на сторонние фреймы.
- **Vditor fork: 0 внешних запросов** — вырезаны hardcoded URL (`plantuml.com`, `unpkg.com`, `cdn.jsdelivr.net`), добавлен DOMPurify + sanitize на paste, `preview.markdown.sanitize: true`. Проверено live: `performance.getEntriesByType('resource')` — ни одного внешнего запроса.

### Исправлено
- **Критично: все admin-эндпоинты контента отвечали 404** — `http.StripPrefix("/api/admin/content", …)` / `(/keys)` в `cmd/server/main.go`: inner mux регистрирует «голые» `/list`, `/page`, без среза префикса запрос не доходил («Ошибка создания страницы», «Ошибка загрузки дерева»).
- **SPA: клики по `target="_blank"`/`target="_self"` ссылкам больше не перехватываются** — `!link.target` в `app.js` (пункт «Страницы» не открывался из-за `preventDefault`).
- **Ник пользователя в шапке редактора не отображался** — браузерный кэш отдавал старый `contentadmin.js` (`max-age=3600` на ассеты панели управления): admin shell + app JS теперь `no-cache`; ник читается из localStorage с фолбэком на JWT-клейм `nickname`.
- **Хлебные крошки вели в 404** (`/pages/docs`, `/pages/blog`): листинг секции теперь рендерится pageHandler'ом, lookup названия раздела ищет `section.json` по правильному пути; крошки продублированы на всех листингах (страницы, новости, секции).
- **«Ошибка секции: path "pages/section.json" must end with .md»** — сохранение раздела шло через `PUT /page`: добавлен отдельный `PUT /section`, форма секции заполняется при открытии страницы.
- **Новости пропадали из дерева после перезагрузки** — дерево загружало один корень: теперь объединённое pages+news.
- **nginx принудительно заменял `Cache-Control` на `no-store` для `/api/`** — ломало публичное меню сайта; теперь заголовок задаёт приложение.
- Тест entrypoint'а nginx ждал самосгенеренный `robots.txt` (теперь его отдаёт приложение).

### Добавлено
- **Политика кэширования**: админ-данные/API — всегда `no-store`/`no-cache` (изменения видны без перезагрузки); публичные страницы/новости/меню — `public, max-age=60`; медиа и вендор редактора — `max-age=3600`; статика js/css — ETag-revalidation.
- **Автосоздание `section.json`** в новых категориях/подкатегориях при создании/перемещении страницы (title = имя папки, order 0, menu true).
- **`PUT /section`** — CRUD разделов (`section.json`) отдельным эндпоинтом.
- **Хлебные крошки на листингах** секций и новостей.
- **UI редактора**: header в стиле mcp-is (ник + «Выйти»), экспорт/импорт `.md`, кнопка «Сохранить раздел (section.json)» (дисамбигуация с «Сохранить»), upload-контракты Vditor (JWT + succMap).
- **PageTree content routing** — `location ^~ /content/` в nginx (prefix-локейт для редактора страниц).
- **Зависимость `github.com/chubuk/pagetree v0.1.0`** — первый тегированый релиз модуля (вместо псевдо-версии).

## [0.14.3] — 2026-11-13 (авто-восстановление протухшей сессии, закрыт open redirect в /app)

### Исправлено
- **Протухание JWT больше не тупик для автологин-пользователей** (24 ч, без refresh): раньше SPA тихо уводила на парольную форму, а пароль у таких пользователей случайный. Теперь при expiry происходит авто-вход через тот же URL (`/app?shop&insales_id`), что и кнопка «Войти в приложение» в личном кабинете InSales, с **возвратом на исходную страницу** (`return_to`, только относительные пути — анти open-redirect). Фолбэк — `/login?expired=1` с кнопкой «Войти через InSales» и ссылкой на список приложений панели управления. Защита от петли: cooldown 5 минут, снимается первым успешным авторизованным ответом API; параллельные 401 не стартуют повторный round-trip.
- **`GET /app` — закрыт open redirect (security review)**: `shop` из query не сверялся с записью установки, авто-302 шёл на любой хост (phishing-вектор с доверенного домена). Теперь `shop` сверяется с `inst.ShopHost` в БД, mismatch → 400; редирект идёт только на хост из записи install.
- Кнопка «Открыть приложение заново» на экране «Код недействителен или истёк» (`/onboarding`).
- `return_to` сгорает при logout и неудачном входе — не применяется к чужому следующему логину.

## [0.14.2] — 2026-11-13 (автологин из InSales сразу в панель, https round-trip, 400 на сгоревший код)

### Исправлено
- **Вход из личного кабинета InSales больше не выглядит как требование авторизации**: вернувшийся пользователь (магазин уже привязан) после автологина попадает **сразу в панель** (`/dashboard`), а не на экран «Подключение MCP / (ключ недоступен)». Наличие ключей проверяется через `GET /api/ai-keys`; если ключей нет — честное предложение создать их в разделе «AI-ключи». Живая проверка ×2 из панели управления (2026-11-13): `/enter` → `/dashboard` «Добро пожаловать», без экранов входа.
- **Round-trip автологина на `https://`** (был `http://`): Secure-куки личного кабинета InSales больше не теряются на http-хопе; закрыт SSL-гэп чек-листа приёмки («URL установки/удаления/входа — только HTTPS»).
- **`POST /api/exchange-code` на сгоревший/невалидный код отвечает 400 вместо 401**: глобальный 401-обработчик SPA сбрасывал живую сессию при reload/back на `/onboarding` (JWT удалялся из localStorage, пользователь вылетал на `/login`). Добавлен guard повторного обмена при уже живой сессии.

### Добавлено
- **`docs/insales-compliance-report.md`** — compliance-аудит приложения по чек-листам приёмки InSales (`docs/dev/03`, `docs/dev/04`): 16 OK / 4 GAP / 3 PARTIAL / 6 NEEDS-LIVE-TEST + диагноз инцидента автологина по access-логам.

## [0.14.1] — 2026-11-13 (память при загрузке картинок 222→12 МБ, таймауты аплоадов)

### Изменено
- **Загрузка картинок не ест ОЗУ: file-spool + body-splice**. Байты `image_data` больше не держатся в памяти: значение base64 потоково декодируется во временный файл и оттуда стримится в InSales, а из JSON-RPC тела вырезается ещё до парсинга mcp-go (внутри остаётся маска). Пик памяти сервера при 20-МБ загрузке **222 МБ → 12 МБ**; две параллельные 20-МБ загрузки — 14 МБ (не складываются). Интерфейс `image_data` не менялся; `changed_fields` теперь показывает `"<base64, N КБ, sha256:…>"` (хэш содержимого вместо голого размера). Временные файлы `/tmp/mcp-is-img-*` удаляются после вызова, забытые старше часа — фоновой очисткой.

### Исправлено
- **30-секундные таймауты рвали загрузку картинок**: `update_blog_post`/`add_image` с 20-МБ вложением укладывались не всегда в 30с (замер: полный цикл ~37с) — соединение обрывалось уже после успешного вызова, клиент не получал ответ. Теперь: чтение/ответ сервера 5мин (плюс `ReadHeaderTimeout` 15с против slowloris), клиент InSales 5мин.
- **nginx-таймауты 12/12/10с → 60с** (стандартные для сайтов): медленный клиент больше не получает 408 при паузе между чтениями тела.

## [0.14.0] — 2026-11-12 (загрузка картинок байтами: image_data для блога и add_image, лимит 20 МБ)

### Добавлено
- **Загрузка картинок байтами (`image_data`)**: `create/update_blog_post` принимают `image_data` (base64 или `data:<mime>;base64,...`) + `image_filename` → `article[image_attributes]{attachment, filename}`; `add_image` принимает `image_data` + `filename` → `image{attachment, filename}`. Ровно одно из `image_url`|`image_data` (`у add_image` — `url`|`image_data`; оба сразу — ошибка, ничего — без картинки). Имя файла обязательно: без него InSales молча затирает слот заглушкой `no_image_original.jpg` (живая проба, `research/probe_article_image.md`). Лимит — 20 МБ раскодированных (28 МиБ на тело запроса; потолок самого InSales ~22 МБ — дальше nginx 413, см. `research/probe_article_image.md`). Передавать **программно** (curl/код агента), не текстом LLM. Проверено на testshop 2026-11-12: create/replace обложки статьи, add-or-replace, `add_image` к товару, обложки оседают на CDN с сохранённым именем файла.

### Изменено
- **`create_blog_post` больше не подставляет `published_at=now`/`author="Admin"`** («без отсебятины» — сервер не выдумывает значения): оба поля теперь **обязательны** — без них InSales отвечает 422 «Не заполнены обязательные поля» (живая проба). Дефолтов нет ни в схеме, ни в коде.
- **`changed_fields` маскирует `image_data`**: в diff уходит `"<base64, N КБ>"`, а не мегабайты base64 (утечка в LLM-контекст и логи закрыта).

### Исправлено
- **`id` в конверте `add_image`/`add_product_to_collection` больше не превращается в экспоненту** (`"3.418753025e+09"` → `"3418753025"`).

## [0.13.0] — 2026-11-11 (блог: дата/картинка/текст, доп. поля field_values, core 49, discovery и совместимость)

### Добавлено
- **Доп. поля магазина в схемах тулов (динамические, per-shop)**: параметр `field_values` `{handle: значение}` у `create/update_product`, `update_variant`, `create/update_collection`, `create/update_order`, `create/update_client`. Описание параметра перечисляет актуальные handle'ы полей этого магазина из `settings_snapshot` и меняется при изменении полей (кнопки «Проверить соединение/доступы»). Запись: товары/варианты — вложенные ресурсы (upsert по id значения — повторная запись обновляет, не создаёт дубль), коллекции — `field_values_attributes[{handle,value}]`, заказы/клиенты — `fields_values_attributes[{field_id,value}]` (resolve handle→id живым запросом; неизвестный handle → явная ошибка со списком доступных — в том числе у коллекций). Поля заказов/клиентов (Field destiny 1–6) добавлены в снимок «Настроек товаров» (группа `fields`).
- **Блог: полный набор полей Article**: `create/update_blog_post` получили `published_at`, `author`, `image_url` (add-or-replace единственной картинки; удаление API не поддерживает — см. `research/probe_article_image.md`), SEO-поля `html_title`/`meta_keywords`/`meta_description`, `notice`, `permalink`, `all_tags`, `pinned`.
- **Core-поверхность 32 → 49 тулов**: товары (`create/update/delete_product`, `add_image`, `update_variant`), заказы (`create/update_order`, `add_order_line`), блог (полный цикл: `list/get/create/update/delete_blog_posts`, `list/get/create/update_blog`). Главные сценарии видны в `tools/list` напрямую; long-tail — через `search_insales_tools` → `call_insales_tool`.
- **Discovery и совместимость**: `store_info` отдаёт `tools:{total,visible,mode}` (visible — по фактическому фильтру ключа), `domain_index` (домен → число тулов), `catalog_version`/`catalog_date`/`catalog_changes`; в инструкциях подключения — «показано X из N», протокол «прежде чем сказать „невозможно“ — store_info → search → call» и напоминание сверить схемы с датой своих скриптов; `search_insales_tools` показывает «найдено M из N».
- **Понятные отказы вместо «tool not found»**: прямой вызов скрытого, но существующего тула отвечает «существует, но скрыт (показано X из N) — вызовите через call_insales_tool»; удалённые тулы (meta_fields, currencies…) объясняют замену; при `ignored_keys` в результат добавляется предупреждение «схема могла измениться».

### Исправлено
- **`field_values`: запись доп. полей доведена до рабочего состояния живыми пробами**: локальные whitelist'ы `update_product`/`update_order` больше не вырезают `field_values`; повторная запись обновляет значение (upsert по id значения, раньше — 422 «уже существует»); числовые id полей больше не превращаются в экспоненту (`4.657297e+06` вместо id); у вариантов матчинг по `variant_field_id`.
- **`create_order` больше не теряет доп. поля** (живая проверка 2026-11-10): InSales `POST /orders.json` игнорирует `fields_values_attributes` — теперь они дописываются отдельным PUT сразу после создания.
- **`field_values` у `create/update_category` убран**: категории InSales (дерево склада) не хранят доп. поля, значения молча терялись; для доп. полей используйте коллекции (`create/update_collection`). Старые вызовы получают предупреждение `ignored_keys`.
- **Коллекции: неизвестный handle доп. поля** отвечает понятной ошибкой со списком доступных (как у товаров/заказов/клиентов), а не сырым 422 InSales.
- **Новости: дата/картинка/текст реально работают** (инцидент партнёра 2026-11-09): `update_blog_post` больше не теряет `published_at`/`image_url` (`ignored_keys`), `body_html` уезжает как `article[content]` (раньше молча не сохранялся), `create_blog_post` больше не ставит дату «2025-01-01» (дефолт — сейчас) и не утекает `blog_id`/`post_id` в пэйлоад.
- **Утечки роутинг-id в тела сущностей**: `*_id` (клиент, категория, коллекция, вебхук, аксессуар, вариант, меню, блог, промокод, property/characteristic, review, страница, option_value, ~23 generic-update) больше не попадают в пэйлоад InSales — вырезаются в хендлерах.
- **Переименования полей к API-именам через алиасы** (оба имени работают): `title→name` (menu, accessory, property_value), `event→topic`/`url→address`/`format→format_type` (webhook), `amount→bonus_points`/`comment→description` (бонус-транзакции), `status_type→system_status` (custom_status), `quantity→quantity_at_warehouse0` (variant), `handle→permalink` (blog), `title→description` (external_discount); обёртка фильтра коллекций `collection_filter→filter`. Плюс расширены схемы под поля API: webhook (`warehouse_id`, `sales_channel_id`, `batch_size`), property_value (`price`, `accounting_variant_id`), accessory (`max_count`, `min_count`, `permalink`), collection (`position`, `sort_type`, SEO, `is_hidden`, `recursive`), page (`permalink`, `created_at`), blog (SEO), discount_code (`disabled`), variant (`dimensions`), external_discount (пересобрана: `description`, `url`, `order_lines_depend`, `active`).
- **`keywords`-алиас `update_seo` ожил**: раньше вырезался whitelist'ом до маппинга.
- **`CreateClient` не теряет `fields_values_attributes`** и принимает `subscribe`/`client_group_id`/`type`/`ip_addr`/`skip_send_mail`.
- **Ответы accessory/property_value/menu**: парсится `name` (API), `title` больше не приходит пустым.
- **PDN-настройки оживлены**: `shops.pdn_enabled` принудительно включает защиту ПДн (ранее галочка не влияла); `pdn_mask_pii` реально управляет маскировкой (по умолчанию включена, раньше маскировка игнорировала настройку); в `pdn_access_log` появился писатель — статистика «Персональные данные» заполняется (гейт `pdn_log_access`, по умолчанию вкл).

### Прочее
- Аудит схем тулов vs API InSales: `docs/setup/tool-schema-audit.md`; сверка со стандартами MCP: `docs/setup/mcp-standards-compliance.md`; семантика картинки статьи: `research/probe_article_image.md`.
- Каталогу инструментов присвоена версия `catalog_version=2026-11-10.2` — интеграции, настроенные раньше, должны сверить схемы (`store_info.catalog_changes`) до работы с данными.

### Изменено
- Удалены мёртвые service-обёртки `Create/Update/DeleteMetaField`, `ListMetaFields`, `ListCurrencies` (вызывающих не было; клиентские методы и пайплайны не тронуты).

### Безопасность
- **esc-свип HTML-билдеров веб-панели**: все данные из API/форм (имена, email, id, ошибки, URL) в шаблонах `web/static/js` проходят через `esc()` (текст, атрибуты, onclick-строки); числа пагинации коэрцируются (onclick-контекст без кавычек). Чинит DOM-XSS поверх учёных данных.
- **Hardening-бэклог (critic-ревью 2026-11-03)**: пины базовых образов (`alpine:3.22`, `nginx:1.29-alpine`), `apk upgrade` в обоих образах, `POSTGRES_PASSWORD` без тихого дефолта (`${DB_PASSWORD:?...}`), HSTS без `preload`, security-headers на 429-локации `@mcp_rate_limited`, deny-regex ловит `.bak~`/`.bak.N`/`.old`/`.orig`, PG `log_min_duration_statement=200ms`, `golang.org/x/crypto` v0.55.0 (CVE-2026-56854). Trivy по образам: 0 HIGH/CRITICAL.

## [0.12.0] — 2026-11-08 (Настройки товаров, Запрет удаления, исправление сломанных тулов)

### Добавлено
- **Снимок «Настройки товаров» и дифф доп. полей**: при добавлении ключа магазина сохраняется снимок 8 групп (Доп. поля Товары/Варианты/Категории, Параметры товаров, Свойства вариантов, Группы категорий, Типы цен, Опции) в `shops.settings_snapshot`; «Проверить соединение» показывает текущий список полей, «Проверить доступы» — что добавилось/удалилось с прошлой проверки.
- **Галочка «Запрет удаления»** у магазина (`is_delete_denied`): тулы класса delete (`delete_*`/`remove_*`/`decline_*`) скрыты из `tools/list`/`search_insales_tools`, `call_insales_tool` их отклоняет. При включённом «Только чтение» галочка включается автоматически (иерархия ограничений).
- **`list_fields`** — чтение справочника полей заказов/клиентов (`GET /admin/fields.json`, `Field::TextField|TextArea|Checkbox|FileField|Delivery`).
- **Быстрое заполнение магазина понимает подписанный формат** («Домен:», «ID ключа:», «Пароль:», «Название:») в дополнение к формату ключа InSales.

### Исправлено
- **Флаги магазина «Только чтение»/«Запрет удаления» не доходили до фильтра тулов**: `APIKeyMiddleware` не проставлял их в контекст запроса (ключи жили в `core`, куда из-за цикла импортов из `auth` не попасть), поэтому tools/list, `search_insales_tools`, ранние проверки `call_insales_tool` и инструкции их не видели — реальное применение было только на записи в `service.checkReadOnly`. Ключи перенесены в `auth` (core алиасит их), middleware читает `is_read_only`/`is_delete_denied` из БД и кладёт в контекст.
- **Выход из аккаунта залипал на «not impersonating»** после долгого простоя страницы: флаг имперсонации в localStorage переживал истечение JWT (24ч) и перелогин, обе кнопки выхода упирались в серверный отказ. «Выйти» теперь всегда полностью разлогинивает локально, кнопка выхода из имперсонации при протухшем флаге сама доводит до полного выхода, а любой новый вход зачищает следы имперсонации.
- **`list_units` всегда отвечал 422 «Отсутствует параметр lang»** — клиент теперь шлёт `GET /units.json?lang=ru`.
- **`create/delete_similar` и `list/create/delete_supplementaries` ходили в несуществующие топ-левел пути** (`/similars.json`, `/supplementaries.json`) — переведены на вложенные линковки `/products/:product_id/(similars|supplementaries).json` (`similar_ids`/`supplementary_ids`). Семантика create — «связать», не «создать сущность»; схемы тулов получили `product_id`.
- **`product_id`/`similar_product_id` в `create_similar` были числовыми** — теперь string (числовой JSON приводил к ошибке валидации, урок `list_variants`).

### Удалено
- **Мёртвые тулы `list/create/update/delete_meta_field`, `list_currencies`, `get_supplementary`**: эндпоинты `/admin/meta_fields.json`, `/admin/currencies.json` в API InSales не существуют (возвращают HTML), одиночного GET у supplementaries в API нет. Клиентские методы и пайплайны (`search_product_details`, `order_full_details`, `client_full_profile`) оставлены: чтение метаполей best-effort. Каталог: 287 → 282 инструмента (121 read / 108 write / 53 delete); `create_*` 52 → 51.

## [0.11.1] — 2026-11-07 (security: SSRF-guard shop_url)

### Безопасность
- **`shop_url` валидируется при создании/обновлении магазина** (`normalizeShopHost`, строгий `host[:port]`) — закрыт SSRF: значение уходило в исходящие запросы probe/InSales-клиента без проверки. Плюс `url.QueryEscape` для `insalesID` в redirect autologin.
- **Сборка на Go 1.26.10** (CI и Docker-образ) — закрыты 12 достижимых stdlib-уязвимостей go1.25.14 (net/http, html/template, crypto/tls, net/textproto, crypto/x509).

## [0.11.0] — 2026-11-07 (idempotency create-*, диагностика отказов, тестовый контур)

### Добавлено
- **`idempotency_key` для всех 52 `create_*`** (опциональный, ≤128 символов): повтор с тем же ключом и payload возвращает сохранённый результат с `idempotent_replay: true`; тот же ключ с другим payload — ошибка; параллельный повтор — «запрос выполняется». Дедупликация на стороне MCP-IS (см. `docs/setup/API.md`). Таблица `idempotency_keys`, TTL 24ч, fail-open при ошибке БД.
- **Диагностика отказов прав**: `call_insales_tool` при отказе показывает причину (политика ключа / нет прав магазина) с датой и источником (`since`/`source`); `store_info` отдаёт блок `domains` со статусами по каждому домену.
- **Тестовый контур**: chain-тесты всех 52 `create_*` против мок-InSales (запрос/путь/корпус + маппинг ответа), e2e через живые handler'ы, веточные тесты idempotency-обёртки, гонка `Begin` (ровно одна запись из N параллельных), `make test-integration` (storage + mcp) и прогон `internal/mcp` в CI-integration; `scripts/restore-drill.sh` — учение backup→verify→restore.
- **Дизайн-нот `docs/design/agency-workspace.md`** (агентское рабочее пространство).

### Исправлено
- **`add_image` и `add_product_to_collection` отвечали конвертом `MutationResult`**, который их handler'ы не возвращали — с `outputSchema`-валидацией (v0.10.0) каждый вызов падал ошибкой схемы. Handler'ы приведены к форме `{ok, action: "create", resource, id, data}`; enum `action` в `MutationResult` расширен до `create|update|delete`.
- **`title: "<nil>"` в ответах update-мутаций** для объектов без поля `title` (заказы) — теперь пустая строка.
- **`idempotency_key` не утекает в InSales**: страховочное удаление в `filterArgsByTool` (ключ не входит в whitelist аргументов).

## [0.10.0] — 2026-11-06 (capabilities probe, политика ИИ-ключей, диагностика для LLM)

### Добавлено
- **Живая проверка прав ключа магазина (capabilities probe)**: 25 GET-доменов InSales (`?per_page=1`), пул 4 процесса, таймаут 30s. Снимок в `shops.capabilities` (JSON с `since`/`source`), TTL 24h, cooldown 1h. Probe только в 4 точках: создание/смена кредов, кнопка «Проверить доступы», TTL-лениво, первый 403. `tools/list` — ноль запросов к InSales.
- **Фильтрация инструментов по правам**: `toolFilter` скрывает инструменты denied-доменов; `call_insales_tool` — remediation-сообщение при denied; mcp-go `ToolFilterFunc` принудительно применяется и к `tools/list`, и к `tools/call`.
- **Политика ИИ-ключа (`ai_keys.command_policy`)**: JSON `{default, groups:{read/write/delete}, commands:{override}}`; приоритет override команды > класс в группе > default; deny побеждает. UI — редактор политики в создании/редактировании ИИ-ключа: пресеты, поиск, аккордеон групп, классы «Чтение/Изменение/Удаление», per-command override, summary-чипсы, diff перед сохранением, серые позиции «нет прав магазина с <дата>» по capabilities-снимку. `GET /api/tool-meta` — метаданные инструментов (name/group/class/domain) для редактора.
- **outputSchema для мутационных инструментов**: `addTool` автоматически ставит схему `MutationResult` (`update_*`/`delete_*`/`add_*`/`decline_*`) — типизированные MCP-клиенты получают контракт результата.
- **Модель состояний (политика × капабилити)**: `enabled` / `off_by_policy` (постоянно) / `unavailable_no_scope` (временно, авто-восстановление перепроверкой) / `unavailable_unknown` (fail-open); denied несёт `since`/`source` (probe|runtime_403).
- **`POST /api/shops/{id}/check-access`** (вместо `check-commands`): probe + сохранение снимка + ответ с доменами/инструментами.
- **`store_info`**: блок `capabilities` (checked_at, stale, credentials_ok, allowed/denied/unknown) + `direct_rest` (прямой REST недоступен).
- **Инструкции соединения**: блок о правах ключа, предупреждение про затирание пустыми значениями, `clear_fields`.
- **Маппинг инструментов (`tool_domains.go`)**: 287 инструментов (123 read / 110 write / 54 delete) → {probe-домен, функциональная группа, класс операции}; drift-тест `TestToolDomainCoverage`.
- **Mutation result (3c)**: delete-обработчики возвращают `{ok, action, resource, id, deleted:<снимок>}` с pre-fetch; update-обработчики — `{ok, action, resource, id, changed_fields:{old,new}, ignored_keys, data}` (pre-fetch +1 GET на мутацию, осознанно); `toolError` — remediation для 403/401.
- **handle/permalink унификация**: `handle` — единый публичный ключ, `permalink` — алиас (дублируется в выдаче).
- **ignored_keys на все мутации**: whitelist аргументов извлекается автоматически из `inputSchema` при регистрации (`addTool`); незнакомые ключи не уходят в InSales и возвращаются списком `ignored_keys` для всех create/update/delete.
- **inputSchema**: форматы полей (HTML/текст/slug/число) в description create/update-инструментов.
- **Лимит ИИ-ключей**: `MAX_AI_KEYS_PER_USER` 20 → 50.

### Изменено
- **`ai_keys.available_commands` — legacy**: производное чтение (политика × капабилити), зеркало не пишется; `UpdateCommands`/`UpdateCommandsByUserID` удалены.
- **Версия**: 0.9.7 → 0.10.0 (скрытие инструментов + переименование роута = breaking-семантика).

## [0.9.7] — 2026-11-04 (security-гейт gosec/govulncheck, закрытые уязвимости, WCAG-контраст)

### Добавлено
- **Go security-гейт** — `govulncheck ./...` в `make lint` и CI (анализ достижимости уязвимостей), `gosec` в golangci-lint (G104 исключён как дубль errcheck, тесты исключены)

### Безопасность
- **Достижимые уязвимости закрыты** (найдены govulncheck): `golang.org/x/text` v0.40.0→v0.41.0 (panic на crafted input в precis), `jackc/pgx/v5` v5.7.4→v5.9.2 (SQL injection через dollar-quoted placeholders)
- **`normalizeShopHost` ужесточён** — строгий шаблон host[:port] (закрывает smuggle `/@\\` в redirect-URL install-потока)
- **WCAG AA контраст в UI** — акценты затемнены (`#e67e22`→`#b85c15`, `#4a6cf7`→`#3b5bdb`), текст футера осветлён (`#666`→`#8a8a9c`), приглушённый токен `#888`→`#707070` (~28 вхождений); все пары ≥4.5:1 (impeccable, живой рендер — 0 находок)

### Исправлено
- **Мёртвый импорт `net/http/pprof`** — pprof-роуты регистрировались на DefaultServeMux, который не обслуживался; удалён
- **`readFile` в backup** — чтение через подпроцесс `cat` заменено на `os.ReadFile`
- **test.html: скрипт-ошибка при загрузке** — `app.js` route() ожидает `#header`/`#app`/`#impersonate-*`; добавлены скрытые DOM-стабы харнеса (61/61 assert зелёные)

## [0.9.6] — 2026-11-04 (FE-tooling, DOM-XSS-исправления, dockerproxy, restore-исправления)

### Добавлено
- **Lint-гейты инфраструктуры**: `make lint-nginx` (реальные тесты entrypoint + `nginx -t` + gixy), `make lint-docker` (hadolint + trivy config/secret + `docker compose config`), `make lint-frontend` (ESLint, safety-правила), `make lint-all`; в CI — job `lint-infra` (gixy HIGH — падение, hadolint/eslint — warn).
- **FE-тулчейн (JS/CSS/HTML)**: `eslint-plugin-no-unsanitized` (DOM-XSS), stylelint 18 + `stylelint-config-recommended`, html-validate, Lighthouse CI (бюджеты perf/BP/a11y/SEO, job `lhci` в CI), retire.js (CVE vendored-библиотек). `make lint-frontend` гоняет eslint+stylelint+html-validate+retire; lhci — `cd web && npx lhci autorun` (бюджеты в `web/lighthouserc.json`).

### Безопасность
- **DOM-XSS во фронтенде (41 сайт `innerHTML`/`insertAdjacentHTML`) закрыт**: добавлен `esc()` (HTML-экранирование, `api.js`) и экранированы данные API/ошибок/имена файлов перед вставкой в HTML; в `confirmRestore` исправлена JS-инъекция через имя файла в inline `onclick` (экранирование в JS-контексте через `JSON.stringify`); `billing_pay_url` в баннере биллинга проверяется на http(s)-схему. Осознанные присваивания HTML собственных render-функций помечены `eslint-disable-next-line` с причиной; правило `no-unsanitized` включено как `error`.
- **Quill 2.0.3 — известная уязвимость CVE-2025-15056 (low, XSS в HTML-export)**: исправления в upstream нет (2.0.3 — последняя версия); риск принят осознанно (редактор email-шаблонов — только для админов), retire печатает её informational (`--severity medium`).
- **docker.sock убран из app-контейнера**: Docker доступен только через allowlist-прокси `dockerproxy` (tecnativa/docker-socket-proxy v0.5.0, internal-сеть): разрешены только containers/exec/allow_start/allow_stop/images + POST — операции certbot и backup/restore; restore-исполнитель тоже без сокета (через `DOCKER_HOST`).
- **`.bak-*` больше не отдаются по HTTP**: deny-regex теперь покрывает `bak-<timestamp>` (раньше `*.bak-20261025-225344` были доступны); устаревшие `.bak-*` файлы удалены.

### Исправлено
- **`entrypoint_test.sh` реально тестирует `entrypoint.sh`** (раньше проверял собственные heredoc-заготовки вместо результата): 4 сценария / 30 проверок внутри nginx-образа.
- **Restore через API не запускался вообще**: `docker run image backup.sh --restore ...` упирался в `ENTRYPOINT ["./mcp-is"]` — сервер получал скрипт аргументами; добавлен `--entrypoint` (проверено живым restore через `/api/admin/backup/restore`).
- **dockerproxy allowlist: `ALLOW_STOP`** — restore-процедуре нужен `docker stop` контейнеров при свапе PGDATA (без флага свап шёл бы при живой БД).
- **CI `lint-infra`**: `nginx -t` получил `--add-host app:127.0.0.1` (на раннере с `--no-deps` upstream не резолвится); gixy — Python 3.12 (в 3.13 удалён `sre_constants`).

## [0.9.5] — 2026-11-02 (безопасная запись payload, честная пагинация, SEO-тулы, исправления create/add)

### Добавлено
- **SEO-инструменты `get_seo` / `update_seo`** (core surface): просмотр и правка `html_title`/`meta_keywords`/`meta_description` у товаров, страниц, записей блога, блогов и коллекций (у коллекций также `seo_description`), очистка через `clear_fields`. SEO главной страницы через API недоступен (задокументировано в README).
- **`ignored_keys` в ответах `update_product`/`update_seo`**: лишние ключи аргументов не отправляются в InSales и возвращаются списком — агент видит, что его параметр проигнорирован.

### Исправлено
- **Пустые значения больше не затирают данные**: исходящие payload'ы чистятся от `nil`/пустых строк (числа `0`/`false` сохраняются — иначе не записать нулевой остаток); эхо-объект `get_product` с пустыми полями больше не перезаписывает товар. Явная очистка поля — только `clear_fields` (с валидацией имён).
- **`update_product` по whitelist**: схема расширена (`short_description`, `vendor`, `sku`, SEO-поля, `category_id`, `clear_fields`), `quantity` и `price` убраны — цена/остатки живут в вариантах и меняются через `update_variant` (попытка записи через `update_product` была тихим no-op); алиас `keywords`→`meta_keywords`.
- **Честная пагинация**: значения `per_page` 1–9 (InSales клампит снизу до 10) эмулируются окном из 250-страниц; `total` в конверте = число элементов в ответе (задокументировано в описаниях и инструкциях); `per_page` принимает и строку, и число; `per_page` < 1 трактуется как не заданный (дефолт 25, раньше молча получали 1).
- **Жёсткое отсутствие кеширования**: исходящие запросы к InSales — `Cache-Control: no-cache, no-store`; ответы `/mcp` — `no-store`.
- `create_collection` принимает `parent_id` (без него InSales отвечал 422 «parent_id: Не заполнены обязательные поля»).
- **`create_product` теперь реально создаёт товары**: payload собирался без обязательного `variants_attributes` (InSales отвечал 422). Цена/артикул/остаток уходят в вариант, как требует API.
- **`add_image` прикрепляет изображения**: payload слал `image[url]`, а InSales принимает только `image[src]` (422 «Не заполнены обязательные поля»).

## [0.9.4] — 2026-11-02 (429 = JSON-RPC error + Retry-After, лимиты в initialize.instructions)

### Исправлено
- **HTTP 429 при переполнении очереди лимита теперь понятен агентам**: вместо nginx-HTML возвращается JSON-RPC error (`code:-32000`, `message` с инструкцией подождать и повторить, `data.retry_after`) + заголовок `Retry-After: 30` (спека MCP разрешает JSON-RPC error body в HTTP-ошибках; текст actionable для LLM self-correction).
- **Лимиты объявлены в `initialize.instructions`** (раздел Rate limits, EN): агенты знают про 300 req/min per key, замедление при приближении к лимиту и поведение при 429 — до первого вызова.

## [0.9.3] — 2026-11-02 (rate limiting per-API-key, замедление вместо 503)

### Исправлено
- **Rate limiting MCP переписан на per-API-ключ** (nginx): раньше лимит 30/мин был на IP-адрес — один агент выбивал бюджет всем за одним NAT и получал HTTP 503. Теперь 300/мин на каждый API-ключ (как лимиты InSales), burst 60 мгновенно, плавное замедление выдачи до очереди 200 (nginx `delay`), отказ — 429 вместо 503. Отдельный щит от флуда 100/с на IP.

## [0.9.2] — 2026-11-01 (исправление: boolean-схемы в outputSchema реально применяются)

### Исправлено
- **Нормализация outputSchema теперь покрывает все 285 инструментов**: предыдущий исправление (0.9.1) был в обёртке `registerTool`, через которую шёл лишь 1 инструмент из 282 — остальные регистрировались напрямую через `s.AddTool` и отдавали boolean-схемы (`items:true`, `additionalProperties:true`), из-за чего строгие типизированные MCP-клиенты (Hermes) падали на discovery. Единая точка `addTool` + тест-регрессия `TestNoBoolSchemasAfterRegistration`.

## [0.9.1] — 2026-11-01 (outputSchema-комплаенс, рантайм-валидация, ремонт маскирования ПДн)

### Исправлено
- **Маскирование ПДн (152-ФЗ) реально работает на всех путях**: раньше типизированные результаты (list_orders, get_order) и часть инструментов (create/update_order, order_sub_ops, order_full_details, client_full_profile) отдавали ИИ реальные email/телефоны/ФИО при включённом режиме. Теперь маска рекурсивна (вложенные client/shipping_address/элементы списков), покрывает name/surname/middlename/full_name/formatted_phone/client_name, не теряет не-строковые значения, применяется во всех order-клиентских путях и в CSV-экспортах (export_orders/export_clients).
- **outputSchema без boolean-схем**: свойства `true` (генерировались для полей `any`) заменены на `{}` — строгие типизированные MCP-клиенты больше не отваливаются на discovery.
- **Рантайм-валидация structuredContent против outputSchema** (opt-in mcp-go): расхождения теперь видны как isError вместо молчаливой рассинхронизации.

## [0.9.0] — 2026-11-01 (MCP-compliance: structuredContent всегда объект)

### Исправлено
- **`structuredContent` по MCP-спеке — всегда JSON-объект** (CallToolResult, 2025-06-18): 52 инструмента списка (list_categories, list_variants, list_images и др.) отдавали массив и ломали строгие MCP-клиенты. Единая обёртка `wrapEnvelope` в `toolResult`: массив → `{items, total}`, скаляры/прочее не-объектное → `{value}`. Формат текстового контента меняется тем же образом (двойная форма идентична). `call_insales_tool` чинится автоматически (passthrough).
- Формат ответов list-инструментов единообразен с домашним конвертом `{items, total}` (семантика `total` = число возвращённых элементов, как у ProductsPage).

## [0.8.0] — 2026-10-31 (обязательная привязка ИИ-ключей к магазинам, именование соединений, лимиты, перевыпуск)

### Добавлено
- **Обязательная привязка ИИ-ключа к магазину**: `POST /api/ai-keys` требует `shop_id` (магазин пользователя); без магазинов в аккаунте создание запрещено (400 «Сначала добавьте магазин», кнопка в UI скрыта). Один ключ — один магазин.
- **Редактор ключей из прежних версий**: `PUT /api/ai-keys/{id}` (merge-patch) не сохранит непривязанный ключ без `shop_id`; для привязанных частичные апдейты (toggle ПДн) работают как раньше. Update/Delete/Rotate проверяют владельца ключа (раньше — нет).
- **`connection_name`** — алиас соединения ИИ-ключа: дефолт `slug(магазин)`, редактируемый, `^[a-z0-9-]{1,64}$`, уникален в аккаунте (авто-суффикс `-2` + partial unique index в БД). Подставляется в примеры конфигов MCP-клиентов вместо slug названия ключа.
- **Идентификация соединения для ИИ**: персональные `instructions` (алиас, магазин, правило «не угадывай запись») через `OnAfterInitialize`; инструмент `store_info` — ground truth (алиас/магазин/домен/привязка) без вызова InSales.
- **Непривязанные ключи — fail-closed**: data-инструменты возвращают модели actionable-ошибку («попросите владельца привязать ключ…») вместо молчаливого фолбэка на дефолт-магазин.
- **Перевыпуск ключа** `POST /api/ai-keys/{id}/rotate` + кнопка в редакторе: новый секрет, старый перестаёт работать немедленно, имя/привязка/алиас сохраняются. Штатное восстановление потерянного ключа.
- **Лимиты**: `MAX_SHOPS_PER_USER` / `MAX_AI_KEYS_PER_USER` (env, дефолт 20 каждая; превышение — 403). Автопровижининг установки InSales — вне квот.
- **Страница установки приложения**: кроме ключа и URL — примеры конфига с алиасом и рабочая кнопка «Скачать файл»; автоключ создаётся с `connection_name`, ответы `ExchangeCode`/`LinkPending` возвращают его.

## [0.7.6] — 2026-10-30 (billing gate, безопасность аккаунтов, restore из бэкапа, настраиваемая цена)

### Добавлено
- **Биллинг-гейт MCP-данных**: вход в приложение всегда бесплатный; при неоплаченном периоде вызовы MCP-инструментов магазина возвращают мягкое пояснение (ИИ сообщает о периоде вместо данных). Статус проверяется лениво (TTL `active` 24ч / `unpaid` 1ч), `billing_until` — локально на каждом вызове (отсечение в середине дня). Баннер «Оплатить/Продлить» (`billing_pay_url`).
- **«Стоимость подписки» в настройках сервера** (Админ → Сервер, super_admin): `billing_monthly` в `server_settings`, hot-reload без рестарта. `0` = бесплатно (гейт прозрачен), `>0` = сумма RecurringApplicationCharge. Env `BILLING_MONTHLY` = значение по умолчанию/фолбэк. Настройка не пересоздаёт уже созданный charge.
- **Восстановление из бэкапа в панели управления** («Бэкапы», super_admin): список файлов на диске (дата/тип/размер/sha256), «Проверить» (целостность без изменений в БД), «Восстановить» (модалка с предупреждением о простое), «Копировать команду» (CLI-фолбэк), поллинг статуса, блок «Как это работает».
- **Restore-скрипт переписан (steps 0–6)**: проверка целостности (sha256/gzip/tar/backup_label, обе раскладки тара) → страховочный дамп `pre_restore_*.sql.gz` (tripwire >1KB + users) → свап → верификация → **автоматический откат** при любом сбое (в т.ч. kill mid-swap). Статус-файл `restore_status.json`, `.sha256`-сайдкары на новых бэкапах.
- API: `GET /api/admin/backup/files`, `POST …/files/{name}/verify`, `POST …/restore` (super_admin, single-flight 409, preflight образа), `GET …/restore/status`. Path-escape юнит-тесты.
- `backup.sh --verify <file>` → `readable|corrupt`.
- **Привязка магазина к существующему аккаунту через OTP-код** (`/api/link-code/send|verify`): 6 цифр, TTL 10 мин, одноразовый, ≤5 попыток → инвалидация, cooldown ресенда ~90с. Верифицированный аккаунт линкуется без смены пароля (вариант B); «мёртвый» (неподтверждённая регистрация) — пароль отзывается + `require_password_change`.
- `favicon.ico` (16/32/48) + `favicon.svg` (метка «M» в цветах интерфейса), `<link rel="icon">` в `index.html`. nginx/deb не менялись — `.ico` уже отдаётся статикой.
- Шаблоны писем `login_code`, `shop_linked` / `shop_unlinked`.
- INSTALL.md: раздел «Если восстановление не удалось»; убрана ложь «дамп поверх работающей БД (без остановки)». TROUBLESHOOTING.md: «Битый бэкап / нет доступа в панель управления».
- Тесты: race exchange (один победитель), CSRF-негатив, e2e cookie-handoff, anti-takeover TTL, порядок burn OTP, path-escape backup API, сид шаблонов.

### Безопасность
- **Утечка MCP-ключа в URL устранена**: one-time код autologin больше не содержит сырой ключ (был внутри HMAC payload) и не передаётся через URL (`/onboarding?code=…` утекал в историю/логи/Referer). Теперь серверный одноразовый стор (TTL 2 мин, атомарное сжигание — replay невозможен), передача через HttpOnly-cookie `mcp_onboarding`.
- **Verify-before-use для публичной регистрации** (инвариант «пароль = владелец ящика»): `users.email_verified` — Register создаёт аккаунт с нерабочим паролем, пароль ставит подтвердивший (форма «код + пароль»); login-gate 403 `require_email`; lazy-чистка неподтверждённых регистраций (24ч).
- **Смена e-mail пользователем удалена** (anti pre-hijack, USENIX Classic-Federated Merge) — только вручную администратором; e-mail нормализуется lower+trim при записи/поиске.
- **Порядок сжигания OTP** (`link-code/verify`): код сгорает только после проверки установки/аккаунта — сбой lookup больше не уничтожает валидный код пользователя.
- **TTL `pending_link` (48 ч)**: протухшая заявка на привязку сбрасывается (включая `user_id`) — anti-takeover: autologin не выдаёт сессию без логина по старой привязке.
- **409 «account conflict»** — редирект на SPA-экран с пояснением вместо голого текста.
- **Уведомления NIST**: письма «Магазин привязан» / «Магазин отвязан» при привязке и удалении приложения (best-effort).
- **Флуд-защита почтовых операций**: отдельный rate limit (5/ч) на register/forgot-password/verify/link-code.

### Изменено
- `POST /api/exchange-code`: код из cookie или body (fallback), одноразовый.
- `NewAppHandler`: убран параметр `hmacSecret` (HMAC-коды заменены серверным стором).

### Исправлено
- **Restore был сломан**: несовпадение раскладки тара (`pg_basebackup/` vs корень), `rm -rf` данных на работающей БД, sql-наложение без DROP SCHEMA, WAL распаковывался в корень PGDATA вместо `pg_wal/`.
- **`email_verified` не выбирался в `GetByID`/`GetByEmail`** — zero-value false запускал условный seize верифицированных пользователей при OTP-линке.
- Общий lock backup+restore в `$BACKUP_DIR/.backup.lock` (mkdir-атомарный, stale >2ч) — взаимное исключение восстановления и бэкапа.
- `pre_restore_*` исключены из `find -size -1k`-чистки.
- **nginx warn'ы**: `listen … http2` (deprecated) → `http2 on;`; убран `ssl_stapling`/`ssl_stapling_verify` (Let's Encrypt серт без OCSP responder URL — stapling игнорировался). `nginx -t` без предупреждений.

### GATE
- 13/13 сценариев restore на одноразовом compose (happy path tar+sql, битые архивы, отказ дампа, kill mid-swap, мусорный PGDATA, lock, 409, disk-full, обрыв sql) — см. план `1793355392246-quick-cactus`.

## [0.7.5] — 2026-10-25 (expired-login cache leak)

### Исправлено
- **Кеш при протухшем JWT**: после истечения токена браузер мог показывать прежнюю страницу (DOM/JSON из кеша или bfcache) вместо формы логина. Теперь:
  - nginx: HTML/SPA/API/MCP/health — `Cache-Control: no-store`; JS/CSS — `private, max-age=3600`; security-заголовки (HSTS, CSP, …) больше не теряются на статике (общий `snippets/security-headers.conf`)
  - Go: `NoStoreMiddleware` на все ответы API
  - SPA: `API.isLoggedIn()` проверяет `exp` JWT (base64url); `pageshow` + bfcache restore → повторная проверка / login

### Добавлено
- `TestNoStoreMiddleware`
- Сниппет `web/nginx/snippets/security-headers.conf`

## [0.7.4] — 2026-10-23 (clear secrets on empty field + version alignment)

### Изменено
- **Стиране пароля при пустом поле**: SMTP (`pass: ""`) и API-пароль магазина (`api_password: ""`) теперь очищаются; поле не отправлено (omit) = оставить как есть. UI спрашивает подтверждение перед стиранием. Раньше пустое поле только «не меняло» пароль.
- **PostgreSQL 16**: compose / deploy.sh / документация; prod-миграция 15→16 через `pg_dump` (см. INSTALL).
- **Версии продуктов**: Go ≥1.25, golangci-lint v2.15.0, примеры/UI 0.7.4, MCP protocolVersion 2025-11-25.

### Добавлено
- `TestUpdateSMTPSettings_EmptyPassClears`, `TestShopUpdate_EmptyPassClears_OmittedKeeps`
- `has_password` в ответе `/api/shops` (для подсказки/подтверждения в UI)

## [0.7.3] — 2026-10-22 (form helper + docs)

### Изменено
- **`App.readFields` / `App.check`** — единый разбор полей формы (`bool|text|trim|int`); `saveServer` / `savePDN` / `saveSMTP` / create-edit магазинов и AI-ключей переведены с разрозненных `getElementById().checked/.value`
- **Документация**: `ui-smoke.sh` в CONTRIBUTING и README (UI-регресс рядом с `make lint` / `go test`)

## [0.7.2] — 2026-10-22 (golangci-lint gate + auth error handling)

### Исправлено
- **Смена пароля / сброс** — ошибки `UpdateRequirePasswordChange`, `ClearResetTokens` игнорировались: пользователь мог застрять с `require_password_change=true`, reset-токены не инвалидировались после использования; теперь возвращается 500
- **`CleanExpiredResetTokens` / `SendResetPassword`** — ошибки логируются (раньше молча терялись)
- **AI-ключи** — `UpdatePDNEnabled` при создании ключа: ошибка → 500 (раньше ключ создавался без PDN-флага)
- **Audit log** — `Insert` на nested write-tools теперь логирует ошибку
- **`tx.Rollback`** в `CreateSuperAdmin` — явная обработка

### Инструменты
- **golangci-lint v2.15.0 gate**: `make lint` / `make lint-fix`, `.golangci.yml` (govet, staticcheck, errcheck, ineffassign, gofmt), CI job `lint`
- Исправлены errcheck/staticcheck находки по auth/storage/backup/pdn/certbot
- `.project_rules.md`: критерий готовности — `make lint` / `go vet` / `go test` зелёные

## [0.7.1] — 2026-10-22 (UI audit fixes)

### Исправлено
- **ПДн-настройки не сохранялись** — `PUT /api/admin/pdn` только сбрасывал кэш, чекбоксы «отскакивали» после «Сохранить»; теперь пишутся в `server_settings`
- **`pdn_enabled` терялся при создании магазина** — INSERT не включал колонку; список магазинов тоже не отдавал флаг
- **Quill «Визуально» пустой** после SPA-перехода (уход/возврат на `/admin/email`) — редактор оставался привязан к удалённому DOM; HTML/Plain text при этом работали. Регрессия `b086f98`
- **Чекбоксы «выше/ниже» подписи** — `input { width:100% }` растягивал checkbox; единый hint `.form-check-hint`
- **Ошибки записи настроек** (`setSetting` / `settingsRepo.Set`) больше не игнорируются — UI получает 500 вместо ложного «сохранено»

### Добавлено
- `showPage()` в `pagination.js` — единая точка перехода по страницам (без своих `goPage`)
- `scripts/ui-smoke.sh` — регресс-guard: login, sticky чекбоксы, Quill после SPA re-mount
- Регресс-тесты: PDN persist, shop create `pdn_enabled`
- CI job `integration` (Postgres) в `.github/workflows/ci.yml`

## [0.7.0] — 2026-10-20 (backlog A/C)

### Добавлено
- **outputSchema** на 11 core tools (`WithOutputSchema`); `list_products`/`list_orders`/`list_clients` → envelope `{items,total,page,per_page}`
- **Audit logging** write-tools: таблица `audit_log` (args только hash — PDN), middleware + `call_insales_tool` nested path
- **Интеграционные тесты PostgreSQL** (`-tags integration`): app_installs, email_templates, ai_keys.shop_id ON DELETE SET NULL, audit_log; CI job `integration` с postgres:16
- **server.json** (MCP Registry remote-only card) + тест синхронизации версии
- **BILLING_MONTHLY** — опциональный RecurringApplicationCharge при установке InSales-приложения (0 = бесплатно)
- RecurringApplicationCharge: пути приведены к singleton API InSales (`/recurring_application_charge.json`)

### Документация
- ARCHITECTURE: «частично» = лимиты InSales API; roadmap MCP 2026-07-28 / OAuth 2.1 / rename
- INSALES-APP: раздел «Биллинг»

## [0.6.0] — 2026-10-20 (MCP coverage + discovery)

### Добавлено
- **284 MCP tools** (120 read-only): поля товаров/вариантов/коллекций (CRUD значений id **и** handle), order lines/discounts/shipping/custom status, menu items, delivery/payment CRUD, accessory links, collect move/position/remove, update recurring application charge
- **Progressive discovery**: default `tools/list` ≈ core surface (~30) + `search_insales_tools` / `call_insales_tool`; `MCP_TOOLS_MODE=all` — полный каталог
- **LLM-формат**: результат JSON text + `structuredContent`; envelope `{items,total,page,per_page}`; id/`product_field_id` как string
- **Описания tools**: EN description + RU `title` (UI); language-invariant args
- **Аннотации** у всех tools: `readOnlyHint` / `destructiveHint` / `idempotentHint` / `openWorldHint`
- **Матрица покрытия** InSales API → tools в `ARCHITECTURE.md` (57 ресурсов / 327 ops)

### Исправлено
- **`create_order` терял payload** — строки/адрес/скидки не доходили до InSales
- **`update_order`** — `order_id` утекал в body; `status` теперь alias `financial_status`
- **`toolFilter`** — tool без `ReadOnlyHint` больше не считается read-only
- **`field_values` в `get_product`** — join `handle`/`title` из справочника полей
- **docs** — counts 74/96/225 → 284; пример `initialize` без `2024-11-05`/`0.1.0`; матрица Collect/RecurringApplicationCharge → OK

## [0.5.3] - 2026-10-19

### Исправлено
- **Галочка «Включить отправку почты»** — больше не слетает после сохранения; enable без хоста → явная ошибка
- **Тест-письмо не врёт** — при выключенном SMTP ответ «SMTP выключен», а не ложное «отправлено»
- **SSL 465** — используется `WithSSL` (implicit TLS); AUTH auto-discover вместо только PLAIN
- **UI**: нет 👁 у SMTP-пароля (сохранённый пароль не отдаётся в браузер); статус «Отправка: включена/выключена»

### Документация
- **mail.ru / biz.mail.ru**: пароль приложений (не основной), ошибка 535, закрытые SMTP-порты на VPS (`EMAIL-DNS.md`, `INSTALL.md`, `README.md`, подсказка в панели управления)

## [0.5.2] - 2026-10-17

### Исправлено
- **Редактор шаблонов: пустое «Визуально»** — Quill не учитывал `innerHTML` (Delta оставался пустым); загрузка через `clipboard.dangerouslyPasteHTML`
- **Сохранение не стирает тело шаблона** — защита: пустой редактор больше не затирает непустой HTML
- **UI SMTP**: чекбокс «Включить отправку почты» в отдельном блоке; у переменных `{{Name}}` / `{{ResetURL}}` / `{{VerifyURL}}` / `{{MCPURL}}` всплывающие подсказки с примерами

## [0.5.1] - 2026-10-17

### Добавлено
- **Почта: шаблоны писем в панели управления** (`/admin/email`) — редактирование темы и тела, Quill-редактор, HTML/plain-режимы, переменные, preview (sandboxed iframe), тест-письмо, сброс к умолчанию. Роли: admin и super_admin
- **SMTP-настройки без рестарта** — `GET/PUT /api/admin/smtp/settings` (host/port/user/pass/from/tls_mode), hot-reload, пароль AES-GCM, env как фоллбэк
- **go-mail** вместо замороженного `net/smtp`: RFC 2047 (кириллица в теме), multipart plain+html, TLS-режимы (ssl/starttls/none)
- **Ретраи отправки** — 3 попытки (1s/5s/30s) на транзиентные ошибки SMTP
- Таблица `email_templates` (сид 4 шаблона: reset, verify, welcome, test)

### Изменено
- `SendVerifyEmail` удалён из API сервиса (шаблон `verify_email` остался в реестре)
- Валидация шаблонов на PUT: `template.Parse` + sample-exec → 400 без panic

## [0.5.0] - 2026-10-17

### Добавлено
- **Стороннее приложение InSales** — установка из бэк-офиса магазина: `GET /install` (пароль = `MD5(token + secret_key)`), `GET /uninstall`, `GET /app` → автологин `GET /autologin` (проверка `token3`). Переменные `INSALES_APP_KEY` / `INSALES_SECRET_KEY`
- **Гибридная выдача доступа** — новый email: автосоздание аккаунта + MCP-ключ на экране `/onboarding`; существующий email: привязка магазина только после входа паролем (защита от захвата аккаунта)
- **Ключи, привязанные к магазину** — `ai_keys.shop_id`; запросы MCP-ключа идут в свой магазин (а не только в default)
- Таблица `app_installs` (журнал установок), one-time code `POST /api/exchange-code`, `POST /api/shops/link-pending`
- Документация: `docs/setup/INSALES-APP.md`, `docs/insales-app-form.md`, `docs/api/api_and_apps.md`

### Изменено
- Удалены неиспользуемые `INSALES_SHOP` / `INSALES_API_KEY` / `INSALES_PASSWORD` (ключ магазина добавляется в веб-интерфейсе)
- `REGISTRATION_ENABLED` без значения в `.env` теперь **закрывает** регистрацию (раньше код считал её открытой — расходился с документацией и `.env.example`)

## [0.4.7] - 2026-10-17

### Добавлено
- **Блокировка публичной регистрации** — переменная `REGISTRATION_ENABLED` в `.env`. При `false` `POST /api/register` возвращает 403. Исключение: если пользователей нет, первый регистрацией становится `super_admin` (bootstrap)
- **Создание пользователя из панели управления** — `POST /api/admin/users` (admin/super_admin) и кнопка «Добавить пользователя» на `/admin/users`. Временный пароль, при первом входе принудительная смена

## [0.4.6] - 2026-10-16

### Добавлено
- **Пагинация журнала бэкапов и инцидентов** — `/api/admin/backup/log` и `/incidents` принимают `page`/`per_page` и возвращают `total`; в панели управления кнопки «Назад/Далее»
- **Ротация журнала и инцидентов** — `cleanup_old_backups` удаляет из `backup_log`/`backup_incidents` записи старше `retention_days` (как и файлы бэкапов)
- **Ротация системных логов** — logrotate для `/var/log/mcp-is-backup.log`, лимиты docker-логов (`10m×5`) для `db` и `nginx`

### Исправлено
- **Журнал бэкапов был пуст при `total > 0`** — pgx не сканирует `timestamptz` в `string`; добавлены `ts::text` и `COALESCE` (как в user_repo/pdn)
- **Чистка не выполнялась при пропуске бэкапа** — `cleanup_old_backups` вызывается до проверок окна/нагрузки в `--scheduled`

## [0.4.5] - 2026-10-16

### Исправлено
- **Бэкапы не работали (0 бэкапов, «backup failed»)** — три причины:
  1. кнопка «Бэкап сейчас» падала в app-контейнере: нет `bash` (добавлен в образ)
  2. ночные бэкапы (хост cron) всегда откладывались: целочисленная арифметика давала порог 0 на 1-ядерном VDS (`cores*pct/100 = 0`), условие «нагрузка >= 0» всегда истинно — проверка теперь в % от ядер
  3. скрипт использовал `docker compose exec`, которого нет в app-контейнере — заменено на `docker exec` (работает и на хосте, и в контейнере)

## [0.4.4] - 2026-10-16

### Исправлено
- **Auto-renew Let's Encrypt** — `certbot.go` вызывал `docker exec` из app-контейнера, где нет docker-клиента: все 10 попыток обновления падали. В образ добавлен `docker-cli`, в compose — `docker.sock` и монтирование `/etc/letsencrypt` (чтение статуса сертификата). Отключён random-delay certbot (`--no-random-sleep-on-renew`)

## [0.4.3] - 2026-10-16

### Добавлено
- **Показ/скрытие пароля** — кнопка «глаз» на всех полях ввода пароля (вход, регистрация, сброс, смена пароля, API-пароль магазина)

### Исправлено
- **Healthcheck nginx** — `localhost` → `127.0.0.1` (wget уходил в IPv6 ::1) и HTTPS (порт 80 отдаёт 301) — контейнер 2 месяца был unhealthy

## [0.4.2] - 2026-08-02

### Добавлено
- **SMTP тест для админа** — `POST /api/admin/smtp/test` отправляет тестовое письмо (super_admin). `GET /api/admin/smtp/status` показывает статус SMTP-конфигурации
- **Панель SMTP в панели управления** — на странице «Настройки сервера» отображается статус SMTP (включён/выключен, сервер, отправитель) и кнопка отправки тестового письма
- **Логирование URL восстановления** — когда SMTP выключен, URL сброса пароля выводится в логи сервера для ручной передачи пользователю
- **Очистка протухших токенов** — `CleanExpiredResetTokens()` автоматически удаляет expired токены из `password_resets` при каждом запросе сброса пароля

### Исправлено
- **INSTALL.md** — исправлены имена SMTP-переменных (`SMTP_USERNAME` → `SMTP_USER`, `SMTP_PASSWORD` → `SMTP_PASS`)

## [0.4.1] - 2026-07-29

### Добавлено
- **AI Key Name в конфигах** — имя AI-ключа теперь используется как JSON-ключ в MCP-конфиге. Ключ "Cursor MCP" → конфиг с `"cursor-mcp"`. Slugify: кириллица → транслитерация, пробелы → дефисы, только латиница и цифры. Fallback на "mcp-is" если имя пустое
- **Outlet (точки выдачи)** — CRUD: `list_outlets`, `get_outlet`, `create_outlet`, `update_outlet`, `delete_outlet`
- **Marketplace (маркетплейсы)** — CRUD: `list_marketplaces`, `get_marketplace`, `create_marketplace`, `update_marketplace`, `delete_marketplace`. Поддержка 3 типов: Google Merchant, Liquid Yandex Market, Model Yandex Market
- **ProviderToken** — `create_provider_token` для генерации токенов мессенджеров (WhatsApp, Telegram, Viber, SMS, Email, VK, Instagram)
- **Account** — `update_account` для обновления настроек аккаунта
- **Count endpoints** — `get_orders_count` и `get_products_count` для быстрого получения количества
- **Пайплайн `collection_products`** — товары коллекции с полной информацией одним вызовом
- **Data Export (CSV)** — экспорт данных в CSV-формате:
  - `export_products` — товары (id, title, price, sku, vendor, quantity, created_at)
  - `export_orders` — заказы (id, number, fulfillment_status, total_price, client_name, created_at)
  - `export_clients` — клиенты (id, name, surname, email, phone, created_at)
- **Integration tests** — тесты для InSales client (Outlet, Marketplace, ProviderToken, Account, Counts), MCP handlers (CSV, integration), storage (Settings, MCPClientTypes)

### Статистика
- 18 новых MCP-инструментов (74 → 92)
- 25+ новых unit/integration тестов

## [0.3.2] - 2026-07-25

### Добавлено
- **Пайплайн-инструменты** — композитные инструменты для частых сценариев:
  - `search_product_details` — поиск товара с кастомными полями, метаполями и изображениями за 1 вызов
  - `order_full_details` — полная информация о заказе (клиент, адрес, позиции, метаполя) за 1 вызов
  - `client_full_profile` — полный профиль клиента (заказы, бонусы, метаполя) за 1 вызов
  - `product_catalog_search` — поиск по каталогу с фильтрами и пагинацией
- **product_field_values** — `get_product` теперь возвращает кастомные поля товара (Противопоказания, Состав и т.д.)
- **Расширены типы Product** — добавлены description, short_description, permalink, is_hidden, available, properties, characteristics, option_names, images, field_values
- **Расширены типы Order** — добавлены shipping_address, fields_values
- **Расширены типы Client** — добавлены bonus_points, progressive_discount, group_discount, client_tags, full_name, fields_values

### Исправлено
- **URL-кодирование** — ListProducts и ListOrders теперь кодируют кириллицу и спецсимволы через `url.QueryEscape()`
- **Meta fields фильтрация** — `list_meta_fields` теперь поддерживает фильтры `resource_type` и `resource_id`

### Тесты
- 5 тестов URL-кодирования (кириллица, пробелы, спецсимволы)
- 4 теста мапперов (Product field values, Order shipping address, Client fields)
- 2 теста MetaFields фильтрации

## [0.3.0] - 2026-07-23

### Добавлено
- **~40 новых MCP-инструментов** по полному API InSales (225 инструментов итого)
- **DiscountCodes** (промокоды) — list, get, create, update, delete
- **Collects** (товар-коллекция) — list, getByProduct, add, remove
- **Properties** (свойства товаров) — list, get, create, update, delete
- **Characteristics** (характеристики свойств) — list, get, create, update, delete
- **Reviews** (отзывы) — list, get, create, update, delete
- **Files** (файлы) — list, get, create (URL), delete
- **Domains** — CRUD
- **ClientGroups** — CRUD
- **CustomStatuses** — CRUD
- **ProductFields, VariantFields, CollectionFields** — CRUD
- **CollectionFilters** — CRUD
- **JsTags** — CRUD
- **ExternalDiscounts** — CRUD
- **DiscountCollectionsGroups** — CRUD
- **Warehouses** — CRUD
- **SalesChannels** — CRUD
- **StockCurrencies** — CRUD
- **PriceKinds** — CRUD
- **OptionNames** — CRUD
- **OptionValues** — CRUD (nested under option_names)
- **ApplicationActions** — CRUD
- **ApplicationCharges** — list, get, create, decline
- **ApplicationWidgets** — CRUD
- **RecurringApplicationCharges** — CRUD
- **BonusSystemTransactions** — list, get, create, listByClient
- **OAuthApps** — CRUD
- **UserTasks** — CRUD
- **Supplementaries** — list, get, create, delete
- **Similars** — listByProduct, create, delete
- **Units** — list (read-only)
- **update_blog** — инструмент для обновления блога (client метод уже был)

### Исправлено
- **UpdatePropertyValue/DeletePropertyValue** — URL изменён с legacy `/accessory_values/:id.json` на официальный `/accessories/:accessory_id/values/:value_id.json` (требуется accessory_id)
- **CreateAccessory** — добавлены обязательные поля `max_count`, `min_count`, `permalink`
- **CreateClient** — обязательные поля заменены с `first_name/last_name` на `name/surname/middlename` (по official API)
- **list_orders** — добавлены фильтры `fulfillment_status`, `updated_since`, `from_id`
- **list_products** — добавлены фильтры `updated_since`, `from_id`, `with_deleted`, `deleted`
- Generic CRUD helpers для клиента, сервиса и хендлеров — сокращение дублирования кода

### Файлы
- Добавлен `docs/api/Insales-api-docs.txt` — полная документация API InSales
- `docs/api/insales-api-reference.md` — структурированный MD-референс (в процессе)

## [0.2.4] - 2026-07-23

### Добавлено
- **Impersonation** — admin/super_admin может войти в аккаунт пользователя и вернуться обратно
  - super_admin → любой user или admin
  - admin → только user
  - Запрет на impersonate super_admin, себя, другого admin
  - Жёлтый баннер «Вы зашли как [имя] | Выйти»
  - Журнал действий через slog
- **MCP client config generator** — на странице AI-ключа выпадающий список из 10 MCP-систем (Claude Desktop, Cursor, VS Code, MiMoCode, OpenCode, LibreChat, Open WebUI, Cline, Cherry Studio, Continue)
  - Генерация готового конфига с подстановкой URL и ключа
  - Кнопки «Копировать» и «Скачать файл» (с правильным именем/расширением)
  - Подсказка «куда класть файл»
  - Запоминание выбранной системы в localStorage
  - Список систем хранится в БД — расширяемый без обновления кода
- **Bot access control** — переменные `BLOCK_AI_BOTS` и `BLOCK_SEARCH_BOTS` в .env
  - Блокировка AI-скраперов (GPTBot, CCBot, Anthropic-AI, Bytespider и др.) через nginx User-Agent
  - Генерация `robots.txt` из переменных окружения
  - 21 unit-тест для entrypoint.sh
- **Расширен список совместимых MCP-клиентов** — 14 систем в документации (Claude Desktop, Cursor, VS Code, MiMoCode, OpenCode, Continue, LibreChat, Open WebUI, Cline, Cherry Studio, ChatGPT Desktop, Windsurf, Zed, Aider)

### Исправлено
- `.gitignore` — паттерн `server` заменён на `/server` (binaries only)
- `stop-impersonate` — убрана лишняя проверка adminMW (impersonated user имеет роль `user`)
- `server_settings` — `InitDefaults()` перезаписывала domain/https/cert_issuer при каждом старте. Заменена на `SetDefaultsIfMissing()` (вставка только отсутствующих ключей)
- **MCP read-only фильтр** — mcp-go по умолчанию считает `ReadOnlyHint=false`, инструменты без аннотации фильтровались в read-only режиме. Добавлены `WithReadOnlyHintAnnotation(true)` к 31 read-инструменту
- **HTML-ошибки InSales API** — MCP-сервер возвращал сырой HTML при 404/500 ошибках API. Теперь возвращает чистые JSON-ошибки
- **get_shop_info** — парсил storefront HTML. Теперь использует `GET /admin/account.json` (официальный API)
- **PropertyValue URL** — использовал legacy `/property_values.json`. Исправлен на `/accessories/:id/values.json` (официальный API)
- **Accessory** — поле `title` заменено на `name` (соответствует официальному API)
- **BlogPost URL** — `/blog_posts.json` заменён на `/articles.json` (официальный API)
- **Blog articles** — URL исправлен на официальный `/blogs/:id/articles.json` (был `/articles.json`)
- **Create Article** — добавлены обязательные поля `content`, `published_at`, `author`
- **Update Blog** — добавлен новый инструмент (PUT /blogs/:id.json)
- blog_posts/articles — InSales API возвращает 404 для read-only ключа (ограничение API)

### Тесты
- 19 новых unit-тестов (3 JWT + 6 middleware + 10 handler)
- 21 bash-тест для entrypoint.sh (robots.txt, nginx config)

## [0.2.3] - 2026-07-23

### Безопасность
- Убрана экспозиция PostgreSQL порта 5432 на хост
- Добавлена Docker-сеть с изоляцией БД (internal/public)
- Заблокирован /metrics эндпоинт (Prometheus)
- Rate limiting: /api/reset-password (3 req/min), /mcp (30 req/min)
- Добавлен Permissions-Policy header
- Автоматическая генерация паролей в deploy.sh
- Пароли сохраняются в /root/.mcp-is-credentials (chmod 600)
- CORS ограниченALLOWED_ORIGINS

### Развёртывание
- deploy.sh: install, update, check, rollback, status, backup
- backup.sh: pg_basebackup, мониторинг нагрузки, retention, удалённые хранилища
- CI/CD: бэкап перед развёртыванием, rollback при ошибке, проверка версии

### API
- /api/admin/backup: настройки, журнал, инциденты, статус, ручной бэкап

### Frontend
- Страница /admin/backup: статистика, настройки, журнал, инциденты

### Документация
- INSTALL.md: раздел автоматического развёртывания и безопасности
- README.md: секция автоматического развёртывания и безопасности
- TROUBLESHOOTING.md: раздел доступа к БД

## [0.2.2] - 2026-07-21

## [Unreleased]

### Добавлено
- **MCP URL** — при создании AI-ключа показывается MCP URL с портом
- **Copy buttons** — копирование ключа, URL и конфигурации для Claude/VS Code
- **AI key PDN toggle** — клик по бейджу ПДн включает/выключает защиту
- **Shop edit** — редактирование магазинов (название, домен, ключ, is_read_only, pdn_enabled)
- **UI/UX скил** — универсальные паттерны (copy, toast, loading, empty states)
- **Responsive Web Design скил** — breakpoints, mobile-first, Flexbox, Grid
- **DB schema check скил** — проверка схемы БД перед коммитом
- **Shop paste feature** — быстрое заполнение ключа из InSales
- **Retry with backoff** — автоматические повторы с exponential backoff + jitter
- **Prometheus метрики** — http_requests_total, http_request_duration_seconds, mcp_tool_calls_total, active_connections
- **OpenAPI spec** — полная спецификация REST API (28 эндпоинтов)
- **GitHub Actions CI/CD** — lint → test → build → docker → deploy
- **Backup script** — автоматический бэкап PostgreSQL с retention 7 дней
- **Certbot unit tests** — 13 тестов для `internal/certbot` (GetCertInfo, CheckRenewal, ShouldRetry, incrementRetry)

### Безопасность
- **Бэкапы закрыты от world-read** — новые архивы в `backups/` (включая `pre_restore_*`) сразу `600` с владельцем `appuser` (uid 1001:1001) — их читает restore-контейнер; каталог `backups/` — `700`. Stale-lock бэкапа/restore теперь снимается и root'ом, и appuser'ом. На установленных серверах права выставляются автоматически при первом прогоне `backup.sh`.
- **deploy.sh** — копия старого `.env` (`.env.backup.*`) теперь `600`, а не `644` (раньше утечка секретов в world-readable файл).

### Исправлено
- **Certbot в nginx** — добавлен `certbot` в nginx Dockerfile, выпуск/продление сертификатов Let's Encrypt теперь работает
- **SettingsStore interface** — `internal/certbot` использует интерфейс вместо конкретного типа, улучшает тестируемость

### Улучшено
- **Docker** — non-root user (appuser), resource limits (2 CPU/512MB), cap_drop: ALL, logging rotation
- **Nginx** — server_tokens off, request size limits, JSON logging, request ID, stricter login rate limit, certbot для Let's Encrypt
- **PostgreSQL** — connection pool tuning (MaxConns=20, MinConns=2), pdn_access_log indexes
- **Auth** — transactional CreateUser+UpdateRole, email masking in logs
- **Config** — JWT expiry configurable (JWT_EXPIRY_HOURS)

## [0.2.0] — 2026-07-16

### Добавлено
- **Миграция на mcp-go SDK** — полная замена ручной реализации MCP
- **MCP 2025-11-25** — обновление спецификации (было 2024-11-05)
- **Streamable HTTP** — новый транспорт вместо ручного SSE
- **Tool annotations** — `readOnlyHint`, `destructiveHint` для безопасности AI
- **Server instructions** — контекст для AI о возможностях сервера
- **Recovery** — автоматическое восстановление от паник
- **24 новых MCP-инструмента**:
  - Variants: list, get, update, delete
  - PropertyValues: list, create, update, delete
  - Menus: list, get, create, update, delete
  - Redirects: list, create, delete
  - Blogs: list, get, create, delete
  - BlogPosts: list, get, create, update, delete
- **Имена магазинов/ключей** — обязательные поля для AI контекста
- **Check-commands** — проверка доступных команд для магазина
- **Server Settings UI** — домен, HTTPS, Let's Encrypt из панели управления
- **Rate limiting** — 10 req/min на login/register/forgot-password
- **Адаптивный дизайн** — mobile (<640px), tablet (640-1024px), desktop
- **CORS middleware** — кросс-доменные запросы
- **Документация**: Tutorial, Architecture, FAQ, Troubleshooting, Changelog

### Изменено
- Миграция с кастомной реализации MCP на mcp-go SDK
- Обновление MCP-протокола с 2024-11-05 на 2025-11-25
- Замена ручного SSE на Streamable HTTP
- Автор лицензии: Vladislav Chubuk <chubuk@mail.ru>

### Исправлено
- Test connection endpoint (shops.json → orders.json)
- Healthcheck для app контейнера

## [0.1.0] — 2026-06-29

### Добавлено
- Начальный релиз
- 49 MCP-инструментов для InSales API
- Web UI с админ-панелью (vanilla JS SPA)
- JWT аутентификация
- API-ключи для MCP-клиентов
- Docker развёртывание (app, db, nginx)
- .deb пакет для установки на VPS
- Read-only режим (глобальный + per-shop)
- PostgreSQL 15 для хранения данных
- SMTP для восстановления пароля
- Pагинация и поиск
