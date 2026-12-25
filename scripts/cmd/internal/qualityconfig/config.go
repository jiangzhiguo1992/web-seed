// Package qualityconfig 读取并校验 scripts/quality/quality.yaml。
//
// 这是质量工具配置，不是契约：它只承载 scripts 中真正被 quality_check 和
// coverage_check 消费的质量策略。
package qualityconfig

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// RelPath 是质量工具配置相对仓库根目录的路径。
const RelPath = "scripts/quality/quality.yaml"

const (
	StatusRequired = "required"
	StatusPlanned  = "planned"
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Policy 是 scripts/quality/quality.yaml 的结构。
type Policy struct {
	SchemaVersion int        `yaml:"schema_version"`
	Coverage      Coverage   `yaml:"coverage"`
	MustTest      []MustTest `yaml:"must_test"`
}

// Coverage 目前只定义实际存在的 API 覆盖率门槛。
type Coverage struct {
	API *CoveragePolicy `yaml:"api"`
}

type CoveragePolicy struct {
	Packages []string `yaml:"packages"`
	Line     *int     `yaml:"line"`
}

type MustTest struct {
	ID     string `yaml:"id"`
	Why    string `yaml:"why"`
	Where  string `yaml:"where"`
	Status string `yaml:"status"`
}

// Load 严格解析配置并校验字段值域；不检查仓库中的文件路径是否存在。
func Load(root string) (*Policy, error) {
	path := filepath.Join(root, filepath.FromSlash(RelPath))
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", RelPath, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var policy Policy
	if err := dec.Decode(&policy); err != nil {
		return nil, fmt.Errorf("%s: %w", RelPath, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("%s: single YAML document required", RelPath)
		}
		return nil, fmt.Errorf("%s: %w", RelPath, err)
	}
	if err := policy.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", RelPath, err)
	}
	return &policy, nil
}

func (p *Policy) Validate() error {
	if p.SchemaVersion != 1 {
		return fmt.Errorf("schema_version must be 1")
	}
	if p.Coverage.API == nil {
		return fmt.Errorf("coverage.api is required")
	}
	if err := validateCoverage(p.Coverage.API); err != nil {
		return fmt.Errorf("coverage.api: %w", err)
	}
	if len(p.MustTest) == 0 {
		return fmt.Errorf("must_test must contain at least one item")
	}
	seen := map[string]bool{}
	for i, item := range p.MustTest {
		prefix := fmt.Sprintf("must_test[%d]", i)
		if !idPattern.MatchString(item.ID) {
			return fmt.Errorf("%s.id %q must match ^[a-z][a-z0-9_]*$", prefix, item.ID)
		}
		if seen[item.ID] {
			return fmt.Errorf("%s.id %q is duplicated", prefix, item.ID)
		}
		seen[item.ID] = true
		if strings.TrimSpace(item.Why) == "" {
			return fmt.Errorf("%s (%s).why is required", prefix, item.ID)
		}
		if strings.TrimSpace(item.Where) == "" {
			return fmt.Errorf("%s (%s).where is required", prefix, item.ID)
		}
		if item.Status != StatusRequired && item.Status != StatusPlanned {
			return fmt.Errorf("%s (%s).status must be required or planned, got %q", prefix, item.ID, item.Status)
		}
	}
	return nil
}

func validateCoverage(c *CoveragePolicy) error {
	if len(c.Packages) == 0 {
		return fmt.Errorf("packages must contain at least one item")
	}
	for i, pkg := range c.Packages {
		if err := validatePackagePath(pkg); err != nil {
			return fmt.Errorf("packages[%d] %q: %w", i, pkg, err)
		}
	}
	if c.Line == nil {
		return fmt.Errorf("line is required")
	}
	if *c.Line < 0 || *c.Line > 100 {
		return fmt.Errorf("line must be between 0 and 100, got %d", *c.Line)
	}
	return nil
}

func validatePackagePath(pkg string) error {
	if pkg == "" || strings.TrimSpace(pkg) != pkg {
		return fmt.Errorf("must be a non-empty path without surrounding whitespace")
	}
	if strings.ContainsAny(pkg, " \t\r\n") {
		return fmt.Errorf("must not contain whitespace")
	}
	if path.IsAbs(pkg) {
		return fmt.Errorf("must be relative to apps/api")
	}
	clean := path.Clean(pkg)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || clean != pkg {
		return fmt.Errorf("must be a clean relative directory path under apps/api")
	}
	return nil
}

// APIPackagePatterns 返回 apps/api 下供 go test 使用的包模式，例如 ./internal/service/...。
func (p *Policy) APIPackagePatterns() []string {
	out := make([]string, 0, len(p.Coverage.API.Packages))
	for _, pkg := range p.Coverage.API.Packages {
		out = append(out, "./"+strings.TrimSuffix(pkg, "/")+"/...")
	}
	return out
}
