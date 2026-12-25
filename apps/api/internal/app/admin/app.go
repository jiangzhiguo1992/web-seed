// Package admin 是管理端 API 的 composition root：选择模块、构造依赖、注册已实现路由并管理进程生命周期。

// 本层不写业务分支；业务能力来自 internal/service，数据实现来自 internal/data，基础设施来自 internal/pkg。
package admin

import (
	"context"
	"database/sql"
	"log/slog"

	_ "github.com/jackc/pgx/v5/stdlib"

	dataidentity "github.com/yourorg/web-seed/apps/api/internal/data/identity"
	"github.com/yourorg/web-seed/apps/api/internal/pkg/config"
	"github.com/yourorg/web-seed/apps/api/internal/pkg/httpserver"
	serviceidentity "github.com/yourorg/web-seed/apps/api/internal/service/identity"
)

// App 持有本应用的依赖，生命周期与进程一致。
type App struct {
	cfg             config.Config
	log             *slog.Logger
	AccountNotifier serviceidentity.DeleteNotifier
	DB              *sql.DB
}

// New 构造应用并装配进程级基础设施；未接入的 feature 不注册路由。
func New(cfg config.Config, log *slog.Logger) *App {
	notifier := dataidentity.NewHTTPNotifier(cfg.AccountNotifyEndpoint)
	if cfg.AccountNotifyTimeout > 0 {
		notifier.Client.Timeout = cfg.AccountNotifyTimeout
	}
	app := &App{cfg: cfg, log: log, AccountNotifier: notifier}
	if cfg.PostgresURL != "" {
		if db, err := sql.Open("pgx", cfg.PostgresURL); err == nil {
			db.SetMaxOpenConns(cfg.DatabaseMaxConns)
			db.SetMaxIdleConns(cfg.DatabaseMaxIdleConns)
			db.SetConnMaxLifetime(cfg.DatabaseConnMaxLifetime)
			db.SetConnMaxIdleTime(cfg.DatabaseConnMaxIdleTime)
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
	registerRoutes(router, a.DB, a.AccountNotifier)
	return httpserver.Run(ctx, httpserver.Options{
		Addr:              a.cfg.HTTPAddr,
		Log:               a.log,
		Handler:           router,
		ReadHeaderTimeout: a.cfg.HTTPReadHeaderTimeout,
		ReadTimeout:       a.cfg.HTTPReadTimeout,
		WriteTimeout:      a.cfg.HTTPWriteTimeout,
		IdleTimeout:       a.cfg.HTTPIdleTimeout,
		ShutdownTimeout:   a.cfg.HTTPShutdownTimeout,
		MaxHeaderBytes:    a.cfg.HTTPMaxHeaderBytes,
	})
}
