package check

import (
	"path/filepath"
)

// topicInfo 是 view.topics 中一个 topic 的归属与载荷索引。
type topicInfo struct {
	ClientKey       string
	Client          string
	Payload         map[string]string
	PayloadRequired map[string]bool
}

// ViewTopicRow 是一个 view.topics topic 及其 client 归属，供 checker 与 gen-graph 共用。
type ViewTopicRow struct {
	ClientKey string
	Client    string
	ID        string
	FullID    string
	Item      map[string]any
}

// ViewTopicRows 展开顶层 client_<name> → topic 列表；已知根字段不参与展开。
func ViewTopicRows(doc map[string]any) []ViewTopicRow {
	var rows []ViewTopicRow
	for key, rawGroup := range doc {
		switch key {
		case "id", "summary", "schema_version", "stability", "do_not":
			continue
		}
		client, _ := viewClientName(key)
		for _, raw := range asList(rawGroup) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if item == nil || id == "" {
				continue
			}
			rows = append(rows, ViewTopicRow{
				ClientKey: key,
				Client:    client,
				ID:        id,
				FullID:    "view.topics." + key + "." + id,
				Item:      item,
			})
		}
	}
	return rows
}

// viewTopicsPath 返回 view.topics 的唯一实例路径；路径来自 _meta targets。
func (c *Checker) viewTopicsPath() string {
	schema, err := c.loadSchemaByType("view.topics")
	if err != nil {
		return filepath.Join("contracts/view", "topics.yaml")
	}
	return filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
}

func (c *Checker) loadTopics() map[string]*topicInfo {
	if c.topicsLoaded {
		return c.topicRegistry
	}
	c.topicsLoaded = true
	doc, err := c.loadYAML(filepath.Join(c.root, c.viewTopicsPath()))
	if err != nil {
		return nil
	}
	out := map[string]*topicInfo{}
	for _, row := range ViewTopicRows(doc) {
		out[row.FullID] = &topicInfo{
			ClientKey:       row.ClientKey,
			Client:          row.Client,
			Payload:         map[string]string{},
			PayloadRequired: map[string]bool{},
		}
		for _, rawField := range asList(row.Item["payload"]) {
			field, _ := asMap(rawField)
			name := stringValue(field["id"])
			if name == "" {
				continue
			}
			out[row.FullID].Payload[name] = stringValue(field["type"])
			out[row.FullID].PayloadRequired[name], _ = field["required"].(bool)
		}
	}
	c.topicRegistry = out
	return out
}
