package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTopicRegistry(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	c.checkFeatureTopics()
	if len(c.errs) != 0 {
		t.Fatalf("feature.topics: %s", strings.Join(c.errs, "\n"))
	}
}

func TestTopicStructureRuleID(t *testing.T) {
	mustContainRule(t, []string{"[topic-structure] fixture"}, "topic-structure")
}
