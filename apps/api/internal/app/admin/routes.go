// routes.go 是管理端应用的路由装配入口；HTTP 路径与方法以 biz.routes 与
// biz.protocols.http.* 为唯一真相源，不得在 handler 内另造路径。
package admin

import (
	"database/sql"

	"github.com/go-chi/chi/v5"

	dataidentity "github.com/yourorg/web-seed/apps/api/internal/data/identity"
	adminhttp "github.com/yourorg/web-seed/apps/api/internal/handler/http/admin"
	serviceidentity "github.com/yourorg/web-seed/apps/api/internal/service/identity"
)

// registerRoutes 只挂载已经完成实现的 HTTP 契约适配器。
// 未完成实现的协议契约保留 adapter 文件与索引落点，但在真实接线前不得注册路由。
func registerRoutes(r chi.Router, db *sql.DB, notifier serviceidentity.DeleteNotifier) {
	var repo serviceidentity.Repository
	if db != nil {
		repo = dataidentity.NewPostgresRepository(db)
	}
	adminhttp.NewAccountHTTP(serviceidentity.New(repo, notifier)).Register(r)
}
