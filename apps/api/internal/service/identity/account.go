// Package identity 承载账号、认证、令牌与验证码的业务能力。
//
// Service 是 HTTP/队列等入站适配器与仓储之间的应用边界；Infrastructure 只通过
// Repository / DeleteNotifier 接口注入，HTTP 层不得直接访问数据库。
package identity

import (
	"context"
	"time"

	"github.com/yourorg/web-seed/apps/api/internal/generated"
	"github.com/yourorg/web-seed/apps/api/internal/generated/model"
)

// Account 是 data.entities.account 的生成标量投影；关系字段按需加载，当前不投影。
type Account = model.Account

// Error 携带 plug.errors.* 错误码。
type Error struct {
	Code string
}

func (e *Error) Error() string     { return e.Code }
func (e *Error) ErrorCode() string { return e.Code }

var (
	ErrNotFound        = &Error{Code: generated.AccountNotFound}
	ErrForbidden       = &Error{Code: generated.CommonForbidden}
	ErrBadRequest      = &Error{Code: generated.CommonBadRequest}
	ErrDBNotConfigured = &Error{Code: generated.InfraDbNotConfigured}
)

// Actor 是 ctx 注入的调用者；Admin 跳过 self_only。
type Actor struct {
	ID    int64
	Admin bool
}

type actorKey struct{}

// WithActor 把调用者写入 ctx；由 HTTP/认证中间件负责。
func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

func actorFrom(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorKey{}).(Actor)
	return actor, ok
}

// Repository 是 data.queries.account.* 的 Go 边界。
// 方法返回数据库错误；业务错误（不可见/已删除等）由 Service 翻译。
type Repository interface {
	NextAccountID(ctx context.Context) (int64, error)
	GetAccount(ctx context.Context, id int64) (Account, error)
	ListAccounts(ctx context.Context, status *int32, offset, limit int) ([]Account, bool, error)
	CreateAccount(ctx context.Context, id int64, number, nickname string, userID *int64, clock time.Time) (Account, error)
	UpdateAccount(ctx context.Context, id int64, nickname *string, clock time.Time) (Account, error)
	DeleteAccount(ctx context.Context, id int64, deletedAt time.Time) (bool, error)
	SetStatus(ctx context.Context, id int64, status int32, clock time.Time) (Account, error)
}

// CreateAccountInput 是 biz.services.account.schemas.CreateAccountInput 的服务层入参。
type CreateAccountInput struct {
	Number   string
	Nickname string
	UserID   *int64
}

// UpdateAccountInput 是 biz.services.account.schemas.UpdateAccountInput 的服务层入参。
type UpdateAccountInput struct {
	Nickname *string
}

// DeleteNotifier 是 biz.services.account.notify_deleted 的投递边界。
// 返回 error 时由异步队列按 dispatch retry/dead_letter 策略重试。
type DeleteNotifier interface {
	NotifyDeleted(ctx context.Context, accountID int64, deletedAt int64) error
}

// ErrNotifierUnavailable 表示未装配注销通知投递器；仅异步任务使用，不进入 HTTP 响应。
var ErrNotifierUnavailable = &Error{Code: generated.AccountNotifierUnavailable}

// Service 实现 biz.services.account.* 中已声明的账号能力。
type Service struct {
	repo     Repository
	notifier DeleteNotifier
}

func New(repo Repository, notifier DeleteNotifier) *Service {
	return &Service{repo: repo, notifier: notifier}
}

// Get 对应 biz.services.account.get：读账号、软删视为不存在、执行 self_only。
func (s *Service) Get(ctx context.Context, id int64) (Account, error) {
	if s.repo == nil {
		return Account{}, ErrDBNotConfigured
	}
	a, err := s.repo.GetAccount(ctx, id)
	if err != nil {
		return Account{}, mapRepoError(err)
	}
	if a.DeletedAt != nil {
		return Account{}, ErrNotFound
	}
	if actor, ok := actorFrom(ctx); ok && !actor.Admin {
		if a.UserID == nil || *a.UserID != actor.ID {
			return Account{}, ErrForbidden
		}
	}
	return a, nil
}

// List 对应 biz.services.account.list：分页查询未删除账号。
func (s *Service) List(ctx context.Context, status *int32, offset, limit int) ([]Account, bool, error) {
	if s.repo == nil {
		return nil, false, ErrDBNotConfigured
	}
	items, hasMore, err := s.repo.ListAccounts(ctx, status, offset, limit)
	if err != nil {
		return nil, false, mapRepoError(err)
	}
	return items, hasMore, nil
}

// Create 对应 biz.services.account.create：校验必填项并创建 pending 账号。
func (s *Service) Create(ctx context.Context, input CreateAccountInput) (Account, error) {
	if s.repo == nil {
		return Account{}, ErrDBNotConfigured
	}
	if input.Number == "" || input.Nickname == "" {
		return Account{}, ErrBadRequest
	}
	id, err := s.repo.NextAccountID(ctx)
	if err != nil {
		return Account{}, mapRepoError(err)
	}
	item, err := s.repo.CreateAccount(ctx, id, input.Number, input.Nickname, input.UserID, time.Now().UTC())
	if err != nil {
		return Account{}, mapRepoError(err)
	}
	return item, nil
}

// Update 对应 biz.services.account.update：仅更新昵称字段。
func (s *Service) Update(ctx context.Context, id int64, input UpdateAccountInput) (Account, error) {
	if s.repo == nil {
		return Account{}, ErrDBNotConfigured
	}
	item, err := s.repo.UpdateAccount(ctx, id, input.Nickname, time.Now().UTC())
	if err != nil {
		return Account{}, mapRepoError(err)
	}
	return item, nil
}

// Delete 对应 biz.services.account.delete 的同步软删部分；异步通知由队列消费者接续。
func (s *Service) Delete(ctx context.Context, id int64) error {
	if s.repo == nil {
		return ErrDBNotConfigured
	}
	deleted, err := s.repo.DeleteAccount(ctx, id, time.Now().UTC())
	if err != nil {
		return mapRepoError(err)
	}
	if !deleted {
		return ErrNotFound
	}
	return nil
}

// Activate 对应 biz.services.account.activate：把未删除账号置为 active。
func (s *Service) Activate(ctx context.Context, id int64) (Account, error) {
	return s.setStatus(ctx, id, int32(model.AccountStatusActive))
}

// Suspend 对应 biz.services.account.suspend：把未删除账号置为 suspended。
func (s *Service) Suspend(ctx context.Context, id int64) (Account, error) {
	return s.setStatus(ctx, id, int32(model.AccountStatusSuspended))
}

func (s *Service) setStatus(ctx context.Context, id int64, status int32) (Account, error) {
	if s.repo == nil {
		return Account{}, ErrDBNotConfigured
	}
	item, err := s.repo.SetStatus(ctx, id, status, time.Now().UTC())
	if err != nil {
		return Account{}, mapRepoError(err)
	}
	return item, nil
}

// NotifyDeleted 对应 biz.services.account.notify_deleted/notify。
// 投递失败直接返回 error，交给 dispatch 的 retry/dead_letter 策略处理。
func (s *Service) NotifyDeleted(ctx context.Context, accountID int64, deletedAt int64) error {
	if s.notifier == nil {
		return ErrNotifierUnavailable
	}
	return s.notifier.NotifyDeleted(ctx, accountID, deletedAt)
}

func mapRepoError(err error) error {
	// 仓储错误保持原样向上传递；传输层只把 *Error 映射为业务码，
	// 其他错误统一落到 CommonInternal，避免泄露数据库细节。
	return err
}
