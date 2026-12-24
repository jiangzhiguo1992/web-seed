package graph

import (
	"os"
	"path/filepath"
	"strings"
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

func TestInfoTopicsTruthDrivesSubscribersAndUsedBy(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	lists, err := derivedFeatureLists(root)
	if err != nil {
		t.Fatal(err)
	}
	for file, fields := range lists {
		if _, ok := fields["info.topics"]; ok {
			t.Fatalf("%s: info.topics must be hand-written and not synthesized", file)
		}
	}
	subs := strings.Join(lists["contracts/features/topics.yaml"]["broadcasts.accountDeleted.subscribers"], ",")
	if subs != "feature.pages.account_detail.actions.refreshAfterDelete" {
		t.Fatalf("subscribers must be derived from container info.topics, got %q", subs)
	}
	used := strings.Join(lists["contracts/features/pages/account_detail.yaml"]["actions.refreshAfterDelete.used_by"], ",")
	if !strings.Contains(used, "feature.topics.broadcasts.accountDeleted") {
		t.Fatalf("topic consumer must be reflected in action.used_by, got %q", used)
	}
	loadUsed := strings.Join(lists["contracts/features/pages/account_list.yaml"]["actions.loadList.used_by"], ",")
	if strings.Contains(loadUsed, "ui.header.filters") {
		t.Fatalf("widget.bind is display data and must not feed action.used_by: %q", loadUsed)
	}
}
