package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestServiceRuleReferenceAndAnchor 校验 cap.services 规则引用的悬空与 used_by 漂移。
func TestServiceRuleReferenceAndAnchor(t *testing.T) {
	c := &Checker{serviceRuleIDs: map[string]bool{"cap.services.x.rules.r1": true}, serviceRuleUsedBy: map[string]map[string]bool{}}
	doc := map[string]any{
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "t", "kind": "logic", "summary": "x",
			"rules":  []any{"cap.services.x.rules.missing"},
			"output": []any{}, "errors": []any{},
		}},
	}
	c.checkServiceItem(doc, "f", "cap.services.x.services.get", "x",
		map[string]serviceMeta{}, c.serviceRuleIDs, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-rule-ref]") {
		t.Fatalf("unknown service rule not reported: %v", c.errs)
	}

	root := t.TempDir()
	path := filepath.Join(root, "contracts/capabilities/services/x.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`id: cap.services.x
rules:
  - id: r1
    summary: "x"
    used_by: []
`), 0o644); err != nil {
		t.Fatal(err)
	}
	c = &Checker{root: root, serviceRuleUsedBy: map[string]map[string]bool{
		"cap.services.x.rules.r1": {"cap.services.x.services.get.steps.t": true},
	}}
	c.checkServiceRuleAnchors(&Schema{Targets: Targets{Dir: "contracts/capabilities/services", Glob: "*.yaml"}})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-rule-anchor]") {
		t.Fatalf("stale service rule used_by not reported: %v", c.errs)
	}
}

// TestServiceWhenDescriptionIsSoftConstraint 校验 when 分支不再承载可执行表达式。
func TestServiceWhenDescriptionIsSoftConstraint(t *testing.T) {
	whenStep := func(description string) map[string]any {
		branch := map[string]any{"input": "flag", "goto": "$end"}
		if description != "" {
			branch["description"] = description
		}
		return map[string]any{
			"id": "branch", "kind": "when", "summary": "x",
			"input": []any{map[string]any{"id": "flag", "value": "params.flag", "description": "开关"}},
			"when":  []any{branch},
			"rules": []any{}, "output": []any{}, "errors": []any{}, "goto": "$end",
		}
	}
	run := func(step map[string]any) string {
		c := &Checker{}
		doc := map[string]any{
			"summary": "x",
			"params": []any{
				map[string]any{"id": "ctx", "type": "context.Context"},
				map[string]any{"id": "flag", "type": "_types.basics.boolean"},
			},
			"returns": []any{},
			"steps":   []any{step},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	if got := run(whenStep("开关为真时进入该分支")); strings.Contains(got, "service-when") {
		t.Fatalf("valid description-only when reported: %s", got)
	}
	if got := run(whenStep("")); !strings.Contains(got, "[service-when-shape]") {
		t.Fatalf("missing when description not reported: %s", got)
	}
}
