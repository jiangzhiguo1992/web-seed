package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/apps/api/internal/pkg/trace"
	service "github.com/yourorg/web-seed/apps/api/internal/service/identity"
)

func TestHTTPNotifierPostsPayload(t *testing.T) {
	deletedAt := int64(1763985600)
	var got deletePayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := NewHTTPNotifier(srv.URL).NotifyDeleted(context.Background(), 42, deletedAt); err != nil {
		t.Fatal(err)
	}
	if got.AccountID != 42 || got.DeletedAt != deletedAt {
		t.Fatalf("payload = %#v", got)
	}
}

func TestHTTPNotifierNoTraceIDNoTraceparent(t *testing.T) {
	var gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("traceparent")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := NewHTTPNotifier(srv.URL).NotifyDeleted(context.Background(), 42, 1); err != nil {
		t.Fatal(err)
	}
	if gotHeader != "" {
		t.Fatalf("traceparent = %q, want empty without trace id", gotHeader)
	}
}

func TestHTTPNotifierPropagatesTraceID(t *testing.T) {
	const traceID = "0123456789abcdef0123456789abcdef"
	var gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("traceparent")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	ctx := trace.WithTraceID(context.Background(), traceID)
	if err := NewHTTPNotifier(srv.URL).NotifyDeleted(ctx, 42, 1); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(gotHeader, "-")
	if len(parts) != 4 || parts[0] != "00" || parts[1] != traceID || len(parts[2]) != 16 || parts[2] == "0000000000000000" || parts[3] != "01" {
		t.Fatalf("traceparent = %q, want 00-%s-<16 hex non-zero>-01", gotHeader, traceID)
	}
}

func TestHTTPNotifierFailureStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	err := NewHTTPNotifier(srv.URL).NotifyDeleted(context.Background(), 42, 1)
	if err == nil {
		t.Fatal("expected error for non-2xx status")
	}
}

func TestHTTPNotifierRequiresEndpoint(t *testing.T) {
	err := NewHTTPNotifier("").NotifyDeleted(context.Background(), 42, 1)
	if !errors.Is(err, service.ErrNotifierUnavailable) {
		t.Fatalf("err = %v, want service.ErrNotifierUnavailable", err)
	}
}
