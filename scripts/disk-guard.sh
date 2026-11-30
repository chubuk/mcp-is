#!/usr/bin/env bash
# disk-guard.sh — сторож диска для MCP-IS
#
# Запускается по cron от root раз в час. При переполнении диска СНАЧАЛА чистит
# безопасный мусор, и только если не помогло — шлёт письмо.
# Намеренно не зависит ни от БД, ни от приложения: оба могут быть мертвы
# именно в том сценарии, от которого сторож защищает.
#
# Usage:
#   ./scripts/disk-guard.sh
#
# Environment (/etc/mcp-is-alert.env, mode 600):
#   SMTP_HOST SMTP_PORT SMTP_USER SMTP_PASS SMTP_FROM ALERT_EMAIL
#   DISK_GUARD_THRESHOLD    Порог занятости / в % (default: 85)
#   ALERT_COOLDOWN_HOURS    Не чаще одного письма в N часов (default: 6)
#   DISK_GUARD_DRY_RUN=1    Только показать, что было бы сделано

set -uo pipefail

THRESHOLD="${DISK_GUARD_THRESHOLD:-85}"
COOLDOWN_HOURS="${ALERT_COOLDOWN_HOURS:-6}"
ALERT_ENV="${ALERT_ENV:-/etc/mcp-is-alert.env}"
STATE_DIR="/var/lib/mcp-is-alert"
LAST_ALERT="${STATE_DIR}/last"
LOG="${DISK_GUARD_LOG:-/var/log/mcp-is-guard.log}"
DRY_RUN="${DISK_GUARD_DRY_RUN:-0}"

log() { printf '%s %s\n' "$(date -Is)" "$*" >>"$LOG" 2>/dev/null; }

disk_pct() { df -P / | awk 'NR==2 { gsub(/%/, "", $5); print $5 }'; }

db_health() {
    docker inspect -f '{{.State.Health.Status}}' mcp_is_db 2>/dev/null || echo "unknown"
}

# Безопасная утилизация: только то, что не используется ни одним контейнером.
reclaim() {
    log "reclaim: старт (диск ${1}%)"
    if [[ "$DRY_RUN" == "1" ]]; then
        echo "DRY RUN: docker image prune -f; docker builder prune -f --filter until=168h;" \
             "journalctl --vacuum-size=200M; apt-get clean; truncate apport.log btmp"
        return 0
    fi
    docker image prune -f >/dev/null 2>&1 || true
    docker builder prune -f --filter until=168h >/dev/null 2>&1 || true
    journalctl --vacuum-size=200M >/dev/null 2>&1 || true
    apt-get clean >/dev/null 2>&1 || true
    : >/var/log/apport.log 2>/dev/null || true
    : >/var/log/btmp 2>/dev/null || true
    log "reclaim: готово (диск $(disk_pct)%)"
}

# Анти-спам по файлу-отметке, а не по БД: БД может быть недоступна.
alert_allowed() {
    [[ -f "$LAST_ALERT" ]] || return 0
    local last now
    last=$(date -r "$LAST_ALERT" +%s 2>/dev/null) || return 0
    now=$(date +%s)
    (( now - last >= COOLDOWN_HOURS * 3600 ))
}

send_alert() {
    local subject="$1" body="$2"

    if [[ "$DRY_RUN" == "1" ]]; then
        echo "DRY RUN: письмо «${subject}» → ${ALERT_EMAIL:-<не настроен>}"
        return 0
    fi

    if [[ ! -f "$ALERT_ENV" ]]; then
        log "alert: нет ${ALERT_ENV}, письмо не отправлено"
        return 1
    fi
    # shellcheck disable=SC1090
    set -a; source "$ALERT_ENV"; set +a

    if [[ -z "${SMTP_HOST:-}" || -z "${ALERT_EMAIL:-}" ]]; then
        log "alert: SMTP_HOST/ALERT_EMAIL не заданы, письмо не отправлено"
        return 1
    fi

    local tmp
    tmp=$(mktemp)
    {
        printf 'To: %s\n' "$ALERT_EMAIL"
        printf 'From: %s\n' "${SMTP_FROM:-$SMTP_USER}"
        printf 'Subject: =?UTF-8?B?%s?=\n' "$(printf '%s' "$subject" | base64 -w0)"
        printf 'Date: %s\n' "$(date -R)"
        printf 'MIME-Version: 1.0\nContent-Type: text/plain; charset=UTF-8\n\n'
        printf '%s\n' "$body"
    } >"$tmp"

    if curl -sS --url "smtps://${SMTP_HOST}:${SMTP_PORT:-465}" \
            --user "${SMTP_USER}:${SMTP_PASS}" \
            --mail-from "${SMTP_FROM:-$SMTP_USER}" \
            --mail-rcpt "$ALERT_EMAIL" \
            --upload-file "$tmp" >>"$LOG" 2>&1; then
        mkdir -p "$STATE_DIR" && touch "$LAST_ALERT"
        log "alert: письмо отправлено на ${ALERT_EMAIL}: ${subject}"
        rm -f "$tmp"
        return 0
    fi

    rm -f "$tmp"
    log "alert: отправка не удалась"
    return 1
}

main() {
    local pct health problems=() body=""
    pct=$(disk_pct)
    health=$(db_health)

    if [[ "$pct" -ge "$THRESHOLD" ]]; then
        reclaim "$pct"
        pct=$(disk_pct)
        [[ "$pct" -ge "$THRESHOLD" ]] && problems+=("Диск / занят на ${pct}% (порог ${THRESHOLD}%), автоочистка не помогла")
    fi
    if [[ "$health" != "healthy" ]]; then
        problems+=("Контейнер mcp_is_db: состояние ${health}")
    fi

    [[ ${#problems[@]} -eq 0 ]] && exit 0

    if ! alert_allowed; then
        log "alert: подавлено кулдауном (${COOLDOWN_HOURS}ч): ${problems[*]}"
        exit 0
    fi

    body="Хост: $(hostname) ($(date -Is))
$(printf ' - %s\n' "${problems[@]}")

Диск: $(df -h / | awk 'NR==2 {print $3" занято из "$2", свободно "$4}')

Что уже сделано автоматически: docker image prune, docker builder prune (старше 168ч),
journalctl vacuum до 200 МБ, apt-get clean, обнулены apport.log и btmp.

Если письмо повторяется — смотреть: docker system df, du -xh /var | sort -h | tail"
    send_alert "[MCP-IS] диск ${pct}% / db ${health}" "$body"
}

main "$@"
