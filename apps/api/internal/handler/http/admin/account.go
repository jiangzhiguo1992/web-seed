package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/yourorg/web-seed/apps/api/internal/generated"
	"github.com/yourorg/web-seed/apps/api/internal/pkg/httpserver"
	service "github.com/yourorg/web-seed/apps/api/internal/service/identity"
)

// AccountService 是 HTTP adapter 依赖的账号用例接口（由 *Service 实现）。
type AccountService interface {
	Get(ctx context.Context, id int64) (service.Account, error)
	List(ctx context.Context, status *int32, offset, limit int) ([]service.Account, bool, error)
	Create(ctx context.Context, input service.CreateAccountInput) (service.Account, error)
	Update(ctx context.Context, id int64, input service.UpdateAccountInput) (service.Account, error)
	Delete(ctx context.Context, id int64) error
	Activate(ctx context.Context, id int64) (service.Account, error)
	Suspend(ctx context.Context, id int64) (service.Account, error)
}

// AccountHTTP 是 biz.protocols.http.account 的入站适配器：只做参数解析、调用服务与响应映射。
type AccountHTTP struct {
	svc AccountService
}

func NewAccountHTTP(svc AccountService) *AccountHTTP {
	return &AccountHTTP{svc: svc}
}

// Register 按 biz.routes.http 与 biz.protocols.http.account 注册管理端账号入口。
func (h *AccountHTTP) Register(r chi.Router) {
	r.Get("/admin/v1/account", h.listAccounts)
	r.Post("/admin/v1/account", h.createAccount)
	r.Get("/admin/v1/account/{id}", h.getAccount)
	r.Put("/admin/v1/account/{id}", h.updateAccount)
	r.Delete("/admin/v1/account/{id}", h.deleteAccount)
	r.Post("/admin/v1/account/{id}/activate", h.activateAccount)
	r.Post("/admin/v1/account/{id}/suspend", h.suspendAccount)
}

func (h *AccountHTTP) getAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, generated.CommonBadRequest)
		return
	}
	item, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *AccountHTTP) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, generated.CommonBadRequest)
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeAccountError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AccountHTTP) listAccounts(w http.ResponseWriter, r *http.Request) {
	offset := intQuery(r, "offset", 0)
	limit := intQuery(r, "limit", 20)
	if limit < 1 || limit > 100 {
		limit = 20
	}
	status := statusQuery(r.URL.Query().Get("status"))
	items, hasMore, err := h.svc.List(r.Context(), status, offset, limit)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeEnvelope(w, http.StatusOK, map[string]any{
		"items": items, "offset": offset, "limit": limit, "has_more": hasMore,
	})
}

func (h *AccountHTTP) createAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Input *struct {
			Number   string `json:"number"`
			Nickname string `json:"nickname"`
			UserID   *int64 `json:"user_id"`
		} `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIProblem(w, r, generated.CommonBadRequest)
		return
	}
	input := service.CreateAccountInput{}
	if body.Input != nil {
		input.Number = body.Input.Number
		input.Nickname = body.Input.Nickname
		input.UserID = body.Input.UserID
	}
	item, err := h.svc.Create(r.Context(), input)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeEnvelope(w, http.StatusOK, item)
}

func (h *AccountHTTP) updateAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, generated.CommonBadRequest)
		return
	}
	var body struct {
		Input *struct {
			Nickname *string `json:"nickname"`
		} `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIProblem(w, r, generated.CommonBadRequest)
		return
	}
	input := service.UpdateAccountInput{}
	if body.Input != nil {
		input.Nickname = body.Input.Nickname
	}
	item, err := h.svc.Update(r.Context(), id, input)
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeEnvelope(w, http.StatusOK, item)
}

func (h *AccountHTTP) activateAccount(w http.ResponseWriter, r *http.Request) {
	h.setAccountStatus(w, r, true)
}

func (h *AccountHTTP) suspendAccount(w http.ResponseWriter, r *http.Request) {
	h.setAccountStatus(w, r, false)
}

func (h *AccountHTTP) setAccountStatus(w http.ResponseWriter, r *http.Request, activate bool) {
	id, ok := pathID(r)
	if !ok {
		writeAPIProblem(w, r, generated.CommonBadRequest)
		return
	}
	var (
		item service.Account
		err  error
	)
	if activate {
		item, err = h.svc.Activate(r.Context(), id)
	} else {
		item, err = h.svc.Suspend(r.Context(), id)
	}
	if err != nil {
		writeAccountError(w, r, err)
		return
	}
	writeEnvelope(w, http.StatusOK, item)
}

func writeAccountError(w http.ResponseWriter, r *http.Request, err error) {
	code := generated.CommonInternal
	switch {
	case errors.Is(err, service.ErrNotFound):
		code = generated.AccountNotFound
	case errors.Is(err, service.ErrForbidden):
		code = generated.CommonForbidden
	case errors.Is(err, service.ErrBadRequest):
		code = generated.CommonBadRequest
	case errors.Is(err, service.ErrDBNotConfigured):
		code = generated.InfraDbNotConfigured
	case errors.Is(err, service.ErrNotifierUnavailable):
		code = generated.CommonInternal
	}
	writeAPIProblem(w, r, code)
}

func statusQuery(raw string) *int32 {
	var value int32
	switch raw {
	case "Pending":
		value = 0
	case "Active":
		value = 1
	case "Suspended":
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

func writeEnvelope(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, map[string]any{"code": 0, "msg": "ok", "data": data})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id, err == nil && id > 0
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIProblem(w http.ResponseWriter, r *http.Request, code string) {
	httpserver.ProblemWriterFrom(r.Context()).WriteCode(w, code)
}
