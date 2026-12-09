package check

import (
	"strings"
	"testing"
)

func TestEnvConsumers(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/env.json", `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": [ "APP_ENV" ],
  "properties": { "APP_ENV": { "type": "string", "x-status": "active" } }
}`)
	writeCapFile(t, root, "apps/api/internal/platform/config/config.go", "package config\n")
	c := &Checker{root: root}
	c.checkConfigEnv()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[env-consumers]") {
		t.Fatalf("missing env consumer error: %v", c.errs)
	}
}

func TestEnvConsumersPlannedRead(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/env.json", `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": [ "APP_ENV" ],
  "properties": {
    "APP_ENV": { "type": "string", "x-status": "active" },
    "LOG_LEVEL": { "type": "string", "x-status": "planned" }
  }
}`)
	writeCapFile(t, root, "apps/api/internal/platform/config/config.go", "package config\nfunc load() { getenv(\"APP_ENV\", \"\"); getenv(\"LOG_LEVEL\", \"\") }\n")
	c := &Checker{root: root}
	c.checkConfigEnv()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "planned property LOG_LEVEL is already read") {
		t.Fatalf("planned read not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "env-consumers")
}

func TestEnvSecretAlignment(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/env.json", `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": [ "APP_ENV" ],
  "properties": {
    "APP_ENV": { "type": "string", "x-status": "active" },
    "JWT_SECRET": { "type": "string", "secret": true, "x-status": "active" }
  }
}`)
	writeCapFile(t, root, "apps/api/internal/platform/config/config.go", "package config\nfunc load() { getenv(\"APP_ENV\", \"\") }\n")
	writeCapFile(t, root, "contracts/platform/runtime/secrets.yaml", "secrets:\n  - { name: JWT_SECRET, env: JWT_SECRET, owner: security, rotation_days: 90, audience: [ admin ], consumers: [ api ], status: planned }\n")
	c := &Checker{root: root}
	c.checkConfigEnv()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "secrets status planned must match env x-status active") {
		t.Fatalf("secret status mismatch not reported: %v", c.errs)
	}
}
