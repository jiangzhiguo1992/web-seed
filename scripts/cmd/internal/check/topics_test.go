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
	c.loadPageIndex()
	c.loadPageFlowOps()
	c.checkFeatureTopics()
	if len(c.errs) != 0 {
		t.Fatalf("feature.topics: %s", strings.Join(c.errs, "\n"))
	}
}

func TestTopicStructureRuleID(t *testing.T) {
	mustContainRule(t, []string{"[topic-structure] fixture"}, "topic-structure")
}

func TestTopicParticipantsBidirectional(t *testing.T) {
	page := &pageInfo{
		ID: "feature.pages.x",
		Actions: map[string]pageActionInfo{
			"publish": {Steps: []pageStepInfo{{ID: "send", Kind: "views"}}},
			"consume": {Steps: []pageStepInfo{{ID: "load", Kind: "views"}}},
		},
	}
	c := &Checker{
		pages:        map[string]*pageInfo{"feature.pages.x": page},
		topicsLoaded: true,
		topicRegistry: map[string]*topicInfo{
			"t": {
				ID:          "t",
				Publishers:  []string{"feature.pages.x.actions.publish.steps.send"},
				Subscribers: []string{"feature.pages.x.actions.consume", "feature.pages.x.actions.consume.steps.load"},
			},
		},
	}
	c.checkTopicParticipants("topics.yaml")
	mustContainRule(t, c.errs, "topic-structure")
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "must be a broadcasts step") || !strings.Contains(joined, "missing from page info.topics") || !strings.Contains(joined, "subscriber action feature.pages.x.actions.consume.steps.load does not exist") {
		t.Fatalf("missing reverse checks: %v", c.errs)
	}
}

func TestTopicPayloadCoversBroadcastInput(t *testing.T) {
	c := &Checker{
		topicsLoaded: true,
		topicRegistry: map[string]*topicInfo{
			"t": {ID: "t", Payload: map[string]string{"id": "_types.customs.id"}, PayloadRequired: map[string]bool{"id": true}},
		},
	}
	step := pageStepInfo{
		ID: "broadcast", Kind: "broadcasts", Broadcast: "feature.topics.broadcasts.t",
		Input: []pageStepInput{{ID: "other", Value: "params.id"}},
	}
	c.checkPageBroadcastStep("x.yaml", step, &pageInfo{Sources: map[string]pageSourceInfo{}}, "broadcast", nil, 0)
	mustContainRule(t, c.errs, "page-topics")
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "is not in payload") || !strings.Contains(joined, "missing required payload") {
		t.Fatalf("missing payload checks: %v", c.errs)
	}
}
