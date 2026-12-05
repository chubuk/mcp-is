package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type contextKey string

const (
	UserIDKey               contextKey = "user_id"
	NicknameKey             contextKey = "nickname"
	RoleKey                 contextKey = "role"
	ShopIDKey               contextKey = "shop_id"
	KeyNameKey              contextKey = "key_name"
	KeyIDKey                contextKey = "key_id"
	KeyPDNKey               contextKey = "ai_key_pdn_enabled"
	RequestIDKey            contextKey = "request_id"
	ImpersonatorIDKey       contextKey = "impersonator_id"
	ConnectionNameKey       contextKey = "connection_name"
	ShopNameKey             contextKey = "ai_shop_name"
	ShopURLKey              contextKey = "ai_shop_url"
	CapabilitiesJSONKey     contextKey = "capabilities_json"      // raw JSON снимка прав магазина
	CommandPolicyJSONKey    contextKey = "command_policy_json"    // raw JSON политики ИИ-ключа
	SettingsSnapshotJSONKey contextKey = "settings_snapshot_json" // raw JSON снимка «Настроек товаров» (динамические схемы доп. полей)
	ShopReadOnlyKey         contextKey = "shop_read_only"         // is_read_only магазина (для toolFilter/диспетчера)
	ShopDeleteDeniedKey     contextKey = "shop_delete_denied"     // is_delete_denied магазина
	ShopPDNEnabledKey       contextKey = "shop_pdn_enabled"       // shops.pdn_enabled || plans.pdn_lock — принудительная защита ПДн
	InSalesIDKey            contextKey = "insales_id"             // app_installs.insales_id магазина (якорь счётчиков/триала)
	PlanLimitKey            contextKey = "plan_limit"             // plans.monthly_limit текущего тарифа (int64; 0 = безлимит)
	PlanMaxAIKeysKey        contextKey = "plan_max_ai_keys"       // plans.max_ai_keys тарифа (int64; 0 = безлимит)
	PlanAllowedToolsKey     contextKey = "plan_allowed_tools"     // plans.allowed_tools (CSV с токенами group:/class:; '' = все)
	ShopBillingStatusKey    contextKey = "shop_billing_status"    // cached billing_status строки shops
	BillingUntilKey         contextKey = "shop_billing_until"     // cached billing_until строки shops (*time.Time)
	OverageUsedKey          contextKey = "shop_overage_used"      // 'YYYY-MM' последнего использования переполосы
	CleanMonthsKey          contextKey = "shop_clean_months"      // подряд чистых оплаченных месяцев (int)
	TrialUntilKey           contextKey = "shop_trial_until"       // shops.trial_until — активный триал = полный функционал
	UserBillingExemptKey    contextKey = "user_billing_exempt"    // users.billing_exempt — оплата не требуется (компед)
)

var (
	lastKeyUpdate   = make(map[string]time.Time)
	lastKeyUpdateMu sync.Mutex
)

// authSelectSQL — SQL авторизации MCP-ключа: ключ → shop → тариф (plan_id или
// дефолтный) → установка (insales_id). Вынесен в константу, чтобы integration-тест
// выполнял ровно тот же запрос, что и middleware (нулевой дрейф).
const authSelectSQL = `SELECT k.id, k.user_id, COALESCE(k.name,''), k.pdn_enabled, COALESCE(k.shop_id::text,''),
				       COALESCE(k.connection_name,''), COALESCE(s.name,''), COALESCE(s.shop_url,''),
				       COALESCE(s.capabilities,''), COALESCE(k.command_policy,''),
				       COALESCE(s.is_read_only,false), COALESCE(s.is_delete_denied,false), COALESCE(s.pdn_enabled,false),
				       COALESCE(s.settings_snapshot,''),
				       COALESCE(p.monthly_limit,0), COALESCE(p.max_ai_keys,0), COALESCE(p.pdn_lock,false), COALESCE(p.allowed_tools,''),
				       COALESCE(s.billing_status,'active'), s.billing_until,
				       COALESCE(s.overage_used,''), COALESCE(s.clean_months,0),
				       COALESCE(ai.insales_id,''), s.trial_until, COALESCE(u.billing_exempt,false)
				 FROM ai_keys k LEFT JOIN shops s ON s.id = k.shop_id
				 LEFT JOIN users u ON u.id = k.user_id
				 LEFT JOIN plans p ON p.id = COALESCE(s.plan_id, (SELECT id FROM plans WHERE is_default ORDER BY sort_order LIMIT 1))
				 LEFT JOIN LATERAL (SELECT ai.insales_id FROM app_installs ai WHERE ai.shop_id = s.id AND ai.status='installed' LIMIT 1) ai ON true
				 WHERE k.key_hash = $1 AND COALESCE(u.is_active, TRUE)`

func shouldUpdateLastUsed(keyID string) bool {
	lastKeyUpdateMu.Lock()
	defer lastKeyUpdateMu.Unlock()

	// Cleanup entries older than 10 minutes periodically
	if len(lastKeyUpdate) > 1000 {
		now := time.Now()
		for k, v := range lastKeyUpdate {
			if now.Sub(v) > 10*time.Minute {
				delete(lastKeyUpdate, k)
			}
		}
	}

	last, exists := lastKeyUpdate[keyID]
	if !exists {
		lastKeyUpdate[keyID] = time.Now()
		return true
	}
	if time.Since(last) > 5*time.Minute {
		lastKeyUpdate[keyID] = time.Now()
		return true
	}
	return false
}

func Chain(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}

func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		// Клиентский ID валидируем: без ограничения в логи/заголовок попадает
		// что угодно (спойлинг логов, раздувание записей).
		if !validRequestID(id) {
			b := make([]byte, 16)
			rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), RequestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
		default:
			return false
		}
	}
	return true
}

// resourceMetadataURL — RFC 9728-метаданные ресурса: подставляются в challenge,
// чтобы клиент мог отличить «нужен токен» от «нужна регистрация».
var resourceMetadataURL string

// SetResourceMetadataURL включает ссылку на protected-resource-metadata
// в WWW-Authenticate (устанавливается из main при старте).
func SetResourceMetadataURL(u string) { resourceMetadataURL = u }

// writeAuthError — JSON-ответ об ошибке аутентификации/авторизации.
// 401 несёт WWW-Authenticate: HTTP-auth клиенты (и MCP-спека) ожидают
// challenge, а http.Error давал text/plain без заголовка.
func writeAuthError(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	if status == http.StatusUnauthorized {
		challenge := `Bearer realm="mcp-is"`
		if resourceMetadataURL != "" {
			challenge += `, resource_metadata="` + resourceMetadataURL + `"`
		}
		w.Header().Set("WWW-Authenticate", challenge)
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered", "error", rec, "path", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"internal error"}`))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// NoStoreMiddleware marks responses as non-cacheable (JWT/API payloads are sensitive).
func NoStoreMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func CORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			allowed := false
			for _, o := range allowedOrigins {
				if o == "*" || o == origin {
					allowed = true
					break
				}
			}

			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
			w.Header().Set("Access-Control-Max-Age", "86400")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// UserChecker сверяет токен с состоянием пользователя в БД: возвращает
// текущий token_version и is_active. Определён здесь (на_consumere), реализация —
// замыкание над pgxpool в main.
type UserChecker func(ctx context.Context, userID string) (ver int, active bool, err error)

func JWTMiddleware(jwtMgr *JWTManager, checkUser UserChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tokenStr := ""
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
			}

			if tokenStr == "" {
				writeAuthError(w, http.StatusUnauthorized, `{"error":"missing token"}`)
				return
			}

			claims, err := jwtMgr.ValidateToken(tokenStr)
			if err != nil {
				writeAuthError(w, http.StatusUnauthorized, `{"error":"invalid token"}`)
				return
			}

			// Отзыв: токен старее token_version (смена пароля) либо пользователь
			// заблокирован — 401, независимо от срока подписи.
			ver, active, err := checkUser(r.Context(), claims.UserID)
			if err != nil || !active || ver != claims.Ver {
				writeAuthError(w, http.StatusUnauthorized, `{"error":"invalid token"}`)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
			ctx = context.WithValue(ctx, NicknameKey, claims.Nickname)
			ctx = context.WithValue(ctx, RoleKey, claims.Role)
			if claims.ImpersonatorID != "" {
				ctx = context.WithValue(ctx, ImpersonatorIDKey, claims.ImpersonatorID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool)
	for _, r := range roles {
		allowed[r] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(RoleKey).(string)
			if role == "" || !allowed[role] {
				writeAuthError(w, http.StatusForbidden, `{"error":"insufficient permissions"}`)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func APIKeyMiddleware(db *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			apiKey := ""
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				apiKey = strings.TrimPrefix(authHeader, "Bearer ")
			}
			if apiKey == "" {
				apiKey = r.Header.Get("X-API-Key")
			}

			if apiKey == "" {
				writeAuthError(w, http.StatusUnauthorized, `{"error":"missing API key"}`)
				return
			}

			keyHash := HashAPIKey(apiKey)

			var userID, keyID, keyName, shopID, connName, shopName, shopURL, capsJSON, policyJSON, settingsJSON string
			var aiKeyPDN, shopReadOnly, shopDeleteDenied, shopPDN, planPDNLock bool
			var planLimit, planMaxKeys, cleanMonths int64
			var allowedTools, billingStatus, overageUsed, insalesID string
			var billingUntil, trialUntil *time.Time
			var userBillingExempt bool
			err := db.QueryRow(r.Context(), authSelectSQL, keyHash).Scan(&keyID, &userID, &keyName, &aiKeyPDN, &shopID, &connName, &shopName, &shopURL, &capsJSON, &policyJSON, &shopReadOnly, &shopDeleteDenied, &shopPDN, &settingsJSON,
				&planLimit, &planMaxKeys, &planPDNLock, &allowedTools, &billingStatus, &billingUntil, &overageUsed, &cleanMonths, &insalesID, &trialUntil, &userBillingExempt)

			if err != nil {
				slog.Warn("invalid api key", "hash", keyHash[:8]+"...")
				writeAuthError(w, http.StatusUnauthorized, `{"error":"invalid API key"}`)
				return
			}

			if shouldUpdateLastUsed(keyID) {
				go func() { // #nosec G118 -- fire-and-forget last_used update; request ctx dies with the response
					if _, err := db.Exec(context.Background(), `UPDATE ai_keys SET last_used_at = NOW() WHERE id = $1`, keyID); err != nil {
						slog.Warn("update ai key last_used_at", "error", err, "key_id", keyID)
					}
				}()
			}

			ctx := context.WithValue(r.Context(), UserIDKey, userID)
			ctx = context.WithValue(ctx, KeyNameKey, keyName)
			ctx = context.WithValue(ctx, KeyIDKey, keyID)
			ctx = context.WithValue(ctx, KeyPDNKey, aiKeyPDN)
			ctx = context.WithValue(ctx, ConnectionNameKey, connName)
			ctx = context.WithValue(ctx, ShopNameKey, shopName)
			ctx = context.WithValue(ctx, ShopURLKey, shopURL)
			ctx = context.WithValue(ctx, CapabilitiesJSONKey, capsJSON)
			ctx = context.WithValue(ctx, CommandPolicyJSONKey, policyJSON)
			ctx = context.WithValue(ctx, SettingsSnapshotJSONKey, settingsJSON)
			ctx = context.WithValue(ctx, ShopReadOnlyKey, shopReadOnly)
			ctx = context.WithValue(ctx, ShopDeleteDeniedKey, shopDeleteDenied)
			// Effective PDN одной точкой: shops.pdn_enabled || pdn_lock тарифа —
			// юрисдикция, маскирование и pdn-лог наследуют это значение автоматически.
			ctx = context.WithValue(ctx, ShopPDNEnabledKey, shopPDN || planPDNLock)
			// Billing plan state: тариф/переполоса/якорь счётчиков (usage-middleware, toolHiddenReason).
			ctx = context.WithValue(ctx, PlanLimitKey, planLimit)
			ctx = context.WithValue(ctx, PlanMaxAIKeysKey, planMaxKeys)
			ctx = context.WithValue(ctx, PlanAllowedToolsKey, allowedTools)
			ctx = context.WithValue(ctx, ShopBillingStatusKey, billingStatus)
			ctx = context.WithValue(ctx, BillingUntilKey, billingUntil)
			ctx = context.WithValue(ctx, OverageUsedKey, overageUsed)
			ctx = context.WithValue(ctx, CleanMonthsKey, cleanMonths)
			if insalesID != "" {
				ctx = context.WithValue(ctx, InSalesIDKey, insalesID)
			}
			if trialUntil != nil {
				ctx = context.WithValue(ctx, TrialUntilKey, trialUntil)
			}
			if userBillingExempt {
				ctx = context.WithValue(ctx, UserBillingExemptKey, true)
			}
			// App-installed keys are bound to a shop; unbound legacy keys fail closed (ErrKeyNotBound).
			if shopID != "" {
				ctx = context.WithValue(ctx, ShopIDKey, shopID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
