// derive 从模板派生新项目：读取 contracts/project.yaml 的 derive 区块，
// 替换模板标识、删除模板文件并写入 docs/DERIVED.md。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./derive -root ../.. -project demo -module github.com/acme/demo/apps/api -scope @demo
//	go run ./derive -root ../.. -project demo -module ... -scope @demo -dry-run
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// maxReplaceBytes 限制单文件读取大小，避免在异常大文件上无界占用内存。
var maxReplaceBytes int64 = 16 << 20

type config struct {
	Root    string
	Project string
	Module  string
	Scope   string
	Display string
	DryRun  bool
	Now     time.Time
}

type projectDoc struct {
	Project struct {
		Name        string `yaml:"name"`
		DisplayName string `yaml:"display_name"`
		Version     string `yaml:"version"`
	} `yaml:"project"`
	Derive struct {
		Go struct {
			Module  string `yaml:"module"`
			Version string `yaml:"version"`
		} `yaml:"go"`
		Web struct {
			PackageScope          string `yaml:"package_scope"`
			NodeVersion           string `yaml:"node_version"`
			PackageManager        string `yaml:"package_manager"`
			PackageManagerVersion string `yaml:"package_manager_version"`
		} `yaml:"web"`
		Replace []struct {
			From string `yaml:"from"`
			To   string `yaml:"to"`
		} `yaml:"replace"`
		DeleteAfterDerive []string `yaml:"delete_after_derive"`
	} `yaml:"derive"`
}

type replacement struct {
	from string
	to   string
}

func main() {
	root := flag.String("root", "../..", "repo root")
	project := flag.String("project", "", "target project name (snake/kebab)")
	module := flag.String("module", "", "target apps/api Go module")
	scope := flag.String("scope", "", "target npm scope, e.g. @demo")
	display := flag.String("display", "", "target display name; defaults to project")
	dryRun := flag.Bool("dry-run", false, "print changes without writing")
	flag.Parse()

	cfg := config{
		Root: *root, Project: *project, Module: *module, Scope: *scope,
		Display: *display, DryRun: *dryRun, Now: time.Now().UTC(),
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "derive:", err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	if strings.TrimSpace(cfg.Project) == "" || strings.TrimSpace(cfg.Module) == "" || strings.TrimSpace(cfg.Scope) == "" {
		return fmt.Errorf("project, module and scope are required")
	}
	if !snakeName(cfg.Project) {
		return fmt.Errorf("project %q must match ^[a-z][a-z0-9-]*$", cfg.Project)
	}
	if strings.ContainsAny(cfg.Module, " \t\n") {
		return fmt.Errorf("module must not contain whitespace")
	}
	if !strings.HasPrefix(cfg.Scope, "@") || len(cfg.Scope) < 2 || strings.ContainsAny(cfg.Scope, " \t\n") {
		return fmt.Errorf("scope %q must start with @ and contain no whitespace", cfg.Scope)
	}
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return err
	}
	doc, err := loadProject(filepath.Join(root, "contracts/project.yaml"))
	if err != nil {
		return err
	}
	sourceName := strings.TrimSpace(doc.Project.Name)
	sourceModule := strings.TrimSpace(doc.Derive.Go.Module)
	sourceScope := strings.TrimSpace(doc.Derive.Web.PackageScope)
	if sourceName == "" || sourceModule == "" || sourceScope == "" {
		return fmt.Errorf("contracts/project.yaml: project.name, derive.go.module and derive.web.package_scope are required")
	}
	sourceRoot := strings.TrimSuffix(sourceModule, "/apps/api")
	targetRoot := strings.TrimSuffix(cfg.Module, "/apps/api")
	if cfg.Display == "" {
		cfg.Display = titleName(cfg.Project)
	}

	// 先校验所有目标路径，避免替换到一半才发现删除/写入会逃逸仓库。
	if err := validateDeletePaths(root, doc.Derive.DeleteAfterDerive); err != nil {
		return err
	}
	if err := ensureWriteInside(root, filepath.Join(root, "docs/DERIVED.md")); err != nil {
		return fmt.Errorf("docs/DERIVED.md: %w", err)
	}

	replacements := buildReplacements(doc, sourceName, sourceModule, sourceRoot, sourceScope, cfg, targetRoot)
	changed, err := replaceFiles(root, replacements, cfg.DryRun)
	if err != nil {
		return err
	}
	deleted, err := deletePaths(root, doc.Derive.DeleteAfterDerive, cfg.DryRun)
	if err != nil {
		return err
	}
	if !cfg.DryRun {
		if err := writeDerived(root, doc, cfg, timeNow(cfg)); err != nil {
			return err
		}
	}
	updatedVerb, deletedVerb := "updated", "deleted"
	if cfg.DryRun {
		updatedVerb, deletedVerb = "would update", "would delete"
	}
	for _, path := range changed {
		fmt.Println(updatedVerb, path)
	}
	for _, path := range deleted {
		fmt.Println(deletedVerb, path)
	}
	if cfg.DryRun {
		fmt.Printf("derive: dry-run; %d file(s) would be updated, %d path(s) would be deleted; would write docs/DERIVED.md\n", len(changed), len(deleted))
		return nil
	}
	fmt.Printf("derive: replaced %d file(s), deleted %d path(s); wrote docs/DERIVED.md\n", len(changed), len(deleted))
	return nil
}

func timeNow(cfg config) time.Time {
	if cfg.Now.IsZero() {
		return time.Now().UTC()
	}
	return cfg.Now
}

func loadProject(path string) (*projectDoc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc projectDoc
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &doc, nil
}

func buildReplacements(doc *projectDoc, sourceName, sourceModule, sourceRoot, sourceScope string, cfg config, targetRoot string) []replacement {
	out := []replacement{
		{from: sourceModule, to: cfg.Module},
		{from: sourceRoot, to: targetRoot},
		{from: sourceScope, to: cfg.Scope},
		{from: sourceName, to: cfg.Project},
	}
	if d := strings.TrimSpace(doc.Project.DisplayName); d != "" && d != sourceName {
		out = append(out, replacement{from: d, to: cfg.Display})
	}
	seen := map[string]bool{}
	for _, r := range out {
		seen[r.from] = true
	}
	placeholder := strings.NewReplacer(
		"<your-module>", cfg.Module,
		"<your-root>", targetRoot,
		"<your-scope>", cfg.Scope,
		"<your-project>", cfg.Project,
	)
	for _, r := range doc.Derive.Replace {
		from := strings.TrimSpace(r.From)
		to := strings.TrimSpace(placeholder.Replace(r.To))
		if from == "" || to == "" || seen[from] {
			continue
		}
		seen[from] = true
		out = append(out, replacement{from: from, to: to})
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].from) > len(out[j].from) })
	return out
}

func replaceFiles(root string, replacements []replacement, dryRun bool) ([]string, error) {
	var changed []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if rel != "." && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if skipReplaceFile(rel) {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		if info.Size() > maxReplaceBytes {
			fmt.Fprintf(os.Stderr, "derive: skip large file %s (%d bytes)\n", filepath.ToSlash(rel), info.Size())
			return nil
		}
		if hasMultipleLinks(info) {
			fmt.Fprintf(os.Stderr, "derive: skip hardlinked file %s\n", filepath.ToSlash(rel))
			return nil
		}
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if bytes.IndexByte(b, 0) >= 0 {
			return nil // 二进制文件不做文本替换
		}
		out := b
		for _, r := range replacements {
			out = bytes.ReplaceAll(out, []byte(r.from), []byte(r.to))
		}
		if bytes.Equal(out, b) {
			return nil
		}
		changed = append(changed, filepath.ToSlash(rel))
		if dryRun {
			return nil
		}
		return writeFileNoFollow(path, out)
	})
	sort.Strings(changed)
	return changed, err
}

// skipReplaceFile 只跳过用户本地的环境文件；.env.example/.sample 等模板仍参与替换。
func skipReplaceFile(rel string) bool {
	base := filepath.Base(rel)
	if base == ".env" || base == ".env.local" {
		return true
	}
	return strings.HasPrefix(base, ".env.") && strings.HasSuffix(base, ".local")
}

// writeFileNoFollow 在打开的文件描述符上校验并写回，避免路径替换导致的 TOCTOU 逃逸。
func writeFileNoFollow(path string, data []byte) error {
	f, err := openNoFollow(path)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	if !info.Mode().IsRegular() || hasMultipleLinks(info) {
		f.Close()
		return fmt.Errorf("refusing to write %s: not a single-link regular file", path)
	}
	if err := f.Truncate(0); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func skipDir(name string) bool {
	switch name {
	case ".git", "node_modules", ".pnpm-store", "dist", "coverage", ".next":
		return true
	}
	return false
}

// validateDeletePaths 在替换前确认每个删除路径都存在且父目录未通过符号链接逃逸。
func validateDeletePaths(root string, paths []string) error {
	for _, rel := range paths {
		clean := filepath.Clean(strings.TrimSpace(rel))
		if clean == "." || clean == "" {
			continue
		}
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("delete_after_derive path %q must stay inside the repo", rel)
		}
		target := filepath.Join(root, clean)
		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if err := ensureRealInside(root, filepath.Dir(target)); err != nil {
			return fmt.Errorf("delete_after_derive path %q: %w", rel, err)
		}
	}
	return nil
}

func deletePaths(root string, paths []string, dryRun bool) ([]string, error) {
	var deleted []string
	for _, rel := range paths {
		clean := filepath.Clean(strings.TrimSpace(rel))
		if clean == "." || clean == "" {
			continue
		}
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("delete_after_derive path %q must stay inside the repo", rel)
		}
		target := filepath.Join(root, clean)
		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if err := ensureRealInside(root, filepath.Dir(target)); err != nil {
			return nil, fmt.Errorf("delete_after_derive path %q: %w", rel, err)
		}
		deleted = append(deleted, filepath.ToSlash(clean))
		if dryRun {
			continue
		}
		if err := os.RemoveAll(target); err != nil {
			return nil, err
		}
	}
	sort.Strings(deleted)
	return deleted, nil
}

func writeDerived(root string, doc *projectDoc, cfg config, now time.Time) error {
	path := filepath.Join(root, "docs/DERIVED.md")
	if err := ensureWriteInside(root, path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf(`# 派生记录

- 来源模板: %s %s
- 目标项目: %s
- Go module: %s
- npm scope: %s
- Go 版本: %s
- Node 主版本: %s
- 包管理器: %s %s
- 派生时间: %s

本文件由 scripts/derive.sh 生成；后续升级请参考来源模板的 CHANGELOG。
`, doc.Project.Name, doc.Project.Version, cfg.Project, cfg.Module, cfg.Scope,
		doc.Derive.Go.Version, doc.Derive.Web.NodeVersion,
		doc.Derive.Web.PackageManager, doc.Derive.Web.PackageManagerVersion,
		now.Format("2006-01-02"))
	return os.WriteFile(path, []byte(body), 0o644)
}

// ensureRealInside 校验 target（已存在）解析符号链接后仍在 root 内。
func ensureRealInside(root, target string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve repo root: %w", err)
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", target, err)
	}
	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path must stay inside the repo")
	}
	return nil
}

// ensureWriteInside 在创建目录前校验最近的已存在祖先，防止通过符号链接写到仓库外。
func ensureWriteInside(root, target string) error {
	dir := filepath.Dir(target)
	for {
		if _, err := os.Lstat(dir); err == nil {
			return ensureRealInside(root, dir)
		} else if !os.IsNotExist(err) {
			return err
		}
		next := filepath.Dir(dir)
		if next == dir {
			return fmt.Errorf("path must stay inside the repo")
		}
		dir = next
	}
}

func snakeName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if r < 'a' || r > 'z' {
				return false
			}
			continue
		}
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func titleName(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}
