package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeWebFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, "apps/web", rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func scanFixture(t *testing.T, body string) []Issue {
	t.Helper()
	root := t.TempDir()
	writeWebFile(t, root, "admin/src/App.vue", body)
	issues, err := scanRoot(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return issues
}

func TestScanAllowsContractClasses(t *testing.T) {
	issues := scanFixture(t, `<template>
  <button class="ui-button ui-button--primary p-4 data-[state=open]:bg-surface">保存</button>
</template>`)
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanRejectsHexColor(t *testing.T) {
	issues := scanFixture(t, `<template><button style="color: #fff">保存</button></template>`)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "hex color") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanRejectsRGBColor(t *testing.T) {
	issues := scanFixture(t, `<style>.x { color: rgb(0 0 0); }</style>`)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "rgb()") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanRejectsArbitraryClass(t *testing.T) {
	issues := scanFixture(t, `<template><div class="w-[13px] p-4">x</div></template>`)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "arbitrary") {
		t.Fatalf("issues = %+v, want 1", issues)
	}
}

func TestScanRejectsPaletteClass(t *testing.T) {
	issues := scanFixture(t, `<template><div class="text-red-500 bg-brand-600 border-neutral-200">x</div></template>`)
	if len(issues) != 3 || !strings.Contains(issues[0].Message, "palette") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanRejectsInlineLength(t *testing.T) {
	issues := scanFixture(t, `<template><div style="width: 240px">x</div></template>`)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "inline style length") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanRejectsInlineStyleObject(t *testing.T) {
	issues := scanFixture(t, `<template><div :style="{ width: '13px' }">x</div></template>`)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "inline style length") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanAllowsTokenInlineStyle(t *testing.T) {
	issues := scanFixture(t, `<template><div style="width: var(--spacing-4); color: var(--color-text-default)">x</div></template>`)
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanRejectsArbitraryVariant(t *testing.T) {
	issues := scanFixture(t, `<template><div class="min-[640px]:p-2 supports-[display:grid]:grid [&>*]:p-1">x</div></template>`)
	if len(issues) != 3 {
		t.Fatalf("issues = %+v, want 3", issues)
	}
	for _, issue := range issues {
		if !strings.Contains(issue.Message, "arbitrary Tailwind variant") {
			t.Fatalf("issue = %+v", issue)
		}
	}
}

func TestScanAllowsDataVariant(t *testing.T) {
	issues := scanFixture(t, `<template><div class="data-[state=open]:bg-surface aria-[expanded=true]:text-text-muted">x</div></template>`)
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanIgnoresCommentsAndGenerated(t *testing.T) {
	root := t.TempDir()
	writeWebFile(t, root, "admin/src/App.vue", `<template><!-- #fff rgb(0 0 0) --><div>ok</div></template>`)
	writeWebFile(t, root, "packages/design-system/theme.css", `:root { --x: #ffffff; }`)
	if issues, err := scanRoot(root, nil, nil); err != nil || len(issues) != 0 {
		t.Fatalf("issues = %+v, err = %v", issues, err)
	}
}

func TestScanRejectsTemplateLiteralClass(t *testing.T) {
	issues := scanFixture(t, "<template><div :class=\"`w-[13px] bg-red-500`\">x</div></template>")
	if len(issues) != 2 {
		t.Fatalf("issues = %+v, want 2", issues)
	}
}

func TestScanArbitraryClassInArrayReportsLine(t *testing.T) {
	issues := scanFixture(t, "<template>\n  <div\n    :class=\"['ui-avatar', 'w-[13px]']\"\n  />\n</template>")
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "arbitrary") {
		t.Fatalf("issues = %+v, want 1 arbitrary", issues)
	}
	if issues[0].Line != 3 || issues[0].Column <= 0 {
		t.Fatalf("issue position = %d:%d, want line 3 with column > 0", issues[0].Line, issues[0].Column)
	}
}

func TestScanRejectsContainerVariant(t *testing.T) {
	issues := scanFixture(t, `<template><div class="@[480px]:p-2">x</div></template>`)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "arbitrary Tailwind variant") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanRejectsTSArbitraryClass(t *testing.T) {
	root := t.TempDir()
	writeWebFile(t, root, "packages/ui-kit/src/x.ts", "const x = cva('ui-button w-[13px]', { variants: {} })")
	issues, err := scanRoot(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "arbitrary") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanFileRejectsUndeclaredVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--color-chart-1)' }"></div>`, map[string]bool{"--color-text-default": true}, nil)
	if len(issues) == 0 {
		t.Fatal("undeclared var not reported")
	}
	for _, issue := range issues {
		if strings.Contains(issue.Message, "not declared") {
			return
		}
	}
	t.Fatalf("unexpected issues: %+v", issues)
}

func TestScanFileRejectsPrimitiveVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--primitive-color-neutral-0)' }"></div>`, map[string]bool{"--primitive-color-neutral-0": true}, nil)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "internal layer variable") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanFileRejectsBrandVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--brand-primary-600)' }"></div>`, map[string]bool{"--brand-primary-600": true}, nil)
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "internal layer variable") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanFileAllowsSemanticVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--color-text-default)' }"></div>`, map[string]bool{"--color-text-default": true}, nil)
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func realClassVocabulary(t *testing.T) *classVocabulary {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	vocab, err := loadClassVocabulary(root)
	if err != nil {
		t.Fatal(err)
	}
	return vocab
}

func TestScanAllowsContractClassesAndVariants(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<template><div class="ui-flex ui-flex--column ui-button--md ui-text-body-sm ui-render-badge ui-table--md">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanRejectsUnknownWidgetVariant(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<template><div class="ui-flex--primary">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "not declared for widget") {
		t.Fatalf("issues = %+v, want unknown variant", issues)
	}
}

func TestScanRejectsUnknownTextAndRenderClass(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<template><div class="ui-text-huge ui-render-json">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 2 {
		t.Fatalf("issues = %+v, want 2", issues)
	}
}

func TestScanRejectsControlVariantSuffix(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<template><input class="ui-input--sm"></template>`, nil, realClassVocabulary(t))
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "control class") {
		t.Fatalf("issues = %+v, want control suffix", issues)
	}
}

func TestScanIgnoresUnknownUiCustomClass(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<template><div class="ui-dropdown-menu-item">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanRejectsRawFlexDirection(t *testing.T) {
	issues := scanFile("apps/web/admin/src/pages/a.vue", "a.vue", `<template><div class="flex flex-col">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "raw flex direction") {
		t.Fatalf("issues = %+v, want raw flex direction", issues)
	}
}

func TestScanRejectsRawGridColumns(t *testing.T) {
	issues := scanFile("apps/web/admin/src/pages/a.vue", "a.vue", `<template><div class="grid grid-cols-3">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "raw grid columns") {
		t.Fatalf("issues = %+v, want raw grid columns", issues)
	}
}

func TestScanAllowsUncoveredGridColumns(t *testing.T) {
	issues := scanFile("apps/web/admin/src/pages/a.vue", "a.vue", `<template><div class="grid grid-cols-6">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanAllowsDynamicArrayClassBinding(t *testing.T) {
	body := "<template><span :class=\"['ui-avatar', `ui-avatar--${props.size}`]\">x</span></template>"
	issues := scanFile("a.vue", "a.vue", body, nil, realClassVocabulary(t))
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestScanStillRejectsArbitraryValueInsideArrayBinding(t *testing.T) {
	body := `<template><span :class="['ui-avatar', 'w-[13px]']">x</span></template>`
	issues := scanFile("a.vue", "a.vue", body, nil, realClassVocabulary(t))
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "arbitrary") {
		t.Fatalf("issues = %+v, want arbitrary value", issues)
	}
}

func TestScanRejectsUnknownVariantInCVAMapping(t *testing.T) {
	body := `<script setup lang="ts">
const button = cva('ui-button', { variants: { intent: { tertiary: 'ui-button--tertiary' } } })
</script>`
	issues := scanFile("a.vue", "a.vue", body, nil, realClassVocabulary(t))
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "not declared for widget") {
		t.Fatalf("issues = %+v, want unknown cva variant", issues)
	}
}

func TestScanDoesNotDoubleReportCNClassAttr(t *testing.T) {
	issues := scanFile("apps/web/admin/src/pages/a.vue", "a.vue", `<template><div :class="cn('ui-flex--primary')">x</div></template>`, nil, realClassVocabulary(t))
	if len(issues) != 1 {
		t.Fatalf("issues = %+v, want exactly 1", issues)
	}
}
