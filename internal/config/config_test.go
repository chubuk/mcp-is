package config

import "testing"

// Missing/invalid quota env vars fall back to 20.
func TestConfigQuotaDefaults(t *testing.T) {
	t.Setenv("MAX_SHOPS_PER_USER", "")
	t.Setenv("MAX_AI_KEYS_PER_USER", "junk")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MaxShopsPerUser != 20 {
		t.Errorf("MaxShopsPerUser = %d, want 20", cfg.MaxShopsPerUser)
	}
	if cfg.MaxAIKeysPerUser != 50 {
		t.Errorf("MaxAIKeysPerUser = %d, want 50", cfg.MaxAIKeysPerUser)
	}
}

// Hard-fail (аудит): без валидного JWT_SECRET сервер не стартует.
func TestLoadRequiresStrongJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Error("expected error for missing JWT_SECRET")
	}

	t.Setenv("JWT_SECRET", "too-short")
	if _, err := Load(); err == nil {
		t.Error("expected error for short JWT_SECRET")
	}
}
