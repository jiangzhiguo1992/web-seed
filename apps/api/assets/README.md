# apps/api/assets

按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的 `/assets` 说明：随仓库/服务使用的其他资产，例如图片、徽标、API 文档插图等。

运行时前端静态资源（favicon、robots 等）在 `apps/web/admin/public/`；不要因为项目有 `assets/` 就把浏览器资源搬到这里。当前本目录没有资产文件；新增时同步 apps 索引，并避免与设计系统/前端 public 资源重复。
