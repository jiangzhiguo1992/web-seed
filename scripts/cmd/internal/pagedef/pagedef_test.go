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
presentations:
  route:
    description: "路由页"
    container: page
    route: required
  dialog:
    description: "弹窗页"
    container: dialog
    route: forbidden
layouts:
  list:
    description: "列表版式"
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

func TestLoadValidPages(t *testing.T) {
	doc, issues, err := Load(writePages(t, validPages))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if got := doc.Presentations["route"]; got.Container != "page" || !got.RequiresRoute() {
		t.Fatalf("unexpected route presentation: %+v", got)
	}
	if got := doc.Presentations["dialog"]; got.Container != "dialog" || !got.ForbidsRoute() {
		t.Fatalf("unexpected dialog presentation: %+v", got)
	}
	list, ok := doc.Layouts["list"]
	if !ok {
		t.Fatal("list layout missing")
	}
	if got := strings.Join(list.SlotOrder(), ","); got != "body,footer" {
		t.Fatalf("slot order = %s, want body,footer", got)
	}
	if !list.Slots[0].Required || list.Slots[0].Max != 8 || len(list.Slots[0].Accepts) != 2 {
		t.Fatalf("unexpected body slot rule: %+v", list.Slots[0])
	}
}

func TestLoadAllowsAdditionalLayouts(t *testing.T) {
	body := strings.Replace(validPages, "  list:\n", "  settings:\n    description: \"设置版式\"\n    slots:\n      - { name: body, required: true, max: 2, accepts: [text] }\n    required_widgets: [text]\n    forbidden_widgets: []\n    max_widgets: 4\n  list:\n", 1)
	doc, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if _, ok := doc.Layouts["settings"]; !ok {
		t.Fatal("additional layout must be accepted")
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
	body := strings.Replace(validPages, "    required_widgets: [table]\n", "    required_widgets: [chart]\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "required widget chart is not accepted by any slot") {
		t.Fatalf("unaccepted required widget not reported: %+v", issues)
	}
}

func TestLoadRejectsRequiredAlsoForbidden(t *testing.T) {
	body := strings.Replace(validPages, "    forbidden_widgets: [chart]\n", "    forbidden_widgets: [table]\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "cannot be required and forbidden") {
		t.Fatalf("required/forbidden overlap not reported: %+v", issues)
	}
}

func TestLoadRejectsMissingMaxWidgets(t *testing.T) {
	body := strings.Replace(validPages, "    max_widgets: 10\n", "", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "max_widgets must be >= 1") {
		t.Fatalf("missing max_widgets not reported: %+v", issues)
	}
}

func TestLoadRejectsInvalidPresentationRoute(t *testing.T) {
	body := strings.Replace(validPages, "    route: required\n", "    route: maybe\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "must be required or forbidden") {
		t.Fatalf("invalid presentation route not reported: %+v", issues)
	}
}

func TestLoadRejectsUnknownTopLevelKey(t *testing.T) {
	body := strings.Replace(validPages, "presentations:\n", "pages:\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, `unknown top-level key "pages"`) {
		t.Fatalf("unknown top-level key not reported: %+v", issues)
	}
}

func TestMissingPresentationContainer(t *testing.T) {
	body := strings.Replace(validPages, "    container: dialog\n", "    container: \"\"\n", 1)
	_, issues, err := Load(writePages(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssue(issues, "container") {
		t.Fatalf("missing container not reported: %+v", issues)
	}
}
