# MCP IS

MCP-сервер (Model Context Protocol) для интеграции AI-агентов с интернет-магазином на платформе InSales.

> **Лицензия: BSL 1.1.** Коммерческое использование проекта **не разрешено без согласия разработчика** (Vladislav Chubuk &lt;chubuk@mail.ru&gt;). Это касается и отдельного сервиса, и платного приложения InSales. Личное, учебное и тестовое использование — свободно. С 2030-01-01 — Apache 2.0. Подробности в разделе [Лицензия](#лицензия) и в `LICENSE`.

## Описание

Сервер предоставляет AI-агентам (Claude Desktop, Cursor и другим MCP-клиентам) набор инструментов для управления магазином InSales через REST API. Поддерживает чтение и запись данных с настраиваемым режимом доступа.

Помимо MCP-сервера InSales, в сервер встроен контент-движок сайта **PageTree** (`github.com/chubuk/pagetree v0.5.11`): страницы и новости (`*.md` + sidecar `*.json`), медиа, меню, тема, SEO-файлы (`robots.txt`, `llms.txt`, `sitemap.xml`) и агентский доступ к ним — REST `/api/agent/v1/` и MCP `/api/agent/mcp` (18 инструментов, Bearer `ptk_*`). Карта документации — `docs/mcp-is.md`.

## Архитектура

```
cmd/server/main.go          — точка входа
internal/
  config/                   — загрузка конфигурации из .env
  core/                     — бизнес-логика, менеджер аккаунтов
  handlers/                 — HTTP-обработчики (auth, shops, aikeys)
  integration/insales/      — HTTP-клиент для InSales API
  mcp/                      — обработка MCP-протокола (JSON-RPC 2.0)
  service/                  — слой сервисов
  storage/                  — работа с PostgreSQL (репозитории)
  auth/                     — JWT, AES-GCM, API-ключи, middleware
  logger/                   — структурное логирование (slog)
  metrics/                  — Prometheus метрики
  resilience/               — circuit breaker, retry с backoff
  webhooks/                 — обработка вебхуков InSales
web/
  nginx/                    — Dockerfile, nginx.conf, entrypoint.sh
  static/                   — HTML, CSS, JS (SPA фронтенд)
scripts/
  backup.sh                 — автоматический бэкап PostgreSQL
```

## Технологии

- **Язык**: Go 1.27.5 (toolchain в `go.mod`; Docker-образ — `golang:1.27.5-alpine`)
- **БД**: PostgreSQL 16
- **Контейнеризация**: Docker (multi-stage сборка, статическая компиляция)
- **Протокол**: MCP 2026-07-28 (`server/discover`, stateless) + legacy 2025-11-25 (через [mcp-go SDK](https://github.com/mark3labs/mcp-go) v1.7.0)
- **Транспорт**: Streamable HTTP
- **Логирование**: slog (структурное JSON)

## Требования

- Docker и Docker Compose v2
- Ключ доступа InSales (Расширения → Разработчикам → Ключи доступа)
- AI-клиент с поддержкой MCP: Claude Desktop, Cursor, VS Code/Copilot, MiMoCode, OpenCode, Continue, LibreChat, Open WebUI, Cline, Cherry Studio, ChatGPT Desktop, Windsurf, Zed, Aider и другие совместимые MCP-клиенты

## Установка

### 1. Клонирование

```bash
git clone <url_repos>
cd mcp-is
```

### 2. Настройка

Скопируйте пример конфигурации и заполните данными вашего магазина:

```bash
cp .env.example .env
```

Содержимое `.env`:

```env
# База данных (обязателен — compose не стартует без DB_PASSWORD)
DB_PASSWORD=CHANGE_ME

# Сервер
SERVER_PORT=8080
LOG_LEVEL=info

# InSales — стороннее приложение (install/uninstall/autologin). Подробнее: docs/setup/INSALES-APP.md
INSALES_APP_KEY=
INSALES_SECRET_KEY=

# Режим доступа (true = только чтение)
MCP_READ_ONLY=true

# Публичная регистрация (false = пользователей создаёт только администратор)
# Отдельный сервис + самообслуживание пользователей → true
REGISTRATION_ENABLED=false

# Auth: JWT secret (обязательно сменить в production!)
JWT_SECRET=change-me-to-random-string

# Auth: AES-GCM key для шифрования паролей InSales (32 байта!)
ENCRYPTION_KEY=12345678901234567890123456789012
```

### 3. Запуск

```bash
docker compose up -d
```

### 4. Проверка

```bash
curl http://localhost:8080/health
# Ответ: ok
```

## MCP Инструменты

Реализовано через [mcp-go SDK](https://github.com/mark3labs/mcp-go) v1.7.0: **MCP 2026-07-28** (stateless, `server/discover`, `resultType`) и legacy-хендшейк **2025-11-25** для старых клиентов. **282 инструмента** (121 read / 108 write / 53 delete). Каждый имеет аннотации `readOnlyHint`/`destructiveHint`/`idempotentHint`/`openWorldHint`. Описания tools — EN, заголовки `title` — RU. Результат — компактный JSON text + `structuredContent` (у крупных списков text — короткое превью `N items (total=…): первые id/title`, полные данные всегда в `structuredContent` — парсить программно нужно его; `structuredContent` всегда JSON-объект, списки — конверт `{items, total}`; `outputSchema` объявлен у 32 из 49 core-инструментов и у всех мутаций — `MutationResult` с `changed_fields`/`deleted`). Для экономии токенов `list_products`/`list_pages`/`list_blog_posts` по умолчанию отдают summary без тяжёлых полей (`summary: true` в конверте), полный объект — `include_full` / `include_content` / `include_body` или `get_*`. Мутации — best effort (InSales API нетранзакционен): после create/update рекомендуется verify-after-write через `get_*`.

По умолчанию `tools/list` возвращает **core surface** (49 tools: товары/заказы/клиенты/категории/коллекции/поля/пайплайны/экспорт + полный цикл блога + `create/update/delete_product`, `add_image`, `update_variant`, `create/update_order`, `add_order_line`; включая discovery meta-tools `search_insales_tools`/`call_insales_tool`/`store_info`). Полный каталог — `search_insales_tools` → `call_insales_tool` или `MCP_TOOLS_MODE=all`; в инструкциях подключения видно «показано X из N».

### Живые данные и безопасная запись

- **Никакого кеширования**: каждый вызов — свежий запрос в InSales; ответы `/mcp` идут с `Cache-Control: no-store`.
- **Пагинация честная**: InSales клампит `per_page` снизу до 10, поэтому значения 1–9 эмулируются окном из 250-страниц; `total` в конверте — число элементов **в этом ответе**, не размер каталога (для подсчёта — `get_products_count`).
- **Пустые значения не затирают поля**: в запрос обновления уходят только непустые значения (пустая строка/`null` отбрасываются; числа `0` и `false` остаются — иначе не записать нулевой остаток). Явная очистка поля — только `clear_fields: ["field"]`.
- **`update_product` по whitelist**: лишние ключи не отправляются в InSales и возвращаются в ответе как `ignored_keys`; устаревший алиас `keywords` → `meta_keywords`. Цена и остатки (`price`/`quantity`) живут в вариантах и обновляются через `update_variant` — в `update_product` эти поля не принимаются.
- **Дедупликация create-вызовов**: у всех 51 `create_*` есть опциональный `idempotency_key` (≤128 символов) — повтор с тем же ключом и payload возвращает первый результат с флагом `idempotent_replay`, тот же ключ с другим payload — ошибка; записи живут 24 часа (см. `docs/setup/API.md`).

### SEO (товары, страницы, блог, коллекции)

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `get_seo` | Просмотр SEO-полей | `resource_type` (product/page/article/blog/collection), `resource_id`, `blog_id?` (для article) |
| `update_seo` | Правка SEO-полей | те же + `html_title`, `meta_keywords`, `meta_description`, `seo_description` (только collection), `clear_fields` |

Оба инструмента входят в core surface. **SEO главной страницы через API не настраивается** — он живёт в настройках панели управления/темы InSales. Учтите: не все темы рендерят `meta_keywords` (например, ShopBerry) — запись проверяйте через `get_seo`.

### Discovery

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `search_insales_tools` | Поиск tool по ключевому слову | `query`, `resource?`, `limit?` (по умолчанию 20; `total` — совпадений до обрезки) |
| `call_insales_tool` | Вызов любого tool из каталога | `name`, `args?` |
| `store_info` | Идентификация магазина и версия каталога схем | `include_details?` (capabilities/domain_index/catalog_changes) |

### Товары

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_products` | Список товаров (summary по умолчанию; `per_page` по умолчанию 10) | `page`, `per_page`, `category_id`, `collection_id`, `q`, `include_full?` |
| `get_product` | Детали товара (field_values c handle/title) | `product_id` |
| `create_product` | Создать товар | `title`, `price`, `description`, `vendor`, `sku`, `quantity` |
| `update_product` | Обновить товар (только изменяемые поля) | `product_id`, `title`, `description`, `short_description`, `vendor`, `sku`, `html_title`, `meta_keywords`, `meta_description`, `category_id`, `clear_fields` |
| `delete_product` | Удалить товар | `product_id` |

### Пользовательские поля товаров

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_product_fields` / `get_product_field` | Справочник полей (title, handle, type) | `field_id` (id или handle) |
| `create_product_field` / `update_product_field` | CRUD определения поля | `title`, `handle`*, `type`, `is_hidden`, `is_indexed`, `position` |
| `delete_product_field` | Удалить поле | `field_id` |
| `list_product_field_values` | Значения полей товара | `product_id` |
| `get_product_field_value` / `update_product_field_value` / `delete_product_field_value` | Значение по id или handle | `product_id`, `value_id` |
| `create_product_field_value` | Установить значение | `product_id`, `product_field_id` **или** `product_field_handle`, `value` |
| `list_product_accessory_links` | Связи аксессуаров | `product_id` |

Аналогично: `*_variant_field_value`, `*_collection_field_value` (collection: только list/get/update).

Для полей заказов/клиентов (`/admin/fields.json`, `Field::TextField|TextArea|Checkbox|FileField|Delivery`) — `list_fields` (только чтение справочника).

### Заказы

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_orders` | Список заказов | `page`, `per_page`, `status`, `fulfillment_status`, `paid` |
| `get_order` | Детали заказа | `order_id` |
| `create_order` | Создать заказ | `client_id` **или** `client`, `order_lines_attributes[]`, `shipping_address_attributes`, `status`→`financial_status` |
| `update_order` | Обновить заказ | `order_id`, `status`/`financial_status`, `custom_status_permalink`, lines/discounts/address |
| `add_order_line` / `update_order_line` / `remove_order_line` | Строки заказа | `order_id`, `product_id`\|`variant_id`, `quantity`, `line_id` |
| `add_order_discount` / `update_order_discount` / `remove_order_discount` | Скидки | `discount`, `type_id` (1=percent, 2=money) |
| `update_order_shipping_address` | Адрес доставки | `address`, `full_locality_name`, … |
| `update_order_custom_status` | Кастомный статус | `custom_status_permalink` |

### Клиенты

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_clients` | Список клиентов | `page`, `per_page`, `q` |
| `get_client` | Данные клиента | `client_id` |
| `create_client` | Создать клиента | `name`*, `surname`*, `middlename`, `email`, `phone`, `password`, `registered` |
| `update_client` | Обновить клиента | `client_id`, `email`, `phone` |
| `delete_client` | Удалить клиента | `client_id` |

### Категории

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_categories` | Список категорий | `page`, `per_page`, `parent_id` |
| `get_category` | Данные категории | `category_id` |
| `create_category` | Создать категорию | `title`, `parent_id` |
| `update_category` | Обновить категорию | `category_id`, `title` |
| `delete_category` | Удалить категорию | `category_id` |

### Коллекции

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_collections` | Список коллекций | `page`, `per_page` |
| `get_collection` | Данные коллекции | `collection_id` |
| `create_collection` | Создать коллекцию | `title` |
| `update_collection` | Обновить коллекцию | `collection_id`, `title` |
| `delete_collection` | Удалить коллекцию | `collection_id` |

### Изображения

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_images` | Изображения товара | `product_id` |
| `add_image` | Добавить изображение | `product_id`, `url`, `filename`, `position` |
| `delete_image` | Удалить изображение | `product_id`, `image_id` |

### Метаполя (удалены)

Тулы `list/create/update/delete_meta_field` и `list_currencies` удалены из тулсета: эндпоинты `/admin/meta_fields.json` и `/admin/currencies.json` в API InSales не существуют (возвращают HTML). Значения метаполей в пайплайнах (`search_product_details`, `order_full_details`, `client_full_profile`) читаются best-effort и при недоступности пропускаются. Пользовательские поля — см. `list_product_fields`/`list_fields`.

### Вебхуки

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_webhooks` | Список вебхуков | — |
| `create_webhook` | Подписаться на событие | `event`, `url`, `format` |
| `update_webhook` | Обновить вебхук | `webhook_id`, `url` |
| `delete_webhook` | Удалить вебхук | `webhook_id` |

### Системные / доставка / оплата

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_delivery_variants` / `get_delivery_variant` | Способы доставки | `variant_id` |
| `create_delivery_variant` / `update_delivery_variant` / `delete_delivery_variant` | CRUD доставки | `title`, `type` (External\|Fixed\|LocationDepend\|PickUp\|PriceDepend) |
| `list_payment_gateways` / `get_payment_gateway` | Способы оплаты | `gateway_id` |
| `create_payment_gateway` / `update_payment_gateway` / `delete_payment_gateway` | CRUD оплаты | `title`, `type` (Cod\|Custom) |

### Меню

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_menus` / `get_menu` / `create_menu` / `update_menu` / `delete_menu` | Меню | `menu_id`, `title`, `handle` |
| `list_menu_items` / `get_menu_item` | Пункты меню | `menu_id`, `item_id` |
| `create_menu_item` / `update_menu_item` / `delete_menu_item` | Пункт меню | `related_object_id` = `Blog_1` \| `Page_2` \| `Collection_3` \| URL |

### Страницы

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_pages` | Список страниц (по умолчанию без `content`) | `page`, `per_page`, `include_content?` |
| `get_page` | Страница по ID | `page_id` |
| `create_page` | Создать страницу | `title`, `content`, `handle` |
| `update_page` | Обновить страницу | `page_id`, `title`, `content`, `handle` |
| `delete_page` | Удалить страницу | `page_id` |

### Аксессуары

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_accessories` | Список аксессуаров | `page`, `per_page` |
| `get_accessory` | Аксессуар по ID | `accessory_id` |
| `create_accessory` | Создать аксессуар | `title` |
| `update_accessory` | Обновить аксессуар | `accessory_id`, `title`, `position` |
| `delete_accessory` | Удалить аксессуар | `accessory_id` |

### Варианты товаров

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_variants` | Список вариантов товара | `product_id` |
| `get_variant` | Вариант по ID | `product_id`, `variant_id` |
| `update_variant` | Обновить вариант | `product_id`, `variant_id`, `price`, `sku`, `quantity`, `weight` |
| `delete_variant` | Удалить вариант | `product_id`, `variant_id` |

### Значения свойств

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_property_values` | Значения аксессуара | `accessory_id` |
| `create_property_value` | Создать значение | `accessory_id`, `title` |
| `update_property_value` | Обновить значение | `property_value_id`, `title` |
| `delete_property_value` | Удалить значение | `property_value_id` |

### Меню

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_menus` | Список меню | — |
| `get_menu` | Меню по ID | `menu_id` |
| `create_menu` | Создать меню | `title`, `handle` |
| `update_menu` | Обновить меню | `menu_id`, `title`, `handle` |
| `delete_menu` | Удалить меню | `menu_id` |

### Редиректы

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_redirects` | Список редиректов | — |
| `create_redirect` | Создать редирект | `url`, `target` |
| `delete_redirect` | Удалить редирект | `redirect_id` |

### Блоги

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_blogs` | Список блогов | — |
| `get_blog` | Блог по ID | `blog_id` |
| `create_blog` | Создать блог | `title`, `handle` |
| `delete_blog` | Удалить блог | `blog_id` |

### Записи блога

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_blog_posts` | Записи блога (summary по умолчанию, без `body_html`) | `blog_id`, `page`, `per_page`, `include_body?` |
| `get_blog_post` | Запись по ID | `blog_id`, `post_id` |
| `create_blog_post` | Создать запись | `blog_id`, `title`, `body_html` |
| `update_blog_post` | Обновить запись | `blog_id`, `post_id`, `title`, `body_html` |
| `delete_blog_post` | Удалить запись | `blog_id`, `post_id` |

### Точки выдачи (Outlets)

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_outlets` | Список точек выдачи | — |
| `get_outlet` | Точка выдачи по ID | `outlet_id` |
| `create_outlet` | Создать точку выдачи | `title`, `address`, `price`, `latitude`, `longitude`, `description` |
| `update_outlet` | Обновить точку выдачи | `outlet_id`, `title`, `address`, `price`, `latitude`, `longitude`, `description` |
| `delete_outlet` | Удалить точку выдачи | `outlet_id` |

### Маркетплейсы

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `list_marketplaces` | Список маркетплейсов | — |
| `get_marketplace` | Маркетплейс по ID | `marketplace_id` |
| `create_marketplace` | Создать маркетплейс | `name`, `type` (обязательные), + параметры типа |
| `update_marketplace` | Обновить маркетплейс | `marketplace_id` + параметры |
| `delete_marketplace` | Удалить маркетплейс | `marketplace_id` |

**Типы маркетплейсов:**
- `Marketplace::GoogleMerchant` — Google Merchant Center
- `Marketplace::LiquidYandexMarket` — Яндекс Маркет (Liquid шаблон)
- `Marketplace::ModelYandexMarket` — Яндекс Маркет (модельный)

### Токены мессенджеров

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `create_provider_token` | Создать токен провайдера | `messenger_type` (whats_app, telegram, viber, sms, email, vk, instagram) |

### Настройки аккаунта

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `update_account` | Обновить настройки аккаунта | `client_cookies_whitelist` |

### Счётчики

| Инструмент | Описание | Параметры |
|------------|----------|-----------|
| `get_orders_count` | Количество заказов | `fulfillment_status` |
| `get_products_count` | Количество товаров | — |

### Экспорт данных (CSV)

| Инструмент | Описание | Формат |
|------------|----------|--------|
| `export_products` | Экспорт товаров | CSV: id, title, price, sku, vendor, quantity, created_at |
| `export_orders` | Экспорт заказов | CSV: id, number, fulfillment_status, total_price, client_name, created_at |
| `export_clients` | Экспорт клиентов | CSV: id, name, surname, email, phone, created_at |

## Аутентификация

### Регистрация

Публичная регистрация управляется переменной `REGISTRATION_ENABLED` в `.env`:
- `false` (рекомендуется для общего сервера) — `/api/register` возвращает 403, пользователей создаёт только администратор из панели управления
- `true` — регистрация открыта

**Если ставите mcp-is как отдельный сервис** (свой инстанс для своей команды/сайта) и хотите, чтобы новые пользователи сами регистрировались на сайте — установите `REGISTRATION_ENABLED=true` в `.env` до запуска.

Исключение: если в базе нет ни одного пользователя, регистрация доступна даже при `false` — первый пользователь становится `super_admin` (bootstrap).

```bash
curl -X POST http://localhost:8080/api/register \
  -H "Content-Type: application/json" \
  -d '{
    "nickname": "myuser",
    "email": "user@example.com",
    "phone": "+79991234567",
    "first_name": "Иван",
    "last_name": "Петров",
    "password": "securepassword"
  }'
```

### Вход (по nickname, email или phone)

```bash
curl -X POST http://localhost:8080/api/login \
  -H "Content-Type: application/json" \
  -d '{"login": "myuser", "password": "securepassword"}'
```

Ответ: `{ "token": "eyJ...", "user_id": "...", "nickname": "myuser" }`

### Управление магазинами

```bash
# Добавить магазин (требуется JWT, name обязателен)
curl -X POST http://localhost:8080/api/shops \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <JWT_TOKEN>" \
  -d '{
    "name": "Моя Аптека",
    "shop_url": "myshop.myinsales.ru",
    "api_key_id": "ваш_api_key_id",
    "api_password": "ваш_пароль",
    "is_default": true
  }'

# Список магазинов
curl http://localhost:8080/api/shops \
  -H "Authorization: Bearer <JWT_TOKEN>"

# Проверить права ключа магазина (probe 25 доменов InSales)
curl -X POST http://localhost:8080/api/shops/{id}/check-access \
  -H "Authorization: Bearer <JWT_TOKEN>"
```

### Управление AI-ключами

```bash
# Сгенерировать ключ (показывается ОДИН раз!)
curl -X POST http://localhost:8080/api/ai-keys \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <JWT_TOKEN>" \
  -d '{"name": "Cursor MCP"}'

# Список ключей (без самих ключей)
curl http://localhost:8080/api/ai-keys \
  -H "Authorization: Bearer <JWT_TOKEN>"
```

#### Имя ключа в конфиге

Имя AI-ключа автоматически используется как JSON-ключ в MCP-конфиге. Slugify: кириллица → транслитерация, пробелы → дефисы, только латиница и цифры.

| Имя ключа | JSON-ключ в конфиге |
|-----------|---------------------|
| `Cursor MCP` | `"cursor-mcp"` |
| `Мой Ключ` | `"moy-klyuch"` |
| `test` | `"test"` |
| *(пустое)* | `"mcp-is"` |

Пример конфига для Claude Desktop с ключом "Cursor MCP":
```json
{
  "mcpServers": {
    "cursor-mcp": {
      "url": "https://mcp-is.ru:443/mcp",
      "headers": {
        "Authorization": "Bearer 59c213ef..."
      }
    }
  }
}
```

### MCP-запросы (требуется API-ключ)

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <AI_KEY>" \
  -d '{
    "jsonrpc": "2.0",
    "method": "tools/call",
    "id": 1,
    "params": {
      "name": "list_products",
      "arguments": {"page": 1, "per_page": 5}
    }
  }'
```

## Админ-панель

### Роли
| Роль | Права |
|------|-------|
| **super_admin** | Первый пользователь. Управляет всеми. Нельзя удалить/заблокировать/сменить роль кроме него самого |
| **admin** | Управляет user-ами. Не может удалить super_admin |
| **user** | Только свои магазины и ключи |

### Страницы
| Страница | URL | Доступ |
|----------|-----|--------|
| Пользователи | `/admin/users` | admin, super_admin |
| Просмотр | `/admin/users/:id` | admin, super_admin |
| Статистика | `/admin/stats` | admin, super_admin |
| Настройки сервера | `/admin/server` | admin, super_admin |
| ПДн | `/admin/pdn` | admin, super_admin |
| Бэкапы | `/admin/backup` | admin, super_admin |
| Почта | `/admin/email` | admin, super_admin |
| Страницы (PageTree) | `/content/admin/` | admin, super_admin |
| Ключи и доступы (PageTree) | `/content/admin/keys.html` | admin, super_admin |
| Дизайн (PageTree) | `/content/admin/theme.html` | super_admin (серверный 403 для admin) |
| SEO-файлы (PageTree) | `/content/admin/seo.html` | super_admin (серверный 403 для admin) |

### Настройки сервера

Суперадмин управляет доменом и HTTPS из web-интерфейса:

| Функция | Доступ | Описание |
|---------|--------|----------|
| Доменное имя | super_admin | Настраивает домен для nginx |
| HTTPS (Let's Encrypt) | super_admin | Включает/выключает SSL |
| Email для LE | super_admin | Email для уведомлений Let's Encrypt |
| Автообновление | super_admin | Галочка + интервал (14–60 дней) |
| Выпуск сертификата | admin, super_admin | Запрос на выпуск LE сертификата |
| Продление сертификата | admin, super_admin | Ручное продление |
| Статус сертификата | admin, super_admin | Тип, дата истечения, ошибки |

**Автообновление:** Go scheduler проверяет каждый час. При ошибке — повтор через 7 часов, максимум 10 попыток (~3 дня). Админы видят ошибки и могут нажать "Попробовать снова".

### Защита super_admin
- Нельзя удалить
- Нельзя заблокировать
- Нельзя изменить роль
- Только сам super_admin может менять свой пароль

## Смена и восстановление пароля

### Смена пароля
На странице `/settings` → блок "Смена пароля". Требуется текущий пароль.

### Восстановление пароля
1. На странице `/login` нажмите "Забыли пароль?"
2. Введите email
3. Получите ссылку для сброса (в логах сервера или по SMTP)
4. Задайте новый пароль

## SMTP (отправка писем)

Настройка в `.env` или в панели управления **Почта** (`/admin/email`, admin/super_admin) — без рестарта:

```env
SMTP_HOST=smtp.mail.ru
SMTP_PORT=465
SMTP_USER=user@mail.ru
SMTP_PASS=пароль-приложений   # mail.ru: НЕ основной пароль, см. docs/setup/EMAIL-DNS.md
SMTP_FROM=MCP IS <user@mail.ru>
```

- **DNS (SPF/DKIM/DMARC)** и **пароль приложений mail.ru** — `docs/setup/EMAIL-DNS.md`, проверка `./scripts/check-email-dns.sh`.
- **Шаблоны писем** — тема + тело (Quill/HTML/plain), переменные, preview, тест-письмо, сброс — там же в `/admin/email`.
- Без SMTP токены сброса логируются в консоль.

## REST API Эндпоинты

| Метод | Путь | Описание | Авторизация |
|-------|------|----------|-------------|
| POST | `/api/register` | Регистрация (если `REGISTRATION_ENABLED=true` или база пуста) | Нет |
| POST | `/api/login` | Вход | Нет |
| POST | `/api/forgot-password` | Запрос сброса пароля | Нет |
| POST | `/api/reset-password` | Сброс по токену | Нет |
| GET | `/install` | Установка приложения InSales | Нет |
| GET | `/uninstall` | Удаление приложения InSales | Нет |
| GET | `/app` | Страница приложения InSales | Нет |
| GET | `/autologin` | Автологин из InSales | Нет |
| POST | `/api/exchange-code` | Обмен one-time code на JWT | Нет |
| POST | `/api/change-password` | Смена пароля | JWT |
| POST | `/api/force-change-password` | Принудительная смена пароля (админ) | JWT |
| POST | `/api/verify-email` | Подтверждение e-mail кодом | Нет |
| POST | `/api/verify-email/resend` | Повторная отправка кода | Нет |
| POST | `/api/link-code/send` | Код привязки магазина InSales | Нет |
| POST | `/api/link-code/verify` | Проверка кода привязки | Нет |
| POST | `/api/shops` | Добавить магазин | JWT |
| POST | `/api/shops/link-pending` | Привязать магазин из InSales | JWT |
| POST | `/api/shops/test-connection` | Проверить ключ InSales | JWT |
| POST | `/api/shops/:id/check-access` | Проверить права ключа магазина (probe) | JWT |
| GET | `/api/shops` | Список магазинов | JWT |
| PUT | `/api/shops/:id` | Обновить магазин | JWT |
| DELETE | `/api/shops/:id` | Удалить магазин | JWT |
| POST | `/api/ai-keys` | Сгенерировать ключ | JWT |
| GET | `/api/ai-keys` | Список ключей | JWT |
| PUT | `/api/ai-keys/:id` | Обновить ключ (merge-patch: имя, политика, лимиты) | JWT |
| POST | `/api/ai-keys/:id/rotate` | Ротация ключа (новый raw-ключ) | JWT |
| GET | `/api/tool-meta` | Метаданные инструментов (для UI-редактора политики) | JWT |
| DELETE | `/api/ai-keys/:id` | Отозвать ключ | JWT |
| POST | `/api/admin/users` | Создать пользователя | JWT + admin |
| GET | `/api/admin/users` | Список пользователей | JWT + admin |
| GET | `/api/admin/users/:id` | Данные пользователя | JWT + admin |
| POST | `/api/admin/users/:id/impersonate` | Войти как пользователь | JWT + admin |
| POST | `/api/admin/stop-impersonate` | Выйти из имперсонации | JWT |
| PUT | `/api/admin/users/:id/role` | Изменить роль | JWT + super_admin |
| PUT | `/api/admin/users/:id/status` | Заблокировать | JWT + admin |
| DELETE | `/api/admin/users/:id` | Удалить пользователя | JWT + admin |
| GET | `/api/admin/stats` | Статистика | JWT + admin |
| GET | `/api/admin/pdn` | Настройки ПДн | JWT + admin |
| PUT | `/api/admin/pdn` | Обновить настройки ПДн | JWT + super_admin |
| GET | `/api/admin/pdn/log` | Журнал доступа к ПДн | JWT + admin |
| GET | `/api/admin/pdn/stats` | Статистика ПДн за сегодня | JWT + admin |
| GET | `/api/admin/pdn/jurisdictions` | Список юрисдикций ПДн | JWT + admin |
| GET | `/api/admin/server` | Настройки сервера | JWT + admin |
| PUT | `/api/admin/server` | Обновить настройки сервера | JWT + super_admin |
| POST | `/api/admin/server/cert-issue` | Выпустить SSL-сертификат | JWT + admin |
| POST | `/api/admin/server/cert-renew` | Продлить SSL-сертификат | JWT + admin |
| GET | `/api/admin/smtp/status` | Статус SMTP | JWT + admin |
| POST | `/api/admin/smtp/test` | Тестовое письмо | JWT + admin |
| GET | `/api/admin/smtp/settings` | Настройки SMTP | JWT + admin |
| PUT | `/api/admin/smtp/settings` | Обновить настройки SMTP | JWT + admin |
| GET | `/api/admin/email/templates` | Список шаблонов писем | JWT + admin |
| GET | `/api/admin/email/templates/:key` | Шаблон письма | JWT + admin |
| PUT | `/api/admin/email/templates/:key` | Сохранить шаблон | JWT + admin |
| POST | `/api/admin/email/templates/:key/reset` | Сбросить шаблон к умолчанию | JWT + admin |
| POST | `/api/admin/email/templates/:key/preview` | Превью шаблона | JWT + admin |
| POST | `/api/admin/email/templates/:key/test` | Тест шаблона | JWT + admin |
| GET | `/api/admin/backup` | Настройки бэкапов | JWT + admin |
| PUT | `/api/admin/backup` | Обновить настройки бэкапов | JWT + super_admin |
| GET | `/api/admin/backup/log` | Журнал бэкапов | JWT + admin |
| GET | `/api/admin/backup/incidents` | Инциденты бэкапов | JWT + admin |
| GET | `/api/admin/backup/status` | Текущий статус бэкапа | JWT + admin |
| POST | `/api/admin/backup/run` | Запустить бэкап | JWT + admin |
| GET | `/api/admin/backup/files` | Список файлов бэкапов | JWT + admin |
| POST | `/api/admin/backup/files/:name/verify` | Проверить целостность файла | JWT + admin |
| POST | `/api/admin/backup/restore` | Восстановление из бэкапа | JWT + super_admin |
| GET | `/api/admin/backup/restore/status` | Статус восстановления | JWT + admin |
| GET | `/api/mcp-client-types` | Типы MCP-клиентов | Нет |
| POST | `/mcp` | MCP-запросы | API Key |
| GET | `/mcp` | SSE-подключение | API Key |
| GET | `/health` | Проверка здоровья | Нет |
| GET | `/metrics` | Метрики Prometheus | Нет |

## Безопасность

- **Пароли пользователей** — хранятся в bcrypt
- **Пароли InSales** — зашифрованы AES-GCM (ключ из `ENCRYPTION_KEY`)
- **AI-ключи** — хранятся как SHA-256 хэши (сами ключи не хранятся)
- **JWT-токены** — используются для управления магазинами (срок 24 часа)
- **MCP-эндпоинты** — защищены API-ключами
- **ПДн (152-ФЗ)** — опциональное маскирование персональных данных (email, телефоны, ФИО) в ответах инструментов и CSV-выгрузках. Управляется тумблерами «Маскировка ПДн»/«Логирование доступа» в `/admin/pdn` (по умолчанию вкл) и флагами «ПДн» у магазина (принудительно включает защиту) и ИИ-ключа; обращения к ПДн пишутся в журнал `/api/admin/pdn/log`

## MCP контекст

При подключении AI-агента MCP сервер возвращает контекст магазина:

```json
{
  "serverInfo": {
    "name": "mcp-is",
    "shop": "Моя Аптека",
    "key": "Cursor MCP",
    "read_only": true
  }
}
```

При `tools/list` с read-only write-инструменты скрыты. По умолчанию возвращается core surface (49 tools, включая `search_insales_tools` / `call_insales_tool`); полный каталог — через catalog или `MCP_TOOLS_MODE=all`.

## Доступные команды

Нажмите "Команды" в списке магазинов чтобы увидеть доступные инструменты с описаниями:

| Режим | Команд | Описание |
|-------|--------|----------|
| core (default tools/list) | 49 | products/orders/clients/categories/collections/fields/pipelines/export + блог + `create/update/delete_product`, `add_image`, `update_variant`, `create/update_order`, `add_order_line` + discovery meta-tools |
| read-only catalog | 121 | все read-команды (list_*, get_*, export, pipeline) |
| read/write catalog | 282 | все команды включая create/update/delete + пайплайны |

## Пайплайн-инструменты

Композитные инструменты для частых сценариев — получите полную информацию за 1 вызов вместо 4-5:

| Инструмент | Что делает |
|------------|-----------|
| `search_product_details` | Поиск товара + кастомные поля + изображения |
| `order_full_details` | Заказ + клиент + адрес + позиции |
| `client_full_profile` | Клиент + последние заказы + бонусы |
| `product_catalog_search` | Поиск по каталогу с фильтрами |
| `collection_products` | Коллекция + все её товары |

## Примеры запросов

### Получить список товаров

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "method": "tools/call",
    "id": 1,
    "params": {
      "name": "list_products",
      "arguments": {"page": 1, "per_page": 5}
    }
  }'
```

### Получить заказ по ID

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "method": "tools/call",
    "id": 2,
    "params": {
      "name": "get_order",
      "arguments": {"order_id": "1523259105"}
    }
  }'
```

### Список доступных инструментов

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc": "2.0", "method": "tools/list", "id": 3}'
```

## Режимы доступа

### Только чтение

**Глобальный (наивысший приоритет):**
```env
MCP_READ_ONLY=true
```
Блокирует ВСЕ write-операции для ВСЕХ пользователей и магазинов.

**Per-shop (если глобальный НЕ установлен):**
При добавлении магазина через Web UI или API можно установить флаг "Только чтение". Этот флаг действует ТОЛЬКО для конкретного магазина — другие магазины и пользователи продолжают работать в обычном режиме.

### Полный доступ

```env
MCP_READ_ONLY=false
```

После изменения перезапустите контейнер:

```bash
docker compose up -d --force-recreate app
```

## Развёртывание на VDS

### Требования

- Ubuntu 24.04 LTS (или Debian/Fedora)
- Docker и Docker Compose v2
- 1 CPU / 256MB RAM (минимум)

### Быстрый старт

```bash
# Клонировать проект
git clone https://github.com/chubuk/mcp-is.git
cd mcp-is

# Настроить .env
cp .env.example .env
nano .env

# Запустить
docker compose up -d

# Проверить
curl -k https://YOUR_DOMAIN/health
```

### Автоматическое развёртывание (deploy.sh)

Скрипт `scripts/deploy.sh` автоматизирует все операции:

```bash
# Проверка системы (pre-flight)
./scripts/deploy.sh check

# Полная установка на чистый сервер
./scripts/deploy.sh install

# Обновление существующей установки
./scripts/deploy.sh update

# Ручной бэкап
./scripts/deploy.sh backup

# Проверка статуса
./scripts/deploy.sh status
```

### Автоматические бэкапы

Бэкапы настраиваются через панель управления (`/admin/backup`) или `.env`:

| Параметр | Описание | По умолчанию |
|----------|----------|--------------|
| `BACKUP_ENABLED` | Включить бэкапы | true |
| `BACKUP_METHOD` | pg_basebackup / pg_dump | pg_basebackup |
| `BACKUP_INTERVAL_HOURS` | Интервал (часов) | 24 |
| `BACKUP_RETENTION_DAYS` | Хранение файлов, журнала и инцидентов (дней) | 14 |

### CI/CD (GitHub Actions)

CI на push в main: lint + lint-infra (gixy/hadolint/trivy/eslint/stylelint/html-validate) → test → integration → lhci (Lighthouse CI, бюджеты perf/a11y/SEO) → сборка Docker-образов (app и nginx) и push в `ghcr.io`.

**Развёртывание — только вручную** (локальная сборка → `ghcr.io` → VDS), см. `.mimocode/skills/mcp-is-deploy/SKILL.md`. Автоматическое развёртывание удалено: **GitHub не хранит SSH-доступ к серверу** (Secrets `SERVER_HOST` / `SERVER_USER` / `SSH_KEY` не используются и не должны добавляться).

### Безопасность

| Мера | Описание |
|------|----------|
| **Пароли** | Генерируются автоматически deploy.sh, сохраняются в `/root/.mcp-is-credentials` |
| **Docker-сеть** | PostgreSQL доступен только из контейнера app (internal сеть) |
| **docker.sock** | App не имеет доступа к сокету Docker — только allowlist-прокси (dockerproxy): exec/run/stop/inspect для certbot и backup |
| **Порт 5432** | НЕ экспортирован на хост |
| **Rate limiting** | login: 5/min, API: 10/s, reset-password: 3/min, MCP: 300/min **на API-ключ** (burst 60, плавное замедление до 200, 429 при переполнении); щит от флуда 100/с на IP |
| **Блокировка файлов** | .env, .git, .sql, .log — 403 Forbidden |
| **Security headers** | HSTS, CSP, X-Frame-Options, Permissions-Policy |
| **Аутентификация** | JWT для API, API-ключи для MCP |
| **RBAC** | user, admin, super_admin роли |

### Systemd (опционально)

```ini
[Unit]
Description=MCP IS Server
After=network.target docker.service
Requires=docker.service

[Service]
Type=simple
WorkingDirectory=/opt/mcp-is
ExecStart=/usr/bin/docker compose up
ExecStop=/usr/bin/docker compose down
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
```

## Команды разработки

```bash
make build          # Собрать бинарник
make run            # Запустить локально
make test           # Запустить тесты
make test-integration  # storage+mcp тесты (нужен TEST_DB_URL на dev Postgres)
make restore-drill  # учение backup→verify→restore в одноразовом контейнере (не трогает рабочую и тестовую базы данных)
make lint           # golangci-lint + govulncheck (обязательно перед коммитом)
make lint-nginx     # entrypoint tests + nginx -t + gixy (при изменении web/nginx)
make lint-docker    # hadolint + trivy + docker compose config
make lint-frontend  # ESLint+no-unsanitized, stylelint, html-validate, retire (web/static)
make lint-all       # все проверки сразу
make docker-up      # Запустить в Docker
make docker-down    # Остановить Docker
make logs           # Смотреть логи
make clean          # Очистить собранные файлы
make deb            # Собрать .deb пакет
./scripts/ui-smoke.sh   # UI smoke: sticky чекбоксы + Quill (нужен локальный :8443)
```

Критерий готовности изменения (Definition of Done), Go-стандарты и правила UI — в [CONTRIBUTING.md](CONTRIBUTING.md).

## Веб-интерфейс

В проект встроен SPA-интерфейс для управления магазинами и ключами.

### Архитектура

```
Браузер → nginx (HTTPS) → статика (HTML/CSS/JS, shell SPA — bind-mount web/static)
                        → /api/* → Go API (REST: mcp-is + PageTree Admin/Agent API)
                        → /mcp   → Go API (MCP InSales)
                        → /api/agent/mcp → Go API (MCP PageTree)
```

### Страницы

| Страница | URL | Описание | Доступ |
|----------|-----|----------|--------|
| Вход | `/login` | Вход по email/phone/nickname | Все |
| Регистрация | `/register` | Создание аккаунта (только bootstrap или `REGISTRATION_ENABLED=true`) | Все |
| Панель | `/dashboard` | Обзор магазинов и ключей | Авторизованные |
| Магазины | `/shops` | Управление магазинами InSales | Авторизованные |
| AI-ключи | `/ai-keys` | Генерация и отзыв ключей | Авторизованные |
| Настройки | `/settings` | Профиль пользователя | Авторизованные |
| Пользователи | `/admin/users` | Управление пользователями (создание, удаление) | admin, super_admin |
| Просмотр | `/admin/users/:id` | Детали пользователя | admin, super_admin |
| Статистика | `/admin/stats` | Статистика системы | admin, super_admin |
| Сервер | `/admin/server` | Домен, HTTPS, сертификаты | admin, super_admin |
| ПДн | `/admin/pdn` | Защита персональных данных | admin, super_admin |
| Бэкапы | `/admin/backup` | Резервные копии | admin, super_admin |
| Почта | `/admin/email` | SMTP, шаблоны писем, тест | admin, super_admin |
| Страницы | `/content/admin/` | Редактор страниц и новостей PageTree | admin, super_admin |
| Ключи и доступы | `/content/admin/keys.html` | Ключи агентов `ptk_*` (pages/news/media/seo), конфиги MCP-клиентов | admin, super_admin |
| Дизайн | `/content/admin/theme.html` | Редактор темы PageTree (только super_admin) | super_admin |
| SEO-файлы | `/content/admin/seo.html` | Редактор `robots.txt` и `llms.txt` (override в DataDir, только super_admin) | super_admin |

### Технологии

- HTML + CSS + vanilla JS (без фреймворков)
- SPA-роутинг через History API
- JWT токены в localStorage
- HTTPS через Let's Encrypt (или самоподписанный для разработки)
- Адаптивный дизайн (мобильный/планшет/десктоп)

### Адаптивный дизайн

Интерфейс работает на всех устройствах:

| Устройство | Ширина | Особенности |
|------------|--------|-------------|
| Десктоп | > 1024px | Полный хедер с навигацией, 2-3 колонки в сетках |
| Планшет | 640–1024px | Компактный хедер, уменьшенные отступы |
| Мобильный | < 640px | Бургер-меню, 1 колонка, скроллируемые таблицы |

**Реализация:**
- CSS media queries для 3 breakpoints
- Бургер-меню для мобильной навигации
- Таблицы с горизонтальным скроллом (`.table-wrap`)
- Адаптивные сетки статистики (`.stats-grid`)
- Увеличенные touch-target для кнопок на мобильных

### Тесты JS

Откройте `web/static/test.html` в браузере для проверки JS-модулей.

## Тестирование

```bash
# Все тесты (включая integration с PostgreSQL)
go test ./... -tags=integration -v

# Только unit-тесты (без БД)
go test ./internal/auth/... ./internal/handlers/... -v

# Только integration-тесты
go test ./internal/storage/... -tags=integration -v
```

## Логирование

Сервер использует структурное JSON-логирование через `slog`. Пример вывода:

```json
{"time":"2026-06-29T11:44:24Z","level":"INFO","msg":"starting mcp-is server","port":"8080"}
{"time":"2026-06-29T11:44:24Z","level":"INFO","msg":"insales account configured","shop":"myshop.myinsales.ru"}
{"time":"2026-06-29T11:44:24Z","level":"INFO","msg":"mcp server mode","read_only":true}
```

Уровень логирования настраивается через `LOG_LEVEL` (debug, info, warn, error).

## Лицензия

[Business Source License 1.1 (BSL 1.1)](LICENSE) — **коммерческое использование проекта без согласия разработчика не разрешено.**

Что считается коммерческим использованием (в том числе):
- продажа продукта или оказание платных услуг на основе MCP IS (включая SaaS и «отдельный сервис» для клиентов);
- публикация платного приложения / расширения для InSales на базе этого кода;
- интеграция в коммерческий продукт, который продаётся или предлагается как услуга.

Разрешено без согласования: личное, учебное, исследовательское и тестовое использование.

Для коммерческого использования (включая коммерческую публикацию приложения в InSales) необходимо письменное соглашение с правообладателем: **Vladislav Chubuk &lt;chubuk@mail.ru&gt;**.

**Форк, имя и коммерция.** Копирование и модификация исходного кода (fork) разрешены условиями BSL 1.1. При этом:
- **коммерческое использование запрещено под любым именем** до даты смены лицензии (2030-01-01), в том числе после переименования продукта;
- **нельзя** выдавать свой продукт за **«MCP IS»** или использовать это имя/бренд без разрешения правообладателя (см. п.4 `LICENSE`);
- смена названия **не отменяет** условия BSL 1.1.

**Self-hosted и агентства.** Если агентство работает через наш хостинг по AI-ключу клиента — нарушений нет, дополнительного соглашения не нужно. Если нужно поднять собственный инстанс и обслуживать клиентов за деньги — это коммерческое использование, есть коммерческая лицензия: напишите **Vladislav Chubuk &lt;chubuk@mail.ru&gt;**.

**Версии и Change Date.** Change Date указана для каждой версии Licensed Work отдельно (сейчас для «MCP IS» — 2030-01-01). Уже опубликованной версии срок не переносится; новые мажорные релизы могут выходить под BSL с новой Change Date. Это стандартная практика BSL, а не обход обещания.

Через 4 года (с 2030-01-01) лицензия автоматически переходит в [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0) — после этого ограничение снимается.
