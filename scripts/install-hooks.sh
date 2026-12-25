#!/usr/bin/env bash
# 把仓库跟踪的 scripts/hooks 设为 git hooksPath；之后 git commit 必然执行契约↔目录对账。
set -euo pipefail
cd "$(dirname "$0")/.."
git config core.hooksPath scripts/hooks
echo "hooks installed: core.hooksPath=scripts/hooks"
