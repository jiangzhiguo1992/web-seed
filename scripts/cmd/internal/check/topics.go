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
	doc, err := loadYAML(filepath.Join(c.root, c.featureTopicsPath()))
	if err != nil {
		return nil
	}
	out := map[string]*topicInfo{}
	for _, raw := range asList(doc["topics"]) {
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

func (c *Checker) checkFeatureTopics() {
	schema, err := c.loadSchemaByType("feature.topics")
	if err != nil {
		c.rulef("schema.load", "load feature.topics schema: %v", err)
		return
	}
	c.checkRules(schema)
	rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	doc, err := loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	c.validateDoc(doc, schema.Fields, rel)
	c.checkFieldOrder(rel, schema.Fields, orderRules{})
	c.checkStability(doc, rel)
	if id, _ := doc["id"].(string); id != schema.Targets.ID {
		c.rulef("topic-structure", "%s: id must be %s, got %q", rel, schema.Targets.ID, id)
	}
	c.checkTopicParticipants(rel)
}

// checkTopicParticipants 双向核对 topic 注册表与页面事实：
// publishers 必须对应页面动作的 broadcasts 步骤，subscribers 必须对应页面 info.topics。
func (c *Checker) checkTopicParticipants(rel string) {
	if c.pages == nil {
		c.loadPageIndex()
	}
	for id, topic := range c.loadTopics() {
		if len(topic.Publishers) == 0 {
			c.rulef("topic-structure", "%s: topic %s publishers must not be empty", rel, id)
		}
		if len(topic.Subscribers) == 0 {
			c.rulef("topic-structure", "%s: topic %s subscribers must not be empty", rel, id)
		}
		for _, ref := range topic.Publishers {
			_, action, ok := c.topicPageAction(rel, id, "publisher", ref)
			if !ok {
				continue
			}
			published := false
			for _, step := range action.Steps {
				if step.Kind == "broadcasts" && step.Broadcast == id {
					published = true
					break
				}
			}
			if !published {
				c.rulef("topic-structure", "%s: topic %s publisher %s has no broadcasts step for %s", rel, id, ref, id)
			}
		}
		for _, ref := range topic.Subscribers {
			page, _, ok := c.topicPageAction(rel, id, "subscriber", ref)
			if !ok {
				continue
			}
			consumed := false
			for _, pageTopic := range page.Topics {
				if pageTopic.ID == id && pageTopic.Consumer == ref {
					consumed = true
					break
				}
			}
			if !consumed {
				c.rulef("topic-structure", "%s: topic %s subscriber %s is missing from page info.topics", rel, id, ref)
			}
		}
	}
}

// topicPageAction 解析并校验 topic 参与者是本页已声明的动作。
func (c *Checker) topicPageAction(rel, topicID, role, ref string) (*pageInfo, pageActionInfo, bool) {
	pageID, actionName, ok := splitPageAction(ref)
	if !ok {
		c.rulef("topic-structure", "%s: topic %s %s %s must be a page action ID", rel, topicID, role, ref)
		return nil, pageActionInfo{}, false
	}
	page, exists := c.pages[pageID]
	if !exists {
		c.rulef("topic-structure", "%s: topic %s %s page %s does not exist", rel, topicID, role, pageID)
		return nil, pageActionInfo{}, false
	}
	action, exists := page.Actions[actionName]
	if !exists {
		c.rulef("topic-structure", "%s: topic %s %s action %s does not exist", rel, topicID, role, ref)
		return nil, pageActionInfo{}, false
	}
	return page, action, true
}

func pageActionConsumesTopic(pi *pageInfo, action string) bool {
	for _, ref := range pi.Topics {
		if _, name, ok := splitPageAction(ref.Consumer); ok && name == action {
			return true
		}
	}
	return false
}
