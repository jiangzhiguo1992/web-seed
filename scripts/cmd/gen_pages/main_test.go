package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pagedef"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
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
		"data-layout': \"detail\"",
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
		`actionLabel("confirm")`,
		`"confirm": true`,
		`"effect": "close_page"`,
		`"onError"`,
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
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`intent: "primary"`, `shape: "icon"`, `width: "block"`, `size: "lg"`, `() => "✓"`, `'aria-label': actionLabel("save")`} {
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
	}, nil)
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
	}, nil)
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
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`view: "list"`, `size: "sm"`, `props.data["items"]`, `emit('action', "delete")`} {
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
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source, `side: "right"`) {
		t.Errorf("generated drawer is missing side: %s", source)
	}
}

func TestRenderWidgetFunctionRejectsUnknownVariantAxis(t *testing.T) {
	_, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variants: map[string]string{"nonsense": "x"},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "has no generated renderer yet") {
		t.Fatalf("unknown variant axis must fail generation, got %v", err)
	}
}

func TestPageComponentTextUsesPageCopy(t *testing.T) {
	def := &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{"route": {Container: "page", Route: "required"}},
		Layouts: map[string]pagedef.Layout{"empty": {
			Slots:      []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text"}}},
			MaxWidgets: 5,
		}},
	}
	source, err := pageComponentSource(pageFile{
		Page:         "not_found",
		Presentation: "route",
		Layout:       "empty",
		UI: pageUI{
			Widgets: []pageWidget{
				{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			},
			ViewStates: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
			Copy:       map[string]string{"title": "页面不存在"},
		},
		Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}},
	}, def, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`copyTexts: Record<string, string>`, `"title": "页面不存在"`, `copyTexts["title"]`} {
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

func TestPageComponentUsesLayoutSlotOrder(t *testing.T) {
	def := &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{"route": {Container: "page", Route: "required"}},
		Layouts: map[string]pagedef.Layout{"empty": {
			Slots: []pagedef.SlotRule{
				{Name: "footer", Max: 2, Accepts: []string{"button"}},
				{Name: "body", Required: true, Max: 5, Accepts: []string{"text"}},
			},
			MaxWidgets: 5,
		}},
	}
	source, err := pageComponentSource(pageFile{
		Page:         "x",
		Presentation: "route",
		Layout:       "empty",
		UI: pageUI{
			Widgets: []pageWidget{
				{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
				{ID: "back", Widget: "button", Variant: "secondary", Triggers: []pageTrigger{{On: "click", Action: "go"}}},
			},
			ViewStates: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
		},
		Action:  map[string]pageAction{"go": {Label: "返回"}},
		Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}, "footer": {{Widget: "back"}}},
	}, def, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	footer := strings.Index(string(source), `'data-region': "footer"`)
	body := strings.Index(string(source), `'data-region': "body"`)
	if footer < 0 || body < 0 || footer > body {
		t.Fatalf("slot order not taken from _pages: footer=%d body=%d\n%s", footer, body, source)
	}
}

func TestPageComponentRejectsUnknownLayout(t *testing.T) {
	def := &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{"route": {Container: "page", Route: "required"}},
		Layouts:       map[string]pagedef.Layout{},
	}
	_, err := pageComponentSource(pageFile{
		Page:         "x",
		Presentation: "route",
		Layout:       "missing",
		UI: pageUI{
			Widgets: []pageWidget{{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}}},
		},
		Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}},
	}, def, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "layout missing is not registered") {
		t.Fatalf("unknown layout must fail generation, got %v", err)
	}
}

func TestPageComponentRequiresEveryWidgetPlaced(t *testing.T) {
	def := &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{"route": {Container: "page", Route: "required"}},
		Layouts: map[string]pagedef.Layout{"empty": {
			Slots:      []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text"}}},
			MaxWidgets: 5,
		}},
	}
	_, err := pageComponentSource(pageFile{
		Page:         "x",
		Presentation: "route",
		Layout:       "empty",
		UI: pageUI{
			Widgets: []pageWidget{
				{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
				{ID: "description", Widget: "text", Variant: "body", Props: map[string]any{"field": "description"}},
			},
		},
		Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}},
	}, def, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "widget description must be placed exactly once") {
		t.Fatalf("missing widget placement must fail, got %v", err)
	}
}

func TestPageComponentUsesStyleOverrides(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	styleDoc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := styles.Build(styleDoc)
	if len(issues) > 0 {
		t.Fatalf("style issues: %+v", issues)
	}
	def := &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{"route": {Container: "page", Route: "required"}},
		Layouts: map[string]pagedef.Layout{"empty": {
			Slots:      []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text"}}},
			MaxWidgets: 5,
		}},
	}
	source, err := pageComponentSource(pageFile{
		Page:         "x",
		Presentation: "route",
		Layout:       "empty",
		Style:        map[string]string{"padding-y": "{primitives.space.5}"},
		UI: pageUI{
			Widgets: []pageWidget{{
				ID: "title", Widget: "text", Variant: "body",
				Props: map[string]any{"field": "title"},
				Style: map[string]string{"background": "{semantics.color.surface.raised}"},
			}},
			ViewStates: map[string]pageState{"empty": {}, "loading": {}, "error": {}, "forbidden": {}},
		},
		Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}},
	}, def, model, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`withStyle(`,
		`"padding-block": "var(--primitive-space-5)"`,
		`"background-color": "var(--color-surface-raised)"`,
	} {
		if !strings.Contains(string(source), want) {
			t.Errorf("generated page is missing style override %q:\n%s", want, source)
		}
	}
}

func TestPageComponentRejectsUnknownStyleProperty(t *testing.T) {
	def := &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{"route": {Container: "page", Route: "required"}},
		Layouts: map[string]pagedef.Layout{"empty": {
			Slots:      []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text"}}},
			MaxWidgets: 5,
		}},
	}
	_, err := pageComponentSource(pageFile{
		Page:         "x",
		Presentation: "route",
		Layout:       "empty",
		Style:        map[string]string{"nonsense": "x"},
		UI: pageUI{
			Widgets: []pageWidget{{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}}},
		},
		Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}},
	}, def, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "style overrides require the styles model") {
		t.Fatalf("style override without model must fail, got %v", err)
	}
}

var _ = yaml.Marshal
var _ = os.ReadFile
