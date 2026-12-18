// cap_crons.go 校验 cap.crons：cron 表达式与 handler service。
package check

import (
	"strconv"
	"strings"
	"time"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// checkCronsDoc 校验 cron 表达式与 handler service。
func (c *Checker) checkCronsDoc(schema *Schema, serviceMeta map[string]serviceMeta) map[string]bool {
	doc, rel, ok := c.loadAsyncDoc(schema)
	if !ok {
		return nil
	}
	async := map[string]bool{}
	bound := map[string]bool{}
	for _, raw := range asList(doc["crons"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if schedule := stringValue(item["schedule"]); !validCron(schedule) {
			c.rulef("cron-schedule", "%s.%s: invalid cron schedule %q", rel, name, schedule)
		}
		if tz := stringValue(item["timezone"]); tz != "" {
			if _, err := time.LoadLocation(tz); err != nil {
				c.rulef("cron-schedule", "%s.%s: invalid timezone %q: %v", rel, name, tz, err)
			}
		}
		c.checkCronConcurrency(rel, name, item)
		svc := stringValue(item["service"])
		itemID := contractid.CronID(name)
		declaredStarts := map[string]bool{}
		for _, stepID := range stringList(item["start_by"]) {
			if c.serviceStepIDs != nil && !c.serviceStepIDs[stepID] && !c.initsBackendIDs[stepID] {
				c.rulef("cron-marker", "%s.%s: unknown start_by step %s", rel, name, stepID)
				continue
			}
			declaredStarts[stepID] = true
			if c.cronStartSteps != nil && !c.cronStartSteps[itemID][stepID] {
				c.rulef("cron-marker", "%s.%s: start_by %s is not a kind=cron_start step targeting this cron", rel, name, stepID)
			}
		}
		if c.cronStartSteps != nil {
			for stepID := range c.cronStartSteps[itemID] {
				if !declaredStarts[stepID] {
					c.rulef("cron-marker", "%s.%s: start_by is missing %s", rel, name, stepID)
				}
			}
		}
		declaredStops := map[string]bool{}
		for _, stepID := range stringList(item["stop_by"]) {
			if c.serviceStepIDs != nil && !c.serviceStepIDs[stepID] {
				c.rulef("cron-marker", "%s.%s: unknown stop_by step %s", rel, name, stepID)
				continue
			}
			declaredStops[stepID] = true
			if c.cronStopSteps != nil && !c.cronStopSteps[itemID][stepID] {
				c.rulef("cron-marker", "%s.%s: stop_by %s is not a kind=cron_stop step targeting this cron", rel, name, stepID)
			}
		}
		if c.cronStopSteps != nil {
			for stepID := range c.cronStopSteps[itemID] {
				if !declaredStops[stepID] {
					c.rulef("cron-marker", "%s.%s: stop_by is missing %s", rel, name, stepID)
				}
			}
		}
		c.bindAsyncService(rel, "cron", name, itemID, svc, "cron-service", "cron-structure", serviceMeta, bound, async)
	}
	return async
}

// checkCronConcurrency 校验重叠策略、最大并发与执行租约的组合关系。
func (c *Checker) checkCronConcurrency(rel, name string, item map[string]any) {
	maxConcurrency, ok := toInt(item["max_concurrency"])
	if !ok {
		return
	}
	overlap := stringValue(item["overlap"])
	switch overlap {
	case "forbid":
		if maxConcurrency != 1 {
			c.rulef("cron-concurrency", "%s.%s: overlap=forbid requires max_concurrency 1, got %d", rel, name, maxConcurrency)
		}
		if stringValue(item["lease_ttl"]) == "" {
			c.rulef("cron-concurrency", "%s.%s: overlap=forbid requires lease_ttl", rel, name)
		}
	case "allow":
		if maxConcurrency <= 1 {
			c.rulef("cron-concurrency", "%s.%s: overlap=allow requires max_concurrency greater than 1", rel, name)
		}
	}
	if stringValue(item["lease_ttl"]) == "" {
		return
	}
	lease, leaseOK := parseQueueDuration(stringValue(item["lease_ttl"]))
	execution, executionOK := parseQueueDuration(stringValue(item["execution_timeout"]))
	if leaseOK && executionOK && lease <= execution {
		c.rulef("cron-concurrency", "%s.%s: lease_ttl %s must be greater than execution_timeout %s", rel, name, stringValue(item["lease_ttl"]), stringValue(item["execution_timeout"]))
	}
}

// validCron 校验 5 字段 cron：分 时 日 月 周。支持 *、*/n、a-b、a-b/n、a,b,c 与数字。
func validCron(expr string) bool {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return false
	}
	ranges := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	for i, field := range fields {
		if !validCronField(field, ranges[i][0], ranges[i][1]) {
			return false
		}
	}
	return true
}

func validCronField(field string, min, max int) bool {
	if field == "" {
		return false
	}
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return false
		}
		if part == "*" {
			continue
		}
		if strings.HasPrefix(part, "*/") {
			n, err := strconv.Atoi(strings.TrimPrefix(part, "*/"))
			if err != nil || n <= 0 || n > max-min+1 {
				return false
			}
			continue
		}
		base, step := part, ""
		if idx := strings.Index(part, "/"); idx >= 0 {
			base, step = part[:idx], part[idx+1:]
		}
		if step != "" {
			n, err := strconv.Atoi(step)
			if err != nil || n <= 0 {
				return false
			}
		}
		if strings.Contains(base, "-") {
			se := strings.SplitN(base, "-", 2)
			a, err1 := strconv.Atoi(se[0])
			b, err2 := strconv.Atoi(se[1])
			if err1 != nil || err2 != nil || a < min || b > max || a > b {
				return false
			}
			continue
		}
		n, err := strconv.Atoi(base)
		if err != nil || n < min || n > max {
			return false
		}
	}
	return true
}
