// biz_queues.go 校验 biz.queues：投递者、消费者语义、payload 与投递参数。
package check

import (
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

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
		c.checkQueuePayloadIdentity(rel, name, item["payload"])
		c.checkQueueOrdering(rel, name, item["ordering"], payload)
		c.checkPayloadTypes(rel, name, item["payload"])
		c.checkQueueTiming(rel, name, item["delay"], item["timeout"])
		full := contractid.QueueID(name)
		declaredEmitters := map[string]bool{}
		for _, emitter := range stringList(item["emitted_by"]) {
			if strings.HasPrefix(emitter, "plug.protocol.http.") {
				if emitter != "plug.protocol.http.middleware.audits" {
					c.rulef("queue-structure", "%s.%s: unknown platform emitter %s; only the declared audits middleware may emit a queue", rel, name, emitter)
					continue
				}
				if !c.auditQueueIDs[full] {
					c.rulef("queue-structure", "%s.%s: emitter %s requires plug.access.audits.backend[].event referencing this queue", rel, name, emitter)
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
		if c.auditQueueIDs[full] && !declaredEmitters["plug.protocol.http.middleware.audits"] {
			c.rulef("queue-structure", "%s.%s: emitted_by is missing plug.protocol.http.middleware.audits required by plug.access.audits", rel, name)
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
			c.checkQueueConcurrency(rel, name+"."+consumerName, consumer)
			c.checkPayloadConsumer(rel, name+"."+consumerName, payload, svc, serviceMeta, kind == "command")
			if _, hasID := payload["id"]; hasID {
				if meta, ok := serviceMeta[svc]; ok && meta.params != nil && !meta.params["id"] {
					c.rulef("queue-payload-id", "%s.%s.%s: consumer must accept payload field id to identify duplicate messages", rel, name, consumerName)
				}
			}
			itemID := contractid.QueueConsumerID(name, consumerName)
			c.bindAsyncService(rel, "queue "+name, consumerName, itemID, svc, "queue-service", "queue-service", serviceMeta, bound, async)
		}
	}
	return async
}

// checkQueuePayloadIdentity 校验 payload 的第一个字段是必填 id，作为消费者识别重复消息的稳定标识。
func (c *Checker) checkQueuePayloadIdentity(rel, name string, raw any) {
	items := asList(raw)
	if len(items) == 0 {
		c.rulef("queue-payload-id", "%s.%s: payload must start with required field id", rel, name)
		return
	}
	first, _ := asMap(items[0])
	if stringValue(first["id"]) != "id" {
		c.rulef("queue-payload-id", "%s.%s: payload first field must be id", rel, name)
		return
	}
	if required, _ := first["required"].(bool); !required {
		c.rulef("queue-payload-id", "%s.%s: payload field id must be required", rel, name)
	}
}

// checkQueueOrdering 校验可选 ordering 是当前 payload 中声明的字段名。
func (c *Checker) checkQueueOrdering(rel, name string, raw any, payload map[string]payloadField) {
	if raw == nil {
		return
	}
	ordering, _ := raw.(string)
	field, ok := payload[ordering]
	if !ok {
		c.rulef("queue-ordering", "%s.%s: ordering %q must name a payload field", rel, name, ordering)
		return
	}
	if !field.required {
		c.rulef("queue-ordering", "%s.%s: ordering field %q must be required in payload", rel, name, ordering)
	}
}

// checkQueueConcurrency 校验消费者并发上限与消息执行租约之间的时间关系。
func (c *Checker) checkQueueConcurrency(rel, name string, consumer map[string]any) {
	lease, hasLease := consumer["lease_ttl"]
	execution, hasExecution := consumer["execution_timeout"]
	if !hasLease {
		return
	}
	if !hasExecution {
		c.rulef("queue-concurrency", "%s.%s: lease_ttl requires execution_timeout", rel, name)
		return
	}
	leaseSeconds, leaseOK := parseQueueDuration(stringValue(lease))
	execSeconds, execOK := parseQueueDuration(stringValue(execution))
	if leaseOK && execOK && leaseSeconds <= execSeconds {
		c.rulef("queue-concurrency", "%s.%s: lease_ttl %s must be greater than execution_timeout %s", rel, name, stringValue(lease), stringValue(execution))
	}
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
