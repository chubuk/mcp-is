package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	ServerPort  string
	LogLevel    string
	// App mode (InSales external application). Both must be set to enable install/uninstall/autologin.
	InSalesAppKey       string
	InSalesSecretKey    string
	ReadOnly            bool
	JWTSecret           string
	EncryptionKey       string
	TrustedProxies      []string // CIDR-список доверенных обратных прокси (X-Forwarded-For)
	SMTPHost            string
	SMTPPort            string
	SMTPUser            string
	SMTPPass            string
	SMTPFrom            string
	Domain              string
	AllowedOrigins      []string
	MaxBodySize         int64
	JWTExpiry           time.Duration
	PDNAutoProtect      bool
	ServerCountry       string
	RegistrationEnabled bool
	BillingMonthly      int           // RUB/month for InSales app; 0 = free
	MaxShopsPerUser     int           // manual creation quota; app-install provisioning exempt
	MaxAIKeysPerUser    int           // manual creation quota; app-install provisioning exempt
	ReconcileEvery      time.Duration // billing reconcile worker tick
	ReconcileBatch      int           // shops per reconcile tick
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		DatabaseURL:      getEnv("DB_URL", "postgres://admin:password@localhost:5432/mcp_is?sslmode=disable"),
		ServerPort:       getEnv("SERVER_PORT", "8080"),
		LogLevel:         getEnv("LOG_LEVEL", "info"),
		InSalesAppKey:    getEnv("INSALES_APP_KEY", ""),
		InSalesSecretKey: getEnv("INSALES_SECRET_KEY", ""),
		ReadOnly:         getEnv("MCP_READ_ONLY", "true") == "true",
		JWTSecret:        getEnv("JWT_SECRET", ""),
		EncryptionKey:    getEnv("ENCRYPTION_KEY", ""),
		TrustedProxies:   splitList(getEnv("TRUSTED_PROXIES", "")),
		SMTPHost:         getEnv("SMTP_HOST", ""),
		SMTPPort:         getEnv("SMTP_PORT", "587"),
		SMTPUser:         getEnv("SMTP_USER", ""),
		SMTPPass:         getEnv("SMTP_PASS", ""),
		SMTPFrom:         getEnv("SMTP_FROM", "MCP IS <noreply@localhost>"),
		Domain:           getEnv("DOMAIN", "localhost"),
		AllowedOrigins:   parseOrigins(getEnv("ALLOWED_ORIGINS", "*")),
		MaxBodySize:      1 << 20, // 1MB default
		ServerCountry:    getEnv("SERVER_COUNTRY", "RU"),
		PDNAutoProtect:   getEnv("PDN_AUTO_PROTECT", "true") == "true",
		JWTExpiry:        parseDuration(getEnv("JWT_EXPIRY_HOURS", "24"), time.Hour),
		// Default false: registration is admin-only unless explicitly enabled (see .env.example).
		RegistrationEnabled: getEnv("REGISTRATION_ENABLED", "false") == "true",
		BillingMonthly:      getEnvInt("BILLING_MONTHLY", 0),
		MaxShopsPerUser:     getEnvInt("MAX_SHOPS_PER_USER", 20),
		MaxAIKeysPerUser:    getEnvInt("MAX_AI_KEYS_PER_USER", 50),
		ReconcileEvery:      parseDuration(getEnv("BILLING_RECONCILE_SECONDS", "120"), time.Second),
		ReconcileBatch:      getEnvInt("BILLING_RECONCILE_BATCH", 50),
	}

	// Security warnings
	if cfg.Domain == "localhost" {
		slog.Warn("SECURITY: DOMAIN is localhost — HTTPS will use self-signed certificate")
	}

	// Hard-fail: запуск с известным/коротким секретом = подделка любых JWT
	// (вплоть до role=super_admin). Сервер не должен стартовать.
	// ENCRYPTION_KEY валидирует NewAESCipher (ровно 32 байта) — дубликат не нужен.
	if len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET is required and must be at least 32 bytes (see .env.example)")
	}

	return cfg, nil
}

// AppModeEnabled reports whether the InSales external-application mode is configured.
func (c *Config) AppModeEnabled() bool {
	return c.InSalesAppKey != "" && c.InSalesSecretKey != ""
}

func parseOrigins(origins string) []string {
	if origins == "*" {
		return []string{"*"}
	}
	return splitList(origins)
}

func splitList(s string) []string {
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseDuration(s string, unit time.Duration) time.Duration {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 24 * time.Hour
	}
	return time.Duration(n) * unit
}

func getEnvInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}
