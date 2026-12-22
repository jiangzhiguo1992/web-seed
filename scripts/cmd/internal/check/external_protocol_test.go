package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestExternalProtocolContractOnRepo(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.protocols.external")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.checkExternalProtocols(schema)
	if len(c.errs) != 0 {
		t.Fatalf("external protocol contracts rejected: %v", c.errs)
	}
	const opID = "cap.protocols.external.huawei_sms.operations.send_sms"
	op, ok := c.externalProtocolOps[opID]
	if !ok {
		t.Fatalf("external protocol operation %s not registered: %v", opID, c.externalProtocolOps)
	}
	if !op.RequestFields["template_id"].Required || op.RequestFields["template_id"].WireName != "templateId" {
		t.Fatalf("request wire field metadata = %#v", op.RequestFields)
	}
	if op.ResponseFields["result"].Type != "_types.basics.json" {
		t.Fatalf("response wire field metadata = %#v", op.ResponseFields)
	}
	doc, err := loadYAML(filepath.Join(root, "contracts/capabilities/protocols/external/huawei_sms.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	transport, _ := asMap(doc["transport"])
	if transport["protocol"] != "https" || transport["method"] != "POST" || transport["content_type"] != "application/x-www-form-urlencoded" {
		t.Fatalf("huawei_sms transport = %#v", transport)
	}
	if !strings.Contains(stringValue(transport["endpoint"]), "/sms/batchSendSms/v1") {
		t.Fatalf("huawei_sms endpoint = %v", transport["endpoint"])
	}
	auth, _ := asMap(doc["auth"])
	if auth["id"] != "huawei_wsse" || !strings.Contains(strings.Join(stringList(auth["rules"]), "\n"), "PasswordDigest") {
		t.Fatalf("huawei_sms auth = %#v", auth)
	}
	if got := len(asList(doc["constraints"])); got < 5 {
		t.Fatalf("huawei_sms constraints = %d, want detailed integration rules", got)
	}
}

func TestExternalProtocolRejectsMismatchedID(t *testing.T) {
	root := t.TempDir()
	repo := repoRoot(t)
	body, err := os.ReadFile(filepath.Join(repo, "contracts/capabilities/protocols/external/huawei_sms.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(body), "id: cap.protocols.external.huawei_sms", "id: cap.protocols.external.wrong_name", 1)
	writeCapFile(t, root, "contracts/capabilities/protocols/external/huawei_sms.yaml", bad)
	schema, _, err := contractspec.LoadSchemaByType(repo, "cap.protocols.external")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.checkExternalProtocols(schema)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol]") || !strings.Contains(got, "must be") {
		t.Fatalf("external protocol id mismatch not reported: %v", c.errs)
	}
}

func TestExternalProtocolRejectsDuplicateOperation(t *testing.T) {
	root := t.TempDir()
	repo := repoRoot(t)
	body, err := os.ReadFile(filepath.Join(repo, "contracts/capabilities/protocols/external/huawei_sms.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// 复制一份 send_sms operation 形成重复 id：在 operations 列表末尾插入简化块。
	src := string(body)
	idx := strings.Index(src, "constraints:\n")
	if idx < 0 {
		t.Fatal("constraints section missing")
	}
	dup := strings.Replace(src[:idx], "  - id: send_sms\n", "  - id: send_sms\n    summary: duplicate\n    request: { fields: [] }\n    response: { fields: [] }\n  - id: send_sms\n", 1) + src[idx:]
	writeCapFile(t, root, "contracts/capabilities/protocols/external/huawei_sms.yaml", dup)
	schema, _, err := contractspec.LoadSchemaByType(repo, "cap.protocols.external")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.checkExternalProtocols(schema)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol]") || !strings.Contains(got, "duplicate id") {
		t.Fatalf("duplicate external protocol operation not reported: %v", c.errs)
	}
}

func externalProtocolSchemaAndRoot(t *testing.T) (*Schema, string) {
	t.Helper()
	repo := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(repo, "cap.protocols.external")
	if err != nil {
		t.Fatal(err)
	}
	return schema, repo
}

func TestExternalProtocolWireAndAuthChecks(t *testing.T) {
	schema, repo := externalProtocolSchemaAndRoot(t)
	body, err := os.ReadFile(filepath.Join(repo, "contracts/capabilities/protocols/external/huawei_sms.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	run := func(text string) string {
		t.Helper()
		root := t.TempDir()
		writeCapFile(t, root, "contracts/capabilities/protocols/external/huawei_sms.yaml", text)
		c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
		c.checkExternalProtocols(schema)
		return strings.Join(c.errs, "\n")
	}
	t.Run("wire names normalize to same step field", func(t *testing.T) {
		line := `          - { name: templateId, type: _types.basics.string, required: true, description: "短信模板 ID（1-32 位）；必须与 templateParas 变量数量/长度匹配且模板已审核通过" }`
		text := strings.Replace(string(body), line, line+"\n          - { name: template_id, type: _types.basics.string, required: true, description: \"重复归一字段\" }", 1)
		if text == string(body) {
			t.Fatal("templateId fixture anchor not found")
		}
		if got := run(text); !strings.Contains(got, "[external-protocol]") || !strings.Contains(got, "both normalize to") {
			t.Fatalf("normalized wire collision not reported: %s", got)
		}
	})
	t.Run("secret credential without env", func(t *testing.T) {
		text := strings.Replace(string(body), "env: HUAWEI_SMS_APP_SECRET, ", "", 1)
		if text == string(body) {
			t.Fatal("app_secret fixture anchor not found")
		}
		if got := run(text); !strings.Contains(got, "[external-protocol]") || !strings.Contains(got, "secret credential must declare env") {
			t.Fatalf("secret credential without env not reported: %s", got)
		}
	})
	t.Run("endpoint placeholder must be credential", func(t *testing.T) {
		text := strings.Replace(string(body), "smsapi.{region}", "smsapi.{unknown_region}", 1)
		if got := run(text); !strings.Contains(got, "[external-protocol]") || !strings.Contains(got, "placeholder {unknown_region} is not declared") {
			t.Fatalf("endpoint placeholder not declared not reported: %s", got)
		}
	})
}

func TestExternalProtocolStepWireMapping(t *testing.T) {
	op := externalProtocolOperation{
		RequestFields: map[string]externalProtocolField{
			"from":           {WireName: "from", Type: "_types.basics.string", Required: true},
			"to":             {WireName: "to", Type: "_types.basics.string", Required: true},
			"template_id":    {WireName: "templateId", Type: "_types.basics.string", Required: true},
			"template_paras": {WireName: "templateParas", Type: "_types.basics.string", Required: false},
		},
		ResponseFields: map[string]externalProtocolField{
			"code":   {WireName: "code", Type: "_types.basics.string", Required: true},
			"result": {WireName: "result", Type: "_types.basics.json", Required: false},
		},
	}
	step := func(outputs ...any) map[string]any {
		return map[string]any{"output": outputs}
	}
	validInput := map[string]any{"from": "params.from", "to": "params.to", "template_id": "params.templateId"}
	c := &Checker{}
	c.checkExternalProtocolStep(op, validInput, step(map[string]any{"id": "code", "type": "_types.basics.string"}), "rel", "send_sms", "cap.services.x.services.send", serviceMeta{})
	if len(c.errs) != 0 {
		t.Fatalf("valid protocol wire mapping reported: %v", c.errs)
	}

	c = &Checker{}
	c.checkExternalProtocolStep(op, map[string]any{"from": "params.from", "to": "params.to"}, step(map[string]any{"id": "code", "type": "_types.basics.string"}), "rel", "send_sms", "cap.services.x.services.send", serviceMeta{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol-ref]") || !strings.Contains(got, "missing required request field template_id") {
		t.Fatalf("missing required protocol input not reported: %s", got)
	}

	c = &Checker{}
	c.checkExternalProtocolStep(op, map[string]any{"from": "params.from", "to": "params.to", "template_id": "params.templateId", "unknown": "x"}, step(map[string]any{"id": "code", "type": "_types.basics.string"}), "rel", "send_sms", "cap.services.x.services.send", serviceMeta{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol-ref]") || !strings.Contains(got, "protocol input \"unknown\" is not declared") {
		t.Fatalf("unknown protocol input not reported: %s", got)
	}

	c = &Checker{}
	c.checkExternalProtocolStep(op, validInput, step(
		map[string]any{"id": "code", "type": "_types.basics.integer.32"},
		map[string]any{"id": "ghost", "type": "_types.basics.string"},
	), "rel", "send_sms", "cap.services.x.services.send", serviceMeta{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"does not match response field type", "protocol output \"ghost\" is not declared"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestExternalProtocolRequestParamMappings(t *testing.T) {
	serviceID := "cap.services.x.services.send"
	op := externalProtocolOperation{
		RequestFields:  map[string]externalProtocolField{},
		ResponseFields: map[string]externalProtocolField{},
		ParamMappings: []externalProtocolParamMapping{
			{Section: "query", Name: "tenant", To: serviceID + ".params.tenant", Type: "_types.basics.string", Required: true},
			{Section: "header", Name: "X-Trace", To: serviceID + ".params.trace_id", Type: "_types.basics.string", Required: true},
		},
	}
	target := serviceMeta{id: serviceID, paramDecls: map[string]string{
		"tenant":   "_types.basics.string",
		"trace_id": "_types.basics.string",
	}}
	c := &Checker{}
	c.checkExternalProtocolStep(op, map[string]any{}, map[string]any{"output": []any{}}, "rel", "send", serviceID, target)
	if len(c.errs) != 0 {
		t.Fatalf("valid request param mappings reported: %v", c.errs)
	}

	bad := op
	bad.ParamMappings = []externalProtocolParamMapping{{Section: "query", Name: "tenant", To: serviceID + ".params.missing", Type: "_types.basics.string", Required: true}}
	c = &Checker{}
	c.checkExternalProtocolStep(bad, map[string]any{}, map[string]any{"output": []any{}}, "rel", "send", serviceID, target)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol-ref]") || !strings.Contains(got, "references unknown service param") {
		t.Fatalf("dangling request param mapping not reported: %s", got)
	}

	bad = op
	bad.ParamMappings = []externalProtocolParamMapping{{Section: "header", Name: "X-Tenant", To: "cap.services.other.services.send.params.tenant", Type: "_types.basics.string", Required: true}}
	c = &Checker{}
	c.checkExternalProtocolStep(bad, map[string]any{}, map[string]any{"output": []any{}}, "rel", "send", serviceID, target)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol-ref]") || !strings.Contains(got, "must map to service param") {
		t.Fatalf("mismatched service param mapping not reported: %s", got)
	}

	bad = op
	bad.ParamMappings = []externalProtocolParamMapping{{Section: "query", Name: "tenant", To: serviceID + ".params.tenant", Type: "_types.basics.integer.32", Required: true}}
	c = &Checker{}
	c.checkExternalProtocolStep(bad, map[string]any{}, map[string]any{"output": []any{}}, "rel", "send", serviceID, target)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[external-protocol-ref]") || !strings.Contains(got, "differs from service param") {
		t.Fatalf("incompatible request param type not reported: %s", got)
	}
}

func TestExternalProtocolBodyFieldParamMapping(t *testing.T) {
	serviceID := "cap.services.x.services.Send"
	target := serviceMeta{id: serviceID, paramDecls: map[string]string{"template_id": "_types.basics.string"}}
	makeOp := func(to, typ string) externalProtocolOperation {
		return externalProtocolOperation{
			RequestFields: map[string]externalProtocolField{
				"template_id": {WireName: "templateId", Type: typ, To: to},
			},
			ResponseFields: map[string]externalProtocolField{},
		}
	}
	step := map[string]any{"output": []any{}}
	c := &Checker{}
	c.checkExternalProtocolStep(makeOp(serviceID+".params.template_id", "_types.basics.string"), map[string]any{}, step, "rel", "send", serviceID, target)
	if len(c.errs) != 0 {
		t.Fatalf("valid body field to mapping reported: %v", c.errs)
	}
	for _, tc := range []struct {
		name, to, typ, want string
	}{
		{"dangling", serviceID + ".params.missing", "_types.basics.string", "references unknown service param"},
		{"wrong service", "cap.services.other.services.Send.params.template_id", "_types.basics.string", "must map to service param"},
		{"type mismatch", serviceID + ".params.template_id", "_types.basics.integer.32", "differs from service param"},
	} {
		c := &Checker{}
		c.checkExternalProtocolStep(makeOp(tc.to, tc.typ), map[string]any{}, step, "rel", "send", serviceID, target)
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[external-protocol-ref]") || !strings.Contains(got, tc.want) {
			t.Fatalf("%s body field to mapping not reported: %s", tc.name, got)
		}
	}
}
