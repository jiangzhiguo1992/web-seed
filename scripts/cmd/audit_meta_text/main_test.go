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
	if !skipToken([]string{"caches", "key_patterns"}, map[string]bool{}) {
		t.Fatal("key_patterns must be treated as a spec key")
	}
}

func TestLegacyTermsIncludeRemovedPageFields(t *testing.T) {
	for _, term := range legacyTerms {
		if term.term == "minLength" || term.term == "props.values" {
			return
		}
	}
	t.Fatal("legacy terms must cover removed page fields")
}
