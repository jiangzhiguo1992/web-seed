package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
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

func (c *Checker) checkFeatureTopics() {
	schema, err := c.loadSchemaByType("feature.topics")
	if err != nil {
		c.rulef("schema.load", "load feature.topics schema: %v", err)
		return
	}
	if err := checkSingletonTargets(schema); err != nil {
		c.rulef("schema.targets", "%s: %v", schema.ID, err)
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
	c.checkTopicParticipants(rel)
}

// checkTopicParticipants 双向核对 topic 注册表与页面事实：
// publishers 必须对应页面动作的 broadcasts step，subscribers 必须对应页面 info.topics 的消费入口 step。
func (c *Checker) checkTopicParticipants(rel string) {
	if c.pages == nil {
		c.loadPageIndex()
	}
	for id, topic := range c.loadTopics() {
		for _, ref := range topic.Publishers {
			_, action, stepID, ok := c.topicPageActionStep(rel, id, "publisher", ref)
			if !ok {
				continue
			}
			step := pageActionStep(action, stepID)
			if step == nil {
				c.rulef("topic-structure", "%s: topic %s publisher %s references unknown step", rel, id, ref)
				continue
			}
			if step.Kind != "broadcasts" || step.Broadcast != contractid.TopicBroadcastID(id) {
				c.rulef("topic-structure", "%s: topic %s publisher %s must be a broadcasts step for %s", rel, id, ref, id)
			}
		}
		for _, ref := range topic.Subscribers {
			pageID, actionName, ok := splitPageAction(ref)
			if !ok {
				c.rulef("topic-structure", "%s: topic %s subscriber %s must be a page action ID", rel, id, ref)
				continue
			}
			page := c.pages[pageID]
			if page == nil {
				c.rulef("topic-structure", "%s: topic %s subscriber page %s does not exist", rel, id, pageID)
				continue
			}
			action, ok := page.Actions[actionName]
			if !ok {
				c.rulef("topic-structure", "%s: topic %s subscriber action %s does not exist", rel, id, ref)
				continue
			}
			params := map[string]bool{}
			for _, param := range action.Params {
				params[param.ID] = true
				payloadType, ok := topic.Payload[param.ID]
				if !ok {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s is not in payload", rel, id, ref, param.ID)
					continue
				}
				if param.Type != "" && payloadType != "" && !c.pageTypeCompatible(param.Type, payloadType) {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s type %s does not match payload %s", rel, id, ref, param.ID, param.Type, payloadType)
				}
				if topic.PayloadRequired[param.ID] != param.Required {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s required=%t but payload required=%t", rel, id, ref, param.ID, param.Required, topic.PayloadRequired[param.ID])
				}
			}
			for name := range topic.Payload {
				if !params[name] {
					c.rulef("topic-structure", "%s: topic %s subscriber %s is missing payload param %s", rel, id, ref, name)
				}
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

// topicPageActionStep 解析并校验 topic 参与者是本页已声明动作的 step。
func (c *Checker) topicPageActionStep(rel, topicID, role, ref string) (*pageInfo, pageActionInfo, string, bool) {
	pageID, actionName, stepID, ok := splitPageActionStep(ref)
	if !ok {
		c.rulef("topic-structure", "%s: topic %s %s %s must be a page action step ID", rel, topicID, role, ref)
		return nil, pageActionInfo{}, "", false
	}
	page, exists := c.pages[pageID]
	if !exists {
		c.rulef("topic-structure", "%s: topic %s %s page %s does not exist", rel, topicID, role, pageID)
		return nil, pageActionInfo{}, "", false
	}
	action, exists := page.Actions[actionName]
	if !exists {
		c.rulef("topic-structure", "%s: topic %s %s action %s does not exist", rel, topicID, role, ref)
		return nil, pageActionInfo{}, "", false
	}
	return page, action, stepID, true
}

// topicConsumerStep 返回页面动作消费 topic 的入口 step：
// 优先第一个读取 topic.* 的 step，否则为第一个 step。
func topicConsumerStep(action pageActionInfo) string {
	for _, step := range action.Steps {
		for _, input := range step.Input {
			if strings.HasPrefix(input.Value, "topic.") {
				return step.ID
			}
		}
	}
	if len(action.Steps) > 0 {
		return action.Steps[0].ID
	}
	return ""
}

// pageActionStep 按 ID 查找动作 step。
func pageActionStep(action pageActionInfo, id string) *pageStepInfo {
	for i := range action.Steps {
		if action.Steps[i].ID == id {
			return &action.Steps[i]
		}
	}
	return nil
}

func pageActionConsumesTopic(pi *pageInfo, action string) bool {
	for _, ref := range pi.Topics {
		if _, name, ok := splitPageAction(ref.Consumer); ok && name == action {
			return true
		}
	}
	return false
}
