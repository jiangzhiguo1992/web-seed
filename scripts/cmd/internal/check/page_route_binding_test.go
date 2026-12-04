package check

import (
	"strings"
	"testing"
)

func TestPageRouteMounts(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: r1, page: feature.pages.p1 }
  - { id: r2, page: feature.pages.p2 }
  - { id: r3, page: feature.pages.p2 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\ninfo:\n  name: p1\n  summary: \"x\"\n")
	writeCapFile(t, root, "contracts/features/pages/p2.yaml", "id: feature.pages.p2\ninfo:\n  name: p2\n  summary: \"x\"\n")
	c := &Checker{root: root}
	c.checkPageRouteMounts()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "route page must be mounted by exactly one feature.routes route, got 2") {
		t.Fatalf("duplicate route mount not reported:\n%s", errs)
	}
	mustContainRule(t, c.errs, "page-container")
	if strings.Contains(errs, "feature.pages.p1:") {
		t.Fatalf("valid route page reported:\n%s", errs)
	}
}

func TestPageRouteMountsRejectsNotFoundMount(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: r1, page: feature.pages.p1 }
not_found: { page: feature.pages.p1 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\ninfo:\n  name: p1\n  summary: \"x\"\n")
	c := &Checker{root: root}
	c.checkPageRouteMounts()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "route feature.routes.routes.r1 must not mount not_found page feature.pages.p1") {
		t.Fatalf("not_found route mount not reported:\n%s", errs)
	}
	mustContainRule(t, c.errs, "route-structure")
}

func TestResolvePageContextMarksNotFoundRoute(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
not_found: { page: feature.pages.p1 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\ninfo:\n  name: p1\n  summary: \"x\"\n")
	c := &Checker{root: root}
	c.loadPageIndex()
	c.checkPageRouteMounts()
	c.resolvePageContext()
	if !c.pages["feature.pages.p1"].IsRoute || c.pages["feature.pages.p1"].Container != "page" {
		t.Fatalf("not_found page must be a route container: %#v", c.pages["feature.pages.p1"])
	}
}
