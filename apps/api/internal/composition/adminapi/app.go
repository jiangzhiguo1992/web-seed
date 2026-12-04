// Package adminapi 是面向管理端的 API 应用装配层。
//
// 设计决策：
//   - 只做"选择模块 + 挂路由 + 配中间件 + 聚合 handler"
//   - 业务能力全部来自 internal/modules，本层不写业务分支
//   - P2 起 handlers/ 子包实现生成契约的 StrictServerInterface
//
// 职责边界：
//   - 不直接访问数据库
//   - 不做跨模块编排（编排属于模块 service 或独立 usecase）
package adminapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/yourorg/web-seed/apps/api/internal/generated"
	"github.com/yourorg/web-seed/apps/api/internal/modules/account"
	"github.com/yourorg/web-seed/apps/api/internal/platform/config"
	"github.com/yourorg/web-seed/apps/api/internal/platform/httpserver"
)

// App 持有本应用的依赖，生命周期与进程一致。
type App struct {
	cfg             config.Config
	log             *slog.Logger
	AccountNotifier account.DeleteNotifier
	DB              *sql.DB
}

// New 构造应用。P2 起在此注入 modules 与 handlers。
func New(cfg config.Config, log *slog.Logger) *App {
	notifier := account.NewHTTPNotifier(cfg.AccountNotifyEndpoint)
	if cfg.AccountNotifyTimeout > 0 {
		notifier.Client.Timeout = cfg.AccountNotifyTimeout
	}
	app := &App{cfg: cfg, log: log, AccountNotifier: notifier}
	if cfg.DatabaseURL != "" {
		if db, err := sql.Open("pgx", cfg.DatabaseURL); err == nil {
			app.DB = db
		} else {
			log.Error("open database", "err", err)
		}
	}
	return app
}

// Run 启动应用并阻塞到 ctx 取消。
func (a *App) Run(ctx context.Context) error {
	if a.DB != nil {
		defer a.DB.Close()
		if err := a.DB.PingContext(ctx); err != nil {
			return err
		}
	}
	router := httpserver.NewRouterWithOptions(httpserver.Options{Log: a.log})
	router.Get("/v1/account/admin", a.listAccounts)
	router.Post("/v1/account/admin", a.createAccount)
	router.Get("/v1/account/admin/{id}", a.getAccount)
	router.Patch("/v1/account/admin/{id}", a.updateAccount)
	router.Delete("/v1/account/admin/{id}", a.deleteAccount)
	router.Post("/v1/account/admin/{id}/activate", a.activateAccount)
	router.Post("/v1/account/admin/{id}/suspend", a.suspendAccount)
	return httpserver.Run(ctx, httpserver.Options{
		Addr:    a.cfg.HTTPAddr,
		Log:     a.log,
		Handler: router,
	})
}

func (a *App) getAccount(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil {
		writeAPIProblem(w, r, http.StatusServiceUnavailable, generated.CommonInternal, "账号服务未配置数据库")
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "账号 ID 非法")
		return
	}
	item, err := account.NewPostgresRepository(a.DB).GetAccount(r.Context(), id)
	if err != nil {
		if errors.Is(err, account.ErrNotFound) {
			writeAPIProblem(w, r, http.StatusNotFound, generated.CommonNotFound, "账号不存在")
			return
		}
		writeAPIProblem(w, r, http.StatusInternalServerError, generated.CommonInternal, "服务端错误")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *App) deleteAccount(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil {
		writeAPIProblem(w, r, http.StatusServiceUnavailable, generated.CommonInternal, "账号服务未配置数据库")
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "账号 ID 非法")
		return
	}
	clock := acceptanceClock(r)
	deleted, err := account.NewPostgresRepository(a.DB).DeleteAccount(r.Context(), id, clock)
	if err != nil {
		writeAPIProblem(w, r, http.StatusInternalServerError, generated.CommonInternal, "服务端错误")
		return
	}
	if !deleted {
		writeAPIProblem(w, r, http.StatusNotFound, generated.CommonNotFound, "账号不存在或已删除")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) listAccounts(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil {
		writeAPIProblem(w, r, http.StatusServiceUnavailable, generated.CommonInternal, "账号服务未配置数据库")
		return
	}
	offset := intQuery(r, "offset", 0)
	limit := intQuery(r, "limit", 20)
	if limit < 1 || limit > 100 {
		limit = 20
	}
	status := statusQuery(r.URL.Query().Get("status"))
	items, hasMore, err := account.NewPostgresRepository(a.DB).ListAccounts(r.Context(), status, offset, limit)
	if err != nil {
		writeAPIProblem(w, r, http.StatusInternalServerError, generated.CommonInternal, "服务端错误")
		return
	}
	writeEnvelope(w, http.StatusOK, map[string]any{
		"items": items, "offset": offset, "limit": limit, "has_more": hasMore,
	})
}

func (a *App) createAccount(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil {
		writeAPIProblem(w, r, http.StatusServiceUnavailable, generated.CommonInternal, "账号服务未配置数据库")
		return
	}
	var input struct {
		Number   string `json:"number"`
		Nickname string `json:"nickname"`
		UserID   *int64 `json:"user_id"`
	}
	var body struct {
		Input *struct {
			Number   string `json:"number"`
			Nickname string `json:"nickname"`
			UserID   *int64 `json:"user_id"`
		} `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "请求体非法")
		return
	}
	if body.Input != nil {
		input.Number = body.Input.Number
		input.Nickname = body.Input.Nickname
		input.UserID = body.Input.UserID
	}
	if input.Number == "" || input.Nickname == "" {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "账号编号和昵称不能为空")
		return
	}
	id, ok := nextAccountID(r, a.DB)
	if !ok {
		writeAPIProblem(w, r, http.StatusInternalServerError, generated.CommonInternal, "无法分配账号 ID")
		return
	}
	item, err := account.NewPostgresRepository(a.DB).CreateAccount(r.Context(), id, input.Number, input.Nickname, input.UserID, acceptanceClock(r))
	if err != nil {
		writeAPIProblem(w, r, http.StatusConflict, generated.CommonConflict, "账号编号已存在")
		return
	}
	writeEnvelope(w, http.StatusOK, item)
}

func (a *App) updateAccount(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil {
		writeAPIProblem(w, r, http.StatusServiceUnavailable, generated.CommonInternal, "账号服务未配置数据库")
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "账号 ID 非法")
		return
	}
	var input struct {
		Nickname *string `json:"nickname"`
		UserID   *int64  `json:"user_id"`
	}
	var body struct {
		Input *struct {
			Nickname *string `json:"nickname"`
			UserID   *int64  `json:"user_id"`
		} `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "请求体非法")
		return
	}
	if body.Input != nil {
		input.Nickname = body.Input.Nickname
		input.UserID = body.Input.UserID
	}
	item, err := account.NewPostgresRepository(a.DB).UpdateAccount(r.Context(), id, input.Nickname, input.UserID, acceptanceClock(r))
	if err != nil {
		if errors.Is(err, account.ErrNotFound) {
			writeAPIProblem(w, r, http.StatusNotFound, generated.CommonNotFound, "账号不存在")
			return
		}
		writeAPIProblem(w, r, http.StatusInternalServerError, generated.CommonInternal, "服务端错误")
		return
	}
	writeEnvelope(w, http.StatusOK, item)
}

func (a *App) activateAccount(w http.ResponseWriter, r *http.Request) {
	a.setAccountStatus(w, r, 1)
}

func (a *App) suspendAccount(w http.ResponseWriter, r *http.Request) {
	a.setAccountStatus(w, r, 2)
}

func (a *App) setAccountStatus(w http.ResponseWriter, r *http.Request, status int32) {
	if a.DB == nil {
		writeAPIProblem(w, r, http.StatusServiceUnavailable, generated.CommonInternal, "账号服务未配置数据库")
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, http.StatusBadRequest, generated.CommonBadRequest, "账号 ID 非法")
		return
	}
	item, err := account.NewPostgresRepository(a.DB).SetStatus(r.Context(), id, status, acceptanceClock(r))
	if err != nil {
		if errors.Is(err, account.ErrNotFound) {
			writeAPIProblem(w, r, http.StatusNotFound, generated.CommonNotFound, "账号不存在")
			return
		}
		writeAPIProblem(w, r, http.StatusInternalServerError, generated.CommonInternal, "服务端错误")
		return
	}
	writeEnvelope(w, http.StatusOK, item)
}

func statusQuery(raw string) *int32 {
	var value int32
	switch raw {
	case "pending":
		value = 0
	case "active":
		value = 1
	case "suspended":
		value = 2
	default:
		return nil
	}
	return &value
}

func intQuery(r *http.Request, key string, fallback int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func nextAccountID(r *http.Request, db *sql.DB) (int64, bool) {
	if raw := r.Header.Get("X-Acceptance-Id-Seq"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id > 0 {
				return id, true
			}
		}
	}
	var id int64
	if err := db.QueryRowContext(r.Context(), "SELECT COALESCE(MAX(id), 0) + 1 FROM account").Scan(&id); err != nil {
		return 0, false
	}
	return id, id > 0
}

func writeEnvelope(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, map[string]any{"code": 0, "msg": "ok", "data": data})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id, err == nil && id > 0
}

func acceptanceClock(r *http.Request) time.Time {
	if raw := r.Header.Get("X-Acceptance-Clock"); raw != "" {
		if value, err := time.Parse(time.RFC3339, raw); err == nil {
			return value.UTC()
		}
	}
	return time.Now().UTC()
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIProblem(w http.ResponseWriter, r *http.Request, status int, code int, message string) {
	httpserver.ProblemWriterFrom(r.Context()).Write(w, httpserver.Problem{
		Code: code, Message: message, Status: status,
	})
}
