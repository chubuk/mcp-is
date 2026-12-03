# MCP IS — документация и возможности

MCP IS — MCP-сервер для интеграции ИИ-агентов с платформой InSales (товары, заказы, клиенты, блог, SEO) + веб-админка, ИИ-ключи, биллинг и контент-движок PageTree. Этот документ — карта документации: что где описано.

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
- Rate limiting `/mcp` — per-ключ; JWT-аутентификация админки; PDN-маскировка персональных данных в выгрузках.

### Биллинг и приложение InSales
- Биллинг-гейт (RecurringApplicationCharge), app-mode установка/автологин, scopes карточки приложения.

### Контент-движок PageTree
- Страницы и новости сайта (`*.md` + sidecar `*.json`), редактор в админке («Страницы»), медиа, SEO, меню.
- Доступ агентов: REST `/api/agent/v1/` и MCP `/api/agent/mcp` (Bearer `ptk_*`), управление ключами — страница «Ключи и доступы».
- **Главная сайта** — `content/pages/index.md` (рендер `GET /` с canonical/og:url = `/`). Нет файла или pagetree выключен → nginx отдаёт SPA-shell (фолбэк). Страницы ошибок: 404/500 — из `content/pages/404.md`/`500.md`, 502/504 — статические страницы nginx-образа (приложение недоступно рендерить).
- **Дизайн-система**: тема PageTree (`content/theme/`) — шаблоны + токены `tokens.css` (`:root` + `prefers-color-scheme: dark`, токен `--placeholder-fg`), общий shell `shell.css` для сайта и админки, публичный контент — `main.css`. Вся админ-статика (редактор страниц, ключи, редактор темы) и SPA темизированы токенами: тёмная/светлая темы поддержаны во всех полях, редакторах (Vditor следует `data-theme`, Quill — через dark-оверрайды `.ql-snow.ql-toolbar` в `style.css`). Редактор — вкладка «Дизайн» (`/content/admin/theme.html`, только super_admin); ассеты — `/theme/assets/` (ETag + revalidate). Навигация публичного сайта — из меню (`menu:true`, подпись `menu_title`), один пункт «Блог» и выпадающее «Ещё ▾» при >6 пунктов. Админ-shell: бургер-меню ≤1024px (dropdown поверх контента, высота шапки не меняется), футер с переключателем темы на всех админ-страницах.
- **Обратная ссылка InSales**: `GET /api/me` возвращает `insales_shop_host` для insales-пользователей (связь через `app_installs.user_id`; `last_autologin_at` = магазин последнего входа, при имперсонации — последний связанный по `updated_at`). SPA показывает в подвале ссылку «Магазин InSales» → `https://<host>/admin`; обычным пользователям ссылка не показывается (требование приёмки InSales «Кнопка перехода в БО магазина»). «Выйти» insales-пользователя возвращает в этот БО; при имперсонации — старое поведение (вход админа в mcp-is).
- Подробно: [REST API PageTree](https://mcp-is.ru/pages/docs/api-pagetree), [MCP API PageTree](https://mcp-is.ru/pages/docs/mcp-pagetree).

### Эксплуатация
- Резервное копирование/восстановление (backup.sh, pg_basebackup), метрики Prometheus `/metrics`, health `/health`.
- Деплой: Docker-образы (app, nginx, db, socket-proxy), ghcr.io; статика веба — volume, не в образе.

## Быстрые ссылки

- Публичный сайт и админка: `/` (SPA), `/content/admin/` (редактор страниц), `/content/admin/keys.html` (ключи PageTree), `/content/admin/theme.html` (дизайн)
- Файлы темы: `/theme/assets/css/tokens.css`, `shell.css`, `main.css`
- MCP-эндпоинт InSales: `/mcp`; PageTree: `/api/agent/mcp`
- Здоровье сервиса: `GET /health`
