package trace

import (
	"context"
	"testing"
)

func TestTraceIDContext(t *testing.T) {
	if got := TraceIDFrom(context.Background()); got != "" {
		t.Fatalf("TraceIDFrom(empty) = %q, want empty", got)
	}
	ctx := WithTraceID(context.Background(), "0123456789abcdef0123456789abcdef")
	if got := TraceIDFrom(ctx); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("TraceIDFrom = %q", got)
	}
}
