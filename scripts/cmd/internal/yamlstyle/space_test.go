package yamlstyle

import "testing"

func TestSpaceEmptyCollections(t *testing.T) {
	in := []byte("a: []\nb: {}\nc: \"keep [] {}\"\nd: 'keep [] {}'\n# keep [] {}\ne: [ ]\nf: { }\ng: [{ }]\n")
	want := "a: [ ]\nb: { }\nc: \"keep [] {}\"\nd: 'keep [] {}'\n# keep [] {}\ne: [ ]\nf: { }\ng: [{ }]\n"
	if got := string(SpaceEmptyCollections(in)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
