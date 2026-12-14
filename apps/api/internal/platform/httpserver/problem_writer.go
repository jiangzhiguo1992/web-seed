package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/yourorg/web-seed/apps/api/internal/generated"
)

type problemWriterKey struct{}

// ProblemWriter 集中写契约错误信封 {code,msg,data}，并记录未知 code、内部错误与非法 Retry-After。
// handler 使用 ProblemWriterFrom(ctx).WriteCode / WriteError，而不是手填 status/message。
type ProblemWriter struct {
	Log       *slog.Logger
	RequestID string
	TraceID   string
}

// CodedError 让模块错误把 catalog code 沿 error 链传上来。
type CodedError interface {
	ErrorCode() string
}

// WriteCode 按错误 code 写响应；internal 错误按契约转换表映射并记录内部 code。
func (pw ProblemWriter) WriteCode(w http.ResponseWriter, code string) {
	problem, internal, ok := ProblemForCode(code)
	if !ok {
		pw.log(slog.LevelError, "unknown error code", "code", code)
	}
	if internal != "" {
		pw.logInternal(internal)
	}
	pw.Write(w, problem)
}

// WriteError 从 error 链提取 catalog code；未登记错误统一回退到 COMMON_INTERNAL。
func (pw ProblemWriter) WriteError(w http.ResponseWriter, err error) {
	var coded CodedError
	if errors.As(err, &coded) && coded.ErrorCode() != "" {
		pw.WriteCode(w, coded.ErrorCode())
		return
	}
	if err != nil {
		pw.log(slog.LevelError, "unhandled error", "error", err)
	}
	pw.WriteCode(w, generated.CommonInternal)
}

func (pw ProblemWriter) Write(w http.ResponseWriter, p Problem) {
	if err := writeProblem(w, p); err != nil {
		pw.log(slog.LevelWarn, "invalid Retry-After", "error", err, "status", p.Status)
	}
}

func (pw ProblemWriter) logInternal(code string) {
	entry, ok := generated.ErrorCatalog[code]
	if !ok {
		return
	}
	level := slog.LevelError
	switch entry.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	}
	pw.log(level, "internal error", "code", code)
}

func (pw ProblemWriter) log(level slog.Level, msg string, args ...any) {
	if pw.Log == nil {
		return
	}
	args = append(args, "request_id", pw.RequestID, "trace_id", pw.TraceID)
	pw.Log.Log(context.Background(), level, msg, args...)
}

// WithProblemWriter 把 ProblemWriter 注入请求上下文。
func WithProblemWriter(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), problemWriterKey{}, ProblemWriter{Log: log, RequestID: middleware.GetReqID(r.Context()), TraceID: TraceIDFrom(r.Context())})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func ProblemWriterFrom(ctx context.Context) ProblemWriter {
	if pw, ok := ctx.Value(problemWriterKey{}).(ProblemWriter); ok {
		return pw
	}
	return ProblemWriter{Log: slog.Default()}
}
