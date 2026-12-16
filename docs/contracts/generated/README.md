# 契约生成的人读视图

> 本目录的**视图文件**由 `contracts/` 生成，禁止手写；本 README 是说明，不受此限。
> 已落地的视图由对应 `make gen-*` 生成；手写视图必然与契约漂移，见 `contracts/README.md` 4.6。

| 文件 | 来源 | 状态 |
|---|---|---|
| `errors.md` | `contracts/platform/errors/*.yaml` | ✅ `make gen-errors` |
| `rule-tests.md` | `_meta/*.yaml` 的 `rules` | ✅ `make gen-rule-tests` |
| `styles.md` | `contracts/_meta/_styles.yaml` + `contracts/_meta/_widgets.yaml` | ✅ `make gen-styles` |
| `style-preview.html` | `contracts/_meta/_styles.yaml` + `contracts/_meta/_widgets.yaml` | ✅ `make gen-styles`（单文件预览） |
| `rbac.md` | `contracts/platform/rbac.yaml` | ✅ `make gen-rbac` |
| `data.md` | `contracts/data/tables/*.yaml` | ⬜ P2 |
| `lineage.md` | `make gen-graph`（当前含 `platform.configs` 参数 `applies_to` 应用关系） | ✅ `make gen-graph` |

`errors.md` 的漂移由 `make gen-errors-check` 拦截；`rule-tests.md` 由 `make gen-rule-tests-check` 拦截；`styles.md` / `style-preview.html` 由 `make gen-styles-check` 拦截；`lineage.md` 由 `make gen-graph-check` 拦截；`rbac.md` 由 `make gen-rbac-check` 拦截；其余生成器落地后同样接入 CI diff。
