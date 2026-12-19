# MCP IS — API Reference

## REST API

### Аутентификация

#### POST /api/register

Регистрация нового пользователя.

Доступна только если `REGISTRATION_ENABLED=true` в `.env` **или** в базе нет ни одного пользователя (bootstrap: первый пользователь становится `super_admin`). Иначе — `403`.

**Тело запроса:**
```json
{
  "nickname": "myuser",
  "email": "user@example.com",
  "phone": "+79991234567",
  "first_name": "Иван",
  "last_name": "Петров",
  "password": "securepassword"
}
```

**Обязательные поля:** `nickname`, `password` (минимум 8 символов, заглавная буква и цифра)

**Ответ (201):**
```json
{
  "user_id": "uuid",
  "nickname": "myuser"
}
```

#### POST /api/login

Вход по email, phone или nickname.

**Тело запроса:**
```json
{
  "login": "myuser",
  "password": "securepassword"
}
```

**Ответ (200):**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "user_id": "uuid",
  "nickname": "myuser",
  "role": "super_admin"
}
```

> **Примечание:** Первый зарегистрированный пользователь автоматически получает роль `super_admin`.

#### POST /api/change-password

Смена пароля (требуется JWT).

**Тело запроса:**
```json
{
  "old_password": "старый_пароль",
  "new_password": "новый_пароль"
}
```

**Ответ (200):**
```json
{ "token": "свежий_JWT", "user_id": "..." }
```

> Смена пароля инкрементирует `token_version`: все прежние JWT пользователя
> (включая другие сессии) отзываются, в ответе выдаётся новый токен.

#### POST /api/forgot-password

Запрос на восстановление пароля.

**Тело запроса:**
```json
{
  "email": "user@example.com"
}
```

**Ответ (200):**
```json
{
  "message": "Письмо отправлено"
}
```

#### POST /api/reset-password

Сброс пароля по токену. Токен хранится на сервере только как SHA-256 хеш,
одноразовый, срок жизни — 1 час. Сброс инкрементирует `token_version`
пользователя: все выданные ранее JWT становятся недействительными.

**Тело запроса:**
```json
{
  "token": "токен_из_письма",
  "new_password": "новый_пароль"
}
```

**Ответ (200):** `{}`

#### POST /api/verify-email

Подтверждение e-mail одноразовым кодом и установка пароля (verify-before-use:
пароль ставит только подтвердивший почту; до подтверждения вход закрыт).
Публичный.

**Тело запроса:**
```json
{ "user_id": "…", "code": "123456", "password": "…" }
```

**Ответ (200):** `{"message": "e-mail подтверждён. Теперь можно войти."}`

#### POST /api/verify-email/resend

Повторная отправка кода подтверждения (cooldown 90 сек, лимит 5/час на IP).

**Тело запроса:** `{ "user_id": "…" }`

#### POST /api/link-code/send

Одноразовый код привязки магазина InSales на e-mail существующего аккаунта
(экран `pending_install` — anti-takeover вместо пароля). Публичный, cooldown 90 сек.

**Тело запроса:** `{ "insales_id": "…" }`

**Ответ (200):** `{"message": "…", "email": "vi***@test.com"}`

#### POST /api/link-code/verify

Проверка кода привязки. Верифицированный аккаунт линкуется **без смены пароля**
(инвариант: пароль ставит владелец ящика). «Мёртвый» аккаунт (неподтверждённая
регистрация) — прежний пароль отзывается, обязательна установка пароля.

**Тело запроса:** `{ "insales_id": "…", "code": "123456" }`

**Ответ (200):** `{"code": "…", "require_password_change": true|false}`

> Смена e-mail пользователем удалена (см. README) — e-mail меняет только
> администратор вручную.

### Приложение InSales (публичные callback-и)

Работают, если заданы `INSALES_APP_KEY` и `INSALES_SECRET_KEY`. Подробности: `docs/setup/INSALES-APP.md`.

#### GET /install

Установка приложения. Query: `shop`, `token`, `insales_id`.  
Пароль магазина: `password = MD5(token + secret_key)`. Ответ `200 OK` = установлено.

#### GET /uninstall

Удаление. Query: `shop`, `token` (пароль приложения), `insales_id`. Ответ `200 OK`.

#### GET /app → GET /autologin

Страница входа и автологин. `token3 = MD5(nonce + user_email + user_name + user_id + email_сonfirmed + password)`.
Query `/app`: `shop`, `insales_id` — сверяются с записью установки в БД:
`shop != inst.ShopHost` (или install не найден) → 400, редирект идёт только на
`inst.ShopHost` (анти open-redirect). Успешный `/autologin` редиректит на
`/onboarding?shop=…&insales_id=…` (SPA запоминает их для авто-восстановления
сессии после протухания JWT).

#### POST /api/exchange-code

Обмен one-time code (после autologin) на JWT и MCP-ключ. Код приходит в
HttpOnly-cookie `mcp_onboarding` (основной путь) или в теле запроса (fallback);
в URL код не передаётся. Одноразовый: невалидный/сгоревший код → 400
(не 401 — чтобы SPA не сбрасывал живую сессию при reload страницы).

**Тело:** `{ "code": "..." }` (опционально при cookie) → `{ "token", "user_id", "nickname", "role", "api_key" }`

#### POST /api/shops/link-pending

Привязка магазина из InSales к существующему аккаунту (требуется JWT).

**Тело:** `{ "insales_id": "..." }` → `{ "status": "linked", "api_key": "..." }`

#### GET /api/me

Данные текущего пользователя для SPA (требуется JWT). Возвращает
`{ "insales_shop_host": "myshop.myinsales.ru" | "" }` — хост магазина InSales,
привязанного к пользователю через `app_installs` (`""` — пользователь не из
InSales или app-mode выключен). SPA использует его для ссылки «Магазин InSales»
в подвале и для возврата в БО магазина при выходе. При имперсонации возвращается
последний связанный магазин, при обычном входе — магазин последнего autologin
(`app_installs.last_autologin_at`).

### Настройки SMTP и шаблоны писем (admin / super_admin)

#### GET/PUT `/api/admin/smtp/settings`

Настройки SMTP-сервера: `host`, `port`, `user`, `pass` (пустое = не менять), `from`, `tls_mode` (`ssl|starttls|none`), `enabled`.  
Пароль в GET не возвращается (флаг `has_password`). Изменения применяются без рестарта.

#### GET/PUT `/api/admin/email/templates/{key}`

Шаблоны: `reset_password`, `verify_email`, `welcome`, `login_code`, `shop_linked`, `shop_unlinked`, `test`.  
Поля: `subject`, `html_body`, `text_body`, `required_vars`. PUT валидирует шаблон (400 при ошибке парсинга).

#### POST `/api/admin/email/templates/{key}/reset` — сброс к умолчанию  
#### POST `/api/admin/email/templates/{key}/preview` — HTML для sandboxed-iframe  
#### POST `/api/admin/email/templates/{key}/test` — тест-письмо `{ "email": "..." }`

### Управление магазинами (требуется JWT)

#### POST /api/shops/test-connection

Проверить валидность ключа InSales.

**Тело запроса:**
```json
{
  "shop_url": "myshop.myinsales.ru",
  "api_key_id": "идентификатор_ключа",
  "api_password": "пароль_ключа"
}
```

**Ответ (200) — успех:**
```json
{
  "ok": true,
  "message": "Соединение успешно установлено",
  "shop": {
    "name": "Мой магазин",
    "domain": "myshop.myinsales.ru",
    "email": "admin@myshop.ru",
    "currency": "RUB"
  },
  "settings": {
    "product_fields": {"title": "Дополнительные поля: Товары", "items": [{"id": "1", "title": "Состав", "handle": "sostav"}]},
    "properties": {"title": "Параметры товаров", "items": [{"id": "2", "title": "Бренд", "handle": "brand"}]}
  }
}
```

`settings` — текущий снимок «Настройки товаров» (8 групп: доп. поля товаров/вариантов/категорий, параметры, свойства вариантов, группы категорий, типы цен, опции).

**Ответ (200) — ошибка:**
```json
{
  "ok": false,
  "error": "API error 401: Unauthorized"
}
```

#### POST /api/shops

Добавить магазин InSales.

**Тело запроса:**
```json
{
  "name": "Моя Аптека",
  "shop_url": "myshop.myinsales.ru",
  "api_key_id": "идентификатор_ключа",
  "api_password": "пароль_ключа",
  "is_default": true,
  "is_read_only": false,
  "is_delete_denied": false,
  "pdn_enabled": false
}
```

**Обязательные поля:** `name`, `shop_url`, `api_key_id`, `api_password`

**Флаги доступа:** `is_read_only` — только чтение (запись и удаление заблокированы); `is_delete_denied` — запрет удаления (`delete_*`/`remove_*`/`decline_*` скрыты, создание и правка работают); при `is_read_only` удаление блокируется и без него. `pdn_enabled` — принудительная защита ПДн для магазина.

`shop_url` — только хост вида `myshop.myinsales.ru` (допускается порт `:NNNN`; схема `https://` и завершающий `/` отбрасываются). Путь, query, `@` и пробелы — **400**. Такой же формат требуется при `PUT /api/shops/:id`.

#### POST /api/shops/:id/check-access

Живая проверка прав ключа магазина (probe 25 доменов InSales, GET `?per_page=1`), снимок сохраняется в `shops.capabilities`.

**Ответ (200):**
```json
{
  "credentials_ok": true,
  "checked_at": "2026-11-06T20:37:17Z",
  "domains": [
    {"domain": "products", "status": "allowed"},
    {"domain": "orders", "status": "denied", "http_status": 403}
  ],
  "allowed_tools": ["list_products", "get_product", "..."],
  "count": 282,
  "settings": [
    {"title": "Дополнительные поля: Товары", "total": 2, "added": [{"id": "1", "title": "Противопоказания"}], "removed": []},
    {"title": "Параметры товаров", "total": 33}
  ]
}
```

**Логика:**
- 25 доменов InSales пробируются параллельно (4 процесса); `allowed`/`denied`/`unknown`
- denied-домены скрывают свои инструменты из `tools/list` (toolFilter)
- снимок TTL 24ч, авто-re-probe не чаще раза в час; смена кредов сбрасывает снимок
- `settings` — дифф «Настройки товаров» с прошлой проверки (`added`/`removed` по каждой группе); после ответа новый снимок сохраняется в `shops.settings_snapshot` (первый прогон — всё в `added`)

#### GET /api/shops

Список магазинов пользователя с пагинацией.

**Параметры запроса:**
| Параметр | Тип | По умолчанию | Описание |
|----------|-----|--------------|----------|
| page | integer | 1 | Номер страницы |
| per_page | integer | 20 | Записей на странице (макс. 100) |

**Ответ (200):**
```json
{
  "items": [
    {
      "id": "uuid",
      "shop_url": "myshop.myinsales.ru",
      "api_key_id": "key123",
      "is_default": true,
      "is_read_only": false,
      "is_delete_denied": false,
      "capabilities": "{\"credentials_ok\":true,\"domains\":{\"orders\":{\"status\":\"denied\",\"since\":\"2026-11-01T10:00:00Z\",\"source\":\"probe\"}}}",
      "created_at": "2026-01-01T00:00:00Z"
    }
  ],
  "total": 3,
  "page": 1,
  "per_page": 20
}
```

`capabilities` — JSON-снимок прав магазина (probe 25 доменов InSales): `{credentials_ok, domains:{<домен>:{status: allowed|denied|unknown, since, source: probe|runtime_403}}}`. UI использует denied-домены для серых позиций в редакторе политики.

#### PUT /api/shops/:id

Обновить магазин.

#### DELETE /api/shops/:id

Удалить магазин.

### Тарифы и оплата (InSales billing)

#### GET /api/plans (публичный)

Прайс-лист тарифов. Ответ (200):
```json
[
  { "id": "uuid", "name": "Старт", "price": 990, "monthly_limit": 3000,
    "max_ai_keys": 3, "pdn_lock": true,
    "allowed_tools": "class:read,group:catalog:write", "is_default": true, "sort_order": 1 }
]
```
`price=0` — биллинг отключён; `monthly_limit=0` — безлимит; `max_ai_keys=0` —
безлимит ИИ-ключей на магазин (проверяется при создании ключа, превышение → 403);
`pdn_lock` — защита ПДн включена принудительно (тумблер магазина заблокирован,
действует и на триале); `allowed_tools` — CSV токенов (пусто = все):

- точное имя тула (`update_product`) или префикс со `*` (`list_product*`);
- `class:read` / `class:write` / `class:delete` — весь класс операций;
- `group:<имя>` — вся группа (`group:catalog`), `group:<имя>:<класс>` — группа+класс (`group:catalog:write`).

Группа `service` (`search_insales_tools`, `call_insales_tool`, `store_info`)
доступна на любом тарифе. Активный триал обходит лимит вызовов и
`allowed_tools` (полный функционал), но не обходит `pdn_lock`.
Применение — мгновенное: тариф перечитывается на каждый вызов.

#### GET /api/shops/:id/plan (JWT, владелец)

Состояние тарифа магазина: `plan`, `next_plan` (отложенный переход),
`used`/`month` (счётчик вызовов), `overage_used`/`clean_months` (переполоса),
`trial_used`/`trial_until`, `billing: {status, until, pay_url}`.

#### POST /api/shops/:id/plan (JWT, владелец)

Сменить тариф: `{"plan_id": "uuid"}`. Переход доступен в любой день; полная
смена (цена+лимит+инструменты) — с даты следующего платежа (`paid_till`),
применяет reconcile-процесс. Ответ: `{status: "immediate"|"deferred", plan,
note, confirmation_url?, applies_at?}`. `confirmation_url` — когда создан
новый счёт и нужно подтверждение в личном кабинете InSales. Переход на тариф с
`price=0` запрещён (400).

### Админ: тарифы (JWT + admin/super_admin)

- `GET /api/admin/plans` — список (аналог публичного).
- `POST /api/admin/plans` — создать `{name, price, monthly_limit, max_ai_keys, pdn_lock, allowed_tools, is_default, sort_order}` (токены `allowed_tools` валидируются: неизвестная группа/класс → 400).
- `PUT /api/admin/plans/:id` — изменить (не перепевыставляет активные charge: новая цена попадает в счёт при следующем создании/смене тарифа; изменения лимитов/наборов действуют мгновенно).
- `DELETE /api/admin/plans/:id` — удалить (409, если тариф назначен магазинам; дефолтный не удаляется).
- `POST /api/admin/trials/reset` — сброс триала `{"insales_id": "..."}` (только для неоплаченных; один триал на insales_id).
- `GET /api/admin/billing/stale` — магазины с расхождением суммы действующего charge и цены тарифа.

Редактор тарифа в панели управления: матрица «группы × классы» — **галка = разрешение**
(белый список: отмечено — инструменты группы доступны, не отмечено — скрыты;
выключенный лимитер «Ограничить список инструментов» = все инструменты).
Пресеты: «Только чтение» (`class:read`), «Классика» (чтение + запись
товаров/заказов/клиентов), «Всё» (`class:read,write,delete`). CSV собирается
с пробелами после запятых — сервер отбрасывает их, обе формы эквивалентны.

### Освобождённые от проверки оплаты пользователи (JWT + admin/super_admin)

`PUT /api/admin/users/:id/billing-exempt` — включить/выключить пользователю
проверку оплаты: `{"enabled": true|false}`. Эффект включённого флага
(`users.billing_exempt`): магазины пользователя освобождены от проверки
оплаты, счёт в InSales **не создаётся** (EnsureTrial/SwitchPlan пропускают
charge, reconcile-процесс их не проверяет); **тариф и лимиты остаются** —
monthly_limit/переполоса, `allowed_tools`, ПДн-замок и лимит ИИ-ключей
действуют как у назначенного тарифа; смена тарифа владельцем применяется
сразу. Включение сбрасывает статусы магазинов (active, без `paid_till` и
зависших `next_plan_id`) и пишется в audit-лог. Снятие флага возвращает
обычную механику — при следующем входе владельца будет создан счёт (триал,
если не использован). Флаг виден в списке пользователей (`billing_exempt`) и
фильтруется `GET /api/admin/users?exempt=1`.

### Управление AI-ключами (требуется JWT)

> Политика ИИ-ключа (`command_policy`) не может расширить функционал тарифа:
> наборы инструментов (`plans.allowed_tools`), лимит ключей (`max_ai_keys`) и
> ПДн-замок enforced на сервере независимо от политики. В редакторе политики
> команды/группы, недоступные на тарифе магазина, показываются серыми с
> подсказкой «недоступно на тарифе …» (UI-индикация).

#### POST /api/ai-keys

Сгенерировать API-ключ для AI-агента. **Ключ отображается ОДИН раз при создании!**

**Тело запроса:**
```json
{
  "name": "Cursor MCP"
}
```

**Ответ (201):**
```json
{
  "id": "uuid",
  "name": "Cursor MCP",
  "key": "a1b2c3d4e5f6... (64 символа)",
  "key_hash": "sha256_hash"
}
```

#### GET /api/ai-keys

Список ключей с пагинацией (без самих ключей).

**Параметры запроса:**
| Параметр | Тип | По умолчанию | Описание |
|----------|-----|--------------|----------|
| page | integer | 1 | Номер страницы |
| per_page | integer | 20 | Записей на странице (макс. 100) |

**Ответ (200):**
```json
{
  "items": [
    {
      "id": "uuid",
      "name": "Cursor MCP",
      "key_hash": "sha256_hash",
      "pdn_enabled": false,
      "command_policy": "{\"default\":\"deny\",\"groups\":{\"catalog\":{\"read\":true,\"write\":false,\"delete\":false}}}",
      "created_at": "2026-01-01T00:00:00Z",
      "last_used_at": "2026-07-17T10:00:00Z"
    }
  ],
  "total": 5,
  "page": 1,
  "per_page": 20
}
```

`command_policy` — JSON политики ИИ-ключа: `{"default":"allow|deny","groups":{<группа>:{read,write,delete}},"commands":{<имя>:true|false}}`. Пустая строка = всё разрешено. Приоритет: override команды > класс в группе > default; deny побеждает.

#### GET /api/tool-meta

Метаданные инструментов для UI-редактора политики: имя, функциональная группа (`catalog`, `orders`, …), класс операции (`read`/`write`/`delete`) и probe-домен InSales (для серых позиций «нет прав магазина»). Источник — единый маппинг `tool_domains.go`.

#### DELETE /api/ai-keys/:id

Отозвать ключ.

---

### Конфигурация MCP-клиентов

#### GET /api/mcp-client-types

Список поддерживаемых MCP-систем для генерации конфигурации.

**Доступ:** публичный (без JWT)

**Ответ (200):**
```json
[
  {
    "id": "uuid",
    "name": "Claude Desktop",
    "config_key": "mcpServers",
    "config_format": "json",
    "config_template": "{...}",
    "file_name": "claude_desktop_config.json",
    "file_description": "~/Library/Application Support/Claude/",
    "sort_order": 1,
    "is_active": true
  }
]
```

**Поля:**
- `config_template` — шаблон с плейсхолдерами `{{URL}}` и `{{API_KEY}}`
- `file_name` — имя файла для скачивания (пусто если файл не нужен, например Open WebUI)
- `file_description` — путь куда положить файл

---

### Админ-панель (требуется JWT + роль admin/super_admin)

#### POST /api/admin/users

Создание пользователя админом (роль `user`). Пароль задаётся временный — при первом входе пользователь обязан сменить его.

**Тело запроса:**
```json
{
  "nickname": "newuser",
  "email": "user@example.com",
  "phone": "+79991234567",
  "first_name": "Иван",
  "last_name": "Петров",
  "password": "TempPass1"
}
```

**Обязательные поля:** `nickname`, `password` (минимум 8 символов, заглавная буква и цифра)

**Ответ (201):** объект пользователя (см. ниже).

Роль назначается отдельно через `PUT /api/admin/users/:id/role` (только super_admin).

#### GET /api/admin/users

Список пользователей с пагинацией и поиском.

**Параметры запроса:**
| Параметр | Тип | По умолчанию | Описание |
|----------|-----|--------------|----------|
| page | integer | 1 | Номер страницы |
| per_page | integer | 20 | Записей на странице (макс. 100) |
| q | string | — | Поиск по никнейму, email, телефону, ФИО |

**Ответ (200):**
```json
{
  "items": [
    {
      "id": "uuid",
      "nickname": "admin",
      "email": "admin@test.com",
      "phone": "+79991234567",
      "first_name": "Иван",
      "last_name": "Петров",
      "role": "super_admin",
      "is_active": true,
      "created_at": "2026-01-01T00:00:00Z"
    }
  ],
  "total": 42,
  "page": 1,
  "per_page": 20
}
```

#### GET /api/admin/users/:id

Получить пользователя по ID.

**Ответ (200):** объект пользователя (см. выше).

#### PUT /api/admin/users/:id/role

Изменить роль пользователя (требуется `super_admin`).

**Тело запроса:**
```json
{
  "role": "admin"
}
```

**Допустимые роли:** `user`, `admin`, `super_admin`

**Ограничения:**
- Нельзя изменить роль `super_admin` (если вы не он сам)
- Только `super_admin` может менять роли

**Ответ (200):**
```json
{
  "id": "uuid",
  "role": "admin"
}
```

#### PUT /api/admin/users/:id/status

Заблокировать/разблокировать пользователя.

**Тело запроса:**
```json
{
  "is_active": false
}
```

**Ограничения:**
- Нельзя заблокировать `super_admin`
- Нельзя заблокировать себя

**Ответ (200):**
```json
{
  "id": "uuid",
  "is_active": false
}
```

#### DELETE /api/admin/users/:id

Удалить пользователя.

**Ограничения:**
- Нельзя удалить `super_admin`
- Нельзя удалить себя

**Ответ (200):**
```json
{
  "id": "uuid"
}
```

#### GET /api/admin/stats

Статистика системы.

**Ответ (200):**
```json
{
  "total_users": 5,
  "total_shops": 3,
  "total_ai_keys": 8
}
```

#### POST /api/admin/users/:id/impersonate

Войти в аккаунт пользователя ( impersonation ).

**Доступ:** admin, super_admin

**Ограничения:**
- super_admin может impersonate: user, admin
- admin может impersonate: только user
- Нельзя impersonate super_admin
- Нельзя impersonate самого себя
- Нельзя impersonate другого admin (если вы admin)

**Ответ (200):**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "user_id": "uuid",
  "nickname": "username",
  "role": "user"
}
```

> Токен содержит поле `impersonator_id` с ID админа, вошедшего в аккаунт.

**Ответ (403):**
```json
{
  "error": "cannot impersonate super_admin"
}
```

#### POST /api/admin/stop-impersonate

Вернуться в аккаунт админа (выход из impersonation).

**Доступ:** JWT (impersonated user)

**Ответ (200):**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "user_id": "uuid",
  "nickname": "admin",
  "role": "super_admin"
}
```

**Ответ (400):**
```json
{
  "error": "not impersonating"
}
```

---

### Персональные данные / 152-ФЗ (требуется JWT + admin/super_admin)

#### GET /api/admin/pdn

Получить настройки контроля персональных данных.

**Доступ:** admin, super_admin

**Ответ (200):**
```json
{
  "enabled": true,
  "log": true,
  "mask_pii": false
}
```

#### PUT /api/admin/pdn

Обновить настройки контроля ПДн.

**Доступ:** super_admin only

**Тело запроса:**
```json
{
  "enabled": true,
  "log": true,
  "mask_pii": true
}
```

#### GET /api/admin/pdn/log

Журнал доступа к персональным данным.

**Доступ:** admin, super_admin

**Параметры:** `limit` (по умолчанию 20, макс. 100)

**Ответ (200):**
```json
{
  "entries": [
    {
      "id": "uuid",
      "timestamp": "2026-07-17T10:00:00Z",
      "tool": "list_clients",
      "data_types": ["email", "phone"],
      "jurisdiction": "RU",
      "llm_provider": "US",
      "masked": true
    }
  ],
  "total": 1
}
```

#### GET /api/admin/pdn/stats

Статистика доступа к ПДн за сегодня.

**Доступ:** admin, super_admin

**Ответ (200):**
```json
{
  "total_today": 45,
  "masked_today": 12,
  "unmasked_today": 33
}
```

---

### Настройки сервера (требуется JWT + admin/super_admin)

#### GET /api/admin/server

Получить текущие настройки сервера и статус сертификата.

**Доступ:** admin, super_admin

**Ответ (200):**
```json
{
  "domain": "example.com",
  "https_enabled": true,
  "auto_renew": true,
  "renew_days_before": 30,
  "cert_expires_at": "2026-12-01T00:00:00Z",
  "cert_issuer": "Let's Encrypt",
  "cert_needs_attention": false,
  "last_renew_error": "",
  "retry_count": 0,
  "last_retry_at": "",
  "letsencrypt_email": "admin@example.com"
}
```

#### PUT /api/admin/server

Обновить настройки сервера.

**Доступ:** super_admin only

**Тело запроса:**
```json
{
  "domain": "example.com",
  "https_enabled": true,
  "auto_renew": true,
  "renew_days_before": 30,
  "letsencrypt_email": "admin@example.com"
}
```

**Ограничения:**
- `renew_days_before`: минимум 14, максимум 60

#### POST /api/admin/server/cert-issue

Запросить выпуск сертификата Let's Encrypt.

**Доступ:** admin, super_admin

**Требования:**
- Домен не должен быть `localhost`
- Email для Let's Encrypt должен быть установлен

**Ответ (200):**
```json
{
  "message": "certificate issuance started",
  "domain": "example.com"
}
```

#### POST /api/admin/server/cert-renew

Продлить сертификат Let's Encrypt.

**Доступ:** admin, super_admin

**Ответ (200):**
```json
{
  "message": "certificate renewal started",
  "domain": "example.com"
}
```

---

#### GET /api/admin/smtp/status

Получить статус SMTP-конфигурации.

**Доступ:** admin, super_admin

**Ответ (200):**
```json
{
  "disabled": false,
  "host": "smtp.mail.ru",
  "port": "587",
  "from": "MCP IS <noreply@mcp-is.ru>"
}
```

---

#### POST /api/admin/smtp/test

Отправить тестовое письмо для проверки SMTP.

**Доступ:** super_admin

**Запрос:**
```json
{
  "email": "test@example.com"
}
```

**Ответ (200):**
```json
{}
```

**Ошибки:**
- `400` — SMTP не настроен или email не указан
- `500` — ошибка отправки

---

## Контент-движок PageTree (Admin/Agent API и MCP)

Встроенный модуль `github.com/chubuk/pagetree v0.5.11` (подробные контракты — в его `docs/api-pagetree.md` и `docs/mcp-pagetree.md`, ссылки на сайте: `/pages/docs/api-pagetree`, `/pages/docs/mcp-pagetree`). Публичные `.md`-адреса страниц/новостей отдают сырой markdown (`text/markdown; charset=utf-8`, draft → 404) — цель `<link rel="alternate" type="text/markdown">`; главная — `/pages/index.md`.

### Admin API (JWT)

| Метод | Путь | Доступ | Описание |
|---|---|---|---|
| GET | `/api/admin/content/list?root=pages\|news` | admin+ | Дерево контента |
| GET | `/api/admin/content/file?path=` | admin+ | Файл `.md`/`.json` |
| PUT | `/api/admin/content/page` | admin+ | Сохранить страницу `{path, md, json}` |
| PUT | `/api/admin/content/section` | admin+ | Сохранить `section.json` `{path, json}` |
| POST | `/api/admin/content/upload` | admin+ | Загрузка медиа (multipart `file`, `dir`, до 20 МБ) |
| POST | `/api/admin/content/rename` | admin+ | Переименовать тройку (только `.md`) |
| DELETE | `/api/admin/content/page?path=` | admin+ | Удалить тройку (только `.md`; честная ошибка, если файл не удалился) |
| GET/DELETE | `/api/admin/content/media?path=` | admin+ | Список/удаление медиа |
| GET/PUT/DELETE | `/api/admin/content/keys/…` | admin+ | Ключи агентов `ptk_*` (scope `pages`/`news`/`media`/`seo`, `paths`; raw один раз) |
| GET/PUT/DELETE | `/api/admin/content/seo/{name}` | **super_admin** | SEO-файлы `robots.txt`/`llms.txt` (allowlist; PUT до 1 МБ → `413`) |
| GET/PUT/POST | `/api/admin/theme/…` | **super_admin** | Файлы темы |

### Agent API (`/api/agent/v1/`, Bearer `ptk_*`)

| Метод | Путь | Scope | Описание |
|---|---|---|---|
| GET | `/pages`, `/pages/{path}` | pages:r | Дерево; файл `.md`/`.json` или unified read без расширения → `{path, url, markdown, meta}` |
| PUT | `/pages/{path}` | pages:w | Сохранить страницу (JSON до 2 МБ → `413`) |
| DELETE | `/pages/{path}` или `/pages?path=` | pages:w | Удалить тройку (только `.md`) |
| GET/PUT/DELETE | `/news…` | news:r / news:w | То же для новостей |
| GET/PUT | `/section/{path}` | pages/news (по префиксу пути) | `section.json` каталога |
| GET/DELETE | `/media?path=` / `/media/{path}` | media:r / media:w | Media parity |
| POST | `/upload` | media:w | Загрузка файла (multipart, до 20 МБ; rate 20/min, burst 20) |
| GET/PUT/DELETE | `/seo`, `/seo/{name}` | seo:r / seo:w | `robots.txt`/`llms.txt`: чтение `{content, source}`, override, сброс |
| GET | `/menu` | pages:r | Меню сайта |

Пустое значение scope ≡ `none`; старые ключи без `seo` валидны и к SEO-файлам не допускаются (fail-closed). Лимиты: 10 req/s на ключ (burst 30), JSON-тело — 2 МБ, переполнение → `413`.

### MCP PageTree (`/api/agent/mcp`, Bearer `ptk_*`)

JSON-RPC 2.0 Streamable HTTP, 18 инструментов: `list_pages`, `get_page`, `save_page`, `delete_page`, `rename_page`, `list_news`, `get_news`, `save_news`, `delete_news`, `list_media`, `upload_media`, `delete_media`, `get_menu`, `get_section`, `save_section`, `get_seo_file`, `save_seo_file`, `reset_seo_file`. Тело до 32 МБ (base64), раскодированный файл до 20 МБ.

---

## MCP (Model Context Protocol)

### Транспорт

- **HTTP**: `POST http://localhost:8080/mcp`
- **SSE**: `GET http://localhost:8080/mcp`

### Протокол

JSON-RPC 2.0

### Авторизация

Все MCP-запросы требуют заголовок:
```
Authorization: Bearer <AI_KEY>
```

### Методы

### initialize

Инициализация MCP-сессии.

```json
{
  "jsonrpc": "2.0",
  "method": "initialize",
  "id": 1
}
```

Ответ (legacy-хендшейк: `initialize` не может вернуть 2026-07-28 — современные клиенты получают ревизию через `server/discover`, см. ниже):
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "protocolVersion": "2025-11-25",
    "capabilities": {"tools": {"listChanged": true}},
    "serverInfo": {
      "name": "mcp-is",
      "version": "1.2.10"
    },
    "instructions": "Discovery: default tools/list is a core surface; use search_insales_tools → call_insales_tool for the full catalog. MCP_TOOLS_MODE=all lists everything."
  }
}
```

### server/discover (MCP 2026-07-28, stateless)

Без `initialize` и без сессии: каждый запрос несёт `MCP-Protocol-Version`, `Mcp-Method` и `_meta` (`io.modelcontextprotocol/protocolVersion`, `clientInfo`, `clientCapabilities`).

```bash
curl -X POST https://mcp-is.ru/mcp \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -H "MCP-Protocol-Version: 2026-07-28" \
  -H "Mcp-Method: server/discover" \
  -d '{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{
        "io.modelcontextprotocol/protocolVersion":"2026-07-28",
        "io.modelcontextprotocol/clientInfo":{"name":"curl","version":"1"},
        "io.modelcontextprotocol/clientCapabilities":{}}}}'
```

Ответ: `{supportedVersions:["2026-07-28","2025-11-25","2025-06-18","2025-03-26","2024-11-05"], capabilities, instructions}`.

### OAuth 2.0 Protected Resource Metadata (RFC 9728)

`GET /.well-known/oauth-protected-resource` и `GET /.well-known/oauth-protected-resource/mcp` возвращают `{resource, scopes_supported, bearer_methods_supported, resource_name, resource_documentation}`. Authorization Server намеренно не публикуется: аутентификация — API-ключ (private hosting). Ответ `401` ссылается на эти метаданные: `WWW-Authenticate: Bearer realm="mcp-is", resource_metadata="https://<domain>/.well-known/oauth-protected-resource/mcp"`.

### tools/list

Получить список доступных инструментов. Ответ пагинируется курсором (`nextCursor`), если инструментов больше 100 — актуально только для `MCP_TOOLS_MODE=all` (282); core surface (49) приходит одним ответом.

По умолчанию возвращается **core surface** (49 tools: products/orders/clients/categories/collections/product fields/pipelines/export + полный цикл блога (`list/get/create/update/delete_blog_posts`, `list/get/create/update_blog`) + `create/update/delete_product`, `add_image`, `update_variant`, `create/update_order`, `add_order_line` + `search_insales_tools`/`call_insales_tool`/`store_info`). Полный каталог (282) — через catalog meta-tools или env `MCP_TOOLS_MODE=all`; в инструкциях подключения видно «показано X из N», а прямой вызов скрытого тула отвечает подсказкой вызвать его через `call_insales_tool`. Инструменты denied-доменов (по capabilities-снимку) и запрещённые политикой ИИ-ключа в список не попадают. Результат каждого tool: **компактный** JSON text + `structuredContent`. Мелкие ответы (объекты, мутации, `get_*`) в text идут полным JSON; крупные списки — коротким превью (`N items (total=…): первые id/title`), полные данные всегда в `structuredContent` — **программно парсить нужно `structuredContent`**, а не text; `structuredContent` всегда JSON-**объект** (MCP-спека), списки — конверт `{items, total[, page, per_page]}`; у мутационных инструментов (`update_*`/`delete_*`/`add_*`/`decline_*`) объявлен `outputSchema` (runtime-валидация включена). Для экономии токенов `list_products`/`list_pages`/`list_blog_posts` по умолчанию возвращают summary (`summary: true`) без тяжёлых полей — полный объект по `include_full`/`include_content`/`include_body` или через `get_*`.

```json
{
  "jsonrpc": "2.0",
  "method": "tools/list",
  "id": 2
}
```

### Discovery meta-tools

- `search_insales_tools` — аргументы `query`, `resource?`, `limit?` (по умолчанию 20, максимум 100). `total` в ответе — число совпадений **до** обрезки, `items` — первые `limit`.
- `call_insales_tool` — аргументы `name`, `args?`. Прокидывает вызов в любой инструмент каталога, включая скрытые текущим `tools/list`.
- `store_info` — аргумент `include_details?` (см. ниже).

### tools/call

Вызов инструмента.

```json
{
  "jsonrpc": "2.0",
  "method": "tools/call",
  "id": 3,
  "params": {
    "name": "имя_инструмента",
    "arguments": {"параметр": "значение"}
  }
}
```

### store_info

Идентификация соединения (без запроса к InSales). По умолчанию (компактный режим) возвращает только `connection_name`, `key_name`, `bound` (ключ привязан к магазину), `store:{id,name,shop_url}`, `read_only`, `tools:{total, visible, mode}` (visible — сколько тулов реально видно этому ключу), `catalog_version`/`catalog_date` (дата схемы каталога — сверяйте с датой настроенных скриптов) и `message` (если ключ не привязан).

Тяжёлые блоки отдаются за `include_details=true`: `capabilities` (при привязке) — `{checked_at, stale, credentials_ok, allowed, denied, unknown, domains:[{domain,status,since,source}], error}`, снимок probe прав ключа (`since`/`source` = `probe`/`runtime_403` объясняют, с какого момента и почему домен недоступен); `domain_index` (домен → число тулов); `catalog_changes` (последние изменения интерфейса); `direct_rest` (всегда «прямой REST недоступен»).

Отказы `call_insales_tool` для LLM:
- политика ключа: `Инструмент "<имя>" отключён политикой ИИ-ключа — измените политику в настройках ключа`
- нет прав магазина: `Нет прав ключа на ресурс "<домен>" — включите доступ в настройках приложения InSales; см. store_info (с <дата>, источник: probe|runtime_403)`

### Результаты мутаций

Create/update/delete-инструменты возвращают подробный конверт (LLM видит, что именно изменено). Поле `action` — одно из `create`/`update`/`delete`.

**update** — `{ok, action:"update", resource, id, title, changed_fields:{<поле>:{old,new}}, ignored_keys, data}`:
- `changed_fields` — diff по присланным аргументам (old из pre-fetch снимка, new — отправленное значение); цена товара берётся из `variants[0].price`
- `image_data` в diff маскируется: `new` = `"<base64, N КБ, sha256:…>"` (размер и хэш содержимого), сырые байты base64 в ответ не попадают (утечка в LLM-контекст/логи закрыта)
- байты `image_data` раскодируются во временный файл (`/tmp/mcp-is-img-*`) и удаляются после завершения вызова; забытые файлы старше часа убирает фоновая очистка
- ограничение: вложенные операции заказа (`update_order_line`, скидки, адрес) шлют обёртки `*_attributes` — их нет в верхнем уровне снимка заказа, поэтому `old` для таких ключей `null`; итоговое состояние видно в `data`
- `ignored_keys` — незнакомые аргументы, не отправленные в InSales
- `data` — полное итоговое состояние объекта; `title` — имя объекта (пусто для объектов без `title`, например заказов)

**delete** — `{ok, action:"delete", resource, id, deleted:<снимок до удаления>, message}`.

**create** — два вида:
- `create_*`-инструменты — полное состояние созданного объекта, плюс `ignored_keys`
- `add_image`, `add_product_to_collection` — конверт `{ok, action:"create", resource, id, data}`

**Best effort (важно).** InSales API нетранзакционен: конверт описывает фактически выполненное, но при частичном сбое (например, заказ создан, а строки — нет) картина может быть неполной. Рекомендуется **verify-after-write**: после create/update выполнить соответствующий `get_*` и сверить состояние. `data` содержит ответ самой мутации, а не повторный GET.

**Idempotency (create).** У всех `create_*`-инструментов есть опциональный аргумент `idempotency_key` (строка до 128 символов). Если MCP-клиент повторяет вызов с тем же ключом и теми же данными (retry после таймаута), вернётся сохранённый ответ первого вызова с флагом `idempotent_replay: true` — дубль не создаётся. Тот же ключ с другими данными — ошибка; параллельный вызов с одним ключом — «запрос уже выполняется». Хранение — 24 часа. Ключ служебный: из аргументов вырезается и в InSales не уходит.

### Доп. поля магазина (field_values)

Параметр `field_values` `{handle: значение}` доступен у `create/update_product`, `update_variant`, `create/update_collection`, `create/update_order`, `create/update_client` (9 тулов). Значения пишутся в пользовательские доп. поля магазина InSales; handle'ы этого магазина перечислены прямо в описании параметра (обновляются при «Проверить соединение/доступы» в кабинете).

Как это работает:
- **неизвестный handle** — явная ошибка со списком доступных (не тихий дроп);
- **товары/варианты** — вложенные ресурсы `product_field_value`/`variant_field_value`; повторная запись обновляет существующее значение (upsert по id значения);
- **заказы/клиенты** — `fields_values_attributes:[{field_id,value}]` (handle резолвится в id поля живым запросом); у `create_order` доп. поля дописываются отдельным PUT после создания — InSales `POST /orders.json` их игнорирует;
- **коллекции** — `field_values_attributes:[{handle,value}]`;
- **категории** — доп. поля **не поддерживаются** (категории InSales — дерево склада, API их не хранит); для полей используйте коллекции. При `field_values` в вызове `create/update_category` аргумент попадает в `ignored_keys` с предупреждением.

## Инструменты

### list_products

Получить список товаров.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы (по умолчанию 1) |
| per_page | integer | Нет | Количество на странице (макс. 250, по умолчанию **10**; для больших выгрузок — `export_products`) |
| category_id | integer | Нет | Фильтр по категории |
| collection_id | integer | Нет | Фильтр по коллекции |
| q | string | Нет | Поиск по названию/артикулу |
| include_full | boolean | Нет | Вернуть полные объекты (description/short_description/images/field_values/properties/characteristics/option_names); по умолчанию — summary без этих полей, в конверте `summary: true` |

### get_product

Получить товар по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |

### create_product

Создать товар.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название |
| price | string | Да | Цена (например "1000.00") |
| description | string | Нет | Описание |
| vendor | string | Нет | Производитель |
| sku | string | Нет | Артикул |
| quantity | integer | Нет | Количество на складе |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### update_product

Обновить товар. Принимает только перечисленные поля; лишние ключи не отправляются в InSales и возвращаются в ответе как `ignored_keys`. Цена и остаток живут в вариантах — обновляются через `update_variant` (здесь `price`/`quantity` не принимаются).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |
| title | string | Нет | Название |
| description | string | Нет | Описание (HTML) |
| short_description | string | Нет | Краткое описание (HTML) |
| vendor | string | Нет | Производитель |
| sku | string | Нет | Артикул |
| html_title | string | Нет | SEO: html title |
| meta_keywords | string | Нет | SEO: meta keywords |
| meta_description | string | Нет | SEO: meta description |
| category_id | number | Нет | ID категории (перемещение товара) |
| clear_fields | array | Нет | Очистить перечисленные поля (записать пустое значение) |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### delete_product

Удалить товар.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |

### list_orders

Получить список заказов.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы |
| per_page | integer | Нет | Количество на странице |
| status | string | Нет | Статус: open, closed, canceled |
| fulfillment_status | string | Нет | Статус выполнения: pending, shipped, delivered, canceled |
| paid | boolean | Нет | Оплачен ли |

### get_order

Получить заказ по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| order_id | string | Да | ID заказа |

### create_order

Создать заказ. Клиент задаётся одним из способов: `client_id` (существующий) **или** `client` (новый).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| client_id | number | Нет | ID существующего клиента |
| client | object | Нет | Новый клиент: `{name?, email?, phone?, consent_to_personal_data?}` |
| comment | string | Нет | Комментарий |
| manager_comment | string | Нет | Комментарий менеджера |
| status | string | Нет | Alias для `financial_status`: `pending`, `paid` |
| financial_status | string | Нет | Финансовый статус: `pending`, `paid` |
| delivery_variant_id | number | Нет | ID способа доставки |
| payment_gateway_id | number | Нет | ID платёжного шлюза |
| coupon | string | Нет | Промокод |
| order_lines_attributes | array | Нет | Строки: `{product_id` ИЛИ `variant_id, quantity, vat?, sale_price?}` |
| shipping_address_attributes | object | Нет | Адрес: `{address?, full_locality_name?}` |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина»); у `create_order` дописываются отдельным PUT после создания |

Живой контракт InSales (422 со списком полей): обязательны `delivery_variant_id`, `payment_gateway_id`, минимум одна позиция в `order_lines_attributes` и `full_locality_name` в адресе. Вложенные записи (`*_attributes`) в `changed_fields` возвращают `old: null` — сверка по верхнему уровню (`data`).

### update_order

Обновить заказ.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| order_id | string | Да | ID заказа |
| status | string | Нет | Alias для `financial_status`: `pending`, `paid` |
| financial_status | string | Нет | Финансовый статус: `pending`, `paid` |
| custom_status_permalink | string | Нет | Permalink кастомного статуса (slug `^[a-z0-9-]+$`) |
| fulfillment_status | string | Нет | Статус выполнения |
| comment | string | Нет | Комментарий клиента |
| manager_comment | string | Нет | Комментарий менеджера |
| delivery_variant_id | number | Нет | ID способа доставки |
| payment_gateway_id | number | Нет | ID платёжного шлюза |
| warehouse_id | number | Нет | ID склада |
| coupon | string | Нет | Промокод |
| order_lines_attributes | array | Нет | Строки: `{id, quantity?, sale_price?, vat?, comment?, _destroy?}` |
| discounts_attributes | array | Нет | Скидки: `{discount, type_id? (1=percent, 2=money), description?, id?, _destroy?, discount_order_lines_ids?}` |
| shipping_address_attributes | object | Нет | Адрес: `{address?, full_locality_name?, …}` |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### list_clients

Получить список клиентов.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы |
| per_page | integer | Нет | Количество на странице |
| q | string | Нет | Поиск по имени/email/телефону |

### get_client

Получить клиента по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| client_id | string | Да | ID клиента |

### create_client

Создать клиента.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| name | string | Да | Имя |
| surname | string | Да | Фамилия |
| middlename | string | Нет | Отчество |
| email | string | Нет | Email |
| phone | string | Нет | Телефон |
| password | string | Нет | Пароль (минимум 6 символов) |
| registered | boolean | Нет | Зарегистрирован (требуется email и пароль) |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

Живой контракт InSales (422): нужен минимум `email` или `phone`.

### update_client

Обновить клиента.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| client_id | string | Да | ID клиента |
| email | string | Нет | Email |
| phone | string | Нет | Телефон |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### delete_client

Удалить клиента.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| client_id | string | Да | ID клиента |

### list_categories

Получить список категорий.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы |
| per_page | integer | Нет | Количество на странице |
| parent_id | integer | Нет | Фильтр по родительской категории |

### get_category

Получить категорию по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| category_id | string | Да | ID категории |

### create_category

Создать категорию.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название |
| parent_id | integer | Нет | ID родительской категории |

Доп. поля не поддерживаются: категории InSales (дерево склада) их не хранят — для `field_values` используйте коллекции.

### update_category

Обновить категорию.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| category_id | string | Да | ID категории |
| title | string | Нет | Название |

Доп. поля не поддерживаются (см. `create_category`).

### delete_category

Удалить категорию.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| category_id | string | Да | ID категории |

### list_collections

Получить список коллекций.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы |
| per_page | integer | Нет | Количество на странице |

### get_collection

Получить коллекцию по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| collection_id | string | Да | ID коллекции |

### create_collection

Создать коллекцию.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название |
| parent_id | integer | Нет | ID родительской коллекции (0 — корень дерева) |
| position | integer | Нет | Позиция в списке |
| sort_type | integer | Нет | Тип сортировки |
| description | string | Нет | Описание (HTML) |
| html_title | string | Нет | SEO: html title |
| meta_keywords | string | Нет | SEO: meta keywords |
| meta_description | string | Нет | SEO: meta description |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### update_collection

Обновить коллекцию.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| collection_id | string | Да | ID коллекции |
| title | string | Нет | Название |
| position | integer | Нет | Позиция в списке |
| sort_type | integer | Нет | Тип сортировки |
| description | string | Нет | Описание (HTML) |
| html_title | string | Нет | SEO: html title |
| seo_description | string | Нет | SEO-описание коллекции |
| meta_keywords | string | Нет | SEO: meta keywords |
| meta_description | string | Нет | SEO: meta description |
| is_hidden | boolean | Нет | Скрыть коллекцию |
| permalink | string | Нет | ЧПУ-адрес |
| recursive | boolean | Нет | Рекурсивная коллекция |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### delete_collection

Удалить коллекцию.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| collection_id | string | Да | ID коллекции |

### list_pages

Получить список страниц магазина (статьи, публикации, информационные страницы). Конверт `{items, total, page, per_page, summary}`; по умолчанию `content` не включается.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы |
| per_page | integer | Нет | Количество на странице |
| include_content | boolean | Нет | Включить полный HTML `content` страниц (по умолчанию — только id/title/handle/даты) |

### get_page

Получить страницу по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page_id | string | Да | ID страницы |

### create_page

Создать новую страницу.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название страницы |
| content | string | Да | HTML-содержимое |
| handle | string | Нет | URL-идентификатор (например 'about') |

### update_page

Обновить данные страницы.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page_id | string | Да | ID страницы |
| title | string | Нет | Название |
| content | string | Нет | Содержимое |
| handle | string | Нет | URL-идентификатор |

### delete_page

Удалить страницу.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page_id | string | Да | ID страницы |

### list_accessories

Получить список аксессуаров (характеристик товаров — цвет, размер и т.д.).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| page | integer | Нет | Номер страницы |
| per_page | integer | Нет | Количество на странице |

### get_accessory

Получить аксессуар по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| accessory_id | string | Да | ID аксессуара |

### create_accessory

Создать новый аксессуар.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название (например 'Цвет', 'Размер') |

### update_accessory

Обновить аксессуар.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| accessory_id | string | Да | ID аксессуара |
| title | string | Нет | Название |
| position | integer | Нет | Позиция в списке |

### delete_accessory

Удалить аксессуар.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| accessory_id | string | Да | ID аксессуара |

### list_variants

Получить список вариантов товара (размеры, цвета и т.д.).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |

### get_variant

Получить вариант товара по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |
| variant_id | string | Да | ID варианта |

### update_variant

Обновить данные варианта товара.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |
| variant_id | string | Да | ID варианта |
| price | string | Нет | Цена |
| sku | string | Нет | Артикул |
| quantity | integer | Нет | Количество (алиас `quantity_at_warehouse0`) |
| quantity_at_warehouse0 | integer | Нет | Количество на основном складе (API-имя) |
| dimensions | string | Нет | Габариты |
| field_values | object | Нет | Доп. поля магазина `{handle: значение}` (см. «Доп. поля магазина») |

### delete_variant

Удалить вариант товара.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |
| variant_id | string | Да | ID варианта |

### list_property_values

Получить список значений аксессуара (например "Красный", "Синий" для аксессуара "Цвет").

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| accessory_id | string | Да | ID аксессуара |

### create_property_value

Создать новое значение для аксессуара.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| accessory_id | string | Да | ID аксессуара |
| title | string | Да | Название значения |

### update_property_value

Обновить значение аксессуара.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| property_value_id | string | Да | ID значения |
| title | string | Нет | Название |

### delete_property_value

Удалить значение аксессуара.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| property_value_id | string | Да | ID значения |

### list_menus

Получить список навигационных меню магазина. Параметры не требуются.

### get_menu

Получить меню по ID со списком пунктов.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| menu_id | string | Да | ID меню |

### create_menu

Создать новое навигационное меню.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название меню |
| handle | string | Нет | URL-идентификатор |

### update_menu

Обновить данные меню.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| menu_id | string | Да | ID меню |
| title | string | Нет | Название |
| handle | string | Нет | URL-идентификатор |

### delete_menu

Удалить меню.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| menu_id | string | Да | ID меню |

### list_redirects

Получить список URL-редиректов магазина. Параметры не требуются.

### create_redirect

Создать URL-редирект (старый URL → новый URL).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| url | string | Да | Старый URL |
| target | string | Да | Новый URL (куда перенаправлять) |

### delete_redirect

Удалить URL-редирект.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| redirect_id | string | Да | ID редиректа |

### list_blogs

Получить список блогов магазина. Параметры не требуются.

### get_blog

Получить информацию о блоге по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |

### create_blog

Создать новый блог в магазине.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название блога |
| handle | string | Нет | URL-идентификатор |

### delete_blog

Удалить блог.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |

### list_blog_posts

Получить список записей в блоге. Конверт `{items, total, page, per_page, summary}`; по умолчанию `body_html` не включается (полный текст — `get_blog_post`). Пагинация режется локально (InSales не документирует `page`/`per_page` у `articles.json`), `total` — все записи блога, не размер страницы.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |
| page | integer | Нет | Номер страницы (по умолчанию 1) |
| per_page | integer | Нет | Записей на странице (макс. 250, по умолчанию 25) |
| include_body | boolean | Нет | Включить полный `body_html` статей (по умолчанию — только id/title/handle/author/published_at) |

### get_blog_post

Получить запись блога по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |
| post_id | string | Да | ID записи |

### create_blog_post

Создать новую запись в блоге.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |
| title | string | Да | Заголовок записи |
| body_html | string | Да | HTML-содержимое записи (API: `article[content]`) |
| published_at | string | Да | Дата публикации (ISO); **дефолтов нет** — InSales требует поле (422 без него) |
| author | string | Да | Автор; **дефолтов нет** — InSales требует поле (422 без него) |
| image_url | string | Нет | URL картинки записи: добавляет **или заменяет** единственную картинку (удаление API не поддерживает); взаимоисключим с `image_data` |
| image_data | string | Нет | Картинка как base64 (или `data:<mime>;base64,...`) + `image_filename`: добавляет **или заменяет** единственную картинку; передавать программно (curl/код), не текстом LLM; ≤20 МБ раскодированных |
| image_filename | string | Нет | Имя файла картинки; **обязательно при `image_data`** (без имени InSales молча затирает картинку заглушкой) |
| notice | string | Нет | Анонс записи |
| permalink | string | Нет | ЧПУ-адрес записи |
| html_title | string | Нет | SEO: html title |
| meta_keywords | string | Нет | SEO: meta keywords |
| meta_description | string | Нет | SEO: meta description |
| all_tags | string[] | Нет | Теги записи (макс 10) |
| pinned | boolean | Нет | Закрепить запись (закреплённая всегда одна) |

### update_blog_post

Обновить запись блога. Поля — как у `create_blog_post`, кроме обязательных;
пустые значения не присылайте (не меняются).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |
| post_id | string | Да | ID записи |
| title | string | Нет | Заголовок |
| body_html | string | Нет | Содержимое (API: `article[content]`) |
| published_at | string | Нет | Дата публикации (ISO) |
| author | string | Нет | Автор |
| image_url | string | Нет | Картинка: добавляет ИЛИ заменяет единственную (удаление API не поддерживает); взаимоисключим с `image_data` |
| image_data | string | Нет | Картинка как base64 (или `data:`-URI) + `image_filename`: добавляет ИЛИ заменяет единственную; программно (curl/код), не текстом LLM; ≤20 МБ |
| image_filename | string | Нет | Имя файла картинки; обязательно при `image_data` |
| notice / permalink / html_title / meta_keywords / meta_description | string | Нет | Анонс, ЧПУ, SEO-поля |
| all_tags | string[] | Нет | Теги записи |
| pinned | boolean | Нет | Закрепить запись |

### delete_blog_post

Удалить запись блога.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| blog_id | string | Да | ID блога |
| post_id | string | Да | ID записи |

### list_images

Получить изображения товара.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |

### add_image

Добавить изображение товару (создание — можно и несколько).

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |
| url | string | Нет* | URL изображения; *ровно одно из `url`\|`image_data` обязательно |
| image_data | string | Нет* | Картинка как base64 (или `data:`-URI); программно (curl/код), не текстом LLM; ≤20 МБ; требуется `filename` |
| filename | string | Нет | Имя файла; обязательно при `image_data` (без имени InSales молча затирает картинку заглушкой) |
| position | integer | Нет | Позиция |

### delete_image

Удалить изображение.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| product_id | string | Да | ID товара |
| image_id | string | Да | ID изображения |

### list_meta_fields / create_meta_field / update_meta_field / delete_meta_field (удалены)

Тулы удалены из тулсета: эндпоинт `/admin/meta_fields.json` в API InSales не существует (возвращает HTML). Метаполя в пайплайнах читаются best-effort и при недоступности пропускаются. Пользовательские поля — `list_product_fields`, `list_fields`.

### list_webhooks

Получить список вебхуков. Параметры не требуются.

### create_webhook

Подписаться на событие InSales.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| event | string | Да | Событие: order_create, order_update, order_delete, product_create, product_update, product_delete, client_create, client_update, client_delete |
| url | string | Да | URL для получения событий |
| format | string | Нет | Формат: json (по умолчанию), xml |

### update_webhook

Обновить URL вебхука.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| webhook_id | string | Да | ID вебхука |
| url | string | Нет | Новый URL |

### delete_webhook

Удалить вебхук.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| webhook_id | string | Да | ID вебхука |

### list_currencies (удалён)

Инструмент удалён: эндпоинт `/admin/currencies.json` в API InSales не существует (возвращает HTML). Живые валюты склада — `list_stock_currencies`.

### list_delivery_variants

Получить способы доставки. Параметры не требуются.

### list_payment_gateways

Получить способы оплаты. Параметры не требуются.

### get_shop_info

Получить информацию о магазине (название, домен, валюта). Название берётся из storefront HTML (`<title>`). Параметры не требуются.

**Ответ (text):**
```json
{
  "title": "Парафарм Шоп",
  "domain": "myshop.myinsales.ru",
  "email": "",
  "currency": "RUB"
}
```

### list_outlets

Получить список точек выдачи. Параметры не требуются.

### get_outlet

Получить точку выдачи по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| outlet_id | string | Да | ID точки выдачи |

### create_outlet

Создать точку выдачи.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| title | string | Да | Название |
| address | string | Да | Адрес |
| price | string | Да | Стоимость доставки |
| latitude | string | Да | Широта |
| longitude | string | Да | Долгота |
| description | string | Нет | Описание |

### update_outlet

Обновить точку выдачи.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| outlet_id | string | Да | ID точки выдачи |
| title | string | Нет | Название |
| address | string | Нет | Адрес |
| price | string | Нет | Стоимость доставки |
| latitude | string | Нет | Широта |
| longitude | string | Нет | Долгота |
| description | string | Нет | Описание |

### delete_outlet

Удалить точку выдачи.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| outlet_id | string | Да | ID точки выдачи |

### list_marketplaces

Получить список маркетплейсов. Параметры не требуются.

### get_marketplace

Получить маркетплейс по ID.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| marketplace_id | string | Да | ID маркетплейса |

### create_marketplace

Создать маркетплейс. Поддерживает 3 типа: `Marketplace::GoogleMerchant`, `Marketplace::LiquidYandexMarket`, `Marketplace::ModelYandexMarket`.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| name | string | Да | Название |
| type | string | Да | Тип маркетплейса |
| page_encoding | string | Для Yandex | Кодировка: windows-1251, utf-8 |
| offer_liquid | string | Для LiquidYandex | Liquid шаблон |
| vendor_id | string | Для ModelYandex | ID свойства |
| image_style | string | Для ModelYandex | thumb, compact, medium, large, original |
| model_type | string | Для ModelYandex | name, sku |
| shop_name | string | Нет | Название магазина |
| shop_company | string | Нет | Название компании |
| description_type | number | Нет | 1=краткое, 2=полное |
| local_delivery_cost | string | Нет | Стоимость локальной доставки |
| adult | boolean | Нет | Только для взрослых |
| utm_label | string | Нет | UTM метка |

### update_marketplace

Обновить маркетплейс. Параметры аналогичны create, кроме `type`.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| marketplace_id | string | Да | ID маркетплейса |
| (остальные параметры как в create, все необязательные) | | | |

### delete_marketplace

Удалить маркетплейс.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| marketplace_id | string | Да | ID маркетплейса |

### create_provider_token

Создать токен провайдера мессенджера.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| messenger_type | string | Да | whats_app, telegram, viber, sms, email, vk, instagram |

**Ответ:**
```json
{
  "api_token": "...",
  "webhook_token": "..."
}
```

### update_account

Обновить настройки аккаунта.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| client_cookies_whitelist | string | Нет | Белый список cookies |

### get_orders_count

Получить количество заказов.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| fulfillment_status | string | Нет | Фильтр по статусу выполнения |

**Ответ:**
```json
{
  "count": 42
}
```

### get_products_count

Получить количество товаров. Параметры не требуются.

**Ответ:**
```json
{
  "count": 100
}
```

### collection_products

Получить товары коллекции с полной информацией.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| collection_id | string | Да | ID коллекции |

### export_products

Экспорт товаров в CSV. Параметры не требуются. Возвращает CSV с колонками: id, title, price, sku, vendor, quantity, created_at.

### export_orders

Экспорт заказов в CSV. Параметры не требуются. Возвращает CSV с колонками: id, number, fulfillment_status, total_price, client_name, created_at.

### export_clients

Экспорт клиентов в CSV. Параметры не требуются. Возвращает CSV с колонками: id, name, surname, email, phone, created_at.

### search_product_details

Поиск товара с полной информацией: кастомные поля, метаполя, изображения.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| query | string | Одно из двух | Поисковый запрос |
| product_id | string | Одно из двух | ID товара |

### order_full_details

Полная информация о заказе: позиции, адрес доставки, клиент, кастомные поля.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| order_id | string | Да | ID заказа |

### client_full_profile

Полный профиль клиента: данные, последние заказы, бонусы, метаполя.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| client_id | string | Да | ID клиента |

### product_catalog_search

Поиск по каталогу товаров с фильтрами, пагинацией и подсчётом.

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| query | string | Нет | Поисковый запрос |
| category_id | string | Нет | Фильтр по категории |
| collection_id | string | Нет | Фильтр по коллекции |
| page | number | Нет | Номер страницы (по умолчанию 1) |
| per_page | number | Нет | Элементов на странице (по умолчанию 25) |

## Коды ошибок

| Код | Описание |
|-----|----------|
| -32000 | Ошибка приложения (tool error) |
| -32601 | Метод не найден |

## Лимиты API InSales

- 500 запросов в 5 минут
- При превышении: HTTP 429 с заголовком `Retry-After`

## Лимиты запросов к MCP-IS

Лимиты привязаны к **API-ключу** (каждый клиент/агент получает свой бюджет), а не к IP-адресу — как и лимиты InSales.

| Параметр | Значение |
|----------|----------|
| Скорость на ключ | 300 запросов/мин |
| Burst (мгновенно сверх нормы) | 60 запросов |
| Очередь (плавное замедление) | до 200 запросов |
| Отказ | HTTP 429 с JSON-RPC телом и `Retry-After` (только за пределами очереди) |
| Потолок на IP (щит от флуда) | 100 запросов/сек |

Пока запросы укладываются в burst — отдаются мгновенно. Между burst и верхней границей очереди nginx **плавно замедляет** выдачу до скорости лимита (агенты не получают ошибок, а работают медленнее). HTTP 429 возвращается только при полном переполнении очереди:

```json
{"jsonrpc":"2.0","id":null,"error":{"code":-32000,"message":"Rate limit exceeded: 300 req/min per API key. Wait and retry after 30 seconds; slow down if this repeats.","data":{"retry_after":30}}}
```

Лимиты также объявлены в `initialize.instructions` — агенты знают их до первого вызова.
