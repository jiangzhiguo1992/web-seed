package check

import (
	"strings"
	"testing"
)

func TestQualityCIAlignment(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, ".github/workflows/ci.yml", `jobs:
  api:
    steps:
      - run: |
          go test ./...
`)
	valid := `ci:
  workflow: .github/workflows/ci.yml
  jobs:
    - { name: api, commands: [ "go test ./..." ], blocking: true }
`
	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", valid)
	c := &Checker{root: root}
	c.checkQuality()
	if len(c.errs) != 0 {
		t.Fatalf("valid CI mapping rejected: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", strings.Replace(valid, "go test ./...", "echo ok", 1))
	c = &Checker{root: root}
	c.checkQuality()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not present in workflow run steps") {
		t.Fatalf("phantom command not reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, ".github/workflows/ci.yml", `jobs:
  api:
    continue-on-error: true
    steps:
      - run: go test ./...
`)
	c = &Checker{root: root}
	c.checkQuality()
	if !strings.Contains(strings.Join(c.errs, "\n"), "blocking must be false") {
		t.Fatalf("blocking mismatch not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "quality-ci")
}
