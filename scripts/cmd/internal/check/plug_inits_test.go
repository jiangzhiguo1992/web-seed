package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validInitsDoc() map[string]any {
	return map[string]any{
		"backend": []any{
			map[string]any{"id": "initLogging", "summary": "x", "rule": "初始化日志"},
			map[string]any{"id": "startX", "summary": "x", "cron": "biz.crons.crons.X"},
			map[string]any{"id": "init_token", "summary": "x", "service": "biz.services.token.services.init"},
		},
		"frontend": map[string]any{
			"admin": []any{
				map[string]any{"id": "_prepare", "summary": "x", "rule": "初始化本地状态"},
				map[string]any{"id": "_profile", "summary": "x", "flow": "view.flows.auth.operations.profile"},
			},
		},
	}
}

func initsChecker(doc map[string]any) *Checker {
	return &Checker{
		initsDoc:   doc,
		initsRel:   "contracts/plug/inits.yaml",
		cronIDs:    map[string]bool{"biz.crons.crons.X": true},
		serviceIDs: map[string]bool{"biz.services.token.services.init": true},
		serviceParamDecls: map[string]map[string]string{
			"biz.services.token.services.init": {"ctx": "context.Context"},
		},
		flowOperations:  map[string]map[string]bool{"view.flows.auth": {"profile": true}},
		flowOwnerClient: map[string]string{"view.flows.auth": "plug.registry.clients.admin"},
		clients:         map[string]clientInfo{"admin": {Name: "admin"}},
	}
}

func TestPlugInitsValid(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.checkPlugInits()
	if len(c.errs) != 0 {
		t.Fatalf("valid inits rejected: %v", c.errs)
	}
}

func TestPlugInitsRejectsUnknownService(t *testing.T) {
	doc := validInitsDoc()
	method := doc["backend"].([]any)[2].(map[string]any)
	method["service"] = "biz.services.missing.services.init"
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-refs]") {
		t.Fatalf("unknown service not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsUnknownCron(t *testing.T) {
	doc := validInitsDoc()
	method := doc["backend"].([]any)[1].(map[string]any)
	method["cron"] = "biz.crons.crons.Missing"
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-refs]") {
		t.Fatalf("unknown cron not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsUnknownFlow(t *testing.T) {
	doc := validInitsDoc()
	method := doc["frontend"].(map[string]any)["admin"].([]any)[1].(map[string]any)
	method["flow"] = "view.flows.auth.operations.missing"
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-refs]") {
		t.Fatalf("unknown flow not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsDuplicateCron(t *testing.T) {
	doc := validInitsDoc()
	backend := doc["backend"].([]any)
	backend[2].(map[string]any)["service"] = ""
	backend[2].(map[string]any)["cron"] = "biz.crons.crons.X"
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "started more than once") {
		t.Fatalf("duplicate cron not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsMultipleBackendTargets(t *testing.T) {
	doc := validInitsDoc()
	method := doc["backend"].([]any)[0].(map[string]any)
	method["cron"] = "biz.crons.crons.X"
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("multiple backend targets not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsMultipleFrontendTargets(t *testing.T) {
	doc := validInitsDoc()
	method := doc["frontend"].(map[string]any)["admin"].([]any)[0].(map[string]any)
	method["flow"] = "view.flows.auth.operations.profile"
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("multiple frontend targets not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsUnknownClient(t *testing.T) {
	doc := validInitsDoc()
	doc["frontend"] = map[string]any{"other": []any{}}
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-client]") {
		t.Fatalf("unknown client not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsClientMismatch(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.flowOwnerClient["view.flows.auth"] = "plug.registry.clients.other"
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-client]") {
		t.Fatalf("client mismatch not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsDuplicateBackendMethod(t *testing.T) {
	doc := validInitsDoc()
	backend := doc["backend"].([]any)
	backend = append(backend, map[string]any{"id": "startX", "summary": "x", "cron": "biz.crons.crons.X"})
	doc["backend"] = backend
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("duplicate backend method not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsDuplicateFrontendMethod(t *testing.T) {
	doc := validInitsDoc()
	methods := doc["frontend"].(map[string]any)["admin"].([]any)
	methods = append(methods, map[string]any{"id": "_prepare", "summary": "x", "rule": "初始化状态"})
	doc["frontend"].(map[string]any)["admin"] = methods
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("duplicate frontend method not reported: %v", c.errs)
	}
}

func TestPlugInitsSchemaShape(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	body := `id: plug.inits
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
backend:
  - { id: startX, summary: "x", cron: biz.crons.crons.X }
frontend:
  admin:
    - { id: _profile, summary: "x", flow: view.flows.auth.operations.profile }
`
	if errs := ValidateScaffold(root, "plug.inits", []byte(body), "inits.yaml"); len(errs) != 0 {
		t.Fatalf("plug.inits schema rejected: %v", errs)
	}
}

func TestPlugInitsRejectsServiceParams(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.serviceParamDecls = map[string]map[string]string{
		"biz.services.token.services.init": {"ctx": "context.Context", "account_id": "_types.customs.Id"},
	}
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-params]") {
		t.Fatalf("service params not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsCronHandlerParams(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.cronServices = map[string]string{"biz.crons.crons.X": "biz.services.token.services.init"}
	c.serviceParamDecls = map[string]map[string]string{
		"biz.services.token.services.init": {"ctx": "context.Context", "account_id": "_types.customs.Id"},
	}
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-params]") {
		t.Fatalf("cron handler params not reported: %v", c.errs)
	}
}

func TestPlugInitsRejectsFlowCallerParams(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.flowOpParams = map[string]map[string]string{
		"view.flows.auth.operations.profile": {"device_id": "_types.basics.string"},
	}
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-params]") {
		t.Fatalf("flow caller params not reported: %v", c.errs)
	}
}

func TestPlugInitsParamsIntegration(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	initsPath := filepath.Join(tmp, "contracts/plug/inits.yaml")
	body, err := os.ReadFile(initsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	text = strings.Replace(text, "backend:\n", "backend:\n  - { id: badService, summary: \"x\", service: biz.services.token.services.Issue }\n  - { id: badCron, summary: \"x\", cron: biz.crons.crons.Cleanup }\n", 1)
	text = strings.Replace(text, "  admin:\n", "  admin:\n    - { id: _badFlow, summary: \"x\", flow: view.flows.auth.operations.login }\n", 1)
	if err := os.WriteFile(initsPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	cronsPath := filepath.Join(tmp, "contracts/biz/crons.yaml")
	crons, err := os.ReadFile(cronsPath)
	if err != nil {
		t.Fatal(err)
	}
	cronsText := strings.Replace(string(crons), "service: biz.services.verification.services.Cleanup", "service: biz.services.token.services.Issue", 1)
	if err := os.WriteFile(cronsPath, []byte(cronsText), 0o644); err != nil {
		t.Fatal(err)
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	got := strings.Join(errs, "\n")
	for _, want := range []string{"badService", "badCron", "_badFlow"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing inits-params error for %s:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "[inits-params]") {
		t.Fatalf("missing inits-params rule:\n%s", got)
	}
}

func TestPlugInitsRejectsDuplicateFrontendFlow(t *testing.T) {
	doc := validInitsDoc()
	methods := doc["frontend"].(map[string]any)["admin"].([]any)
	methods = append(methods, map[string]any{"id": "_profile2", "summary": "x", "flow": "view.flows.auth.operations.profile"})
	doc["frontend"].(map[string]any)["admin"] = methods
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate frontend flow") {
		t.Fatalf("duplicate frontend flow not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-structure")
}

func TestPlugInitsRejectsMethodParamsField(t *testing.T) {
	doc := validInitsDoc()
	backend := doc["backend"].([]any)
	backend[0].(map[string]any)["params"] = []any{}
	c := initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must not declare params") {
		t.Fatalf("method params not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-params")
	doc = validInitsDoc()
	methods := doc["frontend"].(map[string]any)["admin"].([]any)
	methods[0].(map[string]any)["params"] = []any{}
	c = initsChecker(doc)
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must not declare params") {
		t.Fatalf("frontend method params not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-params")
}

func TestPlugInitsRejectsServiceWithoutCtx(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.serviceParamDecls = map[string]map[string]string{"biz.services.token.services.init": {}}
	c.checkPlugInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must declare only ctx") {
		t.Fatalf("missing ctx not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-params")
}
