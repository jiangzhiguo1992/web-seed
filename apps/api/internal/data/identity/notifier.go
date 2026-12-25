package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/yourorg/web-seed/apps/api/internal/pkg/trace"
	service "github.com/yourorg/web-seed/apps/api/internal/service/identity"
)

// HTTPNotifier 是 biz.services.account.notify_deleted 的 HTTP webhook 投递实现。
// 非 2xx 返回 error，由 dispatch 的 retry/dead_letter 策略重试或转死信。
// ctx 带 trace_id 时按 W3C traceparent 传播，供下游日志关联；不要求下游实现。
type HTTPNotifier struct {
	Endpoint string
	Client   *http.Client
}

// NewHTTPNotifier 构造 webhook 投递器；endpoint 为空时投递失败。
func NewHTTPNotifier(endpoint string) *HTTPNotifier {
	return &HTTPNotifier{Endpoint: endpoint, Client: &http.Client{Timeout: 10 * time.Second}}
}

type deletePayload struct {
	AccountID int64 `json:"account_id"`
	DeletedAt int64 `json:"deleted_at"`
}

func newSpanID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err == nil {
		if id := hex.EncodeToString(buf[:]); id != "0000000000000000" {
			return id
		}
	}
	return fmt.Sprintf("%016x", uint64(time.Now().UnixNano())|1)
}

func (n *HTTPNotifier) NotifyDeleted(ctx context.Context, accountID int64, deletedAt int64) error {
	if n.Endpoint == "" {
		return service.ErrNotifierUnavailable
	}
	body, err := json.Marshal(deletePayload{AccountID: accountID, DeletedAt: deletedAt})
	if err != nil {
		return fmt.Errorf("account: encode delete notification: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("account: build delete notification: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if traceID := trace.TraceIDFrom(ctx); traceID != "" {
		req.Header.Set("traceparent", "00-"+traceID+"-"+newSpanID()+"-01")
	}
	client := n.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("account: send delete notification: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("account: delete notification rejected with status %d", resp.StatusCode)
	}
	return nil
}
