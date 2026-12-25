# apps/build

本目录只承载**构建与契约投影产物**，不是源码目录；这里除本说明外全部由生成器或构建命令写入，禁止手改，也不参与 `contract-check` 的源码存在性对账。

| 路径 | 归属 | 说明 |
|---|---|---|
| `contracts/env.example` | 契约投影 | `make gen-env` 从 `contracts/plug/configs.yaml` 生成，供部署系统核对环境变量名与默认值，禁止手改。 |
| `artifacts/` | 构建产物 | API 二进制、Web 静态包等发布前暂存；由后续构建任务写入。 |
| `cache/` | 本地缓存 | 构建/测试临时缓存；可随时删除，不进入 Git。 |
| `reports/` | 验证报告 | 覆盖率、测试与验收报告输出区；可随时重建，不进入 Git。 |

`.gitignore` 忽略本目录全部内容，仅保留本 README 作为布局说明；因此索引里的这些忽略区不要求实际存在。
