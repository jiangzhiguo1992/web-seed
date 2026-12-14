package spec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHTTPRouteVersionsUsesHighestCommonVersion(t *testing.T) {
	root := t.TempDir()
	writeRouteFixture(t, root, `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1:
      account: { get: { auth: Bearer, permissions: [ ] } }
    v2:
      account: { get: { auth: Bearer, permissions: [ ] } }
  web:
    v1:
      home: { get: { auth: None, permissions: [ ] } }
`)
	current, supported, err := HTTPRouteVersions(root)
	if err != nil {
		t.Fatal(err)
	}
	if current != "v1" || !supported["v1"] || !supported["v2"] {
		t.Fatalf("versions = %q, %v", current, supported)
	}
}

func TestHTTPRouteVersionsAdvancesWhenAllClientsShare(t *testing.T) {
	root := t.TempDir()
	writeRouteFixture(t, root, `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1: { x: { get: { auth: None, permissions: [ ] } } }
    v2: { x: { get: { auth: None, permissions: [ ] } } }
  web:
    v1: { x: { get: { auth: None, permissions: [ ] } } }
    v2: { x: { get: { auth: None, permissions: [ ] } } }
`)
	current, _, err := HTTPRouteVersions(root)
	if err != nil {
		t.Fatal(err)
	}
	if current != "v2" {
		t.Fatalf("current = %q, want v2", current)
	}
}

func TestHTTPRouteVersionsRejectsDisjointClients(t *testing.T) {
	root := t.TempDir()
	writeRouteFixture(t, root, `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1: { x: { get: { auth: None, permissions: [ ] } } }
  web:
    v2: { x: { get: { auth: None, permissions: [ ] } } }
`)
	current, _, err := HTTPRouteVersions(root)
	if err != nil {
		t.Fatal(err)
	}
	if current != "" {
		t.Fatalf("current = %q, want empty when clients share no version", current)
	}
}

func writeRouteFixture(t *testing.T, root, body string) {
	t.Helper()
	path := filepath.Join(root, "contracts/capabilities/http_route.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
