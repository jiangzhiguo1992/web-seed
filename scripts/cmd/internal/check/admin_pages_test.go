package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAdminPagesUseGeneratedRenderer 阻止页面再次手写 widget 树与 variant。
// 页面必须消费 gen_pages 生成的 render function，结构只能来自 feature.pages 契约。
func TestAdminPagesUseGeneratedRenderer(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	files, err := filepath.Glob(filepath.Join(root, "apps/web/admin/src/pages/*.vue"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no admin pages found")
	}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		body := string(source)
		if !strings.Contains(body, "Page.generated") || strings.Contains(body, "PageRenderer") {
			t.Errorf("%s must render the generated page component", filepath.Base(file))
		}
	}
}
