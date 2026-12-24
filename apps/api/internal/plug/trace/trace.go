// Package trace 在 context 中传递服务端生成的 trace id。
package trace

import "context"

type traceIDKey struct{}

// WithTraceID 把服务端生成的 trace id 写入 ctx。
func WithTraceID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceIDKey{}, id)
}

// TraceIDFrom 返回当前请求的 trace id；不存在时返回空字符串。
func TraceIDFrom(ctx context.Context) string {
	value, _ := ctx.Value(traceIDKey{}).(string)
	return value
}
