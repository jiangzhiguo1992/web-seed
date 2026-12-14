// Package config 负责进程配置的加载与校验。
//
// 设计决策：
//   - 12-factor：只从环境变量读取，不从文件读；默认值与边界来自 platform.configs 的生成投影
//   - fail-fast：非法值直接返回错误，由 main 终止进程
//   - 配置参数真相源是 contracts/platform/configs.yaml；env 参数由 contract-check 校验
//
// 职责边界：
//   - 只做读取与校验，不持有全局状态
//   - 不感知业务
//
// 使用示例：
//
//	cfg, err := config.Load()
//	if err != nil {
//		log.Error("load config", "err", err)
//		os.Exit(1)
//	}
package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yourorg/web-seed/apps/api/internal/generated"
)

// Config 是进程启动所需的全部配置。
type Config struct {
	AppEnv                  string
	HTTPAddr                string
	LogLevel                string
	DatabaseURL             string
	DatabaseMaxConns        int
	DatabaseMaxIdleConns    int
	DatabaseConnMaxLifetime time.Duration
	DatabaseConnMaxIdleTime time.Duration
	AccountNotifyEndpoint   string
	AccountNotifyTimeout    time.Duration
	HTTPReadHeaderTimeout   time.Duration
	HTTPReadTimeout         time.Duration
	HTTPWriteTimeout        time.Duration
	HTTPIdleTimeout         time.Duration
	HTTPShutdownTimeout     time.Duration
	HTTPMaxHeaderBytes      int
}

// Load 读取并校验配置，缺失项使用 platform.configs 声明的默认值。
func Load() (Config, error) {
	cfg := Config{
		AppEnv:                getenv("APP_ENV", configDefault("backend.runtime.app_env")),
		HTTPAddr:              getenv("HTTP_ADDR", configDefault("backend.runtime.http_addr")),
		LogLevel:              getenv("LOG_LEVEL", configDefault("backend.runtime.log_level")),
		DatabaseURL:           getenv("DATABASE_URL", ""),
		AccountNotifyEndpoint: getenv("ACCOUNT_NOTIFY_ENDPOINT", configDefault("backend.runtime.account_notify_endpoint")),
	}
	switch cfg.AppEnv {
	case "dev", "test", "staging", "prod":
	default:
		return Config{}, fmt.Errorf("config: invalid APP_ENV %q", cfg.AppEnv)
	}
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("config: invalid LOG_LEVEL %q", cfg.LogLevel)
	}
	maxConnsRaw := getenv("DATABASE_MAX_CONNS", configDefault("backend.runtime.database_max_conns"))
	maxConns, err := parseBoundedInt(maxConnsRaw, "DATABASE_MAX_CONNS", "backend.runtime.database_max_conns")
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseMaxConns = maxConns
	maxIdleRaw := getenv("DATABASE_MAX_IDLE_CONNS", configDefault("backend.runtime.database_max_idle_conns"))
	maxIdle, err := parseBoundedInt(maxIdleRaw, "DATABASE_MAX_IDLE_CONNS", "backend.runtime.database_max_idle_conns")
	if err != nil {
		return Config{}, err
	}
	if maxIdle > cfg.DatabaseMaxConns {
		return Config{}, fmt.Errorf("config: DATABASE_MAX_IDLE_CONNS %d exceeds DATABASE_MAX_CONNS %d", maxIdle, cfg.DatabaseMaxConns)
	}
	cfg.DatabaseMaxIdleConns = maxIdle
	connMaxLifetime, err := parseDurationValue(getenv("DATABASE_CONN_MAX_LIFETIME", configDefault("backend.runtime.database_conn_max_lifetime")), "DATABASE_CONN_MAX_LIFETIME")
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseConnMaxLifetime = connMaxLifetime
	connMaxIdleTime, err := parseDurationValue(getenv("DATABASE_CONN_MAX_IDLE_TIME", configDefault("backend.runtime.database_conn_max_idle_time")), "DATABASE_CONN_MAX_IDLE_TIME")
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseConnMaxIdleTime = connMaxIdleTime
	rawTimeout := getenv("ACCOUNT_NOTIFY_TIMEOUT", configDefault("backend.runtime.account_notify_timeout"))
	timeout, err := parseDurationValue(rawTimeout, "ACCOUNT_NOTIFY_TIMEOUT")
	if err != nil {
		return Config{}, err
	}
	cfg.AccountNotifyTimeout = timeout
	for _, item := range []struct {
		target *time.Duration
		path   string
	}{
		{&cfg.HTTPReadHeaderTimeout, "backend.protocols.http.server.read_header_timeout"},
		{&cfg.HTTPReadTimeout, "backend.protocols.http.server.read_timeout"},
		{&cfg.HTTPWriteTimeout, "backend.protocols.http.server.write_timeout"},
		{&cfg.HTTPIdleTimeout, "backend.protocols.http.server.idle_timeout"},
		{&cfg.HTTPShutdownTimeout, "backend.protocols.http.server.shutdown_timeout"},
	} {
		value, err := parseDurationValue(configDefault(item.path), item.path)
		if err != nil {
			return Config{}, err
		}
		*item.target = value
	}
	maxHeaderBytes, err := parseBoundedInt(configDefault("backend.protocols.http.limits.header_bytes"), "backend.protocols.http.limits.header_bytes", "backend.protocols.http.limits.header_bytes")
	if err != nil {
		return Config{}, err
	}
	cfg.HTTPMaxHeaderBytes = maxHeaderBytes
	return cfg, nil
}

func configDefault(path string) string {
	return generated.ConfigDefaults[path].Value
}

func parseBoundedInt(raw, name, path string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("config: invalid %s %q", name, raw)
	}
	bounds := generated.ConfigDefaults[path]
	if bounds.Min != "" {
		min, err := strconv.Atoi(bounds.Min)
		if err != nil {
			return 0, fmt.Errorf("config: invalid %s min %q", path, bounds.Min)
		}
		if value < min {
			return 0, fmt.Errorf("config: %s %d below min %d", name, value, min)
		}
	}
	if bounds.Max != "" {
		max, err := strconv.Atoi(bounds.Max)
		if err != nil {
			return 0, fmt.Errorf("config: invalid %s max %q", path, bounds.Max)
		}
		if value > max {
			return 0, fmt.Errorf("config: %s %d above max %d", name, value, max)
		}
	}
	return value, nil
}

// configDurationRe 与 platform.configs 的 config-value 规则保持同一 duration 文法：
// 正整数 + 单一单位（ns/us/µs/ms/s/m/h/d），拒绝小数、多单位与 0/负值。
var configDurationRe = regexp.MustCompile(`^[1-9][0-9]*(ns|us|µs|ms|s|m|h|d)$`)

func parseDurationValue(raw, name string) (time.Duration, error) {
	if !configDurationRe.MatchString(raw) {
		return 0, fmt.Errorf("config: invalid %s %q", name, raw)
	}
	if strings.HasSuffix(raw, "d") {
		days, err := strconv.ParseInt(strings.TrimSuffix(raw, "d"), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("config: invalid %s %q", name, raw)
		}
		const maxDays = int64(^uint64(0)>>1) / int64(24*time.Hour)
		if days > maxDays {
			return 0, fmt.Errorf("config: invalid %s %q", name, raw)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("config: invalid %s %q", name, raw)
	}
	return value, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
