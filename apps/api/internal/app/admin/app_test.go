package admin

import (
	"io"
	"log/slog"
	"testing"
	"time"

	dataidentity "github.com/yourorg/web-seed/apps/api/internal/data/identity"
	"github.com/yourorg/web-seed/apps/api/internal/pkg/config"
)

func TestNewWiresAccountNotifier(t *testing.T) {
	app := New(config.Config{
		AccountNotifyEndpoint: "http://notify.example/deleted",
		AccountNotifyTimeout:  3 * time.Second,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	n, ok := app.AccountNotifier.(*dataidentity.HTTPNotifier)
	if !ok {
		t.Fatalf("AccountNotifier = %T, want *dataidentity.HTTPNotifier", app.AccountNotifier)
	}
	if n.Endpoint != "http://notify.example/deleted" {
		t.Fatalf("Endpoint = %q", n.Endpoint)
	}
	if n.Client.Timeout != 3*time.Second {
		t.Fatalf("Timeout = %s, want 3s", n.Client.Timeout)
	}
}
