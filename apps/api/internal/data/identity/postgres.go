package identity

import (
	"context"
	"database/sql"
	"time"

	"github.com/yourorg/web-seed/apps/api/internal/generated/model"
	service "github.com/yourorg/web-seed/apps/api/internal/service/identity"
)

// PostgresRepository 是 account 的最小 PostgreSQL 读/删实现。
// 只覆盖当前页面验收需要的能力，写操作仍受表约束保护。
type PostgresRepository struct {
	DB *sql.DB
}

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{DB: db}
}

// NextAccountID 为当前 demo 的最小写入路径生成自增 ID；正式实现应改为数据库序列/雪花等策略。
func (r *PostgresRepository) NextAccountID(ctx context.Context) (int64, error) {
	var id int64
	if err := r.DB.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) + 1 FROM account").Scan(&id); err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, service.ErrBadRequest
	}
	return id, nil
}

func (r *PostgresRepository) GetAccount(ctx context.Context, id int64) (model.Account, error) {
	var (
		item      model.Account
		status    int32
		createdAt time.Time
		updatedAt time.Time
		deletedAt sql.NullTime
		userID    sql.NullInt64
	)
	err := r.DB.QueryRowContext(ctx, `
		SELECT id, status, created_at, updated_at, deleted_at, number, nickname, user_id
		FROM account WHERE id = $1
	`, id).Scan(&item.ID, &status, &createdAt, &updatedAt, &deletedAt, &item.Number, &item.Nickname, &userID)
	if err == sql.ErrNoRows {
		return model.Account{}, service.ErrNotFound
	}
	if err != nil {
		return model.Account{}, err
	}
	item.Status = model.AccountStatus(status)
	item.CreatedAt = createdAt.Unix()
	item.UpdatedAt = updatedAt.Unix()
	if deletedAt.Valid {
		value := deletedAt.Time.Unix()
		item.DeletedAt = &value
	}
	if userID.Valid {
		value := userID.Int64
		item.UserID = &value
	}
	return item, nil
}

// DeleteAccount 软删账号；返回 false 表示行不存在或已删除。
func (r *PostgresRepository) DeleteAccount(ctx context.Context, id int64, deletedAt time.Time) (bool, error) {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE account SET status = 3, deleted_at = $2, updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL
	`, id, deletedAt)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

// ListAccounts 返回账号列表；status 为 nil 时不过滤。
func (r *PostgresRepository) ListAccounts(ctx context.Context, status *int32, offset, limit int) ([]model.Account, bool, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id, status, created_at, updated_at, deleted_at, number, nickname, user_id
		FROM account
		WHERE deleted_at IS NULL AND ($1::integer IS NULL OR status = $1)
		ORDER BY created_at DESC, id DESC
		OFFSET $2 LIMIT $3
	`, status, offset, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]model.Account, 0, limit)
	for rows.Next() {
		item, err := scanAccount(rows)
		if err != nil {
			return nil, false, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

func (r *PostgresRepository) CreateAccount(ctx context.Context, id int64, number, nickname string, userID *int64, clock time.Time) (model.Account, error) {
	item, err := scanAccount(r.DB.QueryRowContext(ctx, `
		INSERT INTO account (id, status, created_at, updated_at, number, nickname, user_id)
		VALUES ($1, 0, $2, $2, $3, $4, $5)
		RETURNING id, status, created_at, updated_at, deleted_at, number, nickname, user_id
	`, id, clock, number, nickname, userID))
	if err != nil {
		return model.Account{}, err
	}
	return item, nil
}

func (r *PostgresRepository) UpdateAccount(ctx context.Context, id int64, nickname *string, clock time.Time) (model.Account, error) {
	item, err := scanAccount(r.DB.QueryRowContext(ctx, `
		UPDATE account
		SET nickname = COALESCE($2, nickname), updated_at = $3
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, status, created_at, updated_at, deleted_at, number, nickname, user_id
	`, id, nickname, clock))
	if err == sql.ErrNoRows {
		return model.Account{}, service.ErrNotFound
	}
	if err != nil {
		return model.Account{}, err
	}
	return item, nil
}

func (r *PostgresRepository) SetStatus(ctx context.Context, id int64, status int32, clock time.Time) (model.Account, error) {
	item, err := scanAccount(r.DB.QueryRowContext(ctx, `
		UPDATE account SET status = $2, updated_at = $3
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, status, created_at, updated_at, deleted_at, number, nickname, user_id
	`, id, status, clock))
	if err == sql.ErrNoRows {
		return model.Account{}, service.ErrNotFound
	}
	if err != nil {
		return model.Account{}, err
	}
	return item, nil
}

type accountScanner interface {
	Scan(dest ...any) error
}

func scanAccount(row accountScanner) (model.Account, error) {
	var (
		item      model.Account
		status    int32
		createdAt time.Time
		updatedAt time.Time
		deletedAt sql.NullTime
		userID    sql.NullInt64
	)
	if err := row.Scan(&item.ID, &status, &createdAt, &updatedAt, &deletedAt, &item.Number, &item.Nickname, &userID); err != nil {
		return model.Account{}, err
	}
	item.Status = model.AccountStatus(status)
	item.CreatedAt = createdAt.Unix()
	item.UpdatedAt = updatedAt.Unix()
	if deletedAt.Valid {
		value := deletedAt.Time.Unix()
		item.DeletedAt = &value
	}
	if userID.Valid {
		value := userID.Int64
		item.UserID = &value
	}
	return item, nil
}
