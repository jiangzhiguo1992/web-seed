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
		for _, emitter := range stringList(item["emitted_by"]) {
			if !emitterIDs[emitter] {
				c.rulef("dispatch-structure", "%s.%s: unknown emitter %s", rel, name, emitter)
			}
		}
		svc := stringValue(item["service"])
		c.checkPayloadConsumer("dispatch-structure", rel, name, topicPayloadFields(item["payload"]), svc, serviceMeta, true)
		itemID := contractid.DispatchID(name)
		c.bindAsyncService(rel, "dispatch", name, itemID, svc, "dispatch-service", "dispatch-structure", serviceMeta, bound, async)
	}
	return async
}
