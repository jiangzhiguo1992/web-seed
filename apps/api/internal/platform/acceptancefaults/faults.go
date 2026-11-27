// Package acceptancefaults 提供仅用于验收的故障注入开关。
//
// 启用条件：环境变量 ACCEPTANCE_FAULTS=1。生产默认关闭，请求头被忽略。
// 验收 runner 通过 X-Acceptance-Faults 传入故障名；业务模块用 Enabled 判断。
package acceptancefaults

import (
	"context"
	"net/http"
	"os"
	"strings"
)

// Header 是验收 runner 注入故障名的请求头。
const Header = "X-Acceptance-Faults"

// Env 是故障注入总开关。
const Env = "ACCEPTANCE_FAULTS"

type ctxKey struct{}

// Middleware 在开关打开时把故障名集合写入 context；否则原样放行。
func Middleware(next http.Handler) http.Handler {
	if os.Getenv(Env) != "1" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get(Header)
		if raw == "" {
			next.ServeHTTP(w, r)
			return
		}
		names := map[string]bool{}
		for _, name := range strings.Split(raw, ",") {
			name = strings.TrimSpace(name)
			if name != "" {
				names[name] = true
			}
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, names)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Enabled 返回当前请求是否注入了指定故障。
func Enabled(ctx context.Context, name string) bool {
	names, _ := ctx.Value(ctxKey{}).(map[string]bool)
	return names[name]
}
