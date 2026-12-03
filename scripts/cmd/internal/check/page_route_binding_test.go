package check

import (
	"strings"
	"testing"
)

func TestPageRouteBindings(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: r1, page: feature.pages.p1 }
  - { id: r3, page: feature.pages.p3 }
  - { id: r4, page: feature.pages.p5 }
  - { id: r5, page: feature.pages.p4 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\npage: p1\npresentation: route\n")
	writeCapFile(t, root, "contracts/features/pages/p2.yaml", "id: feature.pages.p2\npage: p2\npresentation: route\n")
	writeCapFile(t, root, "contracts/features/pages/p3.yaml", "id: feature.pages.p3\npage: p3\npresentation: dialog\n")
	writeCapFile(t, root, "contracts/features/pages/p4.yaml", "id: feature.pages.p4\npage: p4\npresentation: drawer\n")
	writeCapFile(t, root, "contracts/features/pages/p5.yaml", "id: feature.pages.p5\npage: p5\npresentation: dialog\n")
	c := &Checker{root: root}
	c.checkPageRouteBindings()
	mustContainRule(t, c.errs, "page-presentation")
	errs := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"route page must be mounted by exactly one feature.routes route",
		"presentation dialog must not be mounted as a route",
		"route feature.routes.routes.r4 points to page feature.pages.p5 with presentation dialog",
		"route feature.routes.routes.r5 points to page feature.pages.p4 with presentation drawer",
	} {
		if !strings.Contains(errs, want) {
			t.Fatalf("missing %q in:\n%s", want, errs)
		}
	}
	if strings.Contains(errs, "feature.pages.p1:") {
		t.Fatalf("valid route page reported:\n%s", errs)
	}
}

func TestPageRouteBindingsRejectsDuplicateMount(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: r1, page: feature.pages.p1 }
  - { id: r2, page: feature.pages.p1 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\npage: p1\npresentation: route\n")
	c := &Checker{root: root}
	c.checkPageRouteBindings()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "route page must be mounted by exactly one feature.routes route, got 2") {
		t.Fatalf("duplicate route mount not reported:\n%s", errs)
	}
	mustContainRule(t, c.errs, "page-presentation")
}

func TestPageRouteBindingsRejectsNotFoundMount(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: r1, page: feature.pages.p1 }
not_found: { page: feature.pages.p1 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\npage: p1\npresentation: route\n")
	c := &Checker{root: root}
	c.checkPageRouteBindings()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "route feature.routes.routes.r1 must not mount not_found page feature.pages.p1") {
		t.Fatalf("not_found route mount not reported:\n%s", errs)
	}
	mustContainRule(t, c.errs, "route-structure")
}

func TestPageRouteBindingsRejectsNotFoundNonRoutePage(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
not_found: { page: feature.pages.p1 }
`)
	writeCapFile(t, root, "contracts/features/pages/p1.yaml", "id: feature.pages.p1\npage: p1\npresentation: dialog\n")
	c := &Checker{root: root}
	c.checkPageRouteBindings()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "not_found page must have presentation route") {
		t.Fatalf("not_found non-route page not reported:\n%s", errs)
	}
	mustContainRule(t, c.errs, "page-presentation")
}
