# MCP IS — Решение проблем

## Docker

### Контейнер не запускается

**Симптом:** `docker compose up` выдаёт ошибку

**Решение:**
```bash
# Проверить Docker
docker --version
docker compose version

# Проверить порты
sudo lsof -i :80
sudo lsof -i :443
sudo lsof -i :5432

# Если порт занят — измените в .env:
# NGINX_HTTP_PORT=8888
# NGINX_HTTPS_PORT=8443
```

### Nginx показывает "unhealthy"

**Симптом:** `docker compose ps` показывает `unhealthy` для nginx

**Причина:** Healthcheck проверяет HTTP на порту 80, но nginx перенаправляет на 443. Это нормально для dev-окружения.

**Решение:** Игнорировать для dev. Для production настройте SSL.

### Диск заполнен: Postgres в цикле recovery

**Симптом:** API отвечает 5xx, `docker compose ps` показывает `db (unhealthy)`, в `docker logs mcp_is_db`
повторяется:

```
PANIC:  could not write to file "pg_logical/replorigin_checkpoint.tmp": No space left on device
LOG:    all server processes terminated; reinitializing
```

Сайт при этом может отдавать 200 — статику раздаёт nginx, он не зависит от БД.

**Причина:** файловая система на 100% (`df -h /`). Postgres не может писать WAL и не выходит из recovery.
Типовая причина на 12-гиговом VDS — накопленные образы Docker: каждый `docker load`/`compose up --build`
перевешивает `:latest`, а предыдущий образ остаётся без тега (~150 МБ за развёртывание, ~6 ГБ за месяцы).

**Решение:**
```bash
df -h /                      # сколько свободно
docker system df             # кто занял: образы/кэш/тома
docker image prune -f        # удалить образы без тегов (используемые не трогает)
docker builder prune -f --filter until=168h
journalctl --vacuum-size=200M
apt-get clean
: > /var/log/apport.log; : > /var/log/btmp
docker compose restart db    # после освобождения места — выйти из recovery
docker compose logs --tail=20 db   # ждём "database system is ready to accept connections"
curl -s https://<домен>/health
```
Проверить, что БД вышла из recovery и таблицы читаются:
`docker exec mcp_is_db psql -U admin -d mcp_is -c '\dt'`.

**Профилактика:** `/opt/mcp-is/scripts/disk-guard.sh` (cron в `/etc/cron.d/mcp-is-guard`, раз в час) —
при занятости выше 85% сам выполняет перечисленную очистку и, если не помогло, пишет на `ALERT_EMAIL`
из `/etc/mcp-is-alert.env` (mode 600). Он же сообщает, если `mcp_is_db` не `healthy`. Ставится
автоматически из `scripts/deploy.sh` (`install_disk_guard`). Лог: `/var/log/mcp-is-guard.log`.

## Авторизация

### Ошибка "invalid API key"

**Причина:** Ключ невалидный или отозван.

**Решение:**
1. Проверьте что ключ скопирован полностью
2. Проверьте что ключ не отозван в AI-ключи
3. Формат заголовка: `Authorization: Bearer <ключ>`

### Ошибка "missing token"

**Причина:** Не передан JWT-токен.

**Решение:**
```bash
# Получить токен
TOKEN=$(curl -s -X POST http://localhost:8080/api/login \
  -H "Content-Type: application/json" \
  -d '{"login": "admin@mcp-is.local", "password": "Admin123"}' | \
  python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
```

## MCP

### AI не видит инструменты

**Причины:**
1. Сервер не запущен
2. Неверный URL
3. Невалидный API-ключ

**Решение:**
```bash
# Проверить сервер
curl http://localhost:8080/health

# Проверить MCP
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <ключ>" \
  -d '{"jsonrpc":"2.0","method":"tools/list","id":1}'
```

### AI получает ошибку "shop not found"

**Причина:** Не добавлен магазин или неверный ключ.

**Решение:**
1. Добавьте магазин в Web UI
2. Проверьте что магазин привязан к пользователю
3. Убедитесь что используется правильный AI-ключ

## База данных

### Ошибка "connection refused"

**Решение:**
```bash
# Проверить контейнер БД
docker compose ps db

# Проверить логи
docker compose logs db

# Перезапустить
docker compose restart db
```

### Как сбросить пароль admin

```bash
# Сгенерировать хэш
HASH=$(go run -e - <<'EOF'
package main
import ("fmt"; "golang.org/x/crypto/bcrypt")
func main() {
    h, _ := bcrypt.GenerateFromPassword([]byte("newpassword"), bcrypt.DefaultCost)
    fmt.Print(string(h))
}
EOF
)

# Обновить в БД
docker exec mcp_is_db psql -U admin -d mcp_is \
  -c "UPDATE users SET password_hash = '$HASH' WHERE nickname = 'admin';"
```

## Панель управления / дизайн

### В редакторе дизайна превью: «заблокирован… ERR_BLOCKED_BY_CSP»

CSP блокирует iframe с превью сайта. В `web/nginx/snippets/security-headers.conf` должно быть `frame-src 'self'` (не `'none'`). После правки пересобрать образ nginx и перезапустить контейнер `nginx`. Same-origin превью разрешено, кросс-доменные iframe — нет.

## HTTPS

### Ошибка TLS "certificate has expired"

**Решение:**
1. Web UI → Сервер → Продлить сертификат
2. Или: `docker exec mcp_is_nginx certbot renew`

### Let's Encrypt не работает на localhost

**Нормально.** Let's Encrypt требует публичный домен. На localhost используется self-signed сертификат.

### Продление Let's Encrypt «висит» несколько минут

**Нормально.** certbot в неинтерактивном режиме делает случайную паузу до ~5 минут. Для ручного/скриптового продления используйте `--no-random-sleep-on-renew`:

```bash
docker exec mcp_is_nginx certbot renew --no-random-sleep-on-renew --non-interactive
```

## Бэкапы

### Кнопка «Бэкап сейчас» → "backup failed" / exit 127

Скрипту нужен `bash` в app-контейнере (образы до v0.4.5 bash не содержали). Обновите образ до актуального.

### Бэкапы не выполняются по расписанию, «Нагрузка слишком высокая»

Порог `BACKUP_MAX_LOAD_PCT` считается в % от ядер: на 1-ядерном сервере 50% = load 0.5. Если фоновая нагрузка машины выше порога, бэкап будет откладываться каждую ночь. Поднимите порог в панели управления (например, 150) или посмотрите лог: `/var/log/mcp-is-backup.log`.

### Permission denied при записи в /opt/mcp-is/backups

Каталог должен принадлежать appuser (uid 1001):

```bash
chown -R 1001:1001 /opt/mcp-is/backups
```

### Восстановление из бэкапа

См. INSTALL.md → «Восстановление из бэкапа». Restore выполняется **с хоста**:
`/opt/mcp-is/scripts/backup.sh --restore <файл>` или из панели управления (раздел «Бэкапы», super_admin).

### Битый бэкап / «Нет доступа в панель управления» после восстановления

1. Проверьте целостность файла заранее: `backup.sh --verify <файл>` → `readable|corrupt`.
   Повреждённый архив (оборванная копия, битый диск) отклоняется на первом шаге — БД не трогается.
2. Если восстановление уже началось и пошло не так: `cat /opt/mcp-is/backups/restore_status.json`.
   `restored-previous` = автоматический откат выполнен, БД в исходном состоянии.
3. `FATAL` — см. INSTALL.md → «Если восстановление не удалось» (откат вручную из
   `pre_restore_*.sql.gz`, битый PGDATA отодвинут в `data.bad-<timestamp>`).

## Доступ к базе данных

### PostgreSQL не доступен снаружи (port 5432)

**Нормально.** PostgreSQL intentionally не экспортирован на хост для безопасности.

**Доступ к БД:**

```bash
# Через Docker exec
docker compose exec db psql -U admin -d mcp_is

# С паролем
PGASSWORD=$(grep DB_PASSWORD .env | cut -d= -f2) docker compose exec db psql -U admin -d mcp_is
```

### Ошибка "connection refused" при подключении к БД

**Причина:** PostgreSQL контейнер не запущен или не healthy.

**Решение:**
```bash
docker compose ps
docker compose logs db --tail=20
docker compose restart db
```

### Ошибка "password authentication failed"

**Причина:** Неверный пароль в DB_URL или .env.

**Решение:**
```bash
# Проверить пароль в .env
grep DB_PASSWORD .env

# Проверить переменную в контейнере
docker compose exec db env | grep POSTGRES
```

## Логи

```bash
# Все логи
docker compose logs -f

# Только ошибки
docker compose logs -f --since 10m app

# Последние 100 строк
docker compose logs --tail=100 app
```
