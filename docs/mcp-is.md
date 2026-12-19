# MCP IS — документация и возможности

MCP IS — MCP-сервер для интеграции ИИ-агентов с платформой InSales (товары, заказы, клиенты, блог, SEO) + веб-панель управления, ИИ-ключи, биллинг и контент-движок PageTree. Этот документ — карта документации: что где описано.

## Где какая документация

| Документ | Содержание |
|---|---|
| `README.md` | Обзор продукта, быстрый старт, лицензия (BSL 1.1) |
| `CHANGELOG.md` | История версий |
| `docs/setup/INSTALL.md` | Установка (Docker, .deb-пакет, переменные окружения) |
| `docs/setup/ARCHITECTURE.md` | Архитектура: сервисы, БД, схема контуров |
| `docs/setup/API.md` | HTTP API сервера: авторизация, ключи, админ-эндпоинты |
| `docs/setup/FAQ.md` | Частые вопросы |
| `docs/setup/INSALES-APP.md` | Установка как приложение InSales (app-mode, автологин) |
| `docs/setup/EMAIL-DNS.md` | Почта и DNS-настройки |
| `docs/api/openapi-mcp-is.yaml` | OpenAPI-спецификация HTTP API |
| `docs/api/insales-api-reference.md` | Справочник REST API InSales |
| `docs/mcp-acceptance-checklist.md` | Чеклист приёмки MCP-инструментов |
| `server.json` | Манифест MCP-сервера для реестров |
| `mcp-pagetree.md`, `api-pagetree.md` | Контент-движок PageTree: MCP и REST API (в репо `chubuk/pagetree`, см. ссылки ниже) |

## Возможности

### MCP-инструменты InSales
- **49 core-тулов** в `tools/list` по умолчанию (товары, заказы, клиенты, коллекции, блог, SEO, доп. поля); полный каталог (~287) — через `search_insales_tools` + `call_insales_tool` (progressive discovery).
- Экономия токенов: `list_products` / `list_pages` / `list_blog_posts` по умолчанию отдают summary (`summary: true`) без `description`/`images`/`content`/`body_html`; полный объект — `include_full` / `include_content` / `include_body` или `get_*`. `search_insales_tools` ограничен `limit` (по умолчанию 20), `store_info` компактен, детали — `include_details=true`.
- Протокол: **MCP 2026-07-28** (stateless, `server/discover`, `resultType`) через mcp-go v1.7.0; legacy `initialize` (2025-11-25) работает для старых клиентов. OAuth 2.0 Protected Resource Metadata — `/.well-known/oauth-protected-resource` (RFC 9728).
- Классы операций: чтение / запись / удаление — политика ключа может запрещать классы целиком.
- Загрузка картинок байтами (`image_data`), идемпотентность create-операций, фильтрация read-only ключей.

### ИИ-ключи и безопасность
- Ключ на привязан к одному магазину (`shop_id`); политика команд (read/write/delete), ротация, лимиты (50 на пользователя).
- Rate limiting `/mcp` — per-ключ; JWT-аутентификация панели управления; PDN-маскировка персональных данных в выгрузках.

### Биллинг и приложение InSales
- Блокировка доступа до оплаты подписки (RecurringApplicationCharge), установка и автологин в режиме приложения (app-mode), scopes карточки приложения.

### Контент-движок PageTree
- Страницы и новости сайта (`*.md` + sidecar `*.json`), редактор в панели управления («Страницы»), медиа, секции (`section.json`), меню, тема и SEO-файлы (`robots.txt`, `llms.txt`, `sitemap.xml`). Модуль — `github.com/chubuk/pagetree v0.5.11` (MCP-сервер модуля отдаёт `serverInfo.version = 0.5.11`).
- **SEO-файлы**: редактор `/content/admin/seo.html` (override в DataDir, бейджи источника, Сохранить/Сбросить) и Admin SEO API `/api/admin/content/seo/` (GET/PUT/DELETE, только super_admin, тело до 1 МБ). Публичные `/robots.txt` (дефолт с `Sitemap:` либо override) и `/llms.txt` (генерируется из контента либо override) — `Cache-Control: max-age=60`.
- **Публичный markdown**: `<link rel="alternate" type="text/markdown">` ведёт на рабочий адрес — `GET /pages/<path>.md` и `GET /news/<path>.md` отдают сырой markdown (`text/markdown; charset=utf-8`, `Cache-Control: max-age=60`, draft → 404); для главной alternate — `/pages/index.md`; у листингов разделов alternate-ссылки нет.
- Доступ агентов: REST `/api/agent/v1/` (страницы, новости, медиа, секции `GET/PUT /section/{path}`, SEO `/seo/{name}`, unified read страницы без расширения → `{path, url, markdown, meta}`, DELETE `?path=`/по сегменту) и MCP `/api/agent/mcp` (18 инструментов, включая `get_section`/`save_section`, `get_seo_file`/`save_seo_file`/`reset_seo_file`), Bearer `ptk_*`. Управление ключами — страница «Ключи и доступы»: 4 области политики (`pages`/`news`/`media`/`seo` × `r`/`rw`/`w`/`none`, пусто ≡ `none`, старые ключи без `seo` валидны и к SEO-файлам не допускаются), path-скоуп `paths`.
- Лимиты агентского контура: 10 req/s на ключ (burst 30), загрузки — 20/min (burst 20), JSON-тело Agent REST до 2 МБ → `413`, `/upload` до 20 МБ; `DeletePage`/`RenamePage` — только `.md` с честными ошибками удаления.
- **Главная сайта** — `content/pages/index.md` (рендер `GET /` с canonical/og:url = `/`). Нет файла или pagetree выключен → nginx отдаёт SPA-shell (фолбэк). Страницы ошибок: 404/500 — из `content/pages/404.md`/`500.md`, 502/504 — статические страницы nginx-образа (приложение недоступно рендерить).
- **Дизайн-система**: тема PageTree (`content/theme/`) — шаблоны + токены `tokens.css` (`:root` + `prefers-color-scheme: dark`, токен `--placeholder-fg`), общий shell `shell.css` для сайта и панели управления, публичный контент — `main.css`. Вся админ-статика (редактор страниц, ключи, редактор темы) и SPA темизированы токенами: тёмная/светлая темы поддержаны во всех полях, редакторах (Vditor следует `data-theme`, Quill — через dark-оверрайды `.ql-snow.ql-toolbar` в `style.css`). Редактор — вкладка «Дизайн» (`/content/admin/theme.html`, только super_admin); ассеты — `/theme/assets/` (ETag + revalidate). Навигация публичного сайта — из меню (`menu:true`, подпись `menu_title`), один пункт «Блог» и выпадающее «Ещё ▾» при >6 пунктов. Админ-shell: бургер-меню ≤1024px (dropdown поверх контента, высота шапки не меняется), футер с переключателем темы на всех админ-страницах.
- **Обратная ссылка InSales**: `GET /api/me` возвращает `insales_shop_host` для insales-пользователей (связь через `app_installs.user_id`; `last_autologin_at` = магазин последнего входа, при имперсонации — последний связанный по `updated_at`). SPA показывает в подвале ссылку «Магазин InSales» → `https://<host>/admin`; обычным пользователям ссылка не показывается (требование приёмки InSales «Кнопка перехода в БО магазина»). «Выйти» insales-пользователя возвращает в этот БО; при имперсонации — старое поведение (вход админа в mcp-is).
- Подробно: [REST API PageTree](https://github.com/chubuk/pagetree/blob/main/docs/api-pagetree.md), [MCP API PageTree](https://github.com/chubuk/pagetree/blob/main/docs/mcp-pagetree.md).

### Эксплуатация
- Резервное копирование/восстановление (backup.sh, pg_basebackup), метрики Prometheus `/metrics`, health `/health`.
- Развёртывание: Docker-образы (app, nginx, db, socket-proxy), ghcr.io; статика веба — volume, не в образе.

## Быстрые ссылки

- Публичный сайт и панель управления: `/` (SPA), `/content/admin/` (редактор страниц), `/content/admin/keys.html` (ключи PageTree), `/content/admin/theme.html` (дизайн), `/content/admin/seo.html` (SEO-файлы)
- Agent API PageTree: `/api/agent/v1/` (REST), `/api/agent/mcp` (MCP); Admin SEO API: `/api/admin/content/seo/` (super_admin)
- Файлы темы: `/theme/assets/css/tokens.css`, `shell.css`, `main.css`
- MCP-эндпоинт InSales: `/mcp`; PageTree: `/api/agent/mcp`
- Здоровье сервиса: `GET /health`
