package check

import "testing"

func TestArchMatchBoundaries(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"apps/**", "apps/x.go", true},
		{"apps/**", "apps/sub/x.go", true},
		{"apps/**", "apps", true},
		{"apps/**", "apps-extra/x.go", false},
		{"apps/*.go", "apps/main.go", true},
		{"apps/*.go", "apps/sub/main.go", false},
		{"src/*", "src/a/b", false},
		{"**/*.ts", "x.ts", true},
		{"**/*.ts", "a/b/x.ts", true},
		{"**/*.ts", "a/b/x.tsx", false},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/x/bc", false},
		{"**/node_modules/**", "node_modules", true},
		{"**/node_modules/**", "apps/web/node_modules/pkg/index.js", true},
		{"**/node_modules/**", "apps/web/xnode_modules/pkg", false},
		{"**/*.go", "go.mod", false},
	}
	for _, tc := range cases {
		if got := archMatch(tc.pattern, tc.path); got != tc.want {
			t.Errorf("archMatch(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestValidGlobsRejectBadSyntax(t *testing.T) {
	for _, bad := range []string{"", "/abs", "../x", "apps/../x", "apps//x", "apps/[bad", "apps/*/x["} {
		if validRepoGlob(bad) {
			t.Errorf("validRepoGlob(%q) = true, want false", bad)
		}
	}
	for _, good := range []string{"apps/**", "src/*.ts", "apps/api/internal/[a-z]*.go"} {
		if !validRepoGlob(good) {
			t.Errorf("validRepoGlob(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"a/b", "", "a["} {
		if validNameGlob(bad) {
			t.Errorf("validNameGlob(%q) = true, want false", bad)
		}
	}
}
