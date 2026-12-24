package check

import "testing"

func TestCheckerSchemaCacheReusesLoadedSchema(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	first, err := c.loadSchemaByType("plug.env")
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.loadSchemaByType("plug.env")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("same Checker must reuse the loaded schema")
	}
	if !c.loadedMeta["plug.env"] {
		t.Fatal("schema cache hit must preserve loadedMeta registry bookkeeping")
	}
}
