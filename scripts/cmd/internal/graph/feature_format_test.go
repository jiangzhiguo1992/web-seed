package graph

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
	"go.yaml.in/yaml/v4"
)

// TestFeatureContractsUseCanonicalLayout keeps the hand-maintained container YAML on the
// repository's existing layout: section blank lines, spaced flow collections, and no wrapping.
func TestFeatureContractsUseCanonicalLayout(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	for _, family := range []string{"pages", "iframes", "popups", "flows"} {
		files, err := filepath.Glob(filepath.Join(root, "contracts/features", family, "*.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var node yaml.Node
			if err := yaml.Unmarshal(raw, &node); err != nil {
				t.Fatal(err)
			}
			out, err := yaml.Dump(&node, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1))
			if err != nil {
				t.Fatal(err)
			}
			want := yamlstyle.FeatureDocument(out)
			if string(raw) != string(want) {
				t.Errorf("%s does not use the canonical feature YAML layout", file)
			}
		}
	}
}
