# apps/api/api

按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的 `/api` 说明：OpenAPI/Swagger 规格、JSON Schema 与协议定义文件。

本仓库采用契约优先：协议定义的唯一真相源固定在仓库根 `contracts/biz/protocols/`（服务定义、`biz.routes` 与客户端归属在根契约层）。本目录不复制第二份契约定义，避免双源漂移；当前契约设计阶段也不生成 OpenAPI 投影（生成物按约定进入 `apps/build/contracts/`，被忽略）。后续如新增该应用专有的协议 schema/示例文件，直接放到本目录，并在 `contracts/index.yaml` 的 apps 树与相关契约引用中对账。
