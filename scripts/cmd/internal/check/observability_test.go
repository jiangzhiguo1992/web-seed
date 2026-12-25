package check

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

const validLogFieldGroupsDoc = `required:
  - { id: time, type: _types.basics.string }
fields:
  queries:
    - { id: query, type: _types.basics.string, pii: false }
  services:
    - { id: service, type: _types.basics.string, pii: false }
  protocols:
    - { id: protocol, type: _types.basics.string, pii: false }
  flows:
    - { id: flow, type: _types.basics.string, pii: false }
  actions:
    - { id: action, type: _types.basics.string, pii: false }
`

func checkLogFieldGroups(t *testing.T, doc string) []string {
	t.Helper()
	root := t.TempDir()
	full := "id: plug.logs\nsummary: \"x\"\nschema_version: 1\nstability: draft\ndo_not: []\n" + doc
	writeFixtureFile(t, root, "contracts/plug/logs.yaml", full)
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "plug.logs")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	loaded, err := loadYAML(filepath.Join(root, "contracts/plug/logs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c.validateDoc(loaded, schema.Fields, "contracts/plug/logs.yaml")
	c.checkLogFields()
	return c.errs
}

func TestLogFieldGroupsValid(t *testing.T) {
	if errs := checkLogFieldGroups(t, validLogFieldGroupsDoc); len(errs) != 0 {
		t.Fatalf("valid log field groups rejected: %v", errs)
	}
}

func TestLogFieldEnumsMustMatchSourceTemplates(t *testing.T) {
	c := &Checker{root: repoRoot(t)}
	c.checkLogFieldEnums("contracts/plug/logs.yaml", map[string][]string{
		"actionStepKind": {"actions", "broadcasts", "operations", "perm", "providers", "views", "when"},
	})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[log-field-groups]") || !strings.Contains(got, "actionStepKind") {
		t.Fatalf("stale log field enum accepted: %v", c.errs)
	}
	c.errs = nil
	c.checkLogFieldEnums("contracts/plug/logs.yaml", map[string][]string{
		"actionStepKind": {"actions", "broadcasts", "operations", "providers", "views", "when"},
	})
	if len(c.errs) != 0 {
		t.Fatalf("current log field enum rejected: %v", c.errs)
	}
}

func TestLogFieldGroupsRequireAllLayers(t *testing.T) {
	missing := strings.Replace(validLogFieldGroupsDoc, "  flows:\n    - { id: flow, type: _types.basics.string, pii: false }\n", "", 1)
	missingErrs := checkLogFieldGroups(t, missing)
	got := strings.Join(missingErrs, "\n")
	if !strings.Contains(got, "[schema.required]") || !strings.Contains(got, `missing required field "flows"`) {
		t.Fatalf("missing aspect group must be owned by schema.required: %s", got)
	}

	empty := strings.Replace(validLogFieldGroupsDoc, "  flows:\n    - { id: flow, type: _types.basics.string, pii: false }\n", "  flows: []\n", 1)
	got = strings.Join(checkLogFieldGroups(t, empty), "\n")
	if !strings.Contains(got, "[schema.range]") || !strings.Contains(got, "0 items < min_items 1") {
		t.Fatalf("empty aspect group must be owned by schema.range: %s", got)
	}
}

func TestLogFieldGroupsMustBeCustomizedPerLayer(t *testing.T) {
	doc := strings.Replace(validLogFieldGroupsDoc, "    - { id: flow,", "    - { id: service,", 1)
	errs := checkLogFieldGroups(t, doc)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "fields.flows must declare at least one field unique to this implementation layer") {
		t.Fatalf("duplicated layer field sets not reported: %s", got)
	}
	mustContainRule(t, errs, "log-field-groups")
}

func TestLogFieldGroupsRejectDuplicateAndRequiredOverlap(t *testing.T) {
	doc := strings.Replace(validLogFieldGroupsDoc,
		"  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n",
		"  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n    - { id: query, type: _types.basics.string, pii: false }\n    - { id: time, type: _types.basics.string, pii: false }\n", 1)
	got := strings.Join(checkLogFieldGroups(t, doc), "\n")
	for _, want := range []string{
		"[schema.unique]",
		`duplicate "query"`,
		"fields.queries[2] (time) must not duplicate required",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	doc = strings.Replace(validLogFieldGroupsDoc,
		"required:\n  - { id: time, type: _types.basics.string }\n",
		"required:\n  - { id: time, type: _types.basics.string }\n  - { id: time, type: _types.basics.string }\n", 1)
	got = strings.Join(checkLogFieldGroups(t, doc), "\n")
	if !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "time"`) {
		t.Fatalf("duplicate required field must be owned by schema.unique: %s", got)
	}
}

func TestLogFieldGroupsRejectConflictingSharedFields(t *testing.T) {
	doc := strings.Replace(validLogFieldGroupsDoc,
		"  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n",
		"  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n    - { id: duration_ms, type: _types.basics.integer.32, pii: false }\n", 1)
	doc = strings.Replace(doc,
		"  services:\n    - { id: service, type: _types.basics.string, pii: false }\n",
		"  services:\n    - { id: service, type: _types.basics.string, pii: false }\n    - { id: duration_ms, type: _types.basics.string, pii: false }\n", 1)
	got := strings.Join(checkLogFieldGroups(t, doc), "\n")
	if !strings.Contains(got, "fields.services[1] (duration_ms) conflicts with fields.queries definition") {
		t.Fatalf("conflicting shared field type not reported: %s", got)
	}

	doc = strings.Replace(validLogFieldGroupsDoc,
		"  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n",
		"  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n    - { id: duration_ms, type: _types.basics.integer.32, pii: false }\n", 1)
	doc = strings.Replace(doc,
		"  services:\n    - { id: service, type: _types.basics.string, pii: false }\n",
		"  services:\n    - { id: service, type: _types.basics.string, pii: false }\n    - { id: duration_ms, type: _types.basics.integer.32, pii: true }\n", 1)
	got = strings.Join(checkLogFieldGroups(t, doc), "\n")
	if !strings.Contains(got, "fields.services[1] (duration_ms) conflicts with fields.queries definition") {
		t.Fatalf("conflicting shared field pii not reported: %s", got)
	}
}

func TestLogContractIsGroupedAspectOnly(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/plug/logs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"format", "timestamp", "level_field", "pii_source", "rules", "never_log"} {
		if _, ok := doc[removed]; ok {
			t.Fatalf("plug.logs still declares removed field %q", removed)
		}
	}
	fields, ok := asMap(doc["fields"])
	if !ok {
		t.Fatal("plug.logs.fields must be an object")
	}
	if len(fields) != len(logFieldAspectGroups) {
		t.Fatalf("plug.logs.fields must have exactly %d aspect groups, got %v", len(logFieldAspectGroups), sortedKeysOf(fields))
	}
	for _, group := range logFieldAspectGroups {
		if len(asList(fields[group])) == 0 {
			t.Fatalf("plug.logs.fields.%s must not be empty", group)
		}
		for _, raw := range asList(fields[group]) {
			item, _ := asMap(raw)
			if _, ok := item["required_for"]; ok {
				t.Fatalf("plug.logs.fields.%s still declares removed field required_for", group)
			}
			if _, ok := item["ref"]; ok {
				t.Fatalf("plug.logs.fields.%s still declares removed field ref", group)
			}
		}
	}
	meta, err := loadYAML(filepath.Join(root, "contracts/_meta/plug.logs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	nodes, _ := asMap(meta["nodes"])
	for _, raw := range asList(nodes["log_field"]) {
		item, _ := asMap(raw)
		if stringValue(item["name"]) == "ref" {
			t.Fatal("plug.logs nodes.log_field still declares removed field ref")
		}
	}
	c := &Checker{root: root}
	c.checkLogFields()
	if len(c.errs) != 0 {
		t.Fatalf("repository plug.logs rejected: %v", c.errs)
	}
}

func TestContractIDsIncludeFieldPath(t *testing.T) {
	root := repoRoot(t)
	valid := []*regexp.Regexp{
		regexp.MustCompile(`plug\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Za-z0-9]*`),
		regexp.MustCompile(`plug\.i18n\.[a-z][a-z0-9_]*\.strings\.[A-Z][A-Za-z0-9_.]*`),
		regexp.MustCompile(`biz\.queues\.queues\.[A-Z][A-Za-z0-9]*`),
		regexp.MustCompile(`biz\.crons\.crons\.[A-Z][A-Za-z0-9]*`),
	}
	banned := []*regexp.Regexp{
		regexp.MustCompile(`plug\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Za-z0-9]*`),
		regexp.MustCompile(`plug\.i18n\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_.]*`),
		regexp.MustCompile(`biz\.queues\.[a-z][a-z0-9_]*`),
		regexp.MustCompile(`biz\.crons\.[a-z][a-z0-9_]*`),
	}
	for _, file := range walkYAML(root, "contracts") {
		// plug.architecture 的 tree 与 index 必须逐字列出真实文件路径（如 biz.queues.yaml），
		// 它们表达的是文件系统路径而不是契约 ID 引用；其余契约仍执行 ID 字段路径检查。
		if rel := relPath(root, file); rel == archContractRel || rel == "contracts/index.yaml" {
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

func TestMiddlewareAndLogIDsAreLowerCamel(t *testing.T) {
	root := repoRoot(t)
	lowerCamel := regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)

	mwSchema, _, err := contractspec.LoadSchemaByType(root, "plug.protocol.http.middleware")
	if err != nil {
		t.Fatal(err)
	}
	chain, ok := contractspec.FindField(mwSchema.Fields, "chain")
	if !ok {
		t.Fatal("middleware chain field missing")
	}
	mwID, ok := contractspec.FindField(chain.ItemFields, "id")
	if !ok || !match(mwID.Pattern, "requestId") || match(mwID.Pattern, "request_id") {
		t.Fatalf("middleware id pattern = %q, want lowerCamelCase", mwID.Pattern)
	}
	mwDoc, err := loadYAML(filepath.Join(root, "contracts/plug/protocol/http/middleware.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range asList(mwDoc["chain"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if id == "" || !lowerCamel.MatchString(id) {
			t.Fatalf("middleware id %q is not lowerCamelCase", id)
		}
	}

	logSchema, _, err := contractspec.LoadSchemaByType(root, "plug.logs")
	if err != nil {
		t.Fatal(err)
	}
	required, ok := contractspec.FindField(logSchema.Fields, "required")
	if !ok {
		t.Fatal("plug.logs required field missing")
	}
	logID, ok := contractspec.FindField(required.ItemFields, "id")
	if !ok || !match(logID.Pattern, "requestId") || match(logID.Pattern, "request_id") {
		t.Fatalf("plug.logs id pattern = %q, want lowerCamelCase", logID.Pattern)
	}
	logDoc, err := loadYAML(filepath.Join(root, "contracts/plug/logs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range asList(logDoc["required"]) {
		item, _ := asMap(raw)
		if id := stringValue(item["id"]); id == "" || !lowerCamel.MatchString(id) {
			t.Fatalf("plug.logs required id %q is not lowerCamelCase", id)
		}
	}
	fields, _ := asMap(logDoc["fields"])
	for _, group := range logFieldAspectGroups {
		for _, raw := range asList(fields[group]) {
			item, _ := asMap(raw)
			if id := stringValue(item["id"]); id == "" || !lowerCamel.MatchString(id) {
				t.Fatalf("plug.logs.fields.%s id %q is not lowerCamelCase", group, id)
			}
		}
	}
}
