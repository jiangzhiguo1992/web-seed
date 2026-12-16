package check

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func auditRecordPathErrors(t *testing.T, rel, old, new string) []string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repoRoot(t), "contracts"), filepath.Join(root, "contracts"))
	if old != "" {
		path := filepath.Join(root, rel)
		body := string(mustRead(t, path))
		if !strings.Contains(body, old) {
			t.Fatalf("mutation anchor not found in %s: %q", rel, old)
		}
		writeCapFile(t, root, rel, strings.Replace(body, old, new, 1))
	}
	c := &Checker{root: root}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/access.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	storage, _ := asMap(doc["storage"])
	records := c.parseAccessRecords("contracts/platform/access.yaml", storage)
	c.checkAccessRecordWiring("contracts/platform/access.yaml", records)
	c.checkAccessRecordScenarios("contracts/platform/access.yaml", records)
	return c.errs
}

func TestAuditRecordWiringAndScenariosValid(t *testing.T) {
	if errs := auditRecordPathErrors(t, "", "", ""); len(errs) != 0 {
		t.Fatalf("valid audit record wiring rejected: %v", errs)
	}
}

func TestAuditRecordWiringRejectsBrokenFieldPath(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		old  string
		new  string
		want string
	}{
		{
			name: "missing schema property",
			rel:  "contracts/capabilities/services/audit.yaml",
			old: `      - { id: trace_id, schema: { type: _types.basics.string }, required: true, description: "调用链 trace ID" }
`,
			want: "storage.records.backend field trace_id is not declared in cap.services.audit.schemas.AuditEvent",
		},
		{
			name: "missing service step assignment",
			rel:  "contracts/capabilities/services/audit.yaml",
			old: `          - { id: trace_id, value: params.record.trace_id, description: "调用链 trace ID" }
`,
			want: "audit write step input has no assignment for storage.records.backend field trace_id",
		},
		{
			name: "missing query param",
			rel:  "contracts/data/queries/audit.yaml",
			old: `      - { id: trace_id, type: _types.basics.string, column: data.tables.audit_backend_log.columns.trace_id }
`,
			want: "audit insert query data.queries.audit.queries.insert_audit_backend_log has no param trace_id for storage.records.backend field",
		},
		{
			name: "wrong schema required flag",
			rel:  "contracts/capabilities/services/audit.yaml",
			old:  `      - { id: trace_id, schema: { type: _types.basics.string }, required: true, description: "调用链 trace ID" }`,
			new:  `      - { id: trace_id, schema: { type: _types.basics.string }, nullable: true, description: "调用链 trace ID" }`,
			want: "storage.records.backend.required field trace_id must be required in cap.services.audit.schemas.AuditEvent",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := auditRecordPathErrors(t, tc.rel, tc.old, tc.new)
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "access-record-wiring")
		})
	}
}

func TestAuditRecordScenariosRejectMissingFields(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		old  string
		new  string
		want string
	}{
		{
			name: "table scenario input missing field",
			rel:  "contracts/scenarios/tables/audit.yaml",
			old: `      trace_id: "trace-1001"
`,
			want: "input is missing storage.records.backend field trace_id",
		},
		{
			name: "table scenario expected row missing field",
			rel:  "contracts/scenarios/tables/audit.yaml",
			old:  `, trace_id: "trace-1001"`,
			want: "expect.db.added has no storage.records.backend field trace_id",
		},
		{
			name: "protocol scenario body missing field",
			rel:  "contracts/scenarios/protocols/http/audit.yaml",
			old: `            trace_id: "trace-1002"
`,
			want: "when.body is missing storage.records.frontend field trace_id",
		},
		{
			name: "protocol scenario expected row missing field",
			rel:  "contracts/scenarios/protocols/http/audit.yaml",
			old:  `, trigger: "click"`,
			want: "expect.db.added has no storage.records.frontend field trigger",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := auditRecordPathErrors(t, tc.rel, tc.old, tc.new)
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "access-record-scenario")
		})
	}
}

func TestAuditRecordFieldsProjectedToGeneratedModelAndSQL(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/access.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	storage, _ := asMap(doc["storage"])
	records := c.parseAccessRecords("contracts/platform/access.yaml", storage)
	model := string(mustRead(t, filepath.Join(root, "apps/api/internal/generated/model/model_gen.go")))
	sqlFiles := []string{"apps/api/schema.sql", "apps/api/migrations/0001_baseline.sql"}
	for _, side := range accessRecordSideOrder {
		fields := accessRecordFieldSet(records[side])
		typeName := "auditBackendLog"
		tableName := "audit_backend_log"
		if side == "frontend" {
			typeName = "auditFrontendLog"
			tableName = "audit_frontend_log"
		}
		start := strings.Index(model, "type "+typeName+" struct {")
		if start < 0 {
			t.Fatalf("generated model has no %s", typeName)
		}
		end := strings.Index(model[start:], "\n}")
		if end < 0 {
			t.Fatalf("generated model %s has no closing brace", typeName)
		}
		block := model[start : start+end]
		for _, field := range sortedKeys(fields) {
			if !strings.Contains(block, `json:"`+field+`"`) {
				t.Errorf("%s generated model is missing json field %s", typeName, field)
			}
		}
		for _, sqlFile := range sqlFiles {
			schema := string(mustRead(t, filepath.Join(root, sqlFile)))
			ddl := regexp.MustCompile(`(?s)CREATE TABLE "` + tableName + `".*?\);`).FindString(schema)
			if ddl == "" {
				t.Fatalf("%s has no CREATE TABLE for %s", sqlFile, tableName)
			}
			for _, field := range sortedKeys(fields) {
				if !regexp.MustCompile(`(?m)^\s+"` + regexp.QuoteMeta(field) + `"\s`).MatchString(ddl) {
					t.Errorf("%s DDL is missing column %s in %s", tableName, field, sqlFile)
				}
			}
		}
	}
}
