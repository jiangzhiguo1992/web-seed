// cap_dispatches.go 校验 cap.dispatches：投递者、唯一同步消费者与 payload。
package check

import "github.com/yourorg/web-seed/scripts/cmd/internal/contractid"

// checkDispatchesDoc 校验 dispatch 的投递者、唯一的同步消费者与 payload。
func (c *Checker) checkDispatchesDoc(schema *Schema, serviceMeta map[string]serviceMeta, emitterIDs map[string]bool) map[string]bool {
	doc, rel, ok := c.loadAsyncDoc(schema)
	if !ok {
		return nil
	}
	async := map[string]bool{}
	bound := map[string]bool{}
	for _, raw := range asList(doc["dispatches"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		itemID := contractid.DispatchID(name)
		declaredEmitters := map[string]bool{}
		for _, emitter := range stringList(item["emitted_by"]) {
			if !emitterIDs[emitter] {
				c.rulef("dispatch-structure", "%s.%s: unknown emitter %s", rel, name, emitter)
				continue
			}
			declaredEmitters[emitter] = true
			if c.serviceDispatchSteps != nil && !c.serviceDispatchSteps[itemID][emitter] {
				c.rulef("dispatch-structure", "%s.%s: emitter %s is not a kind=dispatch step targeting this dispatch", rel, name, emitter)
			}
		}
		if c.serviceDispatchSteps != nil {
			for stepID := range c.serviceDispatchSteps[itemID] {
				if !declaredEmitters[stepID] {
					c.rulef("dispatch-structure", "%s.%s: emitted_by is missing %s", rel, name, stepID)
				}
			}
		}
		svc := stringValue(item["service"])
		c.checkPayloadConsumer("dispatch-structure", rel, name, topicPayloadFields(item["payload"]), svc, serviceMeta, true)
		c.bindAsyncService(rel, "dispatch", name, itemID, svc, "dispatch-service", "dispatch-structure", serviceMeta, bound, async)
	}
	return async
}
