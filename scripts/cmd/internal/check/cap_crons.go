// cap_crons.go 校验 cap.crons：cron 表达式与 handler service。
package check

import (
	"strconv"
	"strings"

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
	boundServices := map[string]bool{}
	for _, raw := range asList(doc["crons"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if schedule := stringValue(item["schedule"]); !validCron(schedule) {
			c.rulef("cron-schedule", "%s.%s: invalid cron schedule %q", rel, name, schedule)
		}
		svc := stringValue(item["service"])
		if _, ok := serviceMeta[svc]; ok {
			boundServices[svc] = true
			if c.serviceCronSteps != nil {
				switch len(c.serviceCronSteps[svc]) {
				case 0:
					c.rulef("cron-service", "%s.%s: service %s must declare exactly one kind=cron marker step", rel, name, svc)
				case 1:
				default:
					c.rulef("cron-marker", "%s.%s: service %s declares %d kind=cron steps; exactly one is required", rel, name, svc, len(c.serviceCronSteps[svc]))
				}
			}
		}
		itemID := contractid.CronID(name)
		c.bindAsyncService(rel, "cron", name, itemID, svc, "cron-service", "cron-structure", serviceMeta, bound, async)
	}
	if c.serviceCronSteps != nil {
		for svc, steps := range c.serviceCronSteps {
			if len(steps) > 0 && !boundServices[svc] {
				c.rulef("cron-marker", "%s: service %s declares a kind=cron step but is not bound by any cron", rel, svc)
			}
		}
	}
	return async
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
