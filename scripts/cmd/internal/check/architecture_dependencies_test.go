package check

import (
	"strings"
	"testing"
)

const dependenciesTestContract = `id: platform.architecture.dependencies
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
layers:
  - name: app
    language: web
    in: "src/app/**"
    may_use: [ "shared" ]
    packages: [ "vue" ]
  - name: shared
    language: web
    in: "src/shared/**"
    may_use: [ ]
    packages: [ "vue" ]
forbidden_imports: [ ]
`

func dependenciesFixture(t *testing.T, contract string) string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/dependencies.yaml", contract)
	writeCapFile(t, root, "src/app/main.ts", "import { x } from '../shared/x'\nimport { createApp } from 'vue'\nconsole.log(x, createApp)\n")
	writeCapFile(t, root, "src/shared/x.ts", "export const x = 1\n")
	return root
}

func TestDependenciesValidFixture(t *testing.T) {
	root := dependenciesFixture(t, dependenciesTestContract)
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	if len(c.errs) != 0 {
		t.Fatalf("valid dependencies fixture reported: %v", c.errs)
	}
}

func TestDependenciesCoverage(t *testing.T) {
	root := dependenciesFixture(t, dependenciesTestContract)
	writeCapFile(t, root, "src/orphan.ts", "export const y = 1\n")
	writeCapFile(t, root, "scripts/extra.go", "package extra\n")
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[dependencies-coverage]", "src/orphan.ts", "scripts/extra.go"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	contract := strings.Replace(dependenciesTestContract, `  - name: shared
    language: web
    in: "src/shared/**"`, `  - name: shared
    language: web
    in: "src/**"`, 1)
	root2 := dependenciesFixture(t, contract)
	c2 := &Checker{root: root2}
	c2.checkArchitectureDependencies()
	if got := strings.Join(c2.errs, "\n"); !strings.Contains(got, "[dependencies-coverage]") || !strings.Contains(got, "matches multiple layers") {
		t.Fatalf("overlapping layers not reported: %v", c2.errs)
	}
}

func TestDependenciesBoundaryAndPackages(t *testing.T) {
	root := dependenciesFixture(t, dependenciesTestContract)
	writeCapFile(t, root, "src/shared/x.ts", "import { main } from '../app/main'\nexport const x = main\n")
	writeCapFile(t, root, "src/app/main.ts", "import axios from 'axios'\nimport { x } from '../shared/x'\nconsole.log(axios, x)\n")
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[dependencies-boundary]", "layer shared (src/shared/x.ts) may not import layer app",
		"[dependencies-package]", "may not import package axios",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestDependenciesLayerValidation(t *testing.T) {
	contract := strings.Replace(dependenciesTestContract, `may_use: [ "shared" ]`, `may_use: [ "ghost" ]`, 1)
	root := dependenciesFixture(t, contract)
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[dependencies-layer]") || !strings.Contains(got, "unknown layer ghost") {
		t.Fatalf("unknown may_use layer not reported: %v", c.errs)
	}
}

func TestDependenciesForbiddenImportWithFileException(t *testing.T) {
	contract := strings.Replace(dependenciesTestContract, "forbidden_imports: [ ]", `forbidden_imports:
  - from: "src/**"
    import: "vue"
    except: [ "src/app/special.ts" ]
    reason: "组件层之外的代码不得直接依赖 UI 框架"
`, 1)
	root := dependenciesFixture(t, contract)
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[dependencies-package]") || !strings.Contains(got, "src/app/main.ts imports vue") {
		t.Fatalf("forbidden import not reported: %v", c.errs)
	}
	writeCapFile(t, root, "src/app/special.ts", "import { h } from 'vue'\nexport const v = h\n")
	c.errs = nil
	c.checkArchitectureDependencies()
	got = strings.Join(c.errs, "\n")
	if strings.Contains(got, "src/app/special.ts imports vue") {
		t.Fatalf("except file must be allowed: %s", got)
	}
}

func TestDependenciesGoBoundary(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/dependencies.yaml", `id: platform.architecture.dependencies
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
layers:
  - { name: cmd, language: go, in: "api/cmd/**", may_use: [ ], packages: [ "std" ] }
  - { name: platform, language: go, in: "api/platform/**", may_use: [ ], packages: [ "std" ] }
forbidden_imports: [ ]
`)
	writeCapFile(t, root, "api/go.mod", "module example.com/demo/api\n\ngo 1.27.0\n")
	writeCapFile(t, root, "api/cmd/main.go", "package main\n\nimport (\n\t\"example.com/demo/api/platform/x\"\n\t\"fmt\"\n)\n\nvar _ = fmt.Sprint\nvar _ = x.V\n\nfunc main() {}\n")
	writeCapFile(t, root, "api/platform/x/x.go", "package x\n\nconst V = 1\n")
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[dependencies-boundary]") || !strings.Contains(got, "layer cmd (api/cmd/main.go) may not import layer platform") {
		t.Fatalf("Go layer boundary not reported: %v", c.errs)
	}
}

func TestArchitectureDependenciesContractOnRepo(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	for _, e := range c.errs {
		if strings.Contains(e, "[dependencies-") {
			t.Fatalf("platform.architecture.dependencies failed: %s", e)
		}
	}
}

func TestDependenciesSingleFileLayerExclude(t *testing.T) {
	contract := `id: platform.architecture.dependencies
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
layers:
  - name: base
    language: web
    in: "src/**"
    exclude: [ "src/special.ts" ]
    may_use: [ ]
    packages: [ "vue" ]
  - name: special
    language: web
    in: "src/special.ts"
    may_use: [ ]
    packages: [ "axios" ]
forbidden_imports: [ ]
`
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/dependencies.yaml", contract)
	writeCapFile(t, root, "src/base.ts", "import { createApp } from 'vue'\nconsole.log(createApp)\n")
	writeCapFile(t, root, "src/special.ts", "import axios from 'axios'\nconsole.log(axios)\n")
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	if len(c.errs) != 0 {
		t.Fatalf("single-file layer with exclude reported: %v", c.errs)
	}
	// 没有 exclude 时同一文件命中两层，必须报覆盖冲突。
	writeCapFile(t, root, "contracts/platform/architecture/dependencies.yaml", strings.Replace(contract, "    exclude: [ \"src/special.ts\" ]\n", "", 1))
	c = &Checker{root: root}
	c.checkArchitectureDependencies()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[dependencies-coverage]") || !strings.Contains(got, "matches multiple layers") {
		t.Fatalf("overlapping single-file layer not reported: %v", c.errs)
	}
}

func TestDependenciesPackagePrefixBoundary(t *testing.T) {
	root := dependenciesFixture(t, dependenciesTestContract)
	writeCapFile(t, root, "src/app/main.ts", "import { x } from '../shared/x'\nimport { createApp } from 'vue-router'\nimport { y } from '@webseed/ui-kit-evil'\nconsole.log(x, createApp, y)\n")
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"may not import package vue-router",
		"may not import package @webseed/ui-kit-evil",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestDependenciesLayerInvalidGlobAndStaleExcept(t *testing.T) {
	contract := strings.Replace(dependenciesTestContract, "in: \"src/app/**\"", "in: \"src/app/[bad\"", 1)
	root := dependenciesFixture(t, contract)
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[dependencies-layer]") || !strings.Contains(got, "must be a repo-relative glob") {
		t.Fatalf("invalid layer glob not reported: %v", c.errs)
	}
	contract = strings.Replace(dependenciesTestContract, "forbidden_imports: [ ]", `forbidden_imports:
  - from: "src/**"
    import: "vue"
    except: [ "src/missing.ts" ]
    reason: "x"
`, 1)
	root = dependenciesFixture(t, contract)
	c = &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[dependencies-layer]") || !strings.Contains(got, "except src/missing.ts matches no source file") {
		t.Fatalf("stale forbidden except not reported: %v", c.errs)
	}
	// except 只有命中源文件才算有效：同路径的非源码文件不能让例外生效。
	contract = strings.Replace(dependenciesTestContract, "forbidden_imports: [ ]", `forbidden_imports:
  - from: "src/**"
    import: "vue"
    except: [ "src/missing.yaml" ]
    reason: "x"
`, 1)
	root = dependenciesFixture(t, contract)
	writeCapFile(t, root, "src/missing.yaml", "x: 1\n")
	c = &Checker{root: root}
	c.checkArchitectureDependencies()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "except src/missing.yaml matches no source file") {
		t.Fatalf("non-source file must not satisfy forbidden except: %v", c.errs)
	}
}

func TestDependenciesTransitiveLayerBypass(t *testing.T) {
	contract := `id: platform.architecture.dependencies
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
layers:
  - { name: app, language: web, in: "src/app/**", may_use: [ "mid" ], packages: [ ] }
  - { name: mid, language: web, in: "src/mid/**", may_use: [ "base" ], packages: [ ] }
  - { name: base, language: web, in: "src/base/**", may_use: [ ], packages: [ ] }
forbidden_imports: [ ]
`
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/dependencies.yaml", contract)
	writeCapFile(t, root, "src/app/main.ts", "import { b } from '../base/b'\nconsole.log(b)\n")
	writeCapFile(t, root, "src/mid/m.ts", "import { b } from '../base/b'\nexport const m = b\n")
	writeCapFile(t, root, "src/base/b.ts", "export const b = 1\n")
	c := &Checker{root: root}
	c.checkArchitectureDependencies()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[dependencies-boundary]") || !strings.Contains(got, "layer app (src/app/main.ts) may not import layer base") {
		t.Fatalf("transitive layer bypass not reported: %v", c.errs)
	}
	if strings.Contains(got, "src/mid/m.ts) may not import layer base") {
		t.Fatalf("directly allowed mid->base import was rejected: %s", got)
	}
}

func TestWebImportScannerIgnoresCommentsAndStrings(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "src/main.ts", `// import axios from 'axios'
/* import fs from 'node:fs' */
const message = "import left from 'left-pad'"
const tpl = `+"`import t from 'template-lib'`"+`
import { createApp } from 'vue'
export * from './next'
const lazy = () => import('./lazy')
`)
	c := &Checker{root: root}
	imports, err := c.archImportsForFile("src/main.ts", "web")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(imports, "\n")
	if got != "./lazy\n./next\nvue" {
		t.Fatalf("fake imports leaked from comments/strings or real imports missing: %q", got)
	}
}
