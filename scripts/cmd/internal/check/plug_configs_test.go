package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func configsFixture() string {
	return `remote:
  runtime:
    - { id: maintenance_enabled, env: MAINTENANCE_ENABLED, kind: boolean, default: false, description: "维护开关", applies_to: [ plug.protocol.http.middleware ], persist: public, provider: etcd, key: runtime/maintenance_enabled, format: string, reload: watch, required: false }
backend:
  runtime:
    - { id: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: "环境", applies_to: [ plug.env ], persist: public }
    - { id: http_addr, env: HTTP_ADDR, kind: string, default: ":8080", description: "监听地址", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: "日志级别", applies_to: [ plug.logs ], persist: public }
    - { id: database_max_conns, kind: integer, default: 20, min: 1, max: 200, description: "数据库连接池上限", applies_to: [ data.storage ], persist: public }
    - { id: database_max_idle_conns, kind: integer, default: 10, min: 0, max: 200, description: "数据库连接池最大空闲连接数", applies_to: [ data.storage ], persist: public }
  security.auth:
    - { id: access_ttl, kind: duration, default: 15m, description: "access 有效期", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: refresh_ttl, kind: duration, default: 30d, description: "refresh 有效期", applies_to: [ plug.protocol.http.middleware ], persist: public }
  security.session:
    - { id: idle_timeout, kind: duration, default: 30m, description: "空闲超时", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: absolute_timeout, kind: duration, default: 30d, description: "绝对超时", applies_to: [ plug.protocol.http.middleware ], persist: public }
  operations.backup.postgres:
    - { id: schedule, kind: string, default: "0 2 * * *", description: "备份计划", applies_to: [ ], persist: public }
frontend:
  layout:
    - { id: nav_width, kind: integer, default: 240, description: "导航宽度", applies_to: [ plug.protocol.http.middleware ], persist: public }
`
}

func configsFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture())
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  - { id: data.storage }
  - { id: plug.env }
  - { id: plug.protocol.http.middleware }
  - { id: plug.logs }
  - { id: plug.rbac }
`)
	writeFixtureFile(t, root, "contracts/plug/env.yaml", "backend: [ { id: dev, remote: [ { provider: etcd, endpoints: [ http://localhost:2379 ] } ] }, { id: prod, remote: [ { provider: etcd, endpoints: [ http://localhost:2379 ] } ] } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	writeFixtureFile(t, root, "contracts/plug/logs.yaml", "required: [ { id: level, enum: [ info ] } ]\n")
	writeFixtureFile(t, root, "apps/api/internal/plug/config/config.go", "package config\nfunc load() { getenv(\"APP_ENV\", \"\"); getenv(\"HTTP_ADDR\", \"\") }\n")
	return root
}

func runPlugConfigs(t *testing.T, root string) []string {
	t.Helper()
	doc, err := loadYAML(filepath.Join(root, "contracts/plug/configs.yaml"))
	if err != nil {
		t.Fatalf("load configs: %v", err)
	}
	c := &Checker{root: root}
	c.checkPlugConfigs("contracts/plug/configs.yaml", doc)
	return c.errs
}

func TestPlugConfigsValid(t *testing.T) {
	root := configsFixtureRoot(t)
	if errs := runPlugConfigs(t, root); len(errs) != 0 {
		t.Fatalf("valid configs rejected: %v", errs)
	}
}

func TestPlugConfigsUnique(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "plug.configs")
	if err != nil {
		t.Fatal(err)
	}
	frontend, ok := contractspec.FindField(schema.Fields, "frontend")
	if !ok {
		t.Fatal("plug.configs frontend field missing")
	}
	value := map[string]any{"layout": []any{
		map[string]any{"id": "nav_width", "kind": "integer", "default": 240, "description": "x", "applies_to": []any{"plug.protocol.http.middleware"}, "persist": "public"},
		map[string]any{"id": "nav_width", "kind": "integer", "default": 240, "description": "重复", "applies_to": []any{"plug.protocol.http.middleware"}, "persist": "public"},
	}}
	c := &Checker{valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.validateValue(value, frontend, "plug.configs.frontend")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "nav_width"`) {
		t.Fatalf("duplicate config param id must be owned by schema.unique: %v", c.errs)
	}
}

func TestPlugConfigsUniqueEnv(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture()+`    - { id: another_addr, env: HTTP_ADDR, kind: string, default: ":9090", description: "重复 env", applies_to: [ plug.protocol.http.middleware ], persist: public }
`)
	errs := runPlugConfigs(t, root)
	mustContainRule(t, errs, "config-unique")
}

func TestPlugConfigsAppliesToAllowsUnimplementedTarget(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture()+`    - { id: ghost, kind: string, default: x, description: "未知引用", applies_to: [ plug.missing ], persist: public }
`)
	errs := runPlugConfigs(t, root)
	if len(errs) != 0 {
		t.Fatalf("unregistered applies_to target rejected: %v", errs)
	}
}

func TestPlugConfigsAppliesToMeta(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "plug.configs")
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"backend", "frontend", "remote"} {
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
		if domain == "remote" {
			for _, name := range []string{"provider", "key", "format", "reload", "required"} {
				extra, ok := contractspec.FindField(field.ItemFields, name)
				if !ok {
					t.Fatalf("remote item is missing %s", name)
				}
				if !extra.Required {
					t.Fatalf("remote.%s must be required", name)
				}
			}
		}
	}
}

func TestPlugConfigsSingleSource(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/env.yaml", "backend: [ { id: dev, postgres_url: postgres://localhost/db }, { id: prod } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", strings.Replace(configsFixture(),
		"    - { id: database_max_idle_conns, kind: integer, default: 10, min: 0, max: 200, description: \"数据库连接池最大空闲连接数\", applies_to: [ data.storage ], persist: public }\n",
		"    - { id: database_max_idle_conns, kind: integer, default: 10, min: 0, max: 200, description: \"数据库连接池最大空闲连接数\", applies_to: [ data.storage ], persist: public }\n    - { id: postgres_url, kind: string, default: x, description: \"重复环境配置\", applies_to: [ data.storage ], persist: public }\n", 1))
	errs := runPlugConfigs(t, root)
	mustContainRule(t, errs, "config-single-source")
}

func TestPlugConfigsSecret(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture()+`    - { id: token_secret, description: "敏感参数", env: TOKEN_SECRET, kind: string, default: x, persist: sensitive, applies_to: [ plug.rbac ] }
`)
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "must not declare default") {
		t.Fatalf("secret default not reported:\n%s", got)
	}
	mustContainRule(t, errs, "config-secret")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture()+`    - { id: plain_secret, description: "未知等级", env: PLAIN_SECRET, kind: string, persist: weird, applies_to: [ plug.rbac ] }
`)
	errs = runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "unknown persist") {
		t.Fatalf("unknown persist not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-secret")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture()+`    - { id: no_env_secret, description: "缺少 env", kind: string, persist: encrypted, applies_to: [ plug.rbac ] }
`)
	errs = runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "encrypted param must declare env") {
		t.Fatalf("missing env not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-secret")
}

func TestPlugConfigsValue(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", configsFixture()+`    - { id: bad_duration, kind: duration, default: 0s, description: "非法时长", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: bad_bytes, kind: bytes, default: -1, description: "非法字节数", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: bad_range, kind: integer, default: 5, min: 10, max: 20, description: "min 大于 max", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: bad_pattern, kind: string, default: abc, pattern: "[a-z", description: "非法正则", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: loose_pattern, kind: string, default: abc, pattern: "[a-z]+", description: "未锚定正则", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: bad_kind, kind: whatever, description: "未知 kind", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: list_enum, kind: list, default: [ a ], values: [ a ], description: "list 不允许 values", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: dup_values, kind: string, default: dev, values: [ dev, dev ], description: "重复枚举", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: default_off, kind: string, default: dev, values: [ prod ], description: "默认值不在枚举", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: fractional, kind: duration, default: 1.5s, description: "小数时长", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: min_on_string, kind: string, default: a, min: 1, description: "string 不允许 min", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: pattern_on_integer, kind: integer, default: 1, pattern: '^[0-9]+$', description: "integer 不允许 pattern", applies_to: [ plug.protocol.http.middleware ], persist: public }
    - { id: bad_value_type, kind: integer, default: 1, values: [ a ], description: "values 元素类型不符", applies_to: [ plug.protocol.http.middleware ], persist: public }
`)
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"unknown kind", "values is not allowed for kind list", "duplicate values", "is not in values", "must be anchored with ^...$", "must be a positive duration", "min/max are only allowed for integer/number/bytes", "pattern is only allowed for kind string", "values[0] must be an integer"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-value")
}

func TestPlugConfigsRefs(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/protocol/http/middleware.yaml", `id: plug.protocol.http.middleware
summary: "x"
do_not:
  - "超时取 plug.configs.backend.runtime.http_addr 与 plug.configs.backend.security.session.idle_timeout"
  - "远程开关取 plug.configs.remote.runtime.maintenance_enabled"
  - "占位写法 plug.configs.backend.runtime.<name>.*"
`)
	if errs := runPlugConfigs(t, root); len(errs) != 0 {
		t.Fatalf("valid config refs rejected: %v", errs)
	}
	writeFixtureFile(t, root, "contracts/plug/protocol/http/middleware.yaml", `id: plug.protocol.http.middleware
summary: "x"
do_not:
  - "错误路径 plug.configs.backend.security.session.missing"
  - "错误分组 plug.configs.frontend.layout.ghost"
  - "未知远程参数 plug.configs.remote.runtime.missing"
`)
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"plug.configs.backend.security.session.missing", "plug.configs.frontend.layout.ghost", "plug.configs.remote.runtime.missing"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-refs")
}

func TestPlugConfigsCross(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", strings.Replace(strings.Replace(configsFixture(), "id: access_ttl, kind: duration, default: 15m", "id: access_ttl, kind: duration, default: 30d", 1), "id: idle_timeout, kind: duration, default: 30m", "id: idle_timeout, kind: duration, default: 30d", 1))
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"backend.security.auth.access_ttl must be shorter than backend.security.auth.refresh_ttl", "backend.security.session.idle_timeout must be shorter than backend.security.session.absolute_timeout"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlugConfigsCrossDatabasePool(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", strings.Replace(configsFixture(), "id: database_max_idle_conns, kind: integer, default: 10", "id: database_max_idle_conns, kind: integer, default: 30", 1))
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "backend.runtime.database_max_idle_conns must not exceed backend.runtime.database_max_conns") {
		t.Fatalf("idle > max not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlugConfigsCrossMissing(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", "backend:\n  runtime:\n    - { id: app_env, env: APP_ENV, kind: string, default: dev, values: [ dev, prod ], description: \"环境\", applies_to: [ plug.env ], persist: public }\n    - { id: http_addr, env: HTTP_ADDR, kind: string, default: \":8080\", description: \"监听地址\", applies_to: [ plug.protocol.http.middleware ], persist: public }\n    - { id: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: \"日志级别\", applies_to: [ plug.logs ], persist: public }\nfrontend: { }\n")
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "must both exist") {
		t.Fatalf("missing cross params not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlugConfigsCrossMissingDefault(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", strings.Replace(configsFixture(), `id: access_ttl, kind: duration, default: 15m`, `id: access_ttl, kind: duration`, 1))
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "backend.security.auth.access_ttl must declare a parseable duration default") {
		t.Fatalf("missing cross default not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-cross")
}

func TestPlugConfigsEnvEnums(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/env.yaml", "backend: [ { id: dev }, { id: ghost } ]\nfrontend: [ { id: dev }, { id: ghost } ]\n")
	errs := runPlugConfigs(t, root)
	mustContainRule(t, errs, "config-env-enums")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", "backend:\n  runtime:\n    - { id: log_level, env: LOG_LEVEL, kind: string, default: info, values: [ info ], description: \"日志级别\", applies_to: [ plug.logs ], persist: public }\nfrontend: { }\n")
	errs = runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"backend.runtime.app_env is required", "backend.runtime.http_addr is required"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-env-enums")
}

func TestPlugConfigsCORSFromHeaders(t *testing.T) {
	root := configsFixtureRoot(t)
	fixture := strings.Replace(configsFixture(), "  security.auth:", `  protocols.http.cors:
    - { id: allowed_headers, kind: list, default: [ Authorization ], description: "重复真相源", applies_to: [ plug.protocol.http.middleware ], persist: public }
  security.auth:`, 1)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", fixture)
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "must be derived from headers[].cors") {
		t.Fatalf("cors config duplication not reported: %v", errs)
	}
	mustContainRule(t, errs, "http-headers")
}

// withRemoteParam 把一个完整的 remote 参数条目插入 configsFixture 的 remote 分组，
// 避免追加到夹具末尾时落到最后一个 domain（frontend）。
func withRemoteParam(fixture, entry string) string {
	return strings.Replace(fixture, "\nbackend:\n", "\n"+entry+"\nbackend:\n", 1)
}

func TestPlugConfigsRemotePollInterval(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: refreshable, description: "轮询参数", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/refreshable, format: string, reload: poll, poll_interval: "30s", required: false }`))
	if errs := runPlugConfigs(t, root); len(errs) != 0 {
		t.Fatalf("valid poll remote param rejected: %v", errs)
	}

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: refreshable, description: "缺少轮询间隔", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/refreshable, format: string, reload: poll, required: false }`))
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "reload=poll requires poll_interval") {
		t.Fatalf("missing poll_interval not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: watched, description: "非法轮询间隔", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/watched, format: string, reload: watch, poll_interval: "30s", required: false }`))
	errs = runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "poll_interval is only allowed when reload=poll") {
		t.Fatalf("poll_interval on watch not reported: %v", errs)
	}

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: refreshable, description: "非法轮询间隔", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/refreshable, format: string, reload: poll, poll_interval: "0s", required: false }`))
	errs = runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "poll_interval must be a positive duration") {
		t.Fatalf("invalid poll_interval not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")
}

func TestPlugConfigsRemoteKeyUnique(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: duplicate_key, description: "重复 key", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/maintenance_enabled, format: string, reload: none, required: false }`))
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "remote key runtime/maintenance_enabled is already used by remote.runtime.duplicate_key") {
		t.Fatalf("duplicate provider+key not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")
}

func TestPlugConfigsRemoteEnvUniqueAcrossDomains(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: duplicate_env, env: APP_ENV, kind: string, default: dev, description: "跨域重复 env", applies_to: [ plug.env ], persist: public, provider: etcd, key: runtime/duplicate_env, format: string, reload: none, required: false }`))
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "env APP_ENV is used by more than one config param") {
		t.Fatalf("remote env duplicated with backend not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-unique")
}

func TestPlugConfigsRemoteRequiredDefault(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: mandatory_with_default, description: "必填却写了默认值", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/mandatory_with_default, format: string, reload: none, required: true }`))
	errs := runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "required=true remote param must not declare default") {
		t.Fatalf("required remote param with default not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: mandatory, description: "必填远端参数", kind: string, persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/mandatory, format: json, reload: none, required: true }`))
	if errs := runPlugConfigs(t, root); len(errs) != 0 {
		t.Fatalf("valid required remote param rejected: %v", errs)
	}
}

func TestPlugConfigsRemoteMetadataValues(t *testing.T) {
	root := configsFixtureRoot(t)
	fixture := strings.Replace(configsFixture(),
		"provider: etcd, key: runtime/maintenance_enabled, format: string, reload: watch",
		"provider: zookeeper, key: runtime/maintenance_enabled, format: xml, reload: auto", 1)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", fixture)
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"unknown or missing provider", "unknown or missing format", "unknown or missing reload"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, errs, "config-remote")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: remote_list, description: "列表参数", kind: list, default: [ a ], persist: public, applies_to: [ plug.env ], provider: etcd, key: runtime/remote_list, format: string, reload: none, required: false }`))
	errs = runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "kind=list requires format json/yaml/toml") {
		t.Fatalf("list with string format not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")
}

func TestPlugConfigsRemoteEnvProviders(t *testing.T) {
	root := configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/configs.yaml", withRemoteParam(configsFixture(),
		`    - { id: from_consul, description: "consul 参数", kind: string, default: x, persist: public, applies_to: [ plug.env ], provider: consul, key: runtime/from_consul, format: string, reload: none, required: false }`))
	errs := runPlugConfigs(t, root)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "environment dev is missing remote center for provider consul") {
		t.Fatalf("missing env remote center not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/env.yaml", "backend: [ { id: dev, remote: [ { provider: etcd, endpoints: [ http://localhost:2379 ] }, { provider: consul, endpoints: [ http://localhost:8500 ] } ] }, { id: prod, remote: [ { provider: etcd, endpoints: [ http://localhost:2379 ] } ] } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	errs = runPlugConfigs(t, root)
	got = strings.Join(errs, "\n")
	if !strings.Contains(got, "environment dev declares remote center provider consul but no remote param uses it") {
		t.Fatalf("unused env remote provider not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/env.yaml", "backend: [ { id: dev, remote: [ { provider: etcd, endpoints: [ http://localhost:2379 ] }, { provider: etcd, endpoints: [ http://localhost:2380 ] } ] }, { id: prod, remote: [ { provider: etcd, endpoints: [ http://localhost:2379 ] } ] } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	errs = runPlugConfigs(t, root)
	got = strings.Join(errs, "\n")
	if !strings.Contains(got, "environment dev declares provider etcd more than once") {
		t.Fatalf("duplicate env remote provider not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")

	root = configsFixtureRoot(t)
	writeFixtureFile(t, root, "contracts/plug/env.yaml", "backend: [ { id: dev }, { id: prod } ]\nfrontend: [ { id: dev }, { id: prod } ]\n")
	errs = runPlugConfigs(t, root)
	if !strings.Contains(strings.Join(errs, "\n"), "environment dev is missing remote center for provider etcd") {
		t.Fatalf("missing remote declaration for every env not reported: %v", errs)
	}
	mustContainRule(t, errs, "config-remote")
}

func TestPlugEnvRemoteMeta(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "plug.env")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := contractspec.FindField(schema.Fields, "backend")
	if !ok {
		t.Fatal("plug.env backend field missing")
	}
	remote, ok := contractspec.FindField(backend.ItemFields, "remote")
	if !ok {
		t.Fatal("plug.env.backend.remote field missing")
	}
	if remote.Required {
		t.Fatal("plug.env.backend.remote must stay optional when no remote center is used")
	}
	if remote.UniqueKey != "provider" {
		t.Fatalf("plug.env.backend.remote unique_key = %q, want provider", remote.UniqueKey)
	}
	for _, name := range []string{"provider", "endpoints", "namespace"} {
		f, ok := contractspec.FindField(remote.ItemFields, name)
		if !ok || !f.Required {
			t.Fatalf("plug.env.backend.remote.%s must be required", name)
		}
	}
	for _, name := range []string{"username", "password", "token", "ca_cert", "client_cert", "client_key"} {
		if _, ok := contractspec.FindField(remote.ItemFields, name); !ok {
			t.Fatalf("plug.env.backend.remote.%s field missing", name)
		}
	}
	frontend, ok := contractspec.FindField(schema.Fields, "frontend")
	if !ok {
		t.Fatal("plug.env frontend field missing")
	}
	if _, ok := contractspec.FindField(frontend.ItemFields, "remote"); ok {
		t.Fatal("plug.env.frontend.remote must not exist: frontend cannot connect to etcd directly")
	}

	doc, err := loadYAML(filepath.Join(root, "contracts/plug/env.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range asList(doc["backend"]) {
		item, _ := asMap(raw)
		centers := asList(item["remote"])
		if len(centers) != 1 {
			t.Fatalf("backend env %v must declare exactly one remote center in the sample", item["id"])
		}
		center, _ := asMap(centers[0])
		if center["provider"] != "etcd" {
			t.Fatalf("backend env %v remote provider = %v, want etcd", item["id"], center["provider"])
		}
		if namespace, _ := center["namespace"].(string); namespace == "" {
			t.Fatalf("backend env %v remote center must declare namespace", item["id"])
		}
	}
}
