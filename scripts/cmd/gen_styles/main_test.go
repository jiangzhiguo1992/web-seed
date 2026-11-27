package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

func loadRealModel(t *testing.T) *styles.Model {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := styles.Load(filepath.Join(root, "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := styles.Build(doc)
	if len(issues) > 0 {
		t.Fatalf("style issues: %+v", issues)
	}
	return model
}

func loadRealSelection(t *testing.T) *selection {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	sel, err := loadSelection(filepath.Join(root, "contracts/features/styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return sel
}

func TestThemeCSSRendersCompositeParts(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`.ui-table tbody tr:hover`,
		`.ui-table tbody tr[aria-selected="true"]`,
		`.ui-pagination a[aria-selected="true"]`,
		`.ui-dialog footer`,
		`.ui-render-badge`,
		`border-bottom-width: var(--border-width-1)`,
		`border-bottom-color: var(--color-border-default)`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestPreviewShowsSelectedPaginationAndDialogParts(t *testing.T) {
	html := previewHTML(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`class="ui-pagination ui-pagination--default"`,
		`aria-selected="true"`,
		`<footer><button`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview is missing %q", want)
		}
	}
}

func TestThemeCSSHonorsSelection(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`[data-theme="dark"]`,
		`--color-surface-canvas: #020617`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
	if strings.Contains(css, `[data-theme="high-contrast"]`) {
		t.Errorf("generated CSS should not include unselected high-contrast theme")
	}
}

func TestPreviewCyclesThemesAndShowsPrototypes(t *testing.T) {
	html := previewHTML(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`var themes = ["dark", "light"]`,
		`登录 / 详情 / 设置`,
		`账号详情`,
		`通知设置`,
		`状态原型`,
		`数据概览`,
		`表单校验`,
		`权限不足`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview is missing %q", want)
		}
	}
}

func TestGeneratedFilesExist(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"apps/web/packages/design-tokens/theme.css",
		"apps/web/packages/design-tokens/design-tokens.json",
		"docs/contracts/generated/styles.md",
		"docs/contracts/generated/style-preview.html",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("generated artifact %s: %v", rel, err)
		}
	}
}
