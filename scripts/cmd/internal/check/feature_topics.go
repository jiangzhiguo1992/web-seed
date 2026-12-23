package check

import (
	"path/filepath"
)

// topicInfo 是 feature.topics 中一个 topic 的发布者/订阅者索引。
type topicInfo struct {
	ID              string
	Payload         map[string]string
	PayloadRequired map[string]bool
	Publishers      []string
	Subscribers     []string
}

// featureTopicsPath 返回 feature.topics 的唯一实例路径；路径来自 _meta targets。
func (c *Checker) featureTopicsPath() string {
	schema, err := c.loadSchemaByType("feature.topics")
	if err != nil {
		return filepath.Join("contracts/features", "topics.yaml")
	}
	return filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
}

func (c *Checker) loadTopics() map[string]*topicInfo {
	if c.topicsLoaded {
		return c.topicRegistry
	}
	c.topicsLoaded = true
	doc, err := c.loadYAML(filepath.Join(c.root, c.featureTopicsPath()))
	if err != nil {
		return nil
	}
	out := map[string]*topicInfo{}
	for _, raw := range asList(doc["broadcasts"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		id := stringValue(item["id"])
		if id == "" {
			continue
		}
		out[id] = &topicInfo{
			ID:              id,
			Payload:         map[string]string{},
			PayloadRequired: map[string]bool{},
			Publishers:      stringList(item["publishers"]),
			Subscribers:     stringList(item["subscribers"]),
		}
		for _, rawField := range asList(item["payload"]) {
			field, _ := asMap(rawField)
			name := stringValue(field["id"])
			if name == "" {
				continue
			}
			out[id].Payload[name] = stringValue(field["type"])
			out[id].PayloadRequired[name], _ = field["required"].(bool)
		}
	}
	c.topicRegistry = out
	return out
}
