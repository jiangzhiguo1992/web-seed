// cap_queues.go 校验 cap.queues：投递者、消费者语义、payload 与投递参数。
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
		c.checkPayloadTypes(rel, name, item["payload"])
		c.checkQueueTiming(rel, name, item["delay"], item["timeout"])
		c.checkQueueOrdering(rel, name, payload, item)
		full := contractid.QueueID(name)
		declaredEmitters := map[string]bool{}
		for _, emitter := range stringList(item["emitted_by"]) {
			if strings.HasPrefix(emitter, "platform.protocol.http.") {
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
			c.checkQueueConcurrency(rel, name+"."+consumerName, payload, consumer["concurrency"])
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

// checkQueueConcurrency 校验并发隔离字段都来自 payload 且为标量。
func (c *Checker) checkQueueConcurrency(rel, name string, payload map[string]payloadField, raw any) {
	concurrency, _ := asMap(raw)
	if concurrency == nil {
		return
	}
	for _, field := range stringList(concurrency["key_fields"]) {
		c.checkQueueKeyField(rel, name, payload, field, "queue-concurrency")
	}
}

// checkQueueOrdering 校验显式顺序语义：none 不声明字段；per_key 必须有并发隔离覆盖这些字段。
func (c *Checker) checkQueueOrdering(rel, name string, payload map[string]payloadField, item map[string]any) {
	ordering, _ := asMap(item["ordering"])
	if ordering == nil {
		return
	}
	mode := stringValue(ordering["mode"])
	fields := stringList(ordering["key_fields"])
	switch mode {
	case "none":
		if len(fields) > 0 {
			c.rulef("queue-ordering", "%s.%s: ordering.mode=none must not declare key_fields", rel, name)
		}
	case "per_key":
		if len(fields) == 0 {
			c.rulef("queue-ordering", "%s.%s: ordering.mode=per_key requires key_fields", rel, name)
		}
		for _, field := range fields {
			c.checkQueueKeyField(rel, name, payload, field, "queue-ordering")
		}
		for _, rawConsumer := range asList(item["consumers"]) {
			consumer, _ := asMap(rawConsumer)
			consumerID := stringValue(consumer["id"])
			concurrency, _ := asMap(consumer["concurrency"])
			if concurrency == nil {
				c.rulef("queue-ordering", "%s.%s.%s: ordering.mode=per_key requires concurrency on every consumer", rel, name, consumerID)
				continue
			}
			concurrencyFields := stringList(concurrency["key_fields"])
			if len(concurrencyFields) > 0 {
				concurrentSet := map[string]bool{}
				for _, field := range concurrencyFields {
					concurrentSet[field] = true
				}
				for _, field := range fields {
					if !concurrentSet[field] {
						c.rulef("queue-ordering", "%s.%s.%s: ordering key %s must be included in concurrency.key_fields (or use empty global key_fields)", rel, name, consumerID, field)
					}
				}
			}
		}
	}
}

func (c *Checker) checkQueueKeyField(rel, name string, payload map[string]payloadField, field, rule string) {
	f, ok := payload[field]
	if !ok {
		if rule == "queue-ordering" {
			c.rulef("queue-ordering", "%s.%s: key field %s is not declared in payload", rel, name, field)
		} else {
			c.rulef("queue-concurrency", "%s.%s: key field %s is not declared in payload", rel, name, field)
		}
		return
	}
	if !isScalarPayloadFieldType(f.typ) {
		if rule == "queue-ordering" {
			c.rulef("queue-ordering", "%s.%s: key field %s type %s must be scalar (basics/customs/enum), not object/list", rel, name, field, f.typ)
		} else {
			c.rulef("queue-concurrency", "%s.%s: key field %s type %s must be scalar (basics/customs/enum), not object/list", rel, name, field, f.typ)
		}
	}
}

func isScalarPayloadFieldType(typ string) bool {
	typ = strings.TrimPrefix(typ, "*")
	return strings.HasPrefix(typ, "_types.basics.") ||
		strings.HasPrefix(typ, "_types.customs.") ||
		strings.HasPrefix(typ, "data.enums.")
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
