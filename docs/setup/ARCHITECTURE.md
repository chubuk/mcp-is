# MCP IS — Архитектура

## Обзор системы

```
┌─────────────────────────────────────────────────────────────┐
│                     AI-клиенты                              │
│  Claude Desktop │ Cursor │ VS Code │ LibreChat │ Open WebUI │
└────────────────────────┬────────────────────────────────────┘
                         │ MCP (Streamable HTTP)
                         ▼
┌─────────────────────────────────────────────────────────────┐
│                    nginx (порт 443)                         │
│  • SSL/TLS (Let's Encrypt или self-signed)                  │
│  • Reverse proxy: /api/*, /mcp, /pages, /news, /theme → Go │
│  • location ^~ /api/ — regex статики (.png/.js/…) не режет  │
│    API-пути с расширением (agent media DELETE и т.п.)      │
│  • / → Go (главная = content/pages/index.md); 404 в app → SPA│
│  • /* → static (SPA, bind-mount ./web/static); prefix-локации бьют .css-regex│
│  • 502/504 → статические errors/{502,504}.html из образа    │
│  • Rate limiting, security headers                          │
└────────────────────────┬────────────────────────────────────┘
                         │
                         ▼
┌─────────────────────────────────────────────────────────────┐
│               Go API Server (порт 8080)                     │
│                                                             │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐ │
│  │ Auth Layer  │  │ MCP Server  │  │ Web API (REST)      │ │
│  │ JWT/API Key │  │ mcp-go SDK  │  │ handlers/shops/...  │ │
│  │ Rate Limit  │  │ 282 tools   │  │ admin/auth/server   │ │
│  └─────────────┘  └──────┬──────┘  └──────────┬──────────┘ │
│                          │                     │            │
│  ┌───────────────────────┴─────────────────────┴──────────┐ │
│  │              Service Layer (service.go)                 │ │
│  └───────────────────────┬────────────────────────────────┘ │
│                          │                                  │
│  ┌───────────────────────┴────────────────────────────────┐ │
│  │         AccountManager (core/manager.go)                │ │
│  │  • Shop selection (default or by ID)                    │ │
│  │  • Read-only enforcement                                │ │
│  │  • Context propagation (shop_name, key_name)            │ │
│  └───────────────────────┬────────────────────────────────┘ │
└──────────────────────────┼──────────────────────────────────┘
                           │
                           ▼
┌─────────────────────────────────────────────────────────────┐
│              InSales API Client                             │
│  • HTTP Basic Auth                                          │
│  • AES-GCM encrypted passwords                              │
│  • InSales REST (products, orders, fields, …)               │
└──────────────────────────┬──────────────────────────────────┘
                           │
                           ▼
┌─────────────────────────────────────────────────────────────┐
│              PostgreSQL 16                                  │
│  users • shops • ai_keys • idempotency_keys • … (14 таблиц) │
└─────────────────────────────────────────────────────────────┘
```

## Слои системы

### 1. Transport Layer
- **Streamable HTTP** (mcp-go SDK v1.7.0) — MCP 2026-07-28 (`server/discover`, stateless) + legacy `initialize` (2025-11-25)
- **SSE** — для legacy клиентов
- **OAuth 2.0 Protected Resource Metadata** — `/.well-known/oauth-protected-resource` (RFC 9728); аутентификация по API-ключу
- **PageTree**: публичные `/`, `/pages/*`, `/news/*`, `/media/*`, `/robots.txt`, `/sitemap.xml`, `/llms.txt`, `/theme/assets/*`, `/api/content/menu`; Agent API `/api/agent/v1/` (REST) и `/api/agent/mcp` (MCP, Streamable HTTP) — Bearer `ptk_*`; Admin UI `/content/admin/*` (`seo.html`, `keys.html`, `theme.html`)
- **CORS** — разрешённые кросс-доменные запросы

### 2. Auth Layer
- **JWT** — для веб-интерфейса (срок 24 часа)
- **API Keys** — для MCP-клиентов (SHA-256 хэши)
- **PageTree ptk-ключи** — отдельный store `DataDir/keys.json` (SHA-256, опц. AES-256-GCM), политика: scope `pages`/`news`/`media`/`seo` × `r`/`rw`/`w`/`none` + path-скоуп `paths`; пусто ≡ `none`, старые ключи без `seo` валидны и к SEO-файлам не допускаются (fail-closed)
- **Rate Limiting** — per-IP: 10/сек API, 5/мин login, 3/мин reset; per-API-ключ: 300/мин MCP (nginx); PageTree ptk: 10 req/s (burst 30), загрузки 20/min (burst 20)
- **Role-based access** — super_admin, admin, user; Admin Content/Keys API — admin+, Theme API и Admin SEO API (`/api/admin/content/seo/`) — только super_admin

### 3. MCP Server (mcp-go SDK)
- **282 инструмента** для работы с InSales (121 read / 108 write / 53 delete)
- **Progressive discovery** — default `tools/list` = core surface (49) + `search_insales_tools` / `call_insales_tool`; полный каталог через catalog или `MCP_TOOLS_MODE=all`
- **Tool annotations** — readOnlyHint, destructiveHint, idempotentHint, openWorldHint
- **Tool filtering** — read-only режим скрывает write-команды; nil ReadOnlyHint трактуется как write
- **Server instructions** — discovery, envelope, language-invariant args, pipelines
- **Результаты** — компактный JSON text + structuredContent (двойная форма); structuredContent — всегда объект, списки в конверте `{items, total}`; тяжёлые `list_*` по умолчанию отдают summary (`summary: true`) и полный объект только по `include_full`/`include_content`/`include_body`

### 4. Service Layer
- **Service** — бизнес-логика, вызов InSales API
- **AccountManager** — выбор магазина, read-only enforcement
- **BillingService** — тарифы/подписка: SwitchPlan (state machine singleton charge: живой — только PUT, pending/blocked — DELETE+POST), EnsureTrial (7 дней, один на insales_id), ResetTrial (только неоплаченные), ShopPlanInfo
- **UsageService** — счётчик вызовов инструментов на месяц (якорь insales_id): hot path = mutex-инкремент в памяти, bulk-flush в `usage_counters` раз в 10с; месячный лимит тарифа + переполоса +20% (после использования — следующий период без неё, восстановление после 1 чистого оплаченного месяца)
- **Освобождённые пользователи (comped)** — `users.billing_exempt` (переключатель администратора): магазины пользователя проходят проверку оплаты без списаний и без создания charge (EnsureTrial/SwitchPlan/ensureRecurringCharge/syncBilling пропускают, reconcile их не проверяет), тариф и лимиты сохраняются; включение сбрасывает статусы магазинов и next_plan_id (аудит в лог). Снятие — при следующем входе создаётся счёт как у всех.
- **Функционал тарифа (plans)** — помимо цены/лимита: `max_ai_keys` (лимит ИИ-ключей на магазин, проверка при создании; 0 = безлимит), `pdn_lock` (защита ПДн принудительно: effective-PDN = `shops.pdn_enabled || plans.pdn_lock` считается одной точкой в APIKeyMiddleware, тумблер магазина блокируется — Update с false → 409, на Create замок форсирует true), `allowed_tools` (грамматика `class:`/`group:` токенов поверх точных имён/префиксов — `mcp.PlanAllowsTool`, применяется единым предикатом `visibilityReason` к tools/list, вызовам, nested call_insales_tool и search_insales_tools; группа `service` всегда доступна; триал обходит лимит и наборы, но не `pdn_lock`). Тариф перечитывается на каждый вызов — правки админа и смена тарифа действуют мгновенно.
- **Reconciler** — фоновая сверка подписок порциями (по умолчанию 50×2мин ≈ 36k/сутки на 8000 магазинов, ≤5 параллельно): суточная правда по charge, применение отложенных переходов `next_plan_id` при paid_till, месячный rollover переполосы, чистка счётчиков
- **Context propagation** — shop_name, key_name, shop_url в контексте

### 5. Data Layer
- **PostgreSQL 16** — пользователи, магазины, ключи, настройки
- **AES-GCM** — шифрование паролей InSales
- **CASCADE deletes** — каскадное удаление данных
- **PageTree**: контент `content/` (`pages/*.md`+`*.json`, `news/…`, `media/`, `theme/`, `section.json`); служебный `DataDir` — `keys.json`, override-файлы `robots.txt`/`llms.txt` (allowlist имён)

### 6. PageTree (встраиваемый модуль `github.com/chubuk/pagetree v0.5.11`)
- **Публичный сайт**: страницы/новости/медиа/меню/тема, `sitemap.xml`, `robots.txt` (дефолт или override), `llms.txt` (генерация или override); кеш контента/меню 15 с, SEO-кеш llms 1 ч с инвалидацией при записи. Alternate-ссылки `<link rel="alternate" type="text/markdown">` ведут на публичный сырой markdown: `/pages/<path>.md`, `/news/<path>.md` (`text/markdown; charset=utf-8`, draft → 404), главная — `/pages/index.md`.
- **Admin**: страницы/новости/медиа/секции — `/api/admin/content/`; ключи ptk — `/api/admin/content/keys/`; тема — `/api/admin/theme/` (super_admin); SEO-файлы — `/api/admin/content/seo/` (super_admin, allowlist `{robots.txt, llms.txt}`, тело до 1 МБ → 413).
- **Agent REST** (`/api/agent/v1/`): pages/news (unified read без расширения → `{path,url,markdown,meta}`; сырьё с `.md`/`.json`), `DELETE ?path=` или по сегменту, media-parity (`GET /media?path=`, `DELETE /media`), секции `GET/PUT /section/{path}` (ресурс по префиксу), SEO `/seo/{name}`.
- **Agent MCP** (`/api/agent/mcp`): 18 инструментов (страницы/новости/медиа/меню/секции/SEO); `get_section`/`save_section` — динамический ресурс по префиксу `path`.
- **Лимиты и защита**: JSON-тело Agent REST — 2 МБ (`413` через `*http.MaxBytesError`), `/upload` — 20 МБ, MCP-тело — 32 МБ; `DeletePage`/`RenamePage` только `.md` с честными ошибками удаления (идемпотентность отсутствующих сохранена).

## Потоки данных

### MCP-запрос от AI

```
AI → HTTP POST /mcp → API Key Auth → MCP Server → Service → AccountManager → InSales API
                                                        ↓
                                                   PostgreSQL (user, shop, key)
```

### Регистрация пользователя

```
Web UI → HTTP POST /api/register → Auth Handler → PostgreSQL
```

Публичная регистрация закрыта, если `REGISTRATION_ENABLED=false` (в `.env`) и в базе уже есть пользователи. Создание: `POST /api/admin/users` (admin/super_admin) — временный пароль, `require_password_change=true`.
При открытой регистрации действует verify-before-use: аккаунт создаётся с `email_verified=false` и нерабочим паролем, вход закрыт до подтверждения кодом (`POST /api/verify-email`), пароль ставит подтвердивший почту (инвариант «пароль = владелец ящика» — поэтому привязка магазина к верифицированному аккаунту не трогает пароль); неподтверждённые аккаунты старше 24ч удаляются (`PurgeUnverified`). Смена e-mail через API удалена (анти pre-hijack) — только вручную администратором. Операции с почтой (регистрация, коды, forgot-password) ограничены 5/час на IP.

### Добавление магазина

```
Web UI → HTTP POST /api/shops → Shop Handler → AES encrypt → PostgreSQL
```

## Безопасность

| Механизм | Реализация |
|----------|-----------|
| Пароли пользователей | bcrypt |
| Пароли InSales | AES-GCM (ENCRYPTION_KEY) |
| AI-ключи | SHA-256 хэши (сами ключи не хранятся) |
| JWT | HMAC-SHA256 (срок 24 часа) |
| Rate limiting | nginx: MCP per-API-ключ 300/мин (burst 60, замедление до 200, 429), щит 100/с на IP; login/API — in-memory sliding window; PageTree: 10 req/s (burst 30), загрузки 20/min (burst 20) |
| Body caps | Agent REST JSON — 2 МБ, Admin SEO API — 1 МБ, `/upload` — 20 МБ, MCP — 32 МБ; переполнение JSON → `413` |
| CORS | Разрешённые origins |
| CSP | `default-src 'self'; script-src 'self' 'sha256-…' (иконки vditor); script-src-attr 'unsafe-inline'; object-src 'none'; frame-src 'self'` — инлайн-`<script>` запрещён (исключение по хешу: SVG-иконки, которые вендорский vditor вставляет в рантайме; хеш = sha256 `assets/vditor/dist/js/icons/ant.js` в модуле pagetree, пересчёт при обновлении вендора), блокирует `<object>`/кросс-доменные `<iframe>` (XSS-вектор), разрешает same-origin превью темы в редакторе дизайна; `X-Frame-Options: SAMEORIGIN` защищает от clickjacking |
| DNS rebinding | Автоматическая защита (mcp-go) |
| HTTPS | Let's Encrypt или self-signed |
| Таймауты | nginx 60с (header/body/send, стандартные); app: header 15с, чтение/ответ 5мин (20-МБ загрузка картинки + стрим в InSales > 30с); InSales-клиент 5мин |

## Read-only режим

```
Глобальный (MCP_READ_ONLY=true в .env)
    ↓ наивысший приоритет
Per-shop (is_read_only в shops)
    ↓ если глобальный НЕ установлен
Tool filtering (tools/list возвращает только read-команды)
```

## Развёртывание

### Docker Compose

| Сервис | Описание | Порты |
|--------|----------|-------|
| app | Go API + MCP Server (+ встроенный PageTree) | 8080 (internal) |
| db | PostgreSQL 16 | 5432 |
| nginx | Reverse proxy + SSL | 80/443 |

При развёртывании учесть:
- **SPA-шапка/статика — bind-mount** `./web/static:/usr/share/nginx/html:ro`: правки `web/static/*` (nav-ссылки, версия в футере) не приезжают с app-образом — синхронизировать `web/static/` на сервере.
- **Правка `web/nginx/nginx.conf` требует пересборки nginx-образа** (`docker build web/nginx` → push/`save|load` → `compose up -d nginx`); app-образ его не обновляет.

### На VPS

```bash
# Установка
sudo dpkg -i mcp-is_1.2.10_amd64.deb
sudo nano /etc/mcp-is/.env
sudo systemctl start mcp-is
```

### 6. Покрытие InSales API → MCP tools (op→tool)

Сгенерировано из `docs/api/Insales-api-docs.md` vs `internal/mcp/tools.go`. Ресурсов: 57, операций API: 327, MCP tools: 282.

Статусы: **OK** — есть list/get/create/update/delete (или API не даёт большего); **частично** — нет отдельных вербов (часто в API их и нет); **out-of-scope** — ресурс не нужен / сломан на стороне InSales.

> **«частично» = лимит InSales API, а не roadmap MCP-IS.** ApplicationCharge / BonusSystemTransaction / File / Supplementary / Unit / ProviderToken — в API InSales нет update/delete, добавлять нечего. Field (destiny 1–6) — отдельный ресурс от ProductField.

| Ресурс InSales | Ops | Methods | MCP tools | Статус |
|----------------|----:|---------|-----------|--------|
| Accessories | 5 | DELETE, GET, POST, PUT | `create_accessory`, `delete_accessory`, `get_accessory`, `list_accessories`, `list_product_accessory_links`, `update_accessory` | OK |
| AccessoryValues | 8 | DELETE, GET, POST, PUT | `create_property_value`, `delete_property_value`, `list_property_values`, `update_property_value` | OK |
| Account | 2 | GET, PUT | `get_shop_info`, `update_account` | OK (get_shop_info + update_account) |
| ApplicationAction | 5 | DELETE, GET, POST, PUT | `create_application_action`, `delete_application_action`, `get_application_action`, `update_application_action` | OK |
| ApplicationCharge | 4 | GET, POST | `create_application_charge`, `create_recurring_application_charge`, `decline_application_charge`, `delete_recurring_application_charge`, `get_application_charge`, `get_recurring_application_charge` | частично: нет update |
| ApplicationWidget | 5 | DELETE, GET, POST, PUT | `create_application_widget`, `delete_application_widget`, `get_application_widget`, `update_application_widget` | OK |
| Article | 5 | DELETE, GET, POST, PUT | `create_blog_post`, `delete_blog_post`, `get_blog_post`, `list_blog_posts`, `update_blog_post` | OK (API InSales местами 404/500) |
| Blog | 5 | DELETE, GET, POST, PUT | `create_blog`, `create_blog_post`, `delete_blog`, `delete_blog_post`, `get_blog`, `get_blog_post`, `list_blog_posts`, `update_blog`… | OK |
| BonusSystemTransaction | 4 | GET, POST | `create_bonus_system_transaction`, `get_bonus_system_transaction` | частично: нет update,delete |
| Category | 5 | DELETE, GET, POST, PUT | `create_category`, `delete_category`, `get_category`, `update_category` | OK |
| Characteristic | 5 | DELETE, GET, POST, PUT | `create_characteristic`, `delete_characteristic`, `get_characteristic`, `update_characteristic` | OK |
| Client | 6 | DELETE, GET, POST, PUT | `client_full_profile`, `create_client`, `create_client_group`, `delete_client`, `delete_client_group`, `get_client`, `get_client_group`, `list_client_bonus_transactions`… | OK |
| ClientGroup | 5 | DELETE, GET, POST, PUT | `create_client_group`, `delete_client_group`, `get_client_group`, `update_client_group` | OK |
| Collect | 7 | DELETE, GET, POST, PUT | `add_product_to_collection`, `get_collects_by_product`, `list_collects`, `update_collect`, `remove_product_from_collection` | OK |
| Collection | 5 | DELETE, GET, POST, PUT | `add_product_to_collection`, `collection_products`, `create_collection`, `create_collection_field`, `create_collection_filter`, `delete_collection`, `delete_collection_field`, `delete_collection_filter`… | OK |
| CollectionField | 8 | DELETE, GET, POST, PUT | `create_collection_field`, `delete_collection_field`, `get_collection_field`, `get_collection_field_value`, `list_collection_field_values`, `update_collection_field`, `update_collection_field_value` | OK |
| CollectionFieldValue | 5 | GET, PUT | `get_collection_field_value`, `update_collection_field_value` | OK (API: только list/get/update) |
| CollectionFilter | 5 | DELETE, GET, POST, PUT | `create_collection_filter`, `delete_collection_filter`, `get_collection_filter`, `update_collection_filter` | OK |
| CustomStatus | 5 | DELETE, GET, POST, PUT | `create_custom_status`, `delete_custom_status`, `get_custom_status`, `update_custom_status`, `update_order_custom_status` | OK |
| DeliveryVariant | 9 | DELETE, GET, POST, PUT | `create_delivery_variant`, `delete_delivery_variant`, `get_delivery_variant`, `update_delivery_variant` | OK |
| DiscountCode | 5 | DELETE, GET, POST, PUT | `create_discount_code`, `delete_discount_code`, `get_discount_code`, `update_discount_code` | OK |
| DiscountCollectionsGroup | 3 | GET | `create_discount_collections_group`, `delete_discount_collections_group`, `get_discount_collections_group`, `update_discount_collections_group` | OK |
| Domain | 5 | DELETE, GET, POST, PUT | `create_domain`, `delete_domain`, `get_domain`, `update_domain` | OK |
| ExternalDiscount | 5 | DELETE, GET, POST, PUT | `create_external_discount`, `delete_external_discount`, `get_external_discount`, `update_external_discount` | OK |
| Field | 7 | DELETE, GET, POST, PUT | — | out-of-scope: глобальные Field ≠ ProductField |
| File | 5 | DELETE, GET, POST | `create_file`, `delete_file`, `get_file` | частично: нет update |
| Image | 6 | DELETE, GET, POST, PUT | `add_image`, `delete_image`, `list_images` | OK (list/add/delete — без update в API-практике) |
| JsTag | 6 | DELETE, GET, POST, PUT | `create_js_tag`, `delete_js_tag`, `get_js_tag`, `update_js_tag` | OK |
| Marketplace | 9 | DELETE, GET, POST, PUT | `create_marketplace`, `delete_marketplace`, `get_marketplace`, `update_marketplace` | OK |
| Menu | 5 | DELETE, GET, POST, PUT | `create_menu`, `create_menu_item`, `delete_menu`, `delete_menu_item`, `get_menu`, `get_menu_item`, `list_menu_items`, `update_menu`… | OK |
| MenuItem | 8 | DELETE, GET, POST, PUT | `create_menu_item`, `delete_menu_item`, `get_menu_item`, `list_menu_items`, `update_menu_item` | OK |
| OAuthApp | 5 | DELETE, GET, POST, PUT | `create_oauth_app`, `delete_oauth_app`, `get_oauth_app`, `list_oauth_apps`, `update_oauth_app` | OK |
| OptionName | 5 | DELETE, GET, POST, PUT | `create_option_name`, `delete_option_name`, `get_option_name`, `update_option_name` | OK |
| OptionValue | 8 | DELETE, GET, POST, PUT | `create_option_value`, `delete_option_value`, `get_option_value`, `update_option_value` | OK |
| Order | 16 | GET, POST, PUT | `add_order_discount`, `add_order_line`, `create_order`, `get_order`, `order_full_details`, `remove_order_discount`, `remove_order_line`, `update_order`… | OK |
| Outlet | 5 | DELETE, GET, POST, PUT | `create_outlet`, `delete_outlet`, `get_outlet`, `update_outlet` | OK |
| Page | 5 | DELETE, GET, POST, PUT | `create_page`, `delete_page`, `get_page`, `update_page` | OK |
| PaymentGateway | 6 | DELETE, GET, POST, PUT | `create_payment_gateway`, `delete_payment_gateway`, `get_payment_gateway`, `update_payment_gateway` | OK |
| PriceKind | 5 | DELETE, GET, POST, PUT | `create_price_kind`, `delete_price_kind`, `get_price_kind`, `update_price_kind` | OK |
| Product | 8 | DELETE, GET, POST, PUT | `add_product_to_collection`, `create_product`, `create_product_field`, `create_product_field_value`, `delete_product`, `delete_product_field`, `delete_product_field_value`, `get_collects_by_product`… | OK |
| ProductField | 8 | DELETE, GET, POST, PUT | `create_product_field`, `create_product_field_value`, `delete_product_field`, `delete_product_field_value`, `get_product_field`, `get_product_field_value`, `list_product_field_values`, `update_product_field`… | OK |
| ProductFieldValue | 9 | DELETE, GET, POST, PUT | `create_product_field_value`, `delete_product_field_value`, `get_product_field_value`, `update_product_field_value` | OK |
| Property | 5 | DELETE, GET, POST, PUT | `create_property`, `create_property_value`, `delete_property`, `delete_property_value`, `get_property`, `list_property_values`, `update_property`, `update_property_value` | OK |
| ProviderToken | 1 | POST | `create_provider_token` | OK,update,delete |
| RecurringApplicationCharge | 5 | DELETE, GET, PATCH, POST, PUT | `create_recurring_application_charge`, `update_recurring_application_charge`, `delete_recurring_application_charge`, `get_recurring_application_charge` | OK |
| Redirect | 5 | DELETE, GET, POST | `create_redirect`, `delete_redirect` | OK (create/delete/list — без update в API) |
| Review | 5 | DELETE, GET, POST, PUT | `create_review`, `delete_review`, `get_review`, `update_review` | OK |
| SalesChannel | 4 | DELETE, GET, POST | `create_sales_channel`, `delete_sales_channel`, `get_sales_channel`, `update_sales_channel` | OK |
| Similar | 7 | DELETE, GET, POST, PUT | `list_similars`, `create_similar`, `delete_similar` | частично: только линковки `/products/:id/similars` (update отсутствует в API) |
| Supplementary | 3 | DELETE, GET, POST | `list_supplementaries`, `create_supplementary`, `delete_supplementary` | частично: только линковки `/products/:id/supplementaries` |
| Unit | 1 | GET | — | OK (в API только list) |
| UserTask | 5 | DELETE, GET, POST, PUT | `create_user_task`, `delete_user_task`, `get_user_task`, `update_user_task` | OK |
| Variant | 7 | DELETE, GET, POST, PUT | `create_delivery_variant`, `create_variant_field`, `create_variant_field_value`, `delete_delivery_variant`, `delete_variant`, `delete_variant_field`, `delete_variant_field_value`, `get_delivery_variant`… | OK |
| VariantField | 8 | DELETE, GET, POST, PUT | `create_variant_field`, `create_variant_field_value`, `delete_variant_field`, `delete_variant_field_value`, `get_variant_field`, `get_variant_field_value`, `list_variant_field_values`, `update_variant_field`… | OK |
| VariantFieldValue | 9 | DELETE, GET, POST, PUT | `create_variant_field_value`, `delete_variant_field_value`, `get_variant_field_value`, `update_variant_field_value` | OK |
| Warehouse | 5 | DELETE, GET, POST, PUT | `create_warehouse`, `delete_warehouse`, `get_warehouse`, `update_warehouse` | OK |
| Webhook | 5 | DELETE, GET, POST, PUT | `create_webhook`, `delete_webhook`, `update_webhook` | OK |

Примечания:
- `Article`/`Page` — ограничения API InSales (404/500), не баги mcp-is.
- `CollectionFieldValue` — в API только GET/PUT.
- `Field` (destiny 1–6) — отдельный ресурс от ProductField/VariantField/CollectionField.
- Нестыковки имён: `AccessoryValues` = `*_property_values`, `Article` = `blog_posts`.

## Roadmap (осознанно отложено)

| Тема | Статус | Условие |
|------|--------|---------|
| MCP 2026-07-28 (stateless, `server/discover`, `resultType`) | **сделано (0.17.0)** | mcp-go v1.7.0; legacy `initialize` остаётся для старых клиентов |
| OAuth 2.1 / RFC 9728 | **частично (0.17.0)** | публикуются protected-resource metadata и `resource_metadata` в 401; Authorization Server — отдельный продукт (нужен consent-экран, регистрация клиентов) |
| Verb-family rename (`issue_read`) | **не планируется** | breaking; только с alias-политикой ≥12 мес |
| Registry publish (`server.json` есть в корне) | файл готов | публикация через `mcp-publisher` по команде |
| Blog/pages tools | работают с 0.13+ | `articles.json`/`pages.json` читаются; `list_blog_posts` пагинируется локально (0.16.2), summary без `body_html` по умолчанию |
