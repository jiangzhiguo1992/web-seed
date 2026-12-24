package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
)

func TestPageFieldRenderByType(t *testing.T) {
	cases := map[string]string{
		"data.enums.account.enums.AccountStatus": "badge",
		"_types.basics.boolean":                  "boolean",
		"_types.basics.timestamp.long":           "date",
		"_types.basics.date":                     "date",
		"_types.basics.string":                   "text",
		"_types.customs.Id":                      "text",
	}
	for typ, want := range cases {
		if got := pageFieldRender(typ); got != want {
			t.Errorf("pageFieldRender(%q) = %q, want %q", typ, got, want)
		}
	}
}

func TestPageFieldEnum(t *testing.T) {
	if got := pageFieldEnum("data.enums.account.enums.AccountStatus"); got != "data.enums.account.enums.AccountStatus" {
		t.Errorf("enum ID = %q", got)
	}
	if got := pageFieldEnum("_types.basics.string"); got != "" {
		t.Errorf("non-enum must return empty, got %q", got)
	}
}

func TestLoadPageDisplayUsesProjectDefaults(t *testing.T) {
	display := loadPageDisplay(filepath.Join("..", "..", ".."))
	if display.Locale != "zh-CN" || display.TimeZone != "UTC" {
		t.Fatalf("page display = %+v, want zh-CN/UTC", display)
	}
}

func TestRenderCurrentAccountComponent(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, family := range []string{"pages", "iframes", "popups"} {
		entries, err := os.ReadDir(filepath.Join(root, "contracts/features", family))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".yaml") {
				want++
			}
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
		`name: "CurrentAccountPage"`,
		`data-page': "current_account"`,
		"render_refreshBtn",
		"render_logoutBtn",
		"render_loginBtn",
		`class: 'ui-render-text'`,
		`render: "badge"`,
		`fieldDisplay(`,
		`enumLabels: Record<string, Record<string, string>>`,
		`"Pending": "待激活，不能登录"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("generated component is missing %q", want)
		}
	}
	for _, forbidden := range []string{"PageRenderer", "WidgetRenderer", "data-page-variant"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("generated component must not contain %q", forbidden)
		}
	}
}

func TestRenderPageRegistrySortsRoutesBySpecificity(t *testing.T) {
	out := renderPageRegistry([]pageComponentFile{
		{PageID: "feature.pages.dynamic", RouteID: "feature.routes.admin.dynamic", RoutePath: "/account/:id"},
		{PageID: "feature.pages.static", RouteID: "feature.routes.admin.static", RoutePath: "/account/new"},
		{PageID: "feature.pages.deeper", RouteID: "feature.routes.admin.deeper", RoutePath: "/account/:id/edit"},
	}, nil)
	body := string(out.Body)
	body = body[strings.Index(body, "pageRoutePaths"):]
	first := strings.Index(body, "feature.routes.admin.deeper")
	second := strings.Index(body, "feature.routes.admin.static")
	third := strings.Index(body, "feature.routes.admin.dynamic")
	if first < 0 || second < 0 || third < 0 || !(first < second && second < third) {
		t.Fatalf("route order must be deeper, static, dynamic:\n%s", body)
	}
}

func TestRenderAccountListTypedCells(t *testing.T) {
	files, err := renderPageComponents(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var body string
	for _, file := range files {
		if strings.HasSuffix(file.Path, "AccountListPage.generated.ts") {
			body = string(file.Body)
		}
	}
	if body == "" {
		t.Fatal("AccountListPage.generated.ts not generated")
	}
	for _, want := range []string{
		`"status": { label: .*render: "badge"`,
		`'cell-status'`,
		`'cell-createdAt'`,
	} {
		if !regexp.MustCompile(want).MatchString(body) {
			t.Errorf("generated list page is missing %q", want)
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
		`render_cancelBtn`,
		`render_confirmBtn`,
		`"确认删除"`,
		`"kind": "views"`,
		`"kind": "popup_out"`,
		`AccountNotFound`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("generated dialog is missing %q", want)
		}
	}
}

func TestRenderPageRedirects(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	redirects, err := loadPageRedirects(root)
	if err != nil {
		t.Fatal(err)
	}
	file := renderPageRedirects(redirects)
	text := string(file.Body)
	if !strings.Contains(text, `"/": "/account"`) {
		t.Fatalf("page redirects missing / -> /account: %s", text)
	}
}

func TestRenderPageEnumsAndRegistry(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	registry := renderPageRegistry(files, nil)
	if len(registry.Body) == 0 {
		t.Fatal("empty page registry")
	}
	registryText := string(registry.Body)
	for _, id := range []string{
		"feature.pages.account_list",
		"feature.popups.account_delete_confirm",
		"feature.pages.current_account",
	} {
		if !strings.Contains(registryText, id) {
			t.Errorf("page registry is missing %s", id)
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

func TestRenderWidgetFunctionConsumesButtonVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variant:  "primary",
		Variants: map[string]string{"shape": "icon", "width": "block"},
		Triggers: []pageTrigger{{Event: "click", Action: "save", Summary: "保存"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`intent: "primary"`, `shape: "icon"`, `width: "block"`, `() => "保存"`, `'aria-label': "保存"`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated button is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesFlexVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "toolbar",
		Widget:   "flex",
		Variant:  "row",
		Variants: map[string]string{"align": "between", "wrap": "wrap"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`renderWidget('flex', { variant: "row", align: "between", wrap: true })`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated flex is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesTableVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:      "items",
		Widget:  "table",
		Variant: "list",
		Variants: map[string]string{
			"size": "sm",
		},
		Props: []pageProp{{
			Bind: "items", Type: "_types.structures.object",
			Fields: []pagePropField{{ID: "id", Type: "_types.basics.integer"}, {ID: "name", Type: "_types.basics.string"}},
		}},
		Triggers: []pageTrigger{{Event: "row_click", Action: "delete", Summary: "删除"}},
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
		Props:  []pageProp{{Bind: "list", Type: "_types.structures.object", Fields: []pagePropField{{ID: "id", Type: "_types.basics.integer"}}}},
		Triggers: []pageTrigger{
			{Event: "row_click", Action: "delete", Summary: "删除"},
		},
	}
	got := tableSlots(widget)
	if !strings.Contains(got, `emit('action', "delete", undefined, row)`) {
		t.Fatalf("row action must receive the current row: %s", got)
	}
}

func TestTableSlotsRenderTypedCells(t *testing.T) {
	got := tableSlots(pageWidget{
		ID:     "table",
		Widget: "table",
		Props: []pageProp{{Bind: "list", Fields: []pagePropField{
			{ID: "status", Type: "data.enums.account.enums.AccountStatus"},
			{ID: "created_at", Type: "_types.basics.timestamp.long"},
			{ID: "name", Type: "_types.basics.string"},
		}}},
	})
	for _, want := range []string{
		`'cell-status': ({ value }: { value: unknown }) => fieldDisplay("status", value)`,
		`'cell-created_at': ({ value }: { value: unknown }) => fieldDisplay("created_at", value)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("table slots missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, `'cell-name'`) {
		t.Errorf("text field must not get a custom cell slot: %s", got)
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

func TestPageComponentTextUsesInfoSummary(t *testing.T) {
	source, err := pageComponentSource(pageFile{
		Summary: "页面不存在",
		Info:    pageInfo{Name: "NotFoundPage"},
		UI: pageUI{
			Body: []pageWidget{
				{ID: "title", Widget: "_widgets.display.text.variants.body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}},
			},
		},
	}, nil, nil, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`copyTexts: Record<string, string>`, `"summary": "页面不存在"`, `copyTexts["summary"] || ''`} {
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
		Info: pageInfo{Name: "XPage", Summary: "x"},
		UI: pageUI{
			Footer: []pageWidget{{ID: "back", Widget: "_widgets.action.button.variants.secondary", Variant: "secondary", Triggers: []pageTrigger{{Event: "click", Action: "go", Summary: "返回"}}}},
			Header: []pageWidget{{ID: "title", Widget: "_widgets.display.text.variants.body", Variant: "body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}}},
			Body:   []pageWidget{{ID: "copy", Widget: "_widgets.display.text.variants.body", Variant: "body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}}},
		},
		Action: map[string]pageAction{"go": {Summary: "返回"}},
	}, nil, nil, nil, false, nil)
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
		Info: pageInfo{Name: "XPage", Summary: "x"},
		UI: pageUI{
			Body:   []pageWidget{{ID: "title", Widget: "_widgets.display.text.variants.body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}}},
			Footer: []pageWidget{{ID: "title", Widget: "_widgets.action.button.variants.secondary", Triggers: []pageTrigger{{Event: "click", Action: "go", Summary: "返回"}}}},
		},
	}, nil, nil, nil, false, nil)
	if err == nil || !strings.Contains(err.Error(), "duplicate widget id title") {
		t.Fatalf("duplicate widget id must fail generation, got %v", err)
	}
}

func TestPageComponentRequiresBody(t *testing.T) {
	_, err := pageComponentSource(pageFile{
		Info: pageInfo{Name: "XPage", Summary: "x"},
		UI: pageUI{
			Footer: []pageWidget{{ID: "back", Widget: "_widgets.action.button.variants.secondary", Triggers: []pageTrigger{{Event: "click", Action: "go", Summary: "返回"}}}},
		},
	}, nil, nil, nil, false, nil)
	if err == nil || !strings.Contains(err.Error(), "ui.body must be non-empty") {
		t.Fatalf("empty body must fail generation, got %v", err)
	}
}

func TestPageMetaOmitsEmptyCallParams(t *testing.T) {
	file := pageFile{
		ID:      "feature.pages.probe",
		Info:    pageInfo{Name: "ProbePage", Summary: "probe"},
		Sources: pageSources{"list": {Actions: []pageSourceAction{{Kind: "by_returns", Action: "feature.pages.probe.actions.go"}}, Widgets: []string{"table"}}},
		Action: map[string]pageAction{
			"go": {
				Summary: "go",
				Steps: []pageStep{{
					ID:        "call",
					Kind:      "operations",
					Summary:   "go",
					Operation: "feature.flows.x.operations.go",
					Goto:      "$end",
				}},
			},
		},
	}
	body, err := pageMetaSource(file, nil)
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

func TestPageMetaEmitsOnRefreshed(t *testing.T) {
	file := pageFile{
		ID:   "feature.pages.probe",
		Info: pageInfo{Name: "ProbePage", Summary: "probe"},
		UI: pageUI{Body: []pageWidget{{
			ID:          "detail",
			Summary:     "detail",
			Widget:      "_widgets.display.detail.variants.default",
			OnRefreshed: "feature.pages.probe.actions.reload",
		}}},
		Action: map[string]pageAction{
			"reload": {
				Summary: "reload",
				Steps:   []pageStep{{ID: "run", Kind: "providers", Summary: "reload", Goto: "$end"}},
			},
		},
	}
	body, err := pageMetaSource(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"refreshed": "feature.pages.probe.actions.reload"`) {
		t.Fatalf("pageMeta missing refreshed lifecycle: %s", body)
	}
}

func TestPageTypesMatchGeneratorStructs(t *testing.T) {
	body := string(renderPageTypes().Body)
	expected := map[string]any{
		"PageStepInput":        pageStepInput{},
		"PageStepOutput":       pageStepOutput{},
		"PageStepWhen":         pageWhenBranch{},
		"PageStepViews":        pageStepViews{},
		"PageStep":             pageStep{},
		"PageParam":            pageParam{},
		"PageInfoParam":        pageInfoParam{},
		"PageAction":           pageMetaAction{},
		"PageTopic":            pageTopic{},
		"PageSource":           pageSource{},
		"PageSourceAction":     pageSourceAction{},
		"PageOperationBinding": pageOperationBinding{},
		"PageWidgetLifecycle":  pageWidgetLifecycle{},
		"PageError":            pageError{},
		"PageMeta":             pageMetaDoc{},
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
		ID:        "body_layout",
		Widget:    "flex",
		Variant:   "column",
		Container: &pageContainer{Scroll: "vertical", Overflow: "clip", Stretch: true},
		Children:  []pageWidget{{ID: "title_copy", Widget: "_widgets.display.text.variants.body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source, `style: { overflowX: "clip", overflowY: 'auto', flexGrow: 1, alignSelf: 'stretch', minHeight: 0 }`) {
		t.Fatalf("generated flex is missing container style: %s", source)
	}
	if !strings.Contains(source, `h('div', { class: 'ui-container-item' }, [render_title_copy()])`) {
		t.Fatalf("generated flex is missing nested children: %s", source)
	}
}

func TestLoadPageMaxDepth(t *testing.T) {
	depth, err := loadPageMaxDepth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if depth != 100 {
		t.Fatalf("max depth = %d, want 100", depth)
	}
}

func TestPageMetaIncludesInit(t *testing.T) {
	src, err := pageMetaSource(pageFile{
		ID:   "feature.pages.x",
		Info: pageInfo{Name: "XPage", Summary: "x", Inits: []string{"activate"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `"inits"`) || !strings.Contains(string(src), `"activate"`) {
		t.Fatalf("pageMeta must include init steps: %s", src)
	}
}

func TestPageComponentEmitsItemsWithoutWidgetStates(t *testing.T) {
	source, err := pageComponentSource(pageFile{
		Info: pageInfo{Name: "XPage", Summary: "x"},
		UI: pageUI{Body: []pageWidget{
			{ID: "error_panel", Widget: "_widgets.feedback.alert.variants.error"},
			{ID: "account_tabs", Widget: "_widgets.navigation.tabs.variants.default"},
			{ID: "hidden", Widget: "_widgets.display.text.variants.body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}},
		}},
	}, nil, nil, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`const tabs_account_tabs: TabItem[] = []`,
	} {
		if !strings.Contains(string(source), want) {
			t.Errorf("generated page is missing %q", want)
		}
	}
}

func TestPageMetaIncludesActionParams(t *testing.T) {
	src, err := pageMetaSource(pageFile{
		ID: "feature.pages.x",
		Info: pageInfo{Name: "XPage", Summary: "x", Params: map[string][]pageInfoParam{
			"default": {{ID: "id", Type: "_types.customs.Id", Required: true}},
		}},
		Action: map[string]pageAction{
			"load": {Summary: "load", Params: []pageParam{{ID: "id", Type: "_types.customs.Id", Required: true}}},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := string(src)
	for _, want := range []string{`"params"`, `"id"`, `"required": true`} {
		if !strings.Contains(got, want) {
			t.Fatalf("pageMeta missing %s: %s", want, got)
		}
	}
}

func TestPageMetaSerializesWhenDescription(t *testing.T) {
	src, err := pageMetaSource(pageFile{
		ID:   "feature.pages.x",
		Info: pageInfo{Name: "XPage", Summary: "x"},
		Action: map[string]pageAction{"go": {Summary: "go", Steps: []pageStep{{
			ID: "check", Kind: "when", Summary: "check",
			When: []pageWhenBranch{{Inputs: []string{"status"}, Description: "状态不是 pending 时结束", Goto: "$end"}},
			Goto: "$end",
		}}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := string(src)
	if strings.Contains(got, `"expr"`) {
		t.Fatalf("page meta must not serialize expr: %s", got)
	}
	if !strings.Contains(got, `"description": "状态不是 pending 时结束"`) {
		t.Fatalf("page meta missing when description: %s", got)
	}
}

func TestFormWidgetFiltersNonEditableFields(t *testing.T) {
	source, err := pageComponentSource(pageFile{
		Info: pageInfo{Name: "XPage", Summary: "x"},
		UI: pageUI{Body: []pageWidget{{
			ID: "form", Summary: "form", Widget: "_widgets.input.form.variants.default",
			Props: []pageProp{{Bind: "form", Type: "_types.structures.object", Fields: []pagePropField{
				{ID: "name", Type: "_types.basics.string", Edit: true, Default: "guest"},
				{ID: "readonly", Type: "_types.basics.string", Edit: false},
			}}},
			Triggers: []pageTrigger{{Event: "click", Action: "feature.pages.x.actions.submit", Summary: "submit"}},
		}}},
		Action: map[string]pageAction{"submit": {Summary: "submit", Steps: []pageStep{{ID: "call", Kind: "when", Summary: "x", Goto: "$end"}}}},
	}, nil, nil, nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := string(source)
	if !strings.Contains(got, `"name": { label`) || !strings.Contains(got, `edit: true`) || !strings.Contains(got, `default: "guest"`) {
		t.Fatalf("generated form metadata missing edit/default: %s", got)
	}
	if strings.Contains(got, `fieldBlock("readonly")`) {
		t.Fatalf("form rendered non-editable field: %s", got)
	}
}

func TestFieldControlWidgetUsesAppliesToKinds(t *testing.T) {
	controls := map[string]string{
		"text": "input", "string": "input", "select": "select", "switch": "switch",
		"password": "input", "otp": "otp", "date": "input", "number": "input", "email": "input", "tel": "input",
	}
	cases := []struct {
		field pagePropField
		want  string
	}{
		{pagePropField{Type: "data.enums.account.enums.AccountStatus"}, "select"},
		{pagePropField{Type: "_types.basics.boolean"}, "switch"},
		{pagePropField{Type: "_types.basics.string", Secret: true}, "password"},
		{pagePropField{Type: "_types.basics.string", Autocomplete: "one-time-code", Secret: true}, "password"},
		{pagePropField{Type: "_types.basics.string", Autocomplete: "one-time-code"}, "otp"},
		{pagePropField{ID: "email", Type: "_types.basics.string"}, "email"},
		{pagePropField{ID: "phone", Type: "_types.basics.string"}, "tel"},
		{pagePropField{Type: "_types.basics.timestamp.long"}, "date"},
		{pagePropField{Type: "_types.basics.integer.32"}, "number"},
		{pagePropField{Type: "_types.basics.string"}, "text"},
	}
	for _, tc := range cases {
		if got := fieldControlWidget(tc.field, controls); got != tc.want {
			t.Errorf("fieldControlWidget(%+v) = %q, want %q", tc.field, got, tc.want)
		}
	}
}

func TestStalePageRenderers(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "apps/web/admin/src/generated")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AccountPage.generated.ts", "GhostPage.generated.ts", "WidgetHarness.vue", "errors.ts"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := []pageComponentFile{
		{Path: "apps/web/admin/src/generated/AccountPage.generated.ts"},
		{Path: "apps/web/admin/src/generated/page-registry.ts"},
	}
	stale, err := stalePageRenderers(root, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0] != "apps/web/admin/src/generated/GhostPage.generated.ts" {
		t.Fatalf("stale page renderers = %v, want only GhostPage.generated.ts", stale)
	}
	if err := os.Remove(filepath.Join(dir, "GhostPage.generated.ts")); err != nil {
		t.Fatal(err)
	}
	stale, err = stalePageRenderers(root, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 0 {
		t.Fatalf("stale page renderers after cleanup = %v", stale)
	}
}

func TestRenderPageConsumesUiPageAndMetadataShapes(t *testing.T) {
	files, err := renderPageComponents(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bodies := map[string]string{}
	for _, file := range files {
		bodies[filepath.Base(file.Path)] = string(file.Body)
		if strings.Contains(string(file.Body), "renderWidget('toast')") {
			t.Fatalf("%s must not inject a direct toast widget", file.Path)
		}
	}
	if !strings.Contains(bodies["LoginPage.generated.ts"], `renderWidget("auth", { class: "ui-auth ui-auth--card"`) {
		t.Fatal("login page must consume _widgets.page.auth with its card variant")
	}
	if !strings.Contains(bodies["AccountListPage.generated.ts"], `renderWidget("dashboard", { class: "ui-dashboard"`) {
		t.Fatal("account list must consume _widgets.page.dashboard")
	}
	if !strings.Contains(bodies["AttachmentUploadPage.generated.ts"], `class: "ui-dialog ui-page ui-page--centered"`) {
		t.Fatal("non-route page must retain ui-dialog while using its ui.page shell")
	}
	current := bodies["CurrentAccountPage.generated.ts"]
	for _, want := range []string{`"provider": "从本地会话存储读取当前用户的刷新令牌，为刷新 JWT 准备凭据。"`, `"schemas": [`} {
		if !strings.Contains(current, want) {
			t.Fatalf("generated metadata is missing %s", want)
		}
	}
	accountList := bodies["AccountListPage.generated.ts"]
	if !strings.Contains(accountList, `"createdAt": "created_at"`) {
		t.Fatal("generated page must map camelCase field id back to its source wire field")
	}
	attachmentList := bodies["AttachmentListPage.generated.ts"]
	for _, want := range []string{`"originalName": "items[].original_name"`, `"originalName": "original_name"`, `const readSourcePath =`} {
		if !strings.Contains(attachmentList, want) {
			t.Fatalf("generated page is missing nested source path output %q", want)
		}
	}
	if !strings.Contains(bodies["AttachmentDetailPage.generated.ts"], `"replacedOriginalName": "replaces.original_name"`) {
		t.Fatal("generated page must consume nested object source paths")
	}
	for _, want := range []string{`"inputs": [`, `"id": "status"`, `"validation":`} {
		if !strings.Contains(accountList, want) {
			t.Fatalf("generated metadata is missing %s", want)
		}
	}
}

func TestRenderWidgetFunctionConsumesContainerLayout(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID: "detailBlock", Widget: "detail", Variant: "default",
		Props: []pageProp{{Bind: "detail", Type: "data.entities.account", Fields: []pagePropField{{ID: "nickname", Type: "_types.basics.string"}}}},
		Container: &pageContainer{
			Layout: "_widgets.layout.flex.variants.column",
			Scroll: "none", Overflow: "clip",
		},
		Children: []pageWidget{{ID: "titleCopy", Widget: "text", Variant: "body", Props: []pageProp{{Bind: "info", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string"}}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`renderWidget('flex', { variant: "column"`, `render_titleCopy()`, `renderWidget('detail'`} {
		if !strings.Contains(source, want) {
			t.Fatalf("container layout output missing %q: %s", want, source)
		}
	}
}

func TestGeneratedNestedObjectEditFieldReadsNestedValueAndEmitsFieldId(t *testing.T) {
	file := pageFile{
		Info: pageInfo{Name: "NestedEditPage", Summary: "嵌套对象编辑"},
		Sources: pageSources{"detail": {Schemas: []pageSourceSchema{{
			Type: "data.entities.account",
			Fields: []pagePropField{{
				ID: "phoneNumber", Value: "data.entities.account.auth_phone.number", Description: "手机号",
				Type: "_types.customs.PhoneNumber", Nullable: false, Edit: true, Validation: "必须为合法手机号。",
			}},
		}}}},
		UI: pageUI{Body: []pageWidget{{
			ID: "editForm", Widget: "_widgets.input.form.variants.default", Bind: []string{"detail"},
			Triggers: []pageTrigger{{Event: "click", Action: "feature.pages.nested_edit.actions.save", Summary: "保存"}},
		}}},
		Action: map[string]pageAction{"_save": {Summary: "保存"}},
	}
	file.hydrateBindings()
	source, err := pageComponentSource(file, nil, nil, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := string(source)
	for _, want := range []string{`"phoneNumber": "auth_phone.number"`, `fieldBlock("phoneNumber")`, `required: true`, `edit: true`} {
		if !strings.Contains(body, want) {
			t.Fatalf("nested edit generation is missing %q: %s", want, body)
		}
	}
	if !strings.Contains(body, `readSourcePath(scope, raw)`) {
		t.Fatal("nested edit initial value must be read through the nested source path")
	}
}

func TestPageRegistryIncludesRouteCodes(t *testing.T) {
	registry := renderPageRegistry(nil, map[string]pageErrorShow{
		"10007": {Kind: "alert", Target: "feature.popups.common_alert"},
	})
	got := string(registry.Body)
	for _, want := range []string{`export const pageRouteCodes`, `"10007"`, `"alert"`, `"feature.popups.common_alert"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated page registry missing %s: %s", want, got)
		}
	}
}

func TestPageMetaTopicsUseInfoTopicsTuple(t *testing.T) {
	file := pageFile{
		ID: "feature.pages.probe",
		Info: pageInfo{
			Name:   "ProbePage",
			Topics: []pageTopic{{Topic: "feature.topics.broadcasts.accountDeleted", Consumer: "feature.pages.probe.actions.refresh"}},
		},
	}
	body, err := pageMetaSource(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	for _, want := range []string{`"topics"`, `"topic": "feature.topics.broadcasts.accountDeleted"`, `"consumer": "feature.pages.probe.actions.refresh"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated pageMeta missing %s: %s", want, got)
		}
	}
}
