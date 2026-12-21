#!/usr/bin/env bash
# 仓库健康检查：只编排现有 Makefile 闸门，不复制各工具的校验逻辑。
# 完整生成物校验与全量测试仍在 make gen-check / make test-tools / CI 执行。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

make build-api lint-api check-docs lint-tools audit-types contract-check
if [[ ! -f apps/web/packages/design-system/theme.css || ! -f apps/web/packages/design-system/design-system.json ]]; then
  echo "design style artifacts missing; run: make gen-styles"
  exit 1
fi
make gen-styles-check SKIP_CONTRACT_CHECK=1
make gen-pages-coverage
(cd scripts/cmd && go build ./...)

echo "doctor: ok"
