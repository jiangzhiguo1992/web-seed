#!/usr/bin/env bash
# 从 contracts/platform/configs.yaml 生成 apps/build/contracts/env.example（走 scripts/cmd/gen_env）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/scripts/cmd"
exec go run ./gen_env -root "$ROOT" "$@"
