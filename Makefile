SHELL := /bin/bash
.DEFAULT_GOAL := help

APP_API := apps/api
COMPOSE_FILE := deploys/compose.yaml

.PHONY: help build build-api build-web test test-api test-tools test-web test-e2e test-acceptance lint lint-api lint-tools lint-web-styles lint-web-boundaries typecheck versions-report deploy-check deploy-build \
        gen gen-openapi gen-http-routes gen-http-routes-check gen-rbac gen-rbac-check gen-db gen-db-check gen-api-client gen-api-client-check gen-openapi-types gen-openapi-types-check gen-graph gen-graph-check gen-model gen-model-check gen-errors gen-errors-check gen-rule-tests gen-rule-tests-check gen-scenarios gen-scenarios-strict gen-scenarios-strict-tables gen-scenarios-strict-protocols gen-scenarios-strict-pages gen-check contract-new contract-check contract-graph contract-impact contract-compat contract-compat-staged contract-compat-baseline db-verify \
        gen-config gen-config-check gen-env gen-env-check gen-rule-ids check-rule-ids gen-check-core gen-styles gen-styles-check gen-pages gen-pages-coverage gen-pages-check gen-widgets gen-widgets-check gen-widget-usage gen-widget-usage-check gen-i18n-usage gen-i18n-usage-check coverage-api audit-types audit-meta-text audit-architecture dev api-dev web-dev compose-up compose-down doctor derive derive-smoke check-docs check-index

help: ## 显示可用目标
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

build: build-api build-web ## 构建全部

build-api: ## 构建 Go API
	cd $(APP_API) && go build ./...

build-web: ## 构建前端（样式产物由 make gen-styles 生成；ui 先于 app）
	pnpm -C apps/web -r build

test: test-api test-tools ## 运行测试（API + 契约工具）

test-api: ## Go 测试
	cd $(APP_API) && go test ./...

test-tools: gen-scenarios ## 契约工具测试
	cd scripts/cmd && go test ./...

test-race: ## Go 竞态测试
	cd $(APP_API) && go test -race ./...

coverage-api: ## API 覆盖率门槛（读取 platform.quality）
	cd $(APP_API) && go test -coverprofile=coverage.out ./internal/modules/... ./internal/platform/...
	cd scripts/cmd && go run ./coverage_check -root ../.. -profile ../../$(APP_API)/coverage.out -kind api

test-web: ## 前端单元测试与组件验收（Playwright，无 DB）
	pnpm -C apps/web/packages/ui-kit test:unit
	pnpm -C apps/web/packages/api-client test:unit
	pnpm -C apps/web/admin test:unit
	pnpm -C apps/web/admin test:ui

lint: lint-api lint-tools lint-web-styles lint-web-boundaries typecheck ## 静态检查

lint-api: ## Go vet + 格式检查
	cd $(APP_API) && go vet ./... && test -z "$$(gofmt -l .)"

lint-tools: ## 契约工具 vet + 格式检查
	cd scripts/cmd && go vet ./... && test -z "$$(gofmt -l .)"

lint-web-styles: ## 禁止 Vue/TS/CSS 中的裸色值与任意 Tailwind 值
	cd scripts/cmd && go run ./lint_web_styles -root "$(CURDIR)"

lint-web-boundaries: ## 页面不得绕过生成页面直接使用 ui-kit/class/style/原生结构
	cd scripts/cmd && go run ./lint_web_boundaries -root "$(CURDIR)"

typecheck: ## 前端类型检查
	pnpm -C apps/web -r --if-present typecheck

gen: ## 重新生成契约产物
	$(MAKE) gen-widget-usage
	@echo "gen: 生成契约产物"
	# 先写回生成字段（如开始/结束锚点），再做完整契约校验
	$(MAKE) gen-graph
	$(MAKE) contract-check
	$(MAKE) gen-config
	$(MAKE) gen-env
	$(MAKE) gen-http-routes SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-rbac
	$(MAKE) gen-openapi-types SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-model
	$(MAKE) gen-errors
	$(MAKE) gen-db SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-api-client SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-scenarios SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-styles SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-pages SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-widgets SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-rule-ids
	$(MAKE) gen-rule-tests

gen-openapi: contract-check ## 合并 protocols/http/* → build/contracts/openapi
	cd scripts/cmd && go run ./gen_openapi -root "$(CURDIR)"

gen-http-routes: contract-check ## HTTP 契约 + access → docs/contracts/generated/http-routes.md
	cd scripts/cmd && go run ./gen_http_routes -root "$(CURDIR)"

gen-http-routes-check: ## 校验路由总览是否最新
	cd scripts/cmd && go run ./gen_http_routes -root "$(CURDIR)" -check

gen-rbac: ## platform.rbac → docs/contracts/generated/rbac.md（权限类型/入口点统计与角色模型约束）
	cd scripts/cmd && go run ./gen_rbac -root "$(CURDIR)"

gen-rbac-check: ## 校验 RBAC 总览是否最新
	cd scripts/cmd && go run ./gen_rbac -root "$(CURDIR)" -check

gen-api-client: contract-check ## HTTP 契约 → 前端 operation 清单
	cd scripts/cmd && go run ./gen_api_client -root "$(CURDIR)"

gen-api-client-check: ## 校验前端 operation 清单是否最新
	cd scripts/cmd && go run ./gen_api_client -root "$(CURDIR)" -check

gen-openapi-types: gen-openapi ## OpenAPI spec → 前端 TypeScript 类型
	cd scripts/cmd && go run ./gen_openapi_types -root "$(CURDIR)"

gen-openapi-types-check: gen-openapi ## 校验前端 OpenAPI 类型是否最新
	cd scripts/cmd && go run ./gen_openapi_types -root "$(CURDIR)" -check

gen-check: ## 校验全部生成物最新
	$(MAKE) gen-check-core
	$(MAKE) gen-rule-tests-check

gen-widget-usage: ## 页面 ui → contracts/features/widgets.yaml 页面使用索引
	cd scripts/cmd && go run ./gen_widget_usage -root "$(CURDIR)"

gen-widget-usage-check: ## 校验页面 widget 使用索引是否最新
	cd scripts/cmd && go run ./gen_widget_usage -root "$(CURDIR)" -check

gen-i18n-usage: ## 扫描 platform.i18n.strings 引用 → strings[].used_by
	cd scripts/cmd && go run ./gen_i18n_usage -root "$(CURDIR)"

gen-i18n-usage-check: ## 校验 strings[].used_by 是否最新
	cd scripts/cmd && go run ./gen_i18n_usage -root "$(CURDIR)" -check

gen-check-core: ## 校验除规则测试映射外的生成物；build/contracts 投影（env/OpenAPI/scenarios）重新生成
	$(MAKE) gen-i18n-usage-check
	$(MAKE) contract-check
	$(MAKE) check-rule-ids
	$(MAKE) gen-widget-usage-check
	$(MAKE) gen-graph-check
	$(MAKE) gen-config-check
	$(MAKE) gen-env
	$(MAKE) gen-http-routes-check
	$(MAKE) gen-rbac-check
	$(MAKE) gen-openapi-types-check SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-model-check
	$(MAKE) gen-errors-check
	$(MAKE) gen-db-check
	$(MAKE) gen-api-client-check
	$(MAKE) gen-scenarios SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-styles-check SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-pages-check
	$(MAKE) gen-pages-coverage
	$(MAKE) gen-widgets-check

gen-db: contract-check ## data/tables/* → PostgreSQL schema + migrations
	cd scripts/cmd && go run ./gen_db -root "$(CURDIR)"

gen-db-check: ## 校验 PostgreSQL schema 与 migrations 是否为最新
	cd scripts/cmd && go run ./gen_db -root "$(CURDIR)" -check

gen-graph: ## 按引用写回生成字段（table/entity/query/service/constraint/index/enum/lifecycle/queues/cron）与 HTTP 码表模块键/区间
	cd scripts/cmd && go run ./gen_graph -root "$(CURDIR)"

gen-model: ## data/entities + data/enums → Go/TS 模型
	cd scripts/cmd && go run ./gen_model -root "$(CURDIR)"

gen-model-check: ## 校验 Go/TS 模型是否为最新
	cd scripts/cmd && go run ./gen_model -root "$(CURDIR)" -check

gen-graph-check: ## 校验 used_by 与 HTTP 码表模块键/区间是否最新（CI）
	cd scripts/cmd && go run ./gen_graph -root "$(CURDIR)" -check

migrate-generated: ## 旧派生项目补齐缺失的空值生成字段（需再跑 make gen-graph）
	cd scripts/cmd && go run ./migrate_generated -root "$(CURDIR)"

gen-errors: ## platform/errors/*.yaml → Go catalog / Web map / docs/contracts/generated/errors.md
	cd scripts/cmd && go run ./gen_errors -root "$(CURDIR)"

gen-errors-check: ## 校验 errors 三端生成物是否最新（CI）
	cd scripts/cmd && go run ./gen_errors -root "$(CURDIR)" -check

gen-config: ## platform/configs.yaml → Go 配置默认值投影（apps/api/internal/generated/config_gen.go）
	cd scripts/cmd && go run ./gen_config -root "$(CURDIR)"

gen-config-check: ## 校验 config_gen.go 是否最新
	cd scripts/cmd && go run ./gen_config -root "$(CURDIR)" -check

gen-env: ## platform/configs.yaml → build/contracts/env.example
	./scripts/gen-env.sh

gen-env-check: ## 校验 build/contracts/env.example 是否最新
	./scripts/gen-env.sh -check

gen-rule-tests: ## 规则 → 测试映射（docs/contracts/generated/rule-tests.md）
	cd scripts/cmd && go run ./gen_rule_tests -root "$(CURDIR)"

gen-rule-tests-check: ## 校验规则测试映射是否最新（CI）
	cd scripts/cmd && go run ./gen_rule_tests -root "$(CURDIR)" -check -max-zero 0

gen-scenarios: contract-check ## 把 tables/协议/页面验收场景投影为 build/contracts/scenarios
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)"

gen-scenarios-strict: contract-check ## 严格校验全部 query/operation/页面动作都有正反场景（当前为覆盖目标）
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -strict

gen-scenarios-strict-tables: contract-check ## 严格校验每个 query 的正反与返回覆盖
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -strict-tables

gen-scenarios-strict-protocols: contract-check ## 严格校验每个 operation/状态/错误码覆盖
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -strict-protocols

gen-scenarios-strict-pages: contract-check ## 严格校验每个页面动作覆盖
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -strict-pages

gen-styles: contract-check ## _meta/_styles.yaml + _widgets.recipes → theme.css / design-system.json / styles.md / preview
	cd scripts/cmd && go run ./gen_styles -root "$(CURDIR)"

gen-styles-check: contract-check ## 校验样式生成物是否最新
	cd scripts/cmd && go run ./gen_styles -root "$(CURDIR)" -check

gen-pages: contract-check ## feature.pages → apps/web/admin/src/generated/<Page>Page.generated.ts
	cd scripts/cmd && go run ./gen_pages -root "$(CURDIR)"

gen-pages-coverage: ## 列出页面契约中尚无 gen_pages renderer 的 widget
	cd scripts/cmd && go run ./gen_pages -root "$(CURDIR)" -coverage

gen-pages-check: ## 校验页面描述生成物是否最新
	cd scripts/cmd && go run ./gen_pages -root "$(CURDIR)" -check

gen-widgets: contract-check ## 结构性轴 → 固定组件 + 生成式 computed-style/class 测试
	cd scripts/cmd && go run ./gen_widgets -root "$(CURDIR)"

gen-widgets-check: ## 校验结构性组件生成物是否最新
	cd scripts/cmd && go run ./gen_widgets -root "$(CURDIR)" -check

contract-new: ## 生成契约骨架（data.tables|data.enums|data.entities|data.queries|cap.services|cap.lifecycles|cap.queues|cap.http_route|platform.inits|feature.flows|feature.pages|cap.protocols.http）
	@type="$(type)" name="$(name)" module="$(module)" summary="$(summary)" column_type="$(column_type)" table="$(table)" service="$(service)" path="$(path)" http_method="$(http_method)" preset="$(preset)" ./scripts/contract/scaffold.sh

# gen / gen-check-core 先跑一次 contract-check；子目标带 SKIP_CONTRACT_CHECK=1，避免重复校验。
# contract-check 只做结构与引用校验；OpenAPI 由 gen-openapi 构建校验。
contract-check: ## 校验契约结构、引用与 used_by（全部类型）
	@if [ "$(SKIP_CONTRACT_CHECK)" = "1" ]; then echo "contract-check: skipped (already validated)"; else ./scripts/contract/validate.sh; fi

audit-types: ## 审计契约 type 词汇（_types/外部引用/显式例外）
	cd scripts/cmd && go run ./audit_types -root "$(CURDIR)"

audit-meta-text: ## 审计 _meta 规则文本中的字段路径与已移除词汇
	cd scripts/cmd && go run ./audit_meta_text -root "$(CURDIR)"

check-index: ## 校验 _meta 全类型可渲染且 index 接受全部契约类型
	cd scripts/cmd && go test ./internal/check -run '^TestIndexAcceptsAllContractTypes$$' -count=1

audit-architecture: ## 只读巡检 apps 源码 architecture tree/relations 与真实文件系统差异并输出修复提示
	cd scripts/cmd && go run ./audit_architecture -root "$(CURDIR)"

gen-rule-ids: ## 从 checker 的 rulef(...) 生成 rule_ids_gen.go
	cd scripts/cmd && go run ./gen_rule_ids

check-rule-ids: ## 校验 rule_ids_gen.go 是否最新（AST 扫描，独立于 contract-check）
	cd scripts/cmd && go run ./gen_rule_ids -check

contract-graph: ## 锚点图校验：重复/悬空/越层/循环/孤儿（P2）
	@echo "contract-graph: 尚未实现（P2）"
	@exit 1

contract-impact: ## 影响面分析：make contract-impact id=<id>（P2）
	@echo "contract-impact: 尚未实现（P2）"
	@exit 1

contract-compat: ## 兼容检测：enum append-only（id/value/code，默认 HEAD^1）；CONTRACT_BASELINE_REF 时对比 OpenAPI
	./scripts/contract/compat.sh

contract-compat-staged: ## pre-commit：只对 index 中的 enum 做 append-only（基线 HEAD）
	CONTRACT_COMPAT_STAGED=1 ./scripts/contract/compat.sh

contract-compat-baseline: ## oasdiff 与 origin/main 对比（一次性迁移/发布前手动跑）
	CONTRACT_BASELINE_REF=origin/main ./scripts/contract/compat.sh

db-verify: ## 空库重放迁移并与契约目标态比对（P5）
	@echo "db-verify: 尚未实现（P5）"
	@exit 1

test-acceptance: gen-scenarios ## HTTP 验收（需 ACCEPTANCE_BASE_URL + ACCEPTANCE_DATABASE_URL；一次性 PG）
	cd scripts/cmd && go run ./acceptance_http -root "$(CURDIR)"

test-acceptance-seed: gen-scenarios ## 用真实 schema 验证生成场景的 given.db 可 seed（需 ACCEPTANCE_DATABASE_URL）
	cd scripts/cmd && go test ./internal/acceptance -run 'TestGenerated.*Seeds' -count=1

test-e2e: gen-scenarios ## Playwright 页面验收（需 E2E_PAGES_READY=1 + ACCEPTANCE_DATABASE_URL；可选 E2E_BASE_URL）
	@if [ "$$E2E_PAGES_READY" != "1" ] || [ -z "$$ACCEPTANCE_DATABASE_URL" ]; then echo "test-e2e: skipped（需 E2E_PAGES_READY=1 与 ACCEPTANCE_DATABASE_URL）"; else pnpm -C apps/web/admin test:e2e; fi

dev: ## 本地开发说明（P3 串接）
	@echo "分别运行: make compose-up && make api-dev && make web-dev"

api-dev: ## 启动 API
	cd $(APP_API) && go run ./cmd/adminapi

web-dev: ## 启动前端
	pnpm -C apps/web --filter @webseed/admin dev

compose-up: ## 启动本地依赖（PostgreSQL / Redis）
	docker compose -f $(COMPOSE_FILE) --profile core up -d

compose-down: ## 停止本地依赖
	docker compose -f $(COMPOSE_FILE) --profile core down

doctor: ## 仓库健康检查
	./scripts/doctor.sh

derive: ## 从模板派生新项目（project= module= scope= [display=] [dry_run=1]）
	./scripts/derive.sh -project="$(project)" -module="$(module)" -scope="$(scope)" $(if $(display),-display="$(display)") $(if $(filter 1 true yes,$(dry_run)),-dry-run)

derive-smoke: ## 派生烟雾测试：临时目录 derive + contract-check + gen-check
	./scripts/derive-smoke.sh

check-docs: ## 检查文档关键路径
	./scripts/check-docs.sh

versions-report: ## 打印全仓外部版本矩阵摘要；发现漂移时提示需同步的 platform.versions 条目
	cd scripts/cmd && go run ./versions_report -root "$(CURDIR)"

deploy-check: ## 校验部署资产：Dockerfile 构建上下文与 compose 配置
	./scripts/check-deploys.sh

deploy-build: ## 实际构建 API/Web 镜像（需要可用的 Docker daemon）
	./scripts/check-deploys.sh --build
