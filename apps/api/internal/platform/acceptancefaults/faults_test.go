package acceptancefaults_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yourorg/web-seed/apps/api/internal/platform/acceptancefaults"
)

func TestMiddlewareDisabled(t *testing.T) {
	t.Setenv(acceptancefaults.Env, "")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(acceptancefaults.Header, "token.issue_invalid")
	called := false
	h := acceptancefaults.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		if acceptancefaults.Enabled(r.Context(), "token.issue_invalid") {
			t.Fatal("fault must be disabled")
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !called {
		t.Fatal("handler not called")
	}
}

func TestMiddlewareEnabled(t *testing.T) {
	t.Setenv(acceptancefaults.Env, "1")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(acceptancefaults.Header, "token.issue_invalid, attachment.object_key_collision")
	h := acceptancefaults.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if !acceptancefaults.Enabled(r.Context(), "token.issue_invalid") {
			t.Fatal("token fault missing")
		}
		if !acceptancefaults.Enabled(r.Context(), "attachment.object_key_collision") {
			t.Fatal("attachment fault missing")
		}
		if acceptancefaults.Enabled(r.Context(), "other") {
			t.Fatal("unexpected fault")
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), req)
}
