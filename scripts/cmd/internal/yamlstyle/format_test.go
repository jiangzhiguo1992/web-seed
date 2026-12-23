package yamlstyle

import "testing"

func TestSpaceFlowCollections(t *testing.T) {
	in := []byte("a: {x: 1, y: [a, b]}\nb: []\nc: \"keep {x} []\"\nd: 'keep []' \ne: items[].number\n")
	want := "a: { x: 1, y: [ a, b ] }\nb: [ ]\nc: \"keep {x} []\"\nd: 'keep []' \ne: items[].number\n"
	if got := string(SpaceFlowCollections(in)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFeatureDocumentSpacing(t *testing.T) {
	in := []byte("id: x\ninfo:\n  name: X\nui: { }\nsources:\n  a:\n    widgets: [ui.x]\n  b:\n    widgets: [ui.y]\nactions:\n  one:\n    steps: [ ]\n  two:\n    steps: [ ]\noperations:\n  - id: a\n    used_by: [ ]\n  - id: b\n    used_by: [ ]\n")
	want := "id: x\n\ninfo:\n  name: X\n\nui: { }\n\nsources:\n  a:\n    widgets: [ ui.x ]\n  b:\n    widgets: [ ui.y ]\n\nactions:\n  one:\n    steps: [ ]\n\n  two:\n    steps: [ ]\n\noperations:\n  - id: a\n    used_by: [ ]\n\n  - id: b\n    used_by: [ ]\n"
	if got := string(FeatureDocument(in)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
