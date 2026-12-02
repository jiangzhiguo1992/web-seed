package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"gopkg.in/yaml.v3"
)

// pageEnumOption 是生成 select/options 所需的稳定取值。
type pageEnumOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// loadPageEnums 把 data.enums.* 与 cap.lifecycles.*.states.values 解析成页面可选值。
// 页面只引用契约 ID；生成器在这里把 ID 解析成确定性的 value/label 列表。
func loadPageEnums(root string) (map[string][]pageEnumOption, error) {
	out := map[string][]pageEnumOption{}
	for _, file := range glob(root, "contracts/data/enums/*.yaml") {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc struct {
			ID    string `yaml:"id"`
			Enums []struct {
				ID     string `yaml:"id"`
				Values []any  `yaml:"values"`
			} `yaml:"enums"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, enum := range doc.Enums {
			if enum.ID == "" {
				continue
			}
			out[doc.ID+".enums."+enum.ID] = enumOptions(enum.Values)
		}
	}
	for _, file := range glob(root, "contracts/capabilities/lifecycles/*.yaml") {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc struct {
			ID     string `yaml:"id"`
			States struct {
				Values []any `yaml:"values"`
			} `yaml:"states"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if doc.ID == "" || len(doc.States.Values) == 0 {
			continue
		}
		options := enumOptions(doc.States.Values)
		domain := strings.TrimPrefix(doc.ID, "cap.lifecycles.")
		if labels, ok := out[contractid.EnumID(contractid.PrefixID("data.enums.", domain), domain+"_status")]; ok {
			byValue := map[string]string{}
			for _, label := range labels {
				byValue[label.Value] = label.Label
			}
			for i := range options {
				if label := byValue[options[i].Value]; label != "" {
					options[i].Label = label
				}
			}
		}
		out[doc.ID+".states.values"] = options
	}
	return out, nil
}

func enumOptions(values []any) []pageEnumOption {
	out := make([]pageEnumOption, 0, len(values))
	for _, raw := range values {
		switch value := raw.(type) {
		case string:
			out = append(out, pageEnumOption{Value: value, Label: value})
		case map[string]any:
			name, _ := value["value"].(string)
			if name == "" {
				continue
			}
			label := name
			if description, _ := value["description"].(string); description != "" {
				label = description
			}
			out = append(out, pageEnumOption{Value: name, Label: label})
		}
	}
	return out
}

func resolveEnumOptions(enums map[string][]pageEnumOption, ref string) ([]pageEnumOption, error) {
	if ref == "" {
		return []pageEnumOption{}, nil
	}
	options, ok := enums[ref]
	if !ok {
		return nil, fmt.Errorf("enum %s is not declared", ref)
	}
	return options, nil
}

func glob(root, pattern string) []string {
	matches, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		return nil
	}
	return matches
}
