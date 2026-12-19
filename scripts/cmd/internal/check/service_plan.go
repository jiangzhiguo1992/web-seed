package check

import (
	"strings"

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
	for _, doc := range docs {
		mount, ok := asMap(doc.Doc["mount"])
		if !ok {
			continue // schema.required 已报；避免同一缺口重复报错
		}
		want := result.Mounts[doc.FileID]
		checks := []struct {
			field string
			got   []string
			want  []string
		}{
			{"handlers", stringList(mount["handlers"]), want.Handlers},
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
