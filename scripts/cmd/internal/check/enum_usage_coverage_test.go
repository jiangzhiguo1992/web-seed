package check

import "testing"

// TestRepoEnumUsedByIncludesQueries 锁定枚举反向索引覆盖 data.queries，
// 避免查询参数实际使用枚举却从 used_by 消失。
func TestRepoEnumUsedByIncludesQueries(t *testing.T) {
	usages := (&Checker{root: repoRoot(t)}).enumUsages()
	cases := map[string]string{
		"data.enums.account.enums.TokenStatus":        "data.queries.token.queries.ExpireTokens",
		"data.enums.account.enums.TokenRevokeReason":  "data.queries.token.queries.RevokeTokensByAccount",
		"data.enums.account.enums.AuthContactStatus":  "data.queries.auth.queries.CreateAuthPhone",
		"data.enums.account.enums.VerificationStatus": "data.queries.verification.queries.ExpireStaleVerifications",
	}
	for enumID, queryID := range cases {
		usage := usages[enumID]
		if usage == nil || !usage.biz[queryID] {
			t.Errorf("enum %s used_by missing query %s: %#v", enumID, queryID, usage)
		}
	}
}
