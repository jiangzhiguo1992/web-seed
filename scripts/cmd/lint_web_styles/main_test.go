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
	issues, err := scanRoot(root, nil)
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
	if issues, err := scanRoot(root, nil); err != nil || len(issues) != 0 {
		t.Fatalf("issues = %+v, err = %v", issues, err)
	}
}

func TestScanRejectsTemplateLiteralClass(t *testing.T) {
	issues := scanFixture(t, "<template><div :class=\"`w-[13px] bg-red-500`\">x</div></template>")
	if len(issues) != 2 {
		t.Fatalf("issues = %+v, want 2", issues)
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
	issues, err := scanRoot(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "arbitrary") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanFileRejectsUndeclaredVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--color-chart-1)' }"></div>`, map[string]bool{"--color-text-default": true})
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
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--primitive-color-neutral-0)' }"></div>`, map[string]bool{"--primitive-color-neutral-0": true})
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "internal layer variable") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanFileRejectsBrandVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--brand-primary-600)' }"></div>`, map[string]bool{"--brand-primary-600": true})
	if len(issues) != 1 || !strings.Contains(issues[0].Message, "internal layer variable") {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestScanFileAllowsSemanticVar(t *testing.T) {
	issues := scanFile("a.vue", "a.vue", `<div :style="{ color: 'var(--color-text-default)' }"></div>`, map[string]bool{"--color-text-default": true})
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}
