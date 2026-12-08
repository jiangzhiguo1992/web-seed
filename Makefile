SHELL := /bin/bash
.DEFAULT_GOAL := help

APP_API := apps/api

.PHONY: help build build-api build-web test test-api test-tools test-web test-e2e test-acceptance lint lint-api lint-tools lint-web-styles lint-web-boundaries typecheck \
        gen gen-openapi gen-db gen-db-check gen-api-client gen-api-client-check gen-openapi-types gen-openapi-types-check gen-graph gen-graph-check gen-model gen-model-check gen-errors gen-errors-check gen-rule-tests gen-rule-tests-check gen-scenarios gen-scenarios-check gen-scenarios-strict gen-scenarios-strict-tables gen-scenarios-strict-protocols gen-scenarios-strict-pages gen-async gen-async-check gen-check contract-new contract-check contract-graph contract-impact contract-compat contract-compat-staged contract-compat-baseline db-verify \
        gen-rule-ids check-rule-ids gen-flow-closure gen-flow-closure-check gen-check-core gen-styles gen-styles-check gen-pages gen-pages-coverage gen-pages-check gen-widgets gen-widgets-check gen-widget-usage gen-widget-usage-check coverage-api audit-types audit-meta-text dev api-dev web-dev compose-up compose-down doctor derive derive-smoke check-docs check-index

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

test-tools: ## 契约工具测试
	cd scripts/cmd && go test ./...

test-race: ## Go 竞态测试
	cd $(APP_API) && go test -race ./...

coverage-api: ## API 覆盖率门槛（读取 platform.quality）
	cd $(APP_API) && go test -coverprofile=coverage.out ./internal/modules/... ./internal/platform/...
	cd scripts/cmd && go run ./coverage_check -root ../.. -profile ../../$(APP_API)/coverage.out -kind api

test-web: ## 前端单元测试与组件验收（Playwright，无 DB）
	pnpm -C apps/web/packages/ui-kit test:unit
	pnpm -C apps/web/packages/api-client test:unit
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
	$(MAKE) contract-check
	@echo "gen: 生成契约产物"
	$(MAKE) gen-graph
	$(MAKE) gen-model
	$(MAKE) gen-errors
	$(MAKE) gen-db
	$(MAKE) gen-openapi
	$(MAKE) gen-api-client
	$(MAKE) gen-openapi-types
	$(MAKE) gen-scenarios
	$(MAKE) gen-flow-closure
	$(MAKE) gen-async
	$(MAKE) gen-styles
	$(MAKE) gen-pages
	$(MAKE) gen-widgets

gen-openapi: contract-check ## 合并 protocols/http/* → contracts/generated/openapi
	cd scripts/cmd && go run ./gen_openapi -root "$(CURDIR)"

gen-openapi-check: ## 校验 OpenAPI spec 是否最新
	cd scripts/cmd && go run ./gen_openapi -root "$(CURDIR)" -check

gen-api-client: contract-check ## HTTP 契约 → 前端 operation 清单
	cd scripts/cmd && go run ./gen_api_client -root "$(CURDIR)"

gen-api-client-check: ## 校验前端 operation 清单是否最新
	cd scripts/cmd && go run ./gen_api_client -root "$(CURDIR)" -check

gen-openapi-types: contract-check ## OpenAPI spec → 前端 TypeScript 类型
	cd scripts/cmd && go run ./gen_openapi_types -root "$(CURDIR)"

gen-openapi-types-check: ## 校验前端 OpenAPI 类型是否最新
	cd scripts/cmd && go run ./gen_openapi_types -root "$(CURDIR)" -check

gen-check: ## 校验全部生成物最新
	$(MAKE) gen-check-core
	$(MAKE) gen-rule-tests-check

gen-widget-usage: ## _widgets + 页面 ui → contracts/features/widgets.yaml
	cd scripts/cmd && go run ./gen_widget_usage -root "$(CURDIR)"

gen-widget-usage-check: ## 校验全局 widget 使用注册是否最新
	cd scripts/cmd && go run ./gen_widget_usage -root "$(CURDIR)" -check

gen-check-core: ## 校验除规则测试映射外的生成物
	$(MAKE) gen-widget-usage-check
	$(MAKE) gen-graph-check
	$(MAKE) gen-model-check
	$(MAKE) gen-errors-check
	$(MAKE) gen-db-check
	$(MAKE) gen-openapi-check
	$(MAKE) gen-api-client-check
	$(MAKE) gen-openapi-types-check
	$(MAKE) gen-scenarios-check
	$(MAKE) gen-flow-closure-check
	$(MAKE) gen-async-check
	$(MAKE) gen-styles-check
	$(MAKE) gen-pages-check
	$(MAKE) gen-pages-coverage
	$(MAKE) gen-widgets-check

gen-db: contract-check ## data/tables/* → PostgreSQL schema + migrations
	cd scripts/cmd && go run ./gen_db -root "$(CURDIR)"

gen-db-check: ## 校验 PostgreSQL schema 与 migrations 是否为最新
	cd scripts/cmd && go run ./gen_db -root "$(CURDIR)" -check

gen-graph: ## 按引用写回生成字段（table/entity/query/service/constraint/index/enum/lifecycle/event）
	cd scripts/cmd && go run ./gen_graph -root "$(CURDIR)"

gen-model: ## data/entities + data/enums → Go/TS 模型
	cd scripts/cmd && go run ./gen_model -root "$(CURDIR)"

gen-model-check: ## 校验 Go/TS 模型是否为最新
	cd scripts/cmd && go run ./gen_model -root "$(CURDIR)" -check

gen-graph-check: ## 校验 used_by 是否最新（CI）
	cd scripts/cmd && go run ./gen_graph -root "$(CURDIR)" -check

migrate-generated: ## 旧派生项目补齐缺失的空值生成字段（需再跑 make gen-graph）
	cd scripts/cmd && go run ./migrate_generated -root "$(CURDIR)"

gen-errors: ## platform/errors/*.yaml → docs/contracts/generated/errors.md
	cd scripts/cmd && go run ./gen_errors -root "$(CURDIR)"

gen-errors-check: ## 校验 errors.md 是否最新（CI）
	cd scripts/cmd && go run ./gen_errors -root "$(CURDIR)" -check

gen-rule-tests: ## 规则 → 测试映射（docs/contracts/generated/rule-tests.md）
	cd scripts/cmd && go run ./gen_rule_tests -root "$(CURDIR)"

gen-rule-tests-check: ## 校验规则测试映射是否最新（CI）
	cd scripts/cmd && go run ./gen_rule_tests -root "$(CURDIR)" -check -max-zero 0

gen-scenarios: contract-check ## 把 tables/协议/页面验收场景投影为 generated/scenarios
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)"

gen-scenarios-check: ## 校验验收场景清单是否最新
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -check

gen-scenarios-strict: contract-check ## 严格校验全部 query/operation/页面动作都有正反场景（当前为覆盖目标）
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -check -strict

gen-scenarios-strict-tables: contract-check ## 严格校验每个 query 的正反与返回覆盖
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -check -strict-tables

gen-scenarios-strict-protocols: contract-check ## 严格校验每个 operation/状态/错误码覆盖
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -check -strict-protocols

gen-scenarios-strict-pages: contract-check ## 严格校验每个页面动作覆盖
	cd scripts/cmd && go run ./gen_scenarios -root "$(CURDIR)" -check -strict-pages

gen-flow-closure: contract-check ## 把 feature.flows 的 kind 展开为调用闭包
	cd scripts/cmd && go run ./gen_flow_closure -root "$(CURDIR)"

gen-flow-closure-check: ## 校验 flow-closure 展开是否最新
	cd scripts/cmd && go run ./gen_flow_closure -root "$(CURDIR)" -check

gen-async: contract-check ## cap.events → contracts/generated/async/manifest.yaml
	cd scripts/cmd && go run ./gen_async -root "$(CURDIR)"

gen-async-check: ## 校验异步任务清单是否最新
	cd scripts/cmd && go run ./gen_async -root "$(CURDIR)" -check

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

contract-new: ## 生成契约骨架（data.tables|data.enums|data.entities|data.queries|cap.services|cap.lifecycles|feature.flows|feature.pages|cap.events|cap.protocols.http）
	@type="$(type)" name="$(name)" module="$(module)" summary="$(summary)" column_type="$(column_type)" table="$(table)" service="$(service)" path="$(path)" http_method="$(http_method)" preset="$(preset)" ./scripts/contract/scaffold.sh

contract-check: ## 校验契约结构、引用与 used_by（全部类型）
	@./scripts/contract/validate.sh

audit-types: ## 审计契约 type 词汇（_types/外部引用/显式例外）
	cd scripts/cmd && go run ./audit_types -root "$(CURDIR)"

audit-meta-text: ## 审计 _meta 规则文本中的字段路径与已移除词汇
	cd scripts/cmd && go run ./audit_meta_text -root "$(CURDIR)"

check-index: ## 校验 _meta 全类型可渲染且 index 接受全部契约类型
	cd scripts/cmd && go test ./internal/check -run '^TestIndexAcceptsAllContractTypes$$' -count=1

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

contract-compat: ## 兼容检测：enum append-only（name/value/type/code，默认 HEAD^1）+ v2 spec 对比 v1
	./scripts/contract/compat.sh

contract-compat-staged: ## pre-commit：只对 index 中的 enum 做 append-only（基线 HEAD）
	CONTRACT_COMPAT_STAGED=1 ./scripts/contract/compat.sh

contract-compat-baseline: ## oasdiff 与 origin/main 对比（一次性迁移/发布前手动跑）
	CONTRACT_BASELINE_REF=origin/main ./scripts/contract/compat.sh

db-verify: ## 空库重放迁移并与契约目标态比对（P5）
	@echo "db-verify: 尚未实现（P5）"
	@exit 1

test-acceptance: ## HTTP 验收（需 ACCEPTANCE_BASE_URL + ACCEPTANCE_DATABASE_URL；一次性 PG）
	cd scripts/cmd && go run ./acceptance_http -root "$(CURDIR)"

test-acceptance-seed: ## 用真实 schema 验证生成场景的 given.db 可 seed（需 ACCEPTANCE_DATABASE_URL）
	cd scripts/cmd && go test ./internal/acceptance -run 'TestGenerated.*Seeds' -count=1

test-e2e: ## Playwright 页面验收（需 E2E_PAGES_READY=1 + ACCEPTANCE_DATABASE_URL；可选 E2E_BASE_URL）
	@if [ "$$E2E_PAGES_READY" != "1" ] || [ -z "$$ACCEPTANCE_DATABASE_URL" ]; then echo "test-e2e: skipped（需 E2E_PAGES_READY=1 与 ACCEPTANCE_DATABASE_URL）"; else pnpm -C apps/web/admin test:e2e; fi

dev: ## 本地开发说明（P3 串接）
	@echo "分别运行: make compose-up && make api-dev && make web-dev"

api-dev: ## 启动 API
	cd $(APP_API) && go run ./cmd/adminapi

web-dev: ## 启动前端
	pnpm -C apps/web --filter @webseed/admin dev

compose-up: ## 启动本地依赖（PG）
	docker compose -f compose.yaml --profile core up -d

compose-down: ## 停止本地依赖
	docker compose -f compose.yaml --profile core down

doctor: ## 仓库健康检查
	./scripts/doctor.sh

derive: ## 从模板派生新项目（project= module= scope= [display=] [dry_run=1]）
	./scripts/derive.sh -project="$(project)" -module="$(module)" -scope="$(scope)" $(if $(display),-display="$(display)") $(if $(filter 1 true yes,$(dry_run)),-dry-run)

derive-smoke: ## 派生烟雾测试：临时目录 derive + contract-check + gen-check
	./scripts/derive-smoke.sh

check-docs: ## 检查文档关键路径
	./scripts/check-docs.sh
