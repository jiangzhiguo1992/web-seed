package main

import "testing"

func TestExtractTokens(t *testing.T) {
	tokens := extractTokens("`props.fields` 与 `minLength`，以及 bare.dotted.path")
	want := map[string]bool{"props.fields": true, "minLength": true, "bare.dotted.path": true}
	if len(tokens) != len(want) {
		t.Fatalf("tokens = %v", tokens)
	}
	for _, token := range tokens {
		if !want[token] {
			t.Fatalf("unexpected token %q in %v", token, tokens)
		}
	}
}

func TestPathMatchesSuffixAndSingular(t *testing.T) {
	paths := map[string]bool{
		"ui.body.props.fields": true,
		"queries.errors":       true,
	}
	if !pathMatches([]string{"props", "fields"}, paths) {
		t.Fatal("props.fields must match nested path")
	}
	if !pathMatches([]string{"query", "errors"}, paths) {
		t.Fatal("query.errors must match queries.errors after singularization")
	}
	if pathMatches([]string{"props", "values"}, paths) {
		t.Fatal("props.values must not match props.fields")
	}
}

func TestSpecKeyIsNotSingularized(t *testing.T) {
	if !skipToken([]string{"key_patterns"}, map[string]bool{}) {
		t.Fatal("a standalone schema keyword must be skipped")
	}
	if skipToken([]string{"caches", "key_patterns"}, map[string]bool{}) {
		t.Fatal("a dotted path ending in a schema keyword must still be checked against its owner field")
	}
}

func TestDottedPathEndingSpecKeyIsNotGloballySuppressed(t *testing.T) {
	if skipToken([]string{"routes", "description"}, map[string]bool{}) {
		t.Fatal("a dotted path ending in a schema keyword must still be audited")
	}
}

func TestConstraintKeyOnlySuppressesMatchingFieldPrefix(t *testing.T) {
	prefix := []string{"caches"}
	if !pathMatches(prefix, map[string]bool{"caches": true}) {
		t.Fatal("constraint owner field must match")
	}
	if pathMatches([]string{"routes"}, map[string]bool{"caches": true}) {
		t.Fatal("unknown constraint owner must not match")
	}
}

func TestFileNameIsNotTreatedAsFieldPath(t *testing.T) {
	if _, ok := normalizeToken("package.json"); ok {
		t.Fatal("package.json is a file name, not a field path")
	}
}

func TestLegacyTermsIncludeRemovedPageFields(t *testing.T) {
	want := map[string]bool{
		"minLength":         false,
		"props.values":      false,
		"routes.nav":        false,
		"routes.overlay":    false,
		"page_widget.props": false,
		"kind=perm":         false,
		"steps.permissions": false,
		"close_self":        false,
		"close_page":        false,
		"open_page":         false,
	}
	for _, term := range legacyTerms {
		if _, ok := want[term.term]; ok {
			want[term.term] = true
		}
	}
	for term, found := range want {
		if !found {
			t.Errorf("legacy terms must cover %q", term)
		}
	}
}
