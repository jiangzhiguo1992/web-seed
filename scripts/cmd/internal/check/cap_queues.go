// cap_queues.go 校验 cap.queues：投递者、消费者语义、payload 与投递参数。
package check

import (
	"strconv"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const accessAuditMiddlewareEmitter = "platform.protocol.http.middleware.audits"

// checkQueuesDoc 校验队列的投递者、kind 语义、消费者与 payload。
func (c *Checker) checkQueuesDoc(schema *Schema, serviceMeta map[string]serviceMeta, stepIDs map[string]bool) map[string]bool {
	doc, rel, ok := c.loadAsyncDoc(schema)
	if !ok {
		return nil
	}
	async := map[string]bool{}
	for _, raw := range asList(doc["queues"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		kind := stringValue(item["kind"])
		payload := messagePayloadFields(item["payload"])
		c.checkPayloadTypes(rel, name, item["payload"])
		c.checkQueueTiming(rel, name, item["delay"], item["timeout"])
		full := contractid.QueueID(name)
		declaredEmitters := map[string]bool{}
		for _, emitter := range stringList(item["emitted_by"]) {
			if emitter == accessAuditMiddlewareEmitter {
				if full != contractid.QueueID("audit_event") {
					c.rulef("queue-structure", "%s.%s: middleware emitter %s is only allowed for cap.queues.audit_event", rel, name, emitter)
					continue
				}
				declaredEmitters[emitter] = true
				continue
			}
			if !stepIDs[emitter] {
				c.rulef("queue-structure", "%s.%s: unknown emitter %s", rel, name, emitter)
				continue
			}
			declaredEmitters[emitter] = true
			if c.serviceQueueSteps != nil && !c.serviceQueueSteps[full][emitter] {
				c.rulef("queue-structure", "%s.%s: emitter %s is not a kind=queue step targeting this queue", rel, name, emitter)
			}
		}
		if c.serviceQueueSteps != nil {
			for stepID := range c.serviceQueueSteps[full] {
				if !declaredEmitters[stepID] {
					c.rulef("queue-structure", "%s.%s: emitted_by is missing %s", rel, name, stepID)
				}
			}
		}
		consumers := asList(item["consumers"])
		if kind == "command" && len(consumers) != 1 {
			c.rulef("queue-structure", "%s.%s: command queue must have exactly one consumer, got %d", rel, name, len(consumers))
		}
		bound := map[string]bool{}
		for _, rawConsumer := range consumers {
			consumer, _ := asMap(rawConsumer)
			consumerName := stringValue(consumer["id"])
			svc := stringValue(consumer["service"])
			c.checkPayloadConsumer(rel, name+"."+consumerName, payload, svc, serviceMeta, kind == "command")
			c.checkQueueIdempotent(rel, name, item["idempotent"], consumer)
			itemID := contractid.QueueConsumerID(name, consumerName)
			c.bindAsyncService(rel, "queue "+name, consumerName, itemID, svc, "queue-service", "queue-service", serviceMeta, bound, async)
		}
	}
	return async
}

// checkQueueTiming 校验 delay < timeout：否则消息在可被消费前就已过期。
func (c *Checker) checkQueueTiming(rel, name string, rawDelay, rawTimeout any) {
	delay, ok := parseQueueDuration(stringValue(rawDelay))
	if !ok {
		return
	}
	timeout, ok := parseQueueDuration(stringValue(rawTimeout))
	if !ok {
		return
	}
	if delay >= timeout {
		c.rulef("queue-timing", "%s.%s: delay %s must be shorter than timeout %s", rel, name, stringValue(rawDelay), stringValue(rawTimeout))
	}
}

// checkQueueIdempotent 校验 idempotent=false 的队列不得自动重投。
func (c *Checker) checkQueueIdempotent(rel, name string, rawIdempotent any, consumer map[string]any) {
	idempotent, known := rawIdempotent.(bool)
	if !known || idempotent {
		return
	}
	retry, _ := asMap(consumer["retry"])
	if retry == nil {
		return
	}
	attempts, ok := toInt(retry["max_attempts"])
	if !ok {
		return
	}
	if attempts > 1 {
		c.rulef("queue-idempotent", "%s.%s: idempotent=false must not retry (max_attempts=%d)", rel, name, attempts)
	}
}

// parseQueueDuration 解析 <n><s|m|h|d> 为秒数；语法由模板 pattern 保证。
func parseQueueDuration(value string) (int, bool) {
	if len(value) < 2 {
		return 0, false
	}
	unit := value[len(value)-1]
	n, err := strconv.Atoi(value[:len(value)-1])
	if err != nil || n <= 0 {
		return 0, false
	}
	switch unit {
	case 's':
		return n, true
	case 'm':
		return n * 60, true
	case 'h':
		return n * 3600, true
	case 'd':
		return n * 86400, true
	}
	return 0, false
}
