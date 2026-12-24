# 0066 plug.configs 增加 remote 远程配置中心参数域

- 状态：Accepted（2026-12-24 已实施）
- 日期：2026-12-24
- 关联：`contracts/_meta/plug.{configs,env}.yaml`、`contracts/plug/{configs,env}.yaml`、`scripts/cmd/internal/check/plug_configs.go`、`scripts/cmd/gen_config/main.go`、`scripts/cmd/gen_env/main.go`、`scripts/cmd/internal/graph/configs.go`、`scripts/cmd/internal/contractspec/render.go`

## 背景

平台配置注册表原先只有 `backend` / `frontend` 两个域，表达的是配置的消费端；运维希望把一部分参数改由 etcd、Consul、Nacos、Apollo 等远程配置中心下发。远端参数除了值域、默认值与敏感等级外，还需要声明来源中心、远端 key、值编码、变更生效方式与缺失策略；而配置中心地址、凭据、证书本身随部署环境切换，不能写进 `plug.configs` 当默认值。

## 决策

1. `plug.configs` 新增第三个参数域 `remote`，形状与 `backend` / `frontend` 一致（功能分组 → 参数列表），参数全路径为 `plug.configs.remote.<组名>.<id>`。公共字段继续使用 `id/description/env/kind/default/values/min/max/pattern/persist/applies_to`，并追加：
   - `provider`：`etcd` / `consul` / `nacos` / `apollo`；
   - `key`：相对当前环境该 provider 连接 `namespace` 的远端 key/路径，不得以 `/` 开头；
   - `format`：`string` / `json` / `yaml` / `toml`，`string` 按 `kind` 解析原始文本，其余先解析文档；`kind=list` 时 `format` 不得为 `string`；
   - `reload`：`watch` / `poll` / `none`；`poll` 必须声明正时长 `poll_interval`，其他模式禁止声明；
   - `required`：远端 key 是否必须存在；`true` 时远端缺失按启动失败处理（显式 `env` 覆盖除外），且禁止声明 `default`；`false` 时允许用 `default` 兜底。显式 `env` 始终覆盖远端值。
2. 环境接入声明迁入 `plug.env.backend[].remote`：`provider`、必填 `endpoints` 与 `namespace`，以及可选 `username` / `password` / `token` / `ca_cert` / `client_cert` / `client_key`。`frontend` 不声明远程配置中心。配置中心地址、凭据、证书不得写进 `plug.configs.remote`。
3. 新增 checker 规则 `config-remote`：校验 provider/format/reload/required 等元数据完整且枚举合法、同一 `provider + key` 全局唯一、`reload=poll` 与 `poll_interval` 双向一致、`required=true` 禁止 `default`；读取 `plug.env.backend[].remote`，要求每个环境 provider 不重复，且每个环境的 provider 集合与 `plug.configs.remote` 实际使用的 provider 集合精确一致。`config-unique` 的 env 全局唯一覆盖三个域，`config-refs` 的引用路径正则追加 `remote`。
4. 生成器与工具链同步：`gen-config` 输出 `backend` 与 `remote` 的默认值/边界，`gen-env` 输出带 `env` 的后端与远程参数，`gen-graph` 的 `lineage.md` 包含 remote 参数与 `applies_to`，`contract-new` 的 `plug.configs` 骨架包含 `remote: {}`。
5. 示例参数 `remote.runtime.maintenance_enabled`（boolean、`env: MAINTENANCE_ENABLED`、etcd、`reload: watch`、`required: false`）登记在 `contracts/plug/configs.yaml`；四个环境在 `plug.env.backend[].remote` 声明 etcd 端点与 `/web-seed/<env>` namespace。

## 后果

- `remote` 为必填域，派生项目升级时需在 `contracts/plug/configs.yaml` 补 `remote: {}`（未使用远程配置中心时），并在 `plug.env.backend[]` 中按需补 `remote` 连接；本仓库已同步。
- 远程参数仍只有一个注册源 `plug.configs`；环境差异只在 `plug.env` 声明，双写会被 `config-remote` 拒绝。
- `_meta`、实例契约、checker、生成器、文档与测试同步扩展；`make contract-check`、`make gen-graph`、`make gen-config`、`make gen-env`、`make gen-rule-ids` 与 `make gen-rule-tests` 均需重新生成并通过。
