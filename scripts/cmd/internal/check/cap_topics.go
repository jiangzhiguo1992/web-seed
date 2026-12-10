// cap_topics.go 校验 cap.topics：publish/subscribe 与消费者参数。
package check

import "github.com/yourorg/web-seed/scripts/cmd/internal/contractid"

// checkTopicsDoc 校验 topic 的 publish/subscribe 与消费者参数。
func (c *Checker) checkTopicsDoc(schema *Schema, serviceMeta map[string]serviceMeta, emitterIDs map[string]bool) map[string]bool {
	doc, rel, ok := c.loadAsyncDoc(schema)
	if !ok {
		return nil
	}
	async := map[string]bool{}
	bound := map[string]bool{}
	for _, raw := range asList(doc["topics"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		publish, _ := asMap(item["publish"])
		if publish == nil {
			continue
		}
		c.checkPayloadTypes(rel, name, publish["payload"])
		full := contractid.TopicID(name)
		declaredEmitters := map[string]bool{}
		for _, emitter := range stringList(publish["emitted_by"]) {
			if !emitterIDs[emitter] {
				c.rulef("event-topic-structure", "%s.%s: unknown emitter %s", rel, name, emitter)
				continue
			}
			declaredEmitters[emitter] = true
			if c.serviceTopicSteps != nil && !c.serviceTopicSteps[full][emitter] {
				c.rulef("event-topic-structure", "%s.%s: emitter %s is not a kind=topic step targeting this topic", rel, name, emitter)
			}
		}
		if c.serviceTopicSteps != nil {
			for stepID := range c.serviceTopicSteps[full] {
				if !declaredEmitters[stepID] {
					c.rulef("event-topic-structure", "%s.%s: emitted_by is missing %s", rel, name, stepID)
				}
			}
		}
		for _, rawSub := range asList(item["subscribe"]) {
			sub, _ := asMap(rawSub)
			subName := stringValue(sub["id"])
			svc := stringValue(sub["service"])
			c.checkPayloadConsumer("event-topic-structure", rel, name+"."+subName, topicPayloadFields(publish["payload"]), svc, serviceMeta, false)
			itemID := contractid.TopicSubscribeID(name, subName)
			c.bindAsyncService(rel, "topic "+name, subName, itemID, svc, "topic-service", "event-topic-structure", serviceMeta, bound, async)
		}
	}
	return async
}
