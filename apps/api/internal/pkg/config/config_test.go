package config

import (
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DATABASE_MAX_CONNS", "")
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "")
	t.Setenv("DATABASE_CONN_MAX_LIFETIME", "")
	t.Setenv("DATABASE_CONN_MAX_IDLE_TIME", "")
	t.Setenv("ACCOUNT_NOTIFY_ENDPOINT", "")
	t.Setenv("ACCOUNT_NOTIFY_TIMEOUT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != "dev" {
		t.Fatalf("AppEnv = %q, want dev", cfg.AppEnv)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.DatabaseMaxConns != 20 {
		t.Fatalf("DatabaseMaxConns = %d, want 20", cfg.DatabaseMaxConns)
	}
	if cfg.DatabaseMaxIdleConns != 10 {
		t.Fatalf("DatabaseMaxIdleConns = %d, want 10", cfg.DatabaseMaxIdleConns)
	}
	if cfg.DatabaseConnMaxLifetime.String() != "30m0s" || cfg.DatabaseConnMaxIdleTime.String() != "5m0s" {
		t.Fatalf("DatabaseConnMaxLifetime/IdleTime = %s/%s, want 30m/5m", cfg.DatabaseConnMaxLifetime, cfg.DatabaseConnMaxIdleTime)
	}
	if cfg.AccountNotifyEndpoint != "" {
		t.Fatalf("AccountNotifyEndpoint = %q, want empty", cfg.AccountNotifyEndpoint)
	}
	if cfg.AccountNotifyTimeout.String() != "10s" {
		t.Fatalf("AccountNotifyTimeout = %s, want 10s", cfg.AccountNotifyTimeout)
	}
	if cfg.HTTPReadHeaderTimeout.String() != "5s" || cfg.HTTPReadTimeout.String() != "15s" ||
		cfg.HTTPWriteTimeout.String() != "30s" || cfg.HTTPIdleTimeout.String() != "1m0s" {
		t.Fatalf("HTTP timeouts = %s/%s/%s/%s, want 5s/15s/30s/60s",
			cfg.HTTPReadHeaderTimeout, cfg.HTTPReadTimeout, cfg.HTTPWriteTimeout, cfg.HTTPIdleTimeout)
	}
	if cfg.HTTPShutdownTimeout.String() != "10s" {
		t.Fatalf("HTTPShutdownTimeout = %s, want 10s", cfg.HTTPShutdownTimeout)
	}
	if cfg.HTTPMaxHeaderBytes != 16384 {
		t.Fatalf("HTTPMaxHeaderBytes = %d, want 16384", cfg.HTTPMaxHeaderBytes)
	}
}

func TestLoad_LogLevel(t *testing.T) {
	t.Setenv("LOG_LEVEL", "debug")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	t.Setenv("LOG_LEVEL", "verbose")
	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid LOG_LEVEL error")
	}
}

func TestLoad_DatabaseMaxConns(t *testing.T) {
	t.Setenv("DATABASE_MAX_CONNS", "50")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseMaxConns != 50 {
		t.Fatalf("DatabaseMaxConns = %d, want 50", cfg.DatabaseMaxConns)
	}
	for _, raw := range []string{"0", "201", "many"} {
		t.Setenv("DATABASE_MAX_CONNS", raw)
		if _, err := Load(); err == nil {
			t.Fatalf("Load() with DATABASE_MAX_CONNS=%q error = nil, want error", raw)
		}
	}
}

func TestLoad_DatabasePoolOverrides(t *testing.T) {
	t.Setenv("DATABASE_MAX_CONNS", "100")
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "50")
	t.Setenv("DATABASE_CONN_MAX_LIFETIME", "1d")
	t.Setenv("DATABASE_CONN_MAX_IDLE_TIME", "2m")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseMaxIdleConns != 50 {
		t.Fatalf("DatabaseMaxIdleConns = %d, want 50", cfg.DatabaseMaxIdleConns)
	}
	if cfg.DatabaseConnMaxLifetime.String() != "24h0m0s" || cfg.DatabaseConnMaxIdleTime.String() != "2m0s" {
		t.Fatalf("DatabaseConnMaxLifetime/IdleTime = %s/%s, want 24h/2m", cfg.DatabaseConnMaxLifetime, cfg.DatabaseConnMaxIdleTime)
	}
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "101")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with DATABASE_MAX_IDLE_CONNS > DATABASE_MAX_CONNS error = nil, want error")
	}
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "201")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with DATABASE_MAX_IDLE_CONNS=201 error = nil, want error")
	}
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "10")
	t.Setenv("DATABASE_CONN_MAX_LIFETIME", "soon")
	if _, err := Load(); err == nil {
		t.Fatal("Load() with invalid DATABASE_CONN_MAX_LIFETIME error = nil, want error")
	}
}

func TestLoad_DurationGrammar(t *testing.T) {
	for _, raw := range []string{
		"1.5s", "1h30m", "0s", "00s", "+5s", "-1m", " 5s", "5S", "1d2h", "1.5d",
		"106752d", "2562048h", "9223372036854775808ns", "99999999999999999999d",
	} {
		t.Setenv("DATABASE_CONN_MAX_LIFETIME", raw)
		if _, err := Load(); err == nil {
			t.Fatalf("Load() with DATABASE_CONN_MAX_LIFETIME=%q error = nil, want error", raw)
		}
	}
	for raw, want := range map[string]time.Duration{
		"30d":     720 * time.Hour,
		"106751d": 106751 * 24 * time.Hour,
		"1h":      time.Hour,
		"500ms":   500 * time.Millisecond,
	} {
		t.Setenv("DATABASE_CONN_MAX_LIFETIME", raw)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() with %q error = %v", raw, err)
		}
		if cfg.DatabaseConnMaxLifetime != want {
			t.Fatalf("DatabaseConnMaxLifetime(%q) = %s, want %s", raw, cfg.DatabaseConnMaxLifetime, want)
		}
	}
}

func TestLoad_InvalidAppEnv(t *testing.T) {
	t.Setenv("APP_ENV", "prodution") // 拼写错误必须被拦截
	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid APP_ENV error")
	}
}

func TestLoad_ValidAppEnv(t *testing.T) {
	for _, env := range []string{"dev", "test", "staging", "prod"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("APP_ENV", env)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.AppEnv != env {
				t.Fatalf("AppEnv = %q, want %q", cfg.AppEnv, env)
			}
		})
	}
}

func TestLoad_AccountNotifyOverride(t *testing.T) {
	t.Setenv("ACCOUNT_NOTIFY_ENDPOINT", "http://notify.example/deleted")
	t.Setenv("ACCOUNT_NOTIFY_TIMEOUT", "3s")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AccountNotifyEndpoint != "http://notify.example/deleted" {
		t.Fatalf("AccountNotifyEndpoint = %q", cfg.AccountNotifyEndpoint)
	}
	if cfg.AccountNotifyTimeout.String() != "3s" {
		t.Fatalf("AccountNotifyTimeout = %s, want 3s", cfg.AccountNotifyTimeout)
	}
}

func TestLoad_InvalidAccountNotifyTimeout(t *testing.T) {
	t.Setenv("ACCOUNT_NOTIFY_TIMEOUT", "soon")
	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid ACCOUNT_NOTIFY_TIMEOUT error")
	}
}

func TestLoad_HTTPAddrOverride(t *testing.T) {
	t.Setenv("HTTP_ADDR", "127.0.0.1:9090")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Fatalf("HTTPAddr = %q, want 127.0.0.1:9090", cfg.HTTPAddr)
	}
}

func TestLoad_PostgresURLOverride(t *testing.T) {
	t.Setenv("POSTGRES_URL", "postgres://webseed@localhost:5432/webseed")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.PostgresURL != "postgres://webseed@localhost:5432/webseed" {
		t.Fatalf("PostgresURL = %q", cfg.PostgresURL)
	}
}
