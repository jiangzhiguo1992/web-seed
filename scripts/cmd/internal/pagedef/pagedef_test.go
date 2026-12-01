package pagedef

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePages(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_pages.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const validPages = `id: meta.pages
summary: "fixture"
slots:
  body: { description: "主体区域" }
  footer: { description: "底部区域" }
list:
  description: "列表页"
  slots:
    - { name: body, required: true, max: 8, accepts: [table, alert] }
    - { name: footer, max: 2, accepts: [pagination, button] }
  required_widgets: [table]
  forbidden_widgets: [chart]
  max_widgets: 10
`

func hasIssue(issues []Issue, text string) bool {
	for _, issue := range issues {
		if strings.Contains(issue.Message, text) {
			return true
		}
	}
	return false
}

func TestLoadValidPageTypes(t *testing.T) {
	doc, issues, err := Load(writePages(t, validPages))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	list, ok := doc.Types["list"]
	if !ok {
		t.Fatal("list page type missing")
	}
	if got := strings.Join(list.SlotOrder(), ","); got != "body,footer" {
		t.Fatalf("slot order = %s, want body,footer", got)
	}
	if !list.Slots[0].Required || list.Slots[0].Max != 8 || len(list.Slots[0].Accepts) != 2 {
		t.Fatalf("unexpected body slot rule: %+v", list.Slots[0])
	}
}

func TestLoadRejectsUnknownSlotRuleKey(t *testing.T) {
	body := strings.Replace(validPages, "    - { name: body, required: true, max: 8, accepts: [table, alert] }\n", "    - { name: body, required: true, max: 8, accepts: [table, alert], color: red }\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) == 0 || !strings.Contains(issues[0].Message, `unknown key "color"`) {
		t.Fatalf("unknown slot rule key not reported: %+v", issues)
	}
}

func TestLoadRejectsRequiredWidgetNotAccepted(t *testing.T) {
	body := strings.Replace(validPages, "  required_widgets: [table]\n", "  required_widgets: [chart]\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "required widget chart is not accepted by any slot") {
		t.Fatalf("unaccepted required widget not reported: %+v", issues)
	}
}

func TestLoadRejectsRequiredAlsoForbidden(t *testing.T) {
	body := strings.Replace(validPages, "  forbidden_widgets: [chart]\n", "  forbidden_widgets: [table]\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "cannot be required and forbidden") {
		t.Fatalf("required/forbidden overlap not reported: %+v", issues)
	}
}

func TestLoadRejectsMissingMaxWidgets(t *testing.T) {
	body := strings.Replace(validPages, "  max_widgets: 10\n", "", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "max_widgets must be >= 1") {
		t.Fatalf("missing max_widgets not reported: %+v", issues)
	}
}

func TestLoadRejectsMaxBelowRequiredSlots(t *testing.T) {
	body := strings.Replace(validPages, "    - { name: footer, max: 2, accepts: [pagination, button] }\n", "    - { name: footer, required: true, max: 2, accepts: [pagination, button] }\n", 1)
	body = strings.Replace(body, "  max_widgets: 10\n", "  max_widgets: 1\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "max_widgets must be >= required slots") {
		t.Fatalf("max_widgets/required slots mismatch not reported: %+v", issues)
	}
}

func TestMissingPageTypes(t *testing.T) {
	doc, issues, err := Load(writePages(t, validPages))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	missing := doc.MissingPageTypes()
	if len(missing) != 6 || missing[0] != "detail" || missing[5] != "empty" {
		t.Fatalf("missing page types = %v, want detail..empty", missing)
	}
}

func TestExtraPageTypes(t *testing.T) {
	doc, issues, err := Load(writePages(t, validPages))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if extra := doc.ExtraPageTypes(); len(extra) != 0 {
		t.Fatalf("extra page types = %v, want none", extra)
	}
	doc.Types["settings"] = PageType{Slots: []SlotRule{{Name: "body", Required: true, Max: 1, Accepts: []string{"text"}}}}
	if extra := doc.ExtraPageTypes(); len(extra) != 1 || extra[0] != "settings" {
		t.Fatalf("extra page types = %v, want [settings]", extra)
	}
}
