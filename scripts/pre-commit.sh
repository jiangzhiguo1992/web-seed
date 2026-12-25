#!/usr/bin/env bash
# pre-commit 快速闸门：只按暂存路径执行契约/质量策略/工具链/文档的结构与规范校验。
# 完整生成物校验（make gen-check）在 pre-push 与 CI 执行；全量工具测试（make test-tools）在 CI tools job 与手动入口执行。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

changed="$(git diff --cached --name-only)"
if grep -qE '^(contracts/.*\.yaml|scripts/cmd/.*\.go|scripts/cmd/go\.(mod|sum)|scripts/contract/.*\.sh|scripts/check-deploys\.sh|Makefile|apps/.*|deploys/.*|\.github/workflows/.*)$' <<<"$changed"; then
  make contract-check
fi
if grep -qE '^(scripts/quality/.*|scripts/cmd/quality_check/.*\.go|scripts/cmd/coverage_check/.*\.go|scripts/cmd/internal/qualityconfig/.*\.go|apps/.*|Makefile)$' <<<"$changed"; then
  make quality-check
fi
if grep -qE '^scripts/cmd/(.*\.go|go\.(mod|sum))$' <<<"$changed"; then
  make lint-tools
fi
if grep -qE '^(README\.md|contracts/.*\.md|docs/.*\.md|scripts/check-docs\.sh)$' <<<"$changed"; then
  ./scripts/check-docs.sh
fi
