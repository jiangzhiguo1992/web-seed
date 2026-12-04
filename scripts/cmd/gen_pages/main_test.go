package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	"gopkg.in/yaml.v3"
)

func TestRenderCurrentAccountComponent(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "contracts/features/pages"))
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".yaml") {
			want++
		}
	}
	if len(files) != want {
		t.Fatalf("generated %d components, want %d", len(files), want)
	}
	var body string
	for _, file := range files {
		if strings.HasSuffix(file.Path, "CurrentAccountPage.generated.ts") {
			body = string(file.Body)
		}
	}
	if body == "" {
		t.Fatal("CurrentAccountPage.generated.ts not generated")
	}
	for _, want := range []string{
		"name: \"CurrentAccountPage\"",
		"data-page': \"current_account\"",
		"render_refresh_btn",
		"render_logout_btn",
		"render_login_btn",
		"fieldRender(\"status\") === 'badge'",
		"open_account_commands",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("generated component is missing %q", want)
		}
	}
	for _, forbidden := range []string{
		"PageRenderer",
		"WidgetRenderer",
		"widget.Variant",
		"data-page-variant",
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("generated component must not contain %q", forbidden)
		}
	}
}

func TestRenderDeleteConfirmComponent(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	var body string
	for _, file := range files {
		if strings.HasSuffix(file.Path, "AccountDeleteConfirmPage.generated.ts") {
			body = string(file.Body)
		}
	}
	if body == "" {
		t.Fatal("AccountDeleteConfirmPage.generated.ts not generated")
	}
	for _, want := range []string{
		`'data-page': "account_delete_confirm"`,
		`'data-presentation': "dialog"`,
		`render_cancel_btn`,
		`render_confirm_btn`,
		`"确认删除"`,
		`"kind": "close_page"`,
		`"errors"`,
		`ACCOUNT_NOT_FOUND`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("generated dialog is missing %q:\n%s", want, body)
		}
	}
}

func TestRenderPageEnumsAndRegistry(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	registry := renderPageRegistry(files)
	if len(registry.Body) == 0 {
		t.Fatal("empty page registry")
	}
	registryText := string(registry.Body)
	for _, id := range []string{
		"feature.pages.account_list",
		"feature.pages.account_delete_confirm",
		"feature.pages.current_account",
	} {
		if !strings.Contains(registryText, id) {
			t.Errorf("page registry is missing %s", id)
		}
	}
	var login string
	for _, file := range files {
		if strings.HasSuffix(file.Path, "LoginPage.generated.ts") {
			login = string(file.Body)
		}
	}
	if login == "" {
		t.Fatal("LoginPage.generated.ts not generated")
	}
	var accountList string
	for _, file := range files {
		if strings.HasSuffix(file.Path, "AccountListPage.generated.ts") {
			accountList = string(file.Body)
		}
	}
	if !strings.Contains(accountList, "待激活，不能登录") {
		t.Errorf("account status label must come from data.enums.account_status description")
	}
	for _, want := range []string{`"auth_type"`, `"pwd"`, `"密码认证"`, `"purpose"`, `"register"`} {
		if !strings.Contains(login, want) {
			t.Errorf("generated login enum is missing %q", want)
		}
	}
}

func TestRenderPageComponentsDeterministic(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	first, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(second) {
		t.Fatal("component count changed")
	}
	for i := range first {
		if !bytes.Equal(first[i].Body, second[i].Body) {
			t.Fatalf("component %d is not deterministic", i)
		}
	}
}

func TestRenderWidgetFunctionConsumesButtonSecondaryVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variant:  "primary",
		Variants: map[string]string{"shape": "icon", "width": "block"},
		Props:    map[string]any{"size": "lg", "icon": "✓"},
		Triggers: []pageTrigger{{On: "click", Action: "save"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`intent: "primary"`, `shape: "icon"`, `width: "block"`, `size: "lg"`, `() => "✓"`, `'aria-label': "save"`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated button is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionRequiresIconForIconShape(t *testing.T) {
	_, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variant:  "primary",
		Variants: map[string]string{"shape": "icon"},
		Triggers: []pageTrigger{{On: "click", Action: "save"}},
	})
	if err == nil || !strings.Contains(err.Error(), "requires props.icon") {
		t.Fatalf("icon-shaped button without icon must fail generation, got %v", err)
	}
}

func TestRenderWidgetFunctionConsumesFlexSecondaryVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "toolbar",
		Widget:   "flex",
		Variant:  "row",
		Variants: map[string]string{"align": "between", "wrap": "wrap"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`h(FlexWidget, { variant: "row", align: "between", wrap: true })`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated flex is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesTableSecondaryVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "items",
		Widget:   "table",
		Variant:  "list",
		Variants: map[string]string{"size": "sm"},
		Props:    map[string]any{"source": "items", "fields": []any{"id", "name"}},
		Triggers: []pageTrigger{{On: "row", Action: "delete"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`view: "list"`, `size: "sm"`, `props.data["items"]`, `emit('action', "delete", undefined, row)`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated table is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesDrawerSide(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:      "panel",
		Widget:  "drawer",
		Variant: "right",
		Props:   map[string]any{"title": "详情"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source, `side: "right"`) {
		t.Errorf("generated drawer is missing side: %s", source)
	}
}

func TestTableSlotsPassRowToAction(t *testing.T) {
	widget := pageWidget{
		ID:     "table",
		Widget: "table",
		Props:  map[string]any{"source": "list", "fields": []any{"id"}},
		Triggers: []pageTrigger{
			{On: "row", Action: "delete", Label: "删除"},
		},
	}
	got := tableSlots(widget)
	if !strings.Contains(got, `emit('action', "delete", undefined, row)`) {
		t.Fatalf("row action must receive the current row: %s", got)
	}
}

func TestRenderWidgetFunctionRejectsUnknownVariantAxis(t *testing.T) {
	_, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variants: map[string]string{"nonsense": "x"},
	})
	if err == nil || !strings.Contains(err.Error(), "has no generated renderer yet") {
		t.Fatalf("unknown variant axis must fail generation, got %v", err)
	}
}

func TestPageComponentTextUsesPageCopy(t *testing.T) {
	source, err := pageComponentSource(pageFile{
		Page: pageIdentity{
			Name:         "not_found",
			Presentation: "route",
			ViewStates: pageViewStates{
				Copy:   &pageCopy{Title: "页面不存在", Description: "页面不存在"},
				States: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
			},
		},
		UI: pageUI{
			Body: []pageWidget{
				{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`copyTexts: Record<string, string>`, `"title": "页面不存在"`, `copyText("title")`} {
		if !strings.Contains(string(source), want) {
			t.Errorf("generated text page is missing %q", want)
		}
	}
}

func TestEveryLayoutManagedPageWidgetIsExcluded(t *testing.T) {
	for name := range pages.LayoutManaged {
		if pages.IsRenderable(name) {
			t.Errorf("%s is both renderable and layout-managed", name)
		}
	}
}

func TestPageComponentUsesSlotOrder(t *testing.T) {
	source, err := pageComponentSource(pageFile{
		Page: pageIdentity{
			Name:         "x",
			Presentation: "route",
			ViewStates: pageViewStates{
				Copy:   &pageCopy{Title: "x", Description: "x"},
				States: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
			},
		},
		UI: pageUI{
			Footer: []pageWidget{{ID: "back", Widget: "button", Variant: "secondary", Triggers: []pageTrigger{{On: "click", Action: "go"}}}},
			Header: []pageWidget{{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}}},
			Body:   []pageWidget{{ID: "copy", Widget: "text", Variant: "body", Props: map[string]any{"field": "description"}}},
		},
		Action: map[string]pageAction{"go": {Summary: "返回"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	header := strings.Index(string(source), `'data-region': "header"`)
	footer := strings.Index(string(source), `'data-region': "footer"`)
	if header < 0 || footer < 0 || header > footer {
		t.Fatalf("slot order must be header before footer: header=%d footer=%d\n%s", header, footer, source)
	}
}

func TestPageComponentRejectsDuplicateWidgetID(t *testing.T) {
	_, err := pageComponentSource(pageFile{
		Page: pageIdentity{
			Name:         "x",
			Presentation: "route",
			ViewStates: pageViewStates{
				Copy:   &pageCopy{Title: "x", Description: "x"},
				States: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
			},
		},
		UI: pageUI{
			Body:   []pageWidget{{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}}},
			Footer: []pageWidget{{ID: "title", Widget: "button", Variant: "secondary", Triggers: []pageTrigger{{On: "click", Action: "go"}}}},
		},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "duplicate widget id title") {
		t.Fatalf("duplicate widget id must fail generation, got %v", err)
	}
}

func TestPageComponentRequiresBody(t *testing.T) {
	_, err := pageComponentSource(pageFile{
		Page: pageIdentity{
			Name:         "x",
			Presentation: "route",
			ViewStates: pageViewStates{
				Copy:   &pageCopy{Title: "x", Description: "x"},
				States: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
			},
		},
		UI: pageUI{
			Footer: []pageWidget{{ID: "back", Widget: "button", Variant: "secondary", Triggers: []pageTrigger{{On: "click", Action: "go"}}}},
		},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "ui.body must be non-empty") {
		t.Fatalf("empty body must fail generation, got %v", err)
	}
}

var _ = yaml.Marshal
var _ = os.ReadFile

func TestPageMetaOmitsEmptyCallParams(t *testing.T) {
	file := pageFile{
		ID:   "feature.pages.probe",
		Page: pageIdentity{Name: "probe", Presentation: "route"},
		Sources: pageSources{Data: map[string]pageSource{
			"list": {Capability: "cap.services.x.services.list", Operation: "cap.protocols.http.x.paths./list.get"},
		}},
		Action: map[string]pageAction{
			"go": {
				Summary: "go",
				Steps: []pageStep{{
					ID:         "call",
					Kind:       "backend",
					Summary:    "go",
					Capability: "cap.services.x.services.go",
					Operation:  "cap.protocols.http.x.paths./go.post",
				}},
			},
		},
	}
	body, err := pageMetaSource(file)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if strings.Contains(got, `"params": null`) {
		t.Fatalf("pageMeta must omit empty call params: %s", got)
	}
	for _, want := range []string{`"sources"`, `"list"`, `"actions"`, `"go"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("pageMeta missing %s: %s", want, got)
		}
	}
}

func TestPageTypesMatchGeneratorStructs(t *testing.T) {
	body := string(renderPageTypes().Body)
	expected := map[string]any{
		"PageStepInput":  pageStepInput{},
		"PageStepOutput": pageStepOutput{},
		"PageStepWhen":   pageWhenBranch{},
		"PageStep":       pageStep{},
		"PageAction":     pageMetaAction{},
		"PageSource":     pageSource{},
		"PageViewState":  pageState{},
		"PageError":      pageError{},
		"PageMeta":       pageMetaDoc{},
	}
	for name, sample := range expected {
		want := jsonFieldNames(t, sample)
		got := tsTypeFields(t, body, name)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s fields drifted: ts=%v go=%v", name, got, want)
		}
	}
}

func jsonFieldNames(t *testing.T, sample any) []string {
	t.Helper()
	typ := reflect.TypeOf(sample)
	var fields []string
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name != "" {
			fields = append(fields, name)
		}
	}
	sort.Strings(fields)
	return fields
}

func tsTypeFields(t *testing.T, body, name string) []string {
	t.Helper()
	start := strings.Index(body, "export type "+name+" = {")
	if start < 0 {
		t.Fatalf("type %s not found", name)
	}
	rest := body[start:]
	end := strings.Index(rest, "}")
	if end < 0 {
		t.Fatalf("type %s has no closing brace", name)
	}
	var fields []string
	for _, line := range strings.Split(rest[:end], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "export type") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon < 0 {
			continue
		}
		field := strings.TrimSpace(line[:colon])
		field = strings.TrimSuffix(field, "?")
		if field != "" {
			fields = append(fields, field)
		}
	}
	sort.Strings(fields)
	return fields
}

func TestRenderWidgetFunctionRendersNestedWidgets(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:      "body_layout",
		Widget:  "flex",
		Variant: "column",
		Widgets: []pageWidget{{ID: "title_copy", Widget: "text"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source, `h(FlexWidget, { variant: "column" }, [render_title_copy()])`) {
		t.Fatalf("generated flex is missing nested children: %s", source)
	}
}

func TestLoadPageMaxDepth(t *testing.T) {
	root := t.TempDir()
	metaDir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts/_meta/_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(metaDir, "_types.yaml"), shared, 0o644); err != nil {
		t.Fatal(err)
	}
	write := func(limits string) {
		body := "id: meta.feature.pages\n" + limits + "fields:\n  - { name: id, type: _types.basics.string }\n"
		if err := os.WriteFile(filepath.Join(metaDir, "feature.pages.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("limits: { max_widget_depth: 7 }\n")
	if depth, err := loadPageMaxDepth(root); err != nil || depth != 7 {
		t.Fatalf("max depth = %d, err = %v", depth, err)
	}
	write("limits: { max_widget_depth: 0 }\n")
	if _, err := loadPageMaxDepth(root); err == nil || !strings.Contains(err.Error(), "max_widget_depth") {
		t.Fatalf("zero max depth must fail, got %v", err)
	}
	write("")
	if _, err := loadPageMaxDepth(root); err == nil || !strings.Contains(err.Error(), "max_widget_depth") {
		t.Fatalf("missing max depth must fail, got %v", err)
	}
}

func TestPageMetaIncludesInit(t *testing.T) {
	src, err := pageMetaSource(pageFile{
		ID:   "feature.pages.x",
		Page: pageIdentity{Name: "x", Presentation: "route", Init: []pageStep{{ID: "set", Kind: "set_state", Summary: "进入就绪", Target: "page", Value: "idle"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `"init"`) || !strings.Contains(string(src), `"target": "page"`) {
		t.Fatalf("pageMeta must include init steps: %s", src)
	}
}
