package main

import "testing"

func TestParseToolVersion(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"Docker version 27.4.0, build bde2b89", "27.4.0", true},
		{"2.31.0-desktop.2\n", "2.31.0", true},
		{"v2.20.1", "2.20.1", true},
		{"Docker version 24.0.9, build abc", "24.0.9", true},
		{"no version here", "", false},
	}
	for _, tc := range tests {
		got, err := parseToolVersion(tc.input)
		if tc.ok && (err != nil || got != tc.want) {
			t.Fatalf("parseToolVersion(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
		if !tc.ok && err == nil {
			t.Fatalf("parseToolVersion(%q) = %q; want error", tc.input, got)
		}
	}
}

func TestCompareNumericVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"27.4.0", "24.0", 1},
		{"24.0", "24.0.0", 0},
		{"2.19.9", "2.20.0", -1},
		{"2.20.0", "2.20.0", 0},
		{"2.31.0", "2.20.0", 1},
	}
	for _, tc := range tests {
		if got := compareNumericVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareNumericVersions(%q, %q) = %d; want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
