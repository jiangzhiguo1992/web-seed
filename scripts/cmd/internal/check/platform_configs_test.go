package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func configsFixture() string {
	return `backend:
  runtime:
    - { id: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: "环境", applies_to: [ platform.env ], persist: public }
    - { id: http_addr, env: HTTP_ADDR, kind: string, default: ":8080", description: "监听地址", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: "日志级别", applies_to: [ platform.logs ], persist: public }
    - { id: database_max_conns, kind: integer, default: 20, min: 1, max: 200, description: "数据库连接池上限", applies_to: [ data.storage ], persist: public }
    - { id: database_max_idle_conns, kind: integer, default: 10, min: 0, max: 200, description: "数据库连接池最大空闲连接数", applies_to: [ data.storage ], persist: public }
  security.auth:
    - { id: access_ttl, kind: duration, default: 15m, description: "access 有效期", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: refresh_ttl, kind: duration, default: 30d, description: "refresh 有效期", applies_to: [ platform.protocol.http.middleware ], persist: public }
  security.session:
    - { id: idle_timeout, kind: duration, default: 30m, description: "空闲超时", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: absolute_timeout, kind: duration, default: 30d, description: "绝对超时", applies_to: [ platform.protocol.http.middleware ], persist: public }
  operations.backup.postgres:
    - { id: schedule, kind: string, default: "0 2 * * *", description: "备份计划", applies_to: [ ], persist: public }
frontend:
  layout:
    - { id: nav_width, kind: integer, default: 240, description: "导航宽度", applies_to: [ platform.protocol.http.middleware ], persist: public }
`
}

func configsFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture())
	writeCapFile(t, root, "contracts/index.yaml", `entries:
  - { id: data.storage }
  - { id: platform.env }
  - { id: platform.protocol.http.middleware }
  - { id: platform.logs }
  - { id: platform.rbac }
`)
	writeCapFile(t, root, "contracts/platform/env.yaml", "backend: [ { id: dev }, { id: prod } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	writeCapFile(t, root, "contracts/platform/logs.yaml", "required: [ { id: level, enum: [ info ] } ]\n")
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
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.configs")
	if err != nil {
		t.Fatal(err)
	}
	frontend, ok := contractspec.FindField(schema.Fields, "frontend")
	if !ok {
		t.Fatal("platform.configs frontend field missing")
	}
	value := map[string]any{"layout": []any{
		map[string]any{"id": "nav_width", "kind": "integer", "default": 240, "description": "x", "applies_to": []any{"platform.protocol.http.middleware"}, "persist": "public"},
		map[string]any{"id": "nav_width", "kind": "integer", "default": 240, "description": "重复", "applies_to": []any{"platform.protocol.http.middleware"}, "persist": "public"},
	}}
	c := &Checker{valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.validateValue(value, frontend, "platform.configs.frontend")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "nav_width"`) {
		t.Fatalf("duplicate config param id must be owned by schema.unique: %v", c.errs)
	}
}

func TestPlatformConfigsUniqueEnv(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { id: another_addr, env: HTTP_ADDR, kind: string, default: ":9090", description: "重复 env", applies_to: [ platform.protocol.http.middleware ], persist: public }
`)
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-unique")
}

func TestPlatformConfigsAppliesToAllowsUnimplementedTarget(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { id: ghost, kind: string, default: x, description: "未知引用", applies_to: [ platform.missing ], persist: public }
`)
	errs := runPlatformConfigs(t, root)
	if len(errs) != 0 {
		t.Fatalf("unregistered applies_to target rejected: %v", errs)
	}
}

func TestPlatformConfigsAppliesToMeta(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "platform.configs")
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"backend", "frontend"} {
		field, ok := contractspec.FindField(schema.Fields, domain)
		if !ok {
			t.Fatalf("%s field missing", domain)
		}
		if _, ok := contractspec.FindField(field.ItemFields, "id"); !ok {
			t.Fatalf("%s item has no id field", domain)
		}
		if _, ok := contractspec.FindField(field.ItemFields, "name"); ok {
			t.Fatalf("%s item still declares name", domain)
		}
		appliesTo, ok := contractspec.FindField(field.ItemFields, "applies_to")
		if !ok {
			t.Fatalf("%s item has no applies_to field", domain)
		}
		if !appliesTo.Required || appliesTo.MinItems != 1 {
			t.Fatalf("%s.applies_to must be required with min_items=1: %+v", domain, appliesTo)
		}
		if _, ok := contractspec.FindField(field.ItemFields, "used_by"); ok {
			t.Fatalf("%s item still declares used_by", domain)
		}
		c := &Checker{}
		c.validateValue([]any{}, appliesTo, domain+".applies_to")
		if len(c.errs) == 0 {
			t.Fatalf("%s.applies_to empty list accepted; min_items=1 not enforced", domain)
		}
		c.errs = nil
		c.validateValue([]any{"future.target"}, appliesTo, domain+".applies_to")
		if len(c.errs) != 0 {
			t.Fatalf("%s.applies_to rejected an unregistered target: %v", domain, c.errs)
		}
	}
}

func TestPlatformConfigsSingleSource(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/env.yaml", "backend: [ { id: dev, postgres_url: postgres://localhost/db }, { id: prod } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	writeCapFile(t, root, "contracts/platform/configs.yaml", strings.Replace(configsFixture(),
		"    - { id: database_max_idle_conns, kind: integer, default: 10, min: 0, max: 200, description: \"数据库连接池最大空闲连接数\", applies_to: [ data.storage ], persist: public }\n",
		"    - { id: database_max_idle_conns, kind: integer, default: 10, min: 0, max: 200, description: \"数据库连接池最大空闲连接数\", applies_to: [ data.storage ], persist: public }\n    - { id: postgres_url, kind: string, default: x, description: \"重复环境配置\", applies_to: [ data.storage ], persist: public }\n", 1))
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-single-source")
}

func TestPlatformConfigsSecret(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { id: token_secret, description: "敏感参数", env: TOKEN_SECRET, kind: string, default: x, persist: sensitive, applies_to: [ platform.rbac ] }
`)
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "must not declare default") {
		t.Fatalf("secret default not reported:\n%s", got)
	}
	mustContainRule(t, errs, "config-secret")

	root = configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { id: plain_secret, description: "未知等级", env: PLAIN_SECRET, kind: string, persist: weird, applies_to: [ platform.rbac ] }
`)
	errs = runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "unknown persist") {
		t.Fatalf("unknown persist not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-secret")

	root = configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { id: no_env_secret, description: "缺少 env", kind: string, persist: encrypted, applies_to: [ platform.rbac ] }
`)
	errs = runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "encrypted param must declare env") {
		t.Fatalf("missing env not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-secret")
}

func TestPlatformConfigsValue(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", configsFixture()+`    - { id: bad_duration, kind: duration, default: 0s, description: "非法时长", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: bad_bytes, kind: bytes, default: -1, description: "非法字节数", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: bad_range, kind: integer, default: 5, min: 10, max: 20, description: "min 大于 max", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: bad_pattern, kind: string, default: abc, pattern: "[a-z", description: "非法正则", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: loose_pattern, kind: string, default: abc, pattern: "[a-z]+", description: "未锚定正则", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: bad_kind, kind: whatever, description: "未知 kind", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: list_enum, kind: list, default: [ a ], values: [ a ], description: "list 不允许 values", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: dup_values, kind: string, default: dev, values: [ dev, dev ], description: "重复枚举", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: default_off, kind: string, default: dev, values: [ prod ], description: "默认值不在枚举", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: fractional, kind: duration, default: 1.5s, description: "小数时长", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: min_on_string, kind: string, default: a, min: 1, description: "string 不允许 min", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: pattern_on_integer, kind: integer, default: 1, pattern: '^[0-9]+$', description: "integer 不允许 pattern", applies_to: [ platform.protocol.http.middleware ], persist: public }
    - { id: bad_value_type, kind: integer, default: 1, values: [ a ], description: "values 元素类型不符", applies_to: [ platform.protocol.http.middleware ], persist: public }
`)
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"unknown kind", "values is not allowed for kind list", "duplicate values", "is not in values", "must be anchored with ^...$", "must be a positive duration", "min/max are only allowed for integer/number/bytes", "pattern is only allowed for kind string", "values[0] must be an integer"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-value")
}

func TestPlatformConfigsRefs(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
summary: "x"
do_not:
  - "超时取 platform.configs.backend.runtime.http_addr 与 platform.configs.backend.security.session.idle_timeout"
  - "占位写法 platform.configs.backend.runtime.<name>.*"
`)
	if errs := runPlatformConfigs(t, root); len(errs) != 0 {
		t.Fatalf("valid config refs rejected: %v", errs)
	}
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
summary: "x"
do_not:
  - "错误路径 platform.configs.backend.security.session.missing"
  - "错误分组 platform.configs.frontend.layout.ghost"
`)
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"platform.configs.backend.security.session.missing", "platform.configs.frontend.layout.ghost"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-refs")
}

func TestPlatformConfigsCross(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", strings.Replace(strings.Replace(configsFixture(), "id: access_ttl, kind: duration, default: 15m", "id: access_ttl, kind: duration, default: 30d", 1), "id: idle_timeout, kind: duration, default: 30m", "id: idle_timeout, kind: duration, default: 30d", 1))
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"backend.security.auth.access_ttl must be shorter than backend.security.auth.refresh_ttl", "backend.security.session.idle_timeout must be shorter than backend.security.session.absolute_timeout"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlatformConfigsCrossDatabasePool(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", strings.Replace(configsFixture(), "id: database_max_idle_conns, kind: integer, default: 10", "id: database_max_idle_conns, kind: integer, default: 30", 1))
	errs := runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "backend.runtime.database_max_idle_conns must not exceed backend.runtime.database_max_conns") {
		t.Fatalf("idle > max not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlatformConfigsCrossMissing(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend:\n  runtime:\n    - { id: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: \"环境\", applies_to: [ platform.env ], persist: public }\n    - { id: http_addr, env: HTTP_ADDR, kind: string, default: \":8080\", description: \"监听地址\", applies_to: [ platform.protocol.http.middleware ], persist: public }\n    - { id: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: \"日志级别\", applies_to: [ platform.logs ], persist: public }\nfrontend: { }\n")
	errs := runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "must both exist") {
		t.Fatalf("missing cross params not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlatformConfigsCrossMissingDefault(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", strings.Replace(configsFixture(), `id: access_ttl, kind: duration, default: 15m`, `id: access_ttl, kind: duration`, 1))
	errs := runPlatformConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "backend.security.auth.access_ttl must declare a parseable duration default") {
		t.Fatalf("missing cross default not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlatformConfigsEnvEnums(t *testing.T) {
	root := configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/env.yaml", "backend: [ { id: dev }, { id: ghost } ]\nfrontend: [ { id: dev }, { id: ghost } ]\n")
	errs := runPlatformConfigs(t, root)
	mustContainRule(t, errs, "config-env-enums")

	root = configsFixtureRoot(t)
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend:\n  runtime:\n    - { id: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: \"日志级别\", applies_to: [ platform.logs ], persist: public }\nfrontend: { }\n")
	errs = runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"backend.runtime.app_env is required", "backend.runtime.http_addr is required"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-env-enums")
}

func TestPlatformConfigsCORSFromHeaders(t *testing.T) {
	root := configsFixtureRoot(t)
	fixture := strings.Replace(configsFixture(), "  security.auth:", `  protocols.http.cors:
    - { id: allowed_headers, kind: list, default: [ Authorization ], description: "重复真相源", applies_to: [ platform.protocol.http.middleware ], persist: public }
  security.auth:`, 1)
	writeCapFile(t, root, "contracts/platform/configs.yaml", fixture)
	errs := runPlatformConfigs(t, root)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "must be derived from headers[].cors") {
		t.Fatalf("cors config duplication not reported: %v", errs)
	}
	mustContainRule(t, errs, "http-headers")
}
