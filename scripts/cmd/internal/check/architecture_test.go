package check

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// domainFiles 是 checker 内的领域文件。领域文件之间不得互相调用对方的函数；
// 共享类型/主流程放在 sharedFiles，由 biz.go 统一编排。
var domainFiles = map[string]string{
	"services.go":      "services",
	"service_chain.go": "services",
	"service_types.go": "services",
	"http.go":          "http",
	"http_types.go":    "http",
	"lifecycles.go":    "lifecycles",
	"biz_queues.go":    "async",
	"biz_crons.go":     "async",
	"routes.go":        "routes",
}

var sharedFiles = map[string]bool{
	"access.go": true, "business_name.go": true, "biz_routes.go": true, "rbac.go": true, "service_plan.go": true,
	"observability.go": true, "repo_helpers.go": true,
	"plug_configs.go": true, "plug_versions.go": true,
	"architecture.go": true, "architecture_dependencies.go": true, "architecture_derived.go": true,
	"audit.go": true, "http_wire.go": true, "http_errors.go": true, "http_headers.go": true, "http_security.go": true, "http_routing.go": true,
	"i18n.go": true, "biz.go": true, "checker.go": true,
	"external_protocol.go": true,
	"index.go":             true,
	"meta_do_not.go":       true,
	"do_not_audit.go":      true,
	"entities.go":          true, "enum_codes.go": true, "enums.go": true,
	"errors.go": true, "flows.go": true, "modules.go": true, "registry_inventory.go": true, "order.go": true,
	"placement.go": true, "queries.go": true, "query_crud.go": true, "query_indexes.go": true, "query_storage.go": true, "query_table_derived.go": true,
	"redundancy.go": true, "references.go": true, "refs.go": true,
	"rule_ids.go": true, "rule_ids_gen.go": true, "scaffold.go": true, "schema.go": true,
	"plug.go": true, "ref_owner.go": true,
	"styles.go":      true,
	"sensitivity.go": true, "storage.go": true, "tables.go": true,
	"targets.go": true, "typevocab.go": true, "util.go": true, "validate.go": true, "when.go": true,
	"step_fields.go":  true,
	"widget_order.go": true,
	"view_check.go":   true, "view_flows_check.go": true,
	"widget_interface.go": true,
	"widget_renderers.go": true,
	"view_topics.go":      true, "view_shared.go": true, "view_sources.go": true, "view_actions.go": true, "view_steps.go": true, "view_widgets.go": true, "widget_registry.go": true, "clients.go": true, "flow_ops.go": true, "async.go": true, "plug_inits.go": true,
}

// TestCheckerFilesAreClassified 防止新增 checker 文件绕过领域归属。
func TestCheckerFilesAreClassified(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if _, ok := domainFiles[name]; ok {
			continue
		}
		if sharedFiles[name] {
			continue
		}
		t.Errorf("unclassified checker file %s; add it to domainFiles or sharedFiles", name)
	}
}

// TestDomainFilesDoNotCallOtherDomains 用 AST 检查领域文件之间的函数调用。
// 共享文件（biz.go 等）可以编排所有领域；领域文件只能调用本领域或共享函数。
func TestDomainFilesDoNotCallOtherDomains(t *testing.T) {
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	owners := map[string]map[string]bool{}
	for name, domain := range domainFiles {
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		files[name] = file
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if owners[fn.Name.Name] == nil {
				owners[fn.Name.Name] = map[string]bool{}
			}
			owners[fn.Name.Name][domain] = true
		}
	}
	for name, domain := range domainFiles {
		var calls []string
		ast.Inspect(files[name], func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				calls = append(calls, fun.Name)
			case *ast.SelectorExpr:
				calls = append(calls, fun.Sel.Name)
			}
			return true
		})
		for _, call := range calls {
			for owner := range owners[call] {
				if owner != domain {
					t.Errorf("%s (%s) calls %s from %s domain", name, domain, call, owner)
				}
			}
		}
	}
}
