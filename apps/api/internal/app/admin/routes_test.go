package admin

import (
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// TestRegisterRoutesUsesContractAccountPaths 锁定已接入的账号路由集合：
// 契约路径是 /admin/v1/account，不再是历史遗留的 /v1/account/admin。
func TestRegisterRoutesUsesContractAccountPaths(t *testing.T) {
	r := chi.NewRouter()
	registerRoutes(r, nil, nil)

	var got []string
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		got = append(got, method+" "+route)
		return nil
	}); err != nil {
		t.Fatalf("walk routes: %v", err)
	}
	want := []string{
		"GET /admin/v1/account",
		"POST /admin/v1/account",
		"GET /admin/v1/account/{id}",
		"PUT /admin/v1/account/{id}",
		"DELETE /admin/v1/account/{id}",
		"POST /admin/v1/account/{id}/activate",
		"POST /admin/v1/account/{id}/suspend",
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("registered routes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
