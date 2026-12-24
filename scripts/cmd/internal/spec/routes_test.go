package spec

import "testing"

func TestCurrentAPIVersionPicksHighest(t *testing.T) {
	if got := CurrentAPIVersion(map[string]bool{"v1": true, "v2": true, "v10": true}); got != "v10" {
		t.Fatalf("CurrentAPIVersion = %q, want v10", got)
	}
	if got := CurrentAPIVersion(map[string]bool{}); got != "" {
		t.Fatalf("CurrentAPIVersion(empty) = %q, want empty", got)
	}
	if got := CurrentAPIVersion(map[string]bool{"bad": true}); got != "" {
		t.Fatalf("CurrentAPIVersion(invalid) = %q, want empty", got)
	}
}
