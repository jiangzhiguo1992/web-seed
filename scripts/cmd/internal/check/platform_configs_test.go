package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func configsFixture() string {
	return `backend:
  runtime:
    - { name: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: "环境", used_by: [ platform.environments ], sensitive: false, persist: committed, status: active }
    - { name: http_addr, env: HTTP_ADDR, kind: string, default: ":8080", description: "监听地址", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: active }
    - { name: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: "日志级别", used_by: [ platform.observability.log_fields ], sensitive: false, persist: committed, status: planned }
  security.auth:
    - { name: access_ttl, kind: duration, default: 15m, description: "access 有效期", used_by: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
    - { name: refresh_ttl, kind: duration, default: 30d, description: "refresh 有效期", used_by: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
  security.session:
    - { name: idle_timeout, kind: duration, default: 30m, description: "空闲超时", used_by: [ platform.security.session ], sensitive: false, persist: committed, status: planned }
    - { name: absolute_timeout, kind: duration, default: 30d, description: "绝对超时", used_by: [ platform.security.session ], sensitive: false, persist: committed, status: planned }
frontend:
  security.token:
    - { name: access_storage, kind: string, default: memory, values: [ memory ], description: "access 存储", used_by: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
`
}

func configsFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture())
	writeCapFile(t, root, "contracts/index.yaml", `entries:
  - { id: platform.environments }
  - { id: platform.http.middleware }
  - { id: platform.observability.log_fields }
  - { id: platform.security.auth_policy }
  - { id: platform.security.session }
  - { id: platform.security.access }
`)
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", "environments: [ { name: dev }, { name: prod } ]\n")
	writeCapFile(t, root, "contracts/platform/observability/log_fields.yaml", "required: [ { name: level, enum: [ info ] } ]\n")
	writeCapFile(t, root, "contracts/platform/runtime/secrets.yaml", "secrets: [ ]\n")
	writeCapFile(t, root, "apps/api/internal/platform/config/config.go", "package config\nfunc load() { getenv(\"APP_ENV\", \"\"); getenv(\"HTTP_ADDR\", \"\") }\n")
	return root
}

func runPlatformConfigs(t *testing.T, root string) []string {
	t.Helper()
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/configs.yaml"))
	if err != nil {
		t.Fatalf("load configs: %v", err)
	}
	c := &Checker{root: root}
	c.checkPlatformConfigs("contracts/platform/configs.yaml", doc)
	return c.errs
}

func TestPlatformConfigsValid(t *testing.T) {
	root := configsFixtureRoot(t)
	if errs := runPlatformConfigs(t, root); len(errs) != 0 {
		t.Fatalf("valid configs rejected: %v", errs)
	}
}

func TestPlatformConfigsUnique(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { name: access_storage, kind: string, default: memory, description: "重复", used_by: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
`)
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-unique")
}

func TestPlatformConfigsUniqueEnv(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { name: another_addr, env: HTTP_ADDR, kind: string, default: ":9090", description: "重复 env", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
`)
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-unique")
}

func TestPlatformConfigsUsedBy(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { name: ghost, kind: string, default: x, description: "未知引用", used_by: [ platform.missing ], sensitive: false, persist: committed, status: planned }
`)
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-used-by")
}

func TestPlatformConfigsSecret(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { name: token_secret, env: TOKEN_SECRET, kind: string, default: x, description: "敏感参数", used_by: [ platform.security.auth_policy ], sensitive: true, persist: committed, status: planned }
`)
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"must not declare default", "must use persist gitignored or encrypted", "is not registered in platform.runtime.secrets"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-secret")

	root = configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { name: plain_secret, env: PLAIN_SECRET, kind: string, description: "非敏感却加密", used_by: [ platform.security.auth_policy ], sensitive: false, persist: encrypted, status: planned }
`)
	errs = runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "non-sensitive param must use persist committed") {
		t.Fatalf("non-sensitive encrypted not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-secret")
}

func TestPlatformConfigsValue(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { name: bad_duration, kind: duration, default: 0s, description: "非法时长", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: bad_bytes, kind: bytes, default: -1, description: "非法字节数", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: bad_range, kind: integer, default: 5, min: 10, max: 20, description: "min 大于 max", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: bad_pattern, kind: string, default: abc, pattern: "[a-z", description: "非法正则", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: loose_pattern, kind: string, default: abc, pattern: "[a-z]+", description: "未锚定正则", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: bad_kind, kind: whatever, description: "未知 kind", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: list_enum, kind: list, default: [ a ], values: [ a ], description: "list 不允许 values", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: dup_values, kind: string, default: dev, values: [ dev, dev ], description: "重复枚举", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: default_off, kind: string, default: dev, values: [ prod ], description: "默认值不在枚举", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
    - { name: fractional, kind: duration, default: 1.5s, description: "小数时长", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
`)
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"unknown kind", "values is not allowed for kind list", "duplicate values", "is not in values", "must be anchored with ^...$", "must be a positive duration"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-value")
}

func TestPlatformConfigsCross(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  runtime:
    - { name: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: "环境", used_by: [ platform.environments ], sensitive: false, persist: committed, status: active }
    - { name: http_addr, env: HTTP_ADDR, kind: string, default: ":8080", description: "监听地址", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: active }
    - { name: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: "日志级别", used_by: [ platform.observability.log_fields ], sensitive: false, persist: committed, status: planned }
  security.auth:
    - { name: access_ttl, kind: duration, default: 30d, description: "access 有效期", used_by: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
    - { name: refresh_ttl, kind: duration, default: 15m, description: "refresh 有效期", used_by: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
  security.session:
    - { name: idle_timeout, kind: duration, default: 30d, description: "空闲超时", used_by: [ platform.security.session ], sensitive: false, persist: committed, status: planned }
    - { name: absolute_timeout, kind: duration, default: 30m, description: "绝对超时", used_by: [ platform.security.session ], sensitive: false, persist: committed, status: planned }
frontend: { }
`)
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-cross")
}

func TestPlatformConfigsEnvConsumers(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "apps/api/internal/platform/config/config.go", "package config\nfunc load() { getenv(\"APP_ENV\", \"\"); getenv(\"LOG_LEVEL\", \"\") }\n")
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-env-consumers")
}

func TestPlatformConfigsEnvEnums(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", "environments: [ { name: dev }, { name: ghost } ]\n")
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-env-enums")

	root = configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend:\n  runtime:\n    - { name: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: \"日志级别\", used_by: [ platform.observability.log_fields ], sensitive: false, persist: committed, status: planned }\nfrontend: { }\n")
	errs = runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"backend.runtime.app_env is required", "backend.runtime.http_addr is required"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-env-enums")
}

func TestPlatformConfigsCrossMissing(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend:\n  runtime:\n    - { name: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: \"环境\", used_by: [ platform.environments ], sensitive: false, persist: committed, status: active }\n    - { name: http_addr, env: HTTP_ADDR, kind: string, default: \":8080\", description: \"监听地址\", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: active }\n    - { name: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: \"日志级别\", used_by: [ platform.observability.log_fields ], sensitive: false, persist: committed, status: planned }\nfrontend: { }\n")
	errs := runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "must both exist") {
		t.Fatalf("missing cross params not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}
