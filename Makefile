SHELL := /bin/bash
.DEFAULT_GOAL := help

# macOS + SourceTree：Go 生成工具临时二进制会被打上 com.apple.quarantine，Gatekeeper 阻止执行。
# 通过 -exec 在启动前清理属性，覆盖 go run / go test 与 hooks 调用的所有 Go 命令。
ifeq ($(shell uname -s),Darwin)
GOFLAGS += -exec='$(CURDIR)/scripts/go-exec-unquarantine.sh'
export GOFLAGS
endif

APP_API := apps/api
COMPOSE_FILE := deploys/compose.yaml

.PHONY: help build build-api build-web test test-api test-tools test-race test-web test-e2e lint lint-api lint-tools lint-web-styles typecheck versions-report deploy-check deploy-build \
        gen gen-http-routes gen-http-routes-check gen-rbac gen-rbac-check gen-db gen-db-check gen-graph gen-graph-check gen-model gen-model-check gen-errors gen-errors-check gen-rule-tests gen-rule-tests-check gen-check contract-new contract-check contract-compat contract-compat-staged \
        gen-config gen-config-check gen-env gen-rule-ids check-rule-ids gen-contract-rules check-contract-rules gen-skeleton gen-skeleton-check gen-check-core gen-styles gen-styles-check gen-widgets gen-widgets-check gen-widget-usage gen-widget-usage-check gen-i18n-usage coverage-api quality-check audit-types audit-meta-text audit-do-not dev api-dev web-dev compose-up compose-down doctor check-docs hooks-install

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

quality-check: ## 校验质量策略（覆盖率范围与必测文件；读取 scripts/quality/quality.yaml）
	cd scripts/cmd && go run ./quality_check -root "$(CURDIR)"

coverage-api: ## API 覆盖率门槛（读取 scripts/quality/quality.yaml）
	@packages="$$(cd scripts/cmd && go run ./coverage_check -root ../.. -kind api -print-packages)" && \
	test -n "$$packages" && \
	cd $(APP_API) && go test -coverprofile=coverage.out $$packages
	cd scripts/cmd && go run ./coverage_check -root ../.. -profile ../../$(APP_API)/coverage.out -kind api

test-web: ## 前端单元测试与组件验收（Playwright，无 DB）
	pnpm -C apps/web/packages/ui-kit test:unit
	pnpm -C apps/web/packages/api-client test:unit
	pnpm -C apps/web/admin test:unit
	pnpm -C apps/web/admin test:ui

lint: lint-api lint-tools lint-web-styles typecheck ## 静态检查

lint-api: ## Go vet + 格式检查
	cd $(APP_API) && go vet ./... && test -z "$$(gofmt -l .)"

lint-tools: ## 契约工具 vet + 格式检查
	cd scripts/cmd && go vet ./... && test -z "$$(gofmt -l .)"

lint-web-styles: ## 禁止 Vue/TS/CSS 中的裸色值与任意 Tailwind 值
	cd scripts/cmd && go run ./lint_web_styles -root "$(CURDIR)"

typecheck: ## 前端类型检查
	pnpm -C apps/web -r --if-present typecheck

gen: ## 重新生成契约产物
	$(MAKE) gen-rule-ids
	$(MAKE) gen-contract-rules
	$(MAKE) gen-widget-usage
	@echo "gen: 生成契约产物"
	# 先写回生成字段（如开始/结束锚点），再做完整契约校验
	$(MAKE) gen-graph
	$(MAKE) gen-i18n-usage
	$(MAKE) contract-check
	$(MAKE) gen-config
	$(MAKE) gen-env
	$(MAKE) gen-http-routes SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-rbac
	$(MAKE) gen-model
	$(MAKE) gen-errors
	$(MAKE) gen-db SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-styles SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-widgets SKIP_CONTRACT_CHECK=1
	$(MAKE) gen-rule-tests

gen-http-routes: contract-check ## HTTP 契约 + access → docs/contracts/generated/http-routes.md
	cd scripts/cmd && go run ./gen_http_routes -root "$(CURDIR)"

gen-http-routes-check: ## 校验路由总览是否最新
	cd scripts/cmd && go run ./gen_http_routes -root "$(CURDIR)" -check

gen-rbac: ## plug.rbac → docs/contracts/generated/rbac.md（权限类型/入口点统计与角色模型约束）
	cd scripts/cmd && go run ./gen_rbac -root "$(CURDIR)"

gen-rbac-check: ## 校验 RBAC 总览是否最新
	cd scripts/cmd && go run ./gen_rbac -root "$(CURDIR)" -check

gen-check: ## 校验全部生成物、契约与质量策略最新
	$(MAKE) gen-check-core
	$(MAKE) gen-rule-tests-check

gen-skeleton: ## 为 kind=contract 代码文件写入骨架摘要（骨架变更是显式决策）
	cd scripts/cmd && go run ./gen_skeleton -root "$(CURDIR)"

gen-skeleton-check: ## 校验 skeleton 摘要与代码骨架一致
	cd scripts/cmd && go run ./gen_skeleton -root "$(CURDIR)" -check

gen-widget-usage: ## 页面 ui → contracts/view/widgets.yaml 页面使用索引
	cd scripts/cmd && go run ./gen_widget_usage -root "$(CURDIR)"

gen-widget-usage-check: ## 校验页面 widget 使用索引是否最新
	cd scripts/cmd && go run ./gen_widget_usage -root "$(CURDIR)" -check

gen-i18n-usage: ## 扫描 plug.i18n.strings 引用 → strings[].used_by
	cd scripts/cmd && go run ./gen_i18n_usage -root "$(CURDIR)"

gen-check-core: ## 校验除规则测试映射外的全部生成物、契约与质量策略（contract-check 已含 rule-ids/graph 校验与 skeleton）
	$(MAKE) contract-check
	$(MAKE) gen-skeleton-check
	$(MAKE) quality-check
	$(MAKE) gen-widget-usage-check
	$(MAKE) gen-config-check
	$(MAKE) gen-http-routes-check
	$(MAKE) gen-rbac-check
	$(MAKE) gen-model-check
	$(MAKE) gen-errors-check
	$(MAKE) gen-db-check
	$(MAKE) gen-styles-check SKIP_CONTRACT_CHECK=1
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

gen-errors: ## plug/errors/*.yaml → Go catalog / Web map / docs/contracts/generated/errors.md
	cd scripts/cmd && go run ./gen_errors -root "$(CURDIR)"

gen-errors-check: ## 校验 errors 三端生成物是否最新（CI）
	cd scripts/cmd && go run ./gen_errors -root "$(CURDIR)" -check

gen-config: ## plug/configs.yaml → Go 配置默认值投影（apps/api/internal/pkg/config/config_gen.go）
	cd scripts/cmd && go run ./gen_config -root "$(CURDIR)"

gen-config-check: ## 校验 config_gen.go 是否最新
	cd scripts/cmd && go run ./gen_config -root "$(CURDIR)" -check

gen-env: ## plug/configs.yaml → apps/build/contracts/env.example
	./scripts/gen-env.sh

gen-rule-tests: ## 规则 → 测试映射（docs/contracts/generated/rule-tests.md）
	cd scripts/cmd && go run ./gen_rule_tests -root "$(CURDIR)"

gen-rule-tests-check: ## 校验规则测试映射是否最新（CI）
	cd scripts/cmd && go run ./gen_rule_tests -root "$(CURDIR)" -check -max-zero 0

gen-styles: contract-check ## _meta/_styles.yaml + _widgets.recipes → theme.css / design-system.json / styles.md / preview
	cd scripts/cmd && go run ./gen_styles -root "$(CURDIR)"

gen-styles-check: contract-check ## 校验样式生成物是否最新
	cd scripts/cmd && go run ./gen_styles -root "$(CURDIR)" -check

gen-widgets: contract-check ## 结构性轴 → 固定 ui-kit 组件
	cd scripts/cmd && go run ./gen_widgets -root "$(CURDIR)"

gen-widgets-check: ## 校验结构性组件生成物是否最新
	cd scripts/cmd && go run ./gen_widgets -root "$(CURDIR)" -check

contract-new: ## 生成契约骨架（data.* 文件型、biz.services/lifecycles/protocols.*、plug.errors/i18n/inits/configs、view.flows/pages/iframes/popups）
	@type="$(type)" name="$(name)" module="$(module)" summary="$(summary)" column_type="$(column_type)" table="$(table)" service="$(service)" path="$(path)" http_method="$(http_method)" preset="$(preset)" ./scripts/contract/scaffold.sh

# gen / gen-check-core 先跑一次 contract-check；子目标带 SKIP_CONTRACT_CHECK=1，避免重复校验。
# contract-check 校验结构、引用、规则映射与生成字段；当前处于契约设计阶段，不构建 OpenAPI 投影。
contract-check: ## 校验契约结构、引用与 used_by（全部类型）
	@if [ "$(SKIP_CONTRACT_CHECK)" = "1" ]; then echo "contract-check: skipped (already validated)"; else ./scripts/contract/validate.sh; fi

audit-types: ## 审计契约 type 词汇（_types/外部引用/显式例外）
	cd scripts/cmd && go run ./audit_types -root "$(CURDIR)"

audit-meta-text: ## 审计 _meta 规则文本中的字段路径与已移除词汇
	cd scripts/cmd && go run ./audit_meta_text -root "$(CURDIR)"

audit-do-not: ## 输出 _meta.do_not 分类统计与跨 _meta/实例/README 的近似重复提示
	cd scripts/cmd && go run ./audit_do_not -root "$(CURDIR)"

gen-rule-ids: ## 从 checker 的 rulef(...) 生成 rule_ids_gen.go
	cd scripts/cmd && go run ./gen_rule_ids

gen-contract-rules: ## 从 _meta 生成跨领域复用的正则/枚举常量（rule_consts_gen.go）
	cd scripts/cmd && go run ./gen_contract_rules -root "$(CURDIR)"

check-contract-rules: ## 校验 rule_consts_gen.go 是否由 _meta 最新生成
	cd scripts/cmd && go run ./gen_contract_rules -root "$(CURDIR)" -check

check-rule-ids: ## 校验 rule_ids_gen.go 是否最新（AST 扫描，独立于 contract-check）
	cd scripts/cmd && go run ./gen_rule_ids -check

contract-compat: ## 兼容检测：enum append-only（id/value/code，默认 HEAD^1）
	./scripts/contract/compat.sh

contract-compat-staged: ## pre-commit：只对 index 中的 enum 做 append-only（基线 HEAD）
	CONTRACT_COMPAT_STAGED=1 ./scripts/contract/compat.sh


test-e2e: ## Playwright 页面/UI/a11y 测试（可选 E2E_BASE_URL；未设置时自动启动 Vite）
	pnpm -C apps/web/admin test:e2e

dev: ## 本地开发说明（P3 串接）
	@echo "分别运行: make compose-up && make api-dev && make web-dev"

api-dev: ## 启动 API
	cd $(APP_API) && go run ./cmd/admin

web-dev: ## 启动前端
	pnpm -C apps/web --filter @webseed/admin dev

compose-up: ## 启动本地依赖（PostgreSQL / Redis）
	docker compose -f $(COMPOSE_FILE) --profile core up -d

compose-down: ## 停止本地依赖
	docker compose -f $(COMPOSE_FILE) --profile core down

hooks-install: ## 安装仓库跟踪的 git hooks（core.hooksPath=scripts/hooks）
	./scripts/install-hooks.sh

doctor: ## 仓库健康检查
	./scripts/doctor.sh

check-docs: ## 检查文档关键路径
	./scripts/check-docs.sh

versions-report: ## 打印全仓外部版本矩阵摘要；发现漂移时提示需同步的 plug.versions 条目
	cd scripts/cmd && go run ./versions_report -root "$(CURDIR)"

deploy-check: ## 校验部署资产：Dockerfile 构建上下文与 compose 配置
	./scripts/check-deploys.sh

deploy-build: ## 实际构建 API/Web 镜像（需要可用的 Docker daemon）
	./scripts/check-deploys.sh --build
