package check

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const validLogFieldGroupsDoc = `required:
  - { name: time, type: _types.basics.string }
fields:
  queries:
    - { name: query, type: _types.basics.string, pii: false }
  services:
    - { name: service, type: _types.basics.string, pii: false }
  protocols:
    - { name: protocol, type: _types.basics.string, pii: false }
  flows:
    - { name: flow, type: _types.basics.string, pii: false }
  actions:
    - { name: action, type: _types.basics.string, pii: false }
`

func checkLogFieldGroups(t *testing.T, doc string) []string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/logs.yaml", doc)
	c := &Checker{root: root}
	c.checkLogFields()
	return c.errs
}

func TestLogFieldGroupsValid(t *testing.T) {
	if errs := checkLogFieldGroups(t, validLogFieldGroupsDoc); len(errs) != 0 {
		t.Fatalf("valid log field groups rejected: %v", errs)
	}
}

func TestLogFieldGroupsRequireAllLayers(t *testing.T) {
	missing := strings.Replace(validLogFieldGroupsDoc, "  flows:\n    - { name: flow, type: _types.basics.string, pii: false }\n", "", 1)
	got := strings.Join(checkLogFieldGroups(t, missing), "\n")
	if !strings.Contains(got, "fields is missing aspect group flows") {
		t.Fatalf("missing aspect group not reported: %s", got)
	}
	mustContainRule(t, checkLogFieldGroups(t, missing), "log-field-groups")

	empty := strings.Replace(validLogFieldGroupsDoc, "  flows:\n    - { name: flow, type: _types.basics.string, pii: false }\n", "  flows: []\n", 1)
	got = strings.Join(checkLogFieldGroups(t, empty), "\n")
	if !strings.Contains(got, "fields.flows must declare at least one field") {
		t.Fatalf("empty aspect group not reported: %s", got)
	}
}

func TestLogFieldGroupsMustBeCustomizedPerLayer(t *testing.T) {
	doc := strings.Replace(validLogFieldGroupsDoc, "    - { name: flow,", "    - { name: service,", 1)
	errs := checkLogFieldGroups(t, doc)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "fields.flows must declare at least one field unique to this implementation layer") {
		t.Fatalf("duplicated layer field sets not reported: %s", got)
	}
	mustContainRule(t, errs, "log-field-groups")
}

func TestLogFieldGroupsRejectDuplicateAndRequiredOverlap(t *testing.T) {
	doc := strings.Replace(validLogFieldGroupsDoc,
		"  queries:\n    - { name: query, type: _types.basics.string, pii: false }\n",
		"  queries:\n    - { name: query, type: _types.basics.string, pii: false }\n    - { name: query, type: _types.basics.string, pii: false }\n    - { name: time, type: _types.basics.string, pii: false }\n", 1)
	got := strings.Join(checkLogFieldGroups(t, doc), "\n")
	for _, want := range []string{
		"fields.queries[1] duplicate query",
		"fields.queries[2] (time) must not duplicate required",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	doc = strings.Replace(validLogFieldGroupsDoc,
		"required:\n  - { name: time, type: _types.basics.string }\n",
		"required:\n  - { name: time, type: _types.basics.string }\n  - { name: time, type: _types.basics.string }\n", 1)
	got = strings.Join(checkLogFieldGroups(t, doc), "\n")
	if !strings.Contains(got, "required[1] duplicate time") {
		t.Fatalf("duplicate required field not reported: %s", got)
	}
}

func TestLogFieldGroupsRejectConflictingSharedFields(t *testing.T) {
	doc := strings.Replace(validLogFieldGroupsDoc,
		"  queries:\n    - { name: query, type: _types.basics.string, pii: false }\n",
		"  queries:\n    - { name: query, type: _types.basics.string, pii: false }\n    - { name: duration_ms, type: _types.basics.integer.32, pii: false }\n", 1)
	doc = strings.Replace(doc,
		"  services:\n    - { name: service, type: _types.basics.string, pii: false }\n",
		"  services:\n    - { name: service, type: _types.basics.string, pii: false }\n    - { name: duration_ms, type: _types.basics.string, pii: false }\n", 1)
	got := strings.Join(checkLogFieldGroups(t, doc), "\n")
	if !strings.Contains(got, "fields.services[1] (duration_ms) conflicts with fields.queries definition") {
		t.Fatalf("conflicting shared field type not reported: %s", got)
	}

	doc = strings.Replace(validLogFieldGroupsDoc,
		"  queries:\n    - { name: query, type: _types.basics.string, pii: false }\n",
		"  queries:\n    - { name: query, type: _types.basics.string, pii: false }\n    - { name: duration_ms, type: _types.basics.integer.32, pii: false }\n", 1)
	doc = strings.Replace(doc,
		"  services:\n    - { name: service, type: _types.basics.string, pii: false }\n",
		"  services:\n    - { name: service, type: _types.basics.string, pii: false }\n    - { name: duration_ms, type: _types.basics.integer.32, pii: true }\n", 1)
	got = strings.Join(checkLogFieldGroups(t, doc), "\n")
	if !strings.Contains(got, "fields.services[1] (duration_ms) conflicts with fields.queries definition") {
		t.Fatalf("conflicting shared field pii not reported: %s", got)
	}
}

func TestLogContractIsGroupedAspectOnly(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/logs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"format", "timestamp", "level_field", "pii_source", "rules", "never_log"} {
		if _, ok := doc[removed]; ok {
			t.Fatalf("platform.logs still declares removed field %q", removed)
		}
	}
	fields, ok := asMap(doc["fields"])
	if !ok {
		t.Fatal("platform.logs.fields must be an object")
	}
	if len(fields) != len(logFieldAspectGroups) {
		t.Fatalf("platform.logs.fields must have exactly %d aspect groups, got %v", len(logFieldAspectGroups), sortedKeysOf(fields))
	}
	for _, group := range logFieldAspectGroups {
		if len(asList(fields[group])) == 0 {
			t.Fatalf("platform.logs.fields.%s must not be empty", group)
		}
		for _, raw := range asList(fields[group]) {
			item, _ := asMap(raw)
			if _, ok := item["required_for"]; ok {
				t.Fatalf("platform.logs.fields.%s still declares removed field required_for", group)
			}
			if _, ok := item["ref"]; ok {
				t.Fatalf("platform.logs.fields.%s still declares removed field ref", group)
			}
		}
	}
	meta, err := loadYAML(filepath.Join(root, "contracts/_meta/platform.logs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	nodes, _ := asMap(meta["nodes"])
	for _, raw := range asList(nodes["log_field"]) {
		item, _ := asMap(raw)
		if stringValue(item["name"]) == "ref" {
			t.Fatal("platform.logs nodes.log_field still declares removed field ref")
		}
	}
	c := &Checker{root: root}
	c.checkLogFields()
	if len(c.errs) != 0 {
		t.Fatalf("repository platform.logs rejected: %v", c.errs)
	}
}

func TestContractIDsIncludeFieldPath(t *testing.T) {
	root := repoRoot(t)
	valid := []*regexp.Regexp{
		regexp.MustCompile(`platform\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Z0-9_]*`),
		regexp.MustCompile(`platform\.i18n\.[a-z][a-z0-9_]*\.strings\.[a-z][a-z0-9_.]*`),
		regexp.MustCompile(`cap\.queues\.queues\.[a-z][a-z0-9_]*`),
		regexp.MustCompile(`cap\.crons\.crons\.[a-z][a-z0-9_]*`),
	}
	banned := []*regexp.Regexp{
		regexp.MustCompile(`platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*`),
		regexp.MustCompile(`platform\.i18n\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_.]*`),
		regexp.MustCompile(`cap\.queues\.[a-z][a-z0-9_]*`),
		regexp.MustCompile(`cap\.crons\.[a-z][a-z0-9_]*`),
	}
	for _, file := range walkYAML(root, "contracts") {
		// platform.architecture 的 tree 必须逐字列出真实文件 basename（如 cap.queues.yaml），
		// 它表达的是文件系统路径而不是契约 ID 引用；其余契约仍执行 ID 字段路径检查。
		if relPath(root, file) == archContractRel {
			continue
		}
		body := string(mustRead(t, file))
		for _, re := range valid {
			body = re.ReplaceAllString(body, "")
		}
		for _, re := range banned {
			if match := re.FindString(body); match != "" {
				t.Fatalf("%s contains ID without field segment: %q", file, match)
			}
		}
	}
}
