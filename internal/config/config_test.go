package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != 8094 {
		t.Errorf("Port = %d, want 8094", cfg.Port)
	}
	if cfg.DatabaseDSN == "" {
		t.Error("DatabaseDSN should have default")
	}
	if cfg.RedisAddr == "" {
		t.Error("RedisAddr should have default")
	}
	if cfg.PostbackTimeout <= 0 {
		t.Error("PostbackTimeout should be positive")
	}
	if cfg.PostbackRetry <= 0 {
		t.Error("PostbackRetry should be positive")
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("MMP_PORT", "9090")
	t.Setenv("MMP_DATABASE_DSN", "postgres://user:pass@host/db")
	t.Setenv("MMP_REDIS_ADDR", "redis:6380")
	t.Setenv("MMP_POSTBACK_TIMEOUT", "10s")
	t.Setenv("MMP_POSTBACK_RETRY", "5")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != 9090 {
		t.Errorf("Port = %d, want 9090", cfg.Port)
	}
	if cfg.DatabaseDSN != "postgres://user:pass@host/db" {
		t.Errorf("DatabaseDSN = %q", cfg.DatabaseDSN)
	}
	if cfg.RedisAddr != "redis:6380" {
		t.Errorf("RedisAddr = %q", cfg.RedisAddr)
	}
	if cfg.PostbackTimeout != 10*time.Second {
		t.Errorf("PostbackTimeout = %v, want 10s", cfg.PostbackTimeout)
	}
	if cfg.PostbackRetry != 5 {
		t.Errorf("PostbackRetry = %d, want 5", cfg.PostbackRetry)
	}
}

func TestLoadInvalidPort(t *testing.T) {
	t.Setenv("MMP_PORT", "notanumber")
	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid port, got nil")
	}
}

func TestLoadInvalidTimeout(t *testing.T) {
	t.Setenv("MMP_POSTBACK_TIMEOUT", "invalid")
	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid timeout, got nil")
	}
}
