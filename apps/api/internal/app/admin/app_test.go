package admin

import (
	"io"
	"log/slog"
	"testing"
	"time"

	dataaccount "github.com/yourorg/web-seed/apps/api/internal/data/account"
	"github.com/yourorg/web-seed/apps/api/internal/pkg/config"
)

func TestNewWiresAccountNotifier(t *testing.T) {
	app := New(config.Config{
		AccountNotifyEndpoint: "http://notify.example/deleted",
		AccountNotifyTimeout:  3 * time.Second,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	n, ok := app.AccountNotifier.(*dataaccount.HTTPNotifier)
	if !ok {
		t.Fatalf("AccountNotifier = %T, want *dataaccount.HTTPNotifier", app.AccountNotifier)
	}
	if n.Endpoint != "http://notify.example/deleted" {
		t.Fatalf("Endpoint = %q", n.Endpoint)
	}
	if n.Client.Timeout != 3*time.Second {
		t.Fatalf("Timeout = %s, want 3s", n.Client.Timeout)
	}
}
