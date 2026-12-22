package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/serviceplan"
)

// checkServicePlan 用共享分析器校验 query.tx 的跨步骤/跨服务事务语义，
// 并把生成型 mount 与手写服务项/步骤精确对账。
func (c *Checker) checkServicePlan(docs []serviceplan.Document) {
	queryWrites := map[string]bool{}
	for id, query := range c.queries {
		if query != nil && len(query.Writes) > 0 {
			queryWrites[id] = true
		}
	}
	result := serviceplan.Analyze(docs, queryWrites)
	for _, issue := range result.Issues {
		switch issue.Rule {
		case "service-transaction":
			c.rulef("service-transaction", "%s: %s", issue.Rel, issue.Message)
		default:
			c.rulef("schema.rules", "%s: unknown service plan rule %s", issue.Rel, issue.Rule)
		}
	}
	protocols := c.httpProtocolsByService()
	for _, doc := range docs {
		mount, ok := asMap(doc.Doc["mount"])
		if !ok {
			continue // schema.required 已报；避免同一缺口重复报错
		}
		want := result.Mounts[doc.FileID]
		mountName := stringValue(mount["name"])
		if mountName != want.Name {
			c.rulef("service-mount", "%s: mount.name must be %q, got %q", doc.Rel, want.Name, mountName)
		}
		c.checkBusinessName(func(format string, args ...any) { c.rulef("service-mount", format, args...) }, doc.Rel, businessNameRules.ServiceMount, mountName)
		gotHandlers := []string{}
		for _, raw := range asList(mount["handlers"]) {
			handler, _ := asMap(raw)
			if handler == nil {
				continue
			}
			gotHandlers = append(gotHandlers, stringValue(handler["service"])+"\x00"+stringValue(handler["protocol"]))
		}
		wantHandlers := []string{}
		for _, service := range want.Handlers {
			protocol := protocols[service]
			if protocol == "" {
				c.rulef("service-mount", "%s: kind=protocol service %s has no HTTP operation binding for mount.handlers", doc.Rel, service)
			}
			wantHandlers = append(wantHandlers, service+"\x00"+protocol)
		}
		if !sameSet(stringSliceSet(gotHandlers), stringSliceSet(wantHandlers)) {
			c.rulef("service-mount", "%s: mount.handlers must be %v, got %v", doc.Rel, wantHandlers, gotHandlers)
		}
		checks := []struct {
			field string
			got   []string
			want  []string
		}{
			{"publics", stringList(mount["publics"]), want.Publics},
			{"internals", stringList(mount["internals"]), want.Internals},
			{"crons", stringList(mount["crons"]), want.Crons},
			{"queues", stringList(mount["queues"]), want.Queues},
		}
		for _, check := range checks {
			if !sameSet(stringSliceSet(check.got), stringSliceSet(check.want)) {
				c.rulef("service-mount", "%s: mount.%s must be %v, got %v", doc.Rel, check.field, check.want, check.got)
			}
		}
		gotChains := mountTransactions(mount["transactions"])
		if !sameTransactionChains(gotChains, want.Transactions) {
			c.rulef("service-mount", "%s: mount.transactions must be %s, got %s", doc.Rel, renderTransactions(want.Transactions), renderTransactions(gotChains))
		}
	}
}

func stringSliceSet(items []string) map[string]bool {
	out := map[string]bool{}
	for _, item := range items {
		out[item] = true
	}
	return out
}

func mountTransactions(raw any) [][]string {
	var out [][]string
	for _, rawChain := range asList(raw) {
		out = append(out, stringList(rawChain))
	}
	return out
}

func sameTransactionChains(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func renderTransactions(chains [][]string) string {
	if len(chains) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(chains))
	for _, chain := range chains {
		parts = append(parts, "["+strings.Join(chain, ", ")+"]")
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// httpProtocolsByService 读取 cap.protocols.http 源契约，返回 service → HTTP operation ID 的绑定。
func (c *Checker) httpProtocolsByService() map[string]string {
	out := map[string]string{}
	for _, file := range glob(c.root, filepath.Join("contracts/capabilities/protocols/http", "*.yaml")) {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		paths, _ := asMap(doc["paths"])
		contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
			service := stringValue(op["service"])
			if service == "" || fileID == "" {
				return
			}
			out[service] = contractid.HTTPOperationID(fileID, client, version, business, method)
		})
	}
	return out
}
