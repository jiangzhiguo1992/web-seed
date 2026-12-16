package uikit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUikitFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverRealUIKitExports(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	components, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	button, ok := components["Button"]
	if !ok {
		t.Fatal("Button is not discovered")
	}
	if button.Kind != KindSFC || button.Path != SourceDir+"/Button.vue" {
		t.Fatalf("Button = %+v", button)
	}
	buttonWidget, ok := components["ButtonWidget"]
	if !ok {
		t.Fatal("ButtonWidget is not discovered")
	}
	if buttonWidget.Kind != KindGenerated || buttonWidget.Path != SourceDir+"/generated/button.ts" {
		t.Fatalf("ButtonWidget = %+v", buttonWidget)
	}
	generic, ok := components["GenericWidget"]
	if !ok || generic.Kind != KindGenerated || generic.Path != SourceDir+"/generated/renderers.ts" {
		t.Fatalf("GenericWidget = %+v, ok=%v", generic, ok)
	}
	for _, name := range []string{"TableCore", "ToastTone", "toast", "cn"} {
		if _, ok := components[name]; ok {
			t.Fatalf("%s must not be derived as a public component", name)
		}
	}
}

func TestDiscoverRejectsInvalidExports(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name:    "missing module",
			files:   map[string]string{"apps/web/packages/ui-kit/src/index.ts": "export { default as Foo } from './Foo.vue'\n"},
			wantErr: "does not resolve to a source file",
		},
		{
			name: "missing named export",
			files: map[string]string{
				"apps/web/packages/ui-kit/src/index.ts":         "export { Missing } from './generated/lib'\n",
				"apps/web/packages/ui-kit/src/generated/lib.ts": "export const Existing = 1\n",
			},
			wantErr: "does not export a value named Missing",
		},
		{
			name: "duplicate component",
			files: map[string]string{
				"apps/web/packages/ui-kit/src/index.ts": "export { default as Foo } from './Foo.vue'\nexport { default as Foo } from './Bar.vue'\n",
				"apps/web/packages/ui-kit/src/Foo.vue":  "<template><div /></template>\n",
				"apps/web/packages/ui-kit/src/Bar.vue":  "<template><div /></template>\n",
			},
			wantErr: "duplicate component Foo",
		},
		{
			name:    "star export",
			files:   map[string]string{"apps/web/packages/ui-kit/src/index.ts": "export * from './generated/lib'\n"},
			wantErr: "export * is not supported",
		},
		{
			name:    "direct declaration",
			files:   map[string]string{"apps/web/packages/ui-kit/src/index.ts": "export const Foo = 1\n"},
			wantErr: "direct declarations are not supported",
		},
		{
			name: "non-generated ts component",
			files: map[string]string{
				"apps/web/packages/ui-kit/src/index.ts":  "export { Foo } from './helper'\n",
				"apps/web/packages/ui-kit/src/helper.ts": "export const Foo = 1\n",
			},
			wantErr: "must be an SFC or live under src/generated/",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, body := range tc.files {
				writeUikitFile(t, root, rel, body)
			}
			_, err := Discover(root)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestDiscoverIgnoresTypesAndNonComponents(t *testing.T) {
	root := t.TempDir()
	writeUikitFile(t, root, "apps/web/packages/ui-kit/src/Foo.vue", "<template><div /></template>\n")
	writeUikitFile(t, root, "apps/web/packages/ui-kit/src/generated/lib.ts", "export const LocalWidget = 1\nexport const helper = 2\n")
	writeUikitFile(t, root, "apps/web/packages/ui-kit/src/index.ts", strings.Join([]string{
		"export { default as Foo } from './Foo.vue'",
		"export type { FooType } from './Foo.vue'",
		"export { LocalWidget as RenamedWidget } from './generated/lib'",
		"export { helper } from './generated/lib'",
		"",
	}, "\n"))
	components, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := Names(components); strings.Join(got, ",") != "Foo,RenamedWidget" {
		t.Fatalf("components = %v", got)
	}
	renamed := components["RenamedWidget"]
	if renamed.Local != "LocalWidget" || renamed.Kind != KindGenerated {
		t.Fatalf("RenamedWidget = %+v", renamed)
	}
	line, err := renamed.ImportLine("apps/web/packages/ui-kit/src/generated")
	if err != nil {
		t.Fatal(err)
	}
	if line != "import { LocalWidget as RenamedWidget } from './lib'" {
		t.Fatalf("alias import line = %q", line)
	}
}

func TestImportLine(t *testing.T) {
	sfc := Component{Name: "Button", Local: "default", Kind: KindSFC, Path: SourceDir + "/Button.vue"}
	line, err := sfc.ImportLine(SourceDir + "/generated")
	if err != nil {
		t.Fatal(err)
	}
	if line != "import Button from '../Button.vue'" {
		t.Fatalf("SFC import line = %q", line)
	}
	generated := Component{Name: "ButtonWidget", Local: "ButtonWidget", Kind: KindGenerated, Path: SourceDir + "/generated/button.ts"}
	line, err = generated.ImportLine(SourceDir + "/generated")
	if err != nil {
		t.Fatal(err)
	}
	if line != "import { ButtonWidget } from './button'" {
		t.Fatalf("generated import line = %q", line)
	}
}
