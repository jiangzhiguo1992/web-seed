package yamlcmp

import "testing"

func TestEqualIgnoresFormatting(t *testing.T) {
	canonical := []byte("a: []\nb: {}\nc:\n  - {x: 1, y: 2}\n")
	formatted := []byte("a: [ ]\nb: { }\nc:\n  - { x: 1, y: 2 }\n")
	if !Equal(canonical, formatted) {
		t.Fatal("formatting-only difference must be equal")
	}
}

func TestEqualDetectsContentDrift(t *testing.T) {
	left := []byte("a: [1]\n")
	right := []byte("a: [2]\n")
	if Equal(left, right) {
		t.Fatal("content difference must not be equal")
	}
}
