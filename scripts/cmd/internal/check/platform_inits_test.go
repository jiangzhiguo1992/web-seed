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
			map[string]any{"id": "init_logging", "summary": "x", "rule": "初始化日志"},
			map[string]any{"id": "start_x", "summary": "x", "cron": "cap.crons.crons.x"},
			map[string]any{"id": "init_token", "summary": "x", "service": "cap.services.token.services.init"},
		},
		"frontend": map[string]any{
			"admin": []any{
				map[string]any{"id": "prepare", "summary": "x", "rule": "初始化本地状态"},
				map[string]any{"id": "profile", "summary": "x", "flow": "feature.flows.auth.operations.profile"},
			},
		},
	}
}

func initsChecker(doc map[string]any) *Checker {
	return &Checker{
		initsDoc:   doc,
		initsRel:   "contracts/platform/inits.yaml",
		cronIDs:    map[string]bool{"cap.crons.crons.x": true},
		serviceIDs: map[string]bool{"cap.services.token.services.init": true},
		serviceParamDecls: map[string]map[string]string{
			"cap.services.token.services.init": {"ctx": "context.Context"},
		},
		flowOperations:  map[string]map[string]bool{"feature.flows.auth": {"profile": true}},
		flowOwnerClient: map[string]string{"feature.flows.auth": "platform.registry.clients.admin"},
		clients:         map[string]clientInfo{"admin": {Name: "admin"}},
	}
}

func TestPlatformInitsValid(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.checkPlatformInits()
	if len(c.errs) != 0 {
		t.Fatalf("valid inits rejected: %v", c.errs)
	}
}

func TestPlatformInitsRejectsUnknownService(t *testing.T) {
	doc := validInitsDoc()
	method := doc["backend"].([]any)[2].(map[string]any)
	method["service"] = "cap.services.missing.services.init"
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-refs]") {
		t.Fatalf("unknown service not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsUnknownCron(t *testing.T) {
	doc := validInitsDoc()
	method := doc["backend"].([]any)[1].(map[string]any)
	method["cron"] = "cap.crons.crons.missing"
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-refs]") {
		t.Fatalf("unknown cron not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsUnknownFlow(t *testing.T) {
	doc := validInitsDoc()
	method := doc["frontend"].(map[string]any)["admin"].([]any)[1].(map[string]any)
	method["flow"] = "feature.flows.auth.operations.missing"
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-refs]") {
		t.Fatalf("unknown flow not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsDuplicateCron(t *testing.T) {
	doc := validInitsDoc()
	backend := doc["backend"].([]any)
	backend[2].(map[string]any)["service"] = ""
	backend[2].(map[string]any)["cron"] = "cap.crons.crons.x"
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "started more than once") {
		t.Fatalf("duplicate cron not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsMultipleBackendTargets(t *testing.T) {
	doc := validInitsDoc()
	method := doc["backend"].([]any)[0].(map[string]any)
	method["cron"] = "cap.crons.crons.x"
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("multiple backend targets not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsMultipleFrontendTargets(t *testing.T) {
	doc := validInitsDoc()
	method := doc["frontend"].(map[string]any)["admin"].([]any)[0].(map[string]any)
	method["flow"] = "feature.flows.auth.operations.profile"
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("multiple frontend targets not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsUnknownClient(t *testing.T) {
	doc := validInitsDoc()
	doc["frontend"] = map[string]any{"other": []any{}}
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-client]") {
		t.Fatalf("unknown client not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsClientMismatch(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.flowOwnerClient["feature.flows.auth"] = "platform.registry.clients.other"
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-client]") {
		t.Fatalf("client mismatch not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsDuplicateBackendMethod(t *testing.T) {
	doc := validInitsDoc()
	backend := doc["backend"].([]any)
	backend = append(backend, map[string]any{"id": "start_x", "summary": "x", "cron": "cap.crons.crons.x"})
	doc["backend"] = backend
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("duplicate backend method not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsDuplicateFrontendMethod(t *testing.T) {
	doc := validInitsDoc()
	methods := doc["frontend"].(map[string]any)["admin"].([]any)
	methods = append(methods, map[string]any{"id": "prepare", "summary": "x", "rule": "初始化状态"})
	doc["frontend"].(map[string]any)["admin"] = methods
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-structure]") {
		t.Fatalf("duplicate frontend method not reported: %v", c.errs)
	}
}

func TestPlatformInitsSchemaShape(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	body := `id: platform.inits
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
backend:
  - { id: start_x, summary: "x", cron: cap.crons.crons.x }
frontend:
  admin:
    - { id: profile, summary: "x", flow: feature.flows.auth.operations.profile }
`
	if errs := ValidateScaffold(root, "platform.inits", []byte(body), "inits.yaml"); len(errs) != 0 {
		t.Fatalf("platform.inits schema rejected: %v", errs)
	}
}

func TestPlatformInitsRejectsServiceParams(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.serviceParamDecls = map[string]map[string]string{
		"cap.services.token.services.init": {"ctx": "context.Context", "account_id": "_types.customs.id"},
	}
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-params]") {
		t.Fatalf("service params not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsCronHandlerParams(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.cronServices = map[string]string{"cap.crons.crons.x": "cap.services.token.services.init"}
	c.serviceParamDecls = map[string]map[string]string{
		"cap.services.token.services.init": {"ctx": "context.Context", "account_id": "_types.customs.id"},
	}
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-params]") {
		t.Fatalf("cron handler params not reported: %v", c.errs)
	}
}

func TestPlatformInitsRejectsFlowCallerParams(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.flowOpParams = map[string]map[string]string{
		"feature.flows.auth.operations.profile": {"device_id": "_types.basics.string"},
	}
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[inits-params]") {
		t.Fatalf("flow caller params not reported: %v", c.errs)
	}
}

func TestPlatformInitsParamsIntegration(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	initsPath := filepath.Join(tmp, "contracts/platform/inits.yaml")
	body, err := os.ReadFile(initsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	text = strings.Replace(text, "backend:\n", "backend:\n  - { id: bad_service, summary: \"x\", service: cap.services.token.services.Issue }\n  - { id: bad_cron, summary: \"x\", cron: cap.crons.crons.cleanup }\n", 1)
	text = strings.Replace(text, "  admin:\n", "  admin:\n    - { id: bad_flow, summary: \"x\", flow: feature.flows.auth.operations.login }\n", 1)
	if err := os.WriteFile(initsPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	cronsPath := filepath.Join(tmp, "contracts/capabilities/crons.yaml")
	crons, err := os.ReadFile(cronsPath)
	if err != nil {
		t.Fatal(err)
	}
	cronsText := strings.Replace(string(crons), "service: cap.services.verification.services.Cleanup", "service: cap.services.token.services.Issue", 1)
	if err := os.WriteFile(cronsPath, []byte(cronsText), 0o644); err != nil {
		t.Fatal(err)
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	got := strings.Join(errs, "\n")
	for _, want := range []string{"bad_service", "bad_cron", "bad_flow"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing inits-params error for %s:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "[inits-params]") {
		t.Fatalf("missing inits-params rule:\n%s", got)
	}
}

func TestPlatformInitsRejectsDuplicateFrontendFlow(t *testing.T) {
	doc := validInitsDoc()
	methods := doc["frontend"].(map[string]any)["admin"].([]any)
	methods = append(methods, map[string]any{"id": "profile2", "summary": "x", "flow": "feature.flows.auth.operations.profile"})
	doc["frontend"].(map[string]any)["admin"] = methods
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate frontend flow") {
		t.Fatalf("duplicate frontend flow not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-structure")
}

func TestPlatformInitsRejectsMethodParamsField(t *testing.T) {
	doc := validInitsDoc()
	backend := doc["backend"].([]any)
	backend[0].(map[string]any)["params"] = []any{}
	c := initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must not declare params") {
		t.Fatalf("method params not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-params")
	doc = validInitsDoc()
	methods := doc["frontend"].(map[string]any)["admin"].([]any)
	methods[0].(map[string]any)["params"] = []any{}
	c = initsChecker(doc)
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must not declare params") {
		t.Fatalf("frontend method params not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-params")
}

func TestPlatformInitsRejectsServiceWithoutCtx(t *testing.T) {
	c := initsChecker(validInitsDoc())
	c.serviceParamDecls = map[string]map[string]string{"cap.services.token.services.init": {}}
	c.checkPlatformInits()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must declare only ctx") {
		t.Fatalf("missing ctx not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "inits-params")
}
