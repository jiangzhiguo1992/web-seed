package check

import (
	"path/filepath"
)

type topicInfo struct {
	ID          string
	Summary     string
	Payload     map[string]string
	Publishers  []string
	Subscribers []string
}

func (c *Checker) loadTopics() map[string]*topicInfo {
	if c.topicRegistry != nil || c.topicsLoaded {
		return c.topicRegistry
	}
	c.topicsLoaded = true
	doc, err := loadYAML(filepath.Join(c.root, "contracts/features/topics.yaml"))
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
		if _, exists := out[id]; exists {
			c.rulef("page-topics", "feature.topics: duplicate topic %s", id)
			continue
		}
		payload := map[string]string{}
		for _, rawField := range asList(item["payload"]) {
			field, _ := asMap(rawField)
			if field == nil {
				continue
			}
			name := stringValue(field["id"])
			if name == "" {
				continue
			}
			if _, exists := payload[name]; exists {
				c.rulef("page-topics", "feature.topics.%s: duplicate payload field %s", id, name)
			}
			payload[name] = stringValue(field["type"])
		}
		out[id] = &topicInfo{
			ID:          id,
			Summary:     stringValue(item["summary"]),
			Payload:     payload,
			Publishers:  stringList(item["publishers"]),
			Subscribers: stringList(item["subscribers"]),
		}
	}
	c.topicRegistry = out
	return out
}

func (c *Checker) topicExists(id string) bool {
	_, ok := c.loadTopics()[id]
	return ok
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
	topics := c.loadTopics()
	for id, topic := range topics {
		if len(topic.Publishers) == 0 {
			c.rulef("page-topics", "feature.topics.%s: publishers must not be empty", id)
		}
		if len(topic.Subscribers) == 0 {
			c.rulef("page-topics", "feature.topics.%s: subscribers must not be empty", id)
		}
		for _, ref := range append(append([]string{}, topic.Publishers...), topic.Subscribers...) {
			if !validTopicConsumer(ref, c) {
				c.rulef("page-topics", "feature.topics.%s: reference %s does not exist", id, ref)
			}
		}
	}
	for pageID, page := range c.pages {
		for _, ref := range page.Topics {
			topic, ok := topics[ref.ID]
			if !ok {
				c.rulef("page-topics", "%s: topic %s is not registered in feature.topics", pageID, ref.ID)
				continue
			}
			if !containsString(topic.Subscribers, ref.Consumer) {
				c.rulef("page-topics", "%s: topic %s consumer %s is not a subscriber in feature.topics", pageID, ref.ID, ref.Consumer)
			}
		}
		for name, action := range page.Actions {
			for _, step := range action.Steps {
				if step.Kind != "broadcasts" {
					continue
				}
				topic, ok := topics[step.Broadcast]
				if !ok {
					c.rulef("page-topics", "%s: action %s broadcast %s is not registered in feature.topics", pageID, name, step.Broadcast)
					continue
				}
				ref := pageID + ".actions." + name
				if !containsString(topic.Publishers, ref) {
					c.rulef("page-topics", "%s: topic %s publishers must include %s", pageID, step.Broadcast, ref)
				}
			}
		}
	}
}

func validTopicConsumer(ref string, c *Checker) bool {
	if pageID, action, ok := splitPageAction(ref); ok {
		page, exists := c.pages[pageID]
		if !exists {
			return false
		}
		_, declared := page.Actions[action]
		return declared
	}
	_, ok := c.pageFlowOps[ref]
	return ok
}

func pageActionConsumesTopic(pi *pageInfo, action string) bool {
	for _, ref := range pi.Topics {
		if _, name, ok := splitPageAction(ref.Consumer); ok && name == action {
			return true
		}
	}
	return false
}
