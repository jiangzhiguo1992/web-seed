// Package yamlcmp 比较两份 YAML 的内容，忽略空白、缩进、flow/block 排版与键顺序。
//
// 生成物检查只关心数据是否一致；格式化器把 `[]` 改成 `[ ]` 不应视为过期。
// 解析失败时退回字节比较，避免掩盖真实的格式损坏。
package yamlcmp

import (
	"bytes"
	"reflect"

	"go.yaml.in/yaml/v4"
)

// Equal 报告两份 YAML 文档的内容是否相同。
func Equal(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var left, right any
	if err := yaml.Unmarshal(a, &left); err != nil {
		return false
	}
	if err := yaml.Unmarshal(b, &right); err != nil {
		return false
	}
	return reflect.DeepEqual(left, right)
}
