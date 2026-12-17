// versions.go 读取 platform.versions 中由契约生成器消费的规范版本。
//
// 版本号的唯一真相源在 contracts/platform/versions.yaml，生成器不得另写常量。
package spec

import (
	"fmt"
	"path/filepath"
)

// PlatformOpenAPIVersion 返回 platform.versions.specs 中登记的 OpenAPI 输出版本。
func PlatformOpenAPIVersion(root string) (string, error) {
	path := filepath.Join(root, "contracts/platform/versions.yaml")
	var doc struct {
		Specs []struct {
			ID      string `yaml:"id"`
			Version string `yaml:"version"`
		} `yaml:"specs"`
	}
	if err := readYAML(path, &doc); err != nil {
		return "", err
	}
	for _, s := range doc.Specs {
		if s.ID == "openapi" && s.Version != "" {
			return s.Version, nil
		}
	}
	return "", fmt.Errorf("%s: specs missing openapi version", path)
}
