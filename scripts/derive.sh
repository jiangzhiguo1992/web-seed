#!/usr/bin/env bash
# 从模板派生新项目：读取 contracts/project.yaml 的 derive 区块。
# 用法：./scripts/derive.sh -project=<name> -module=<apps/api module> -scope=<@scope> [-display=...] [-dry-run]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/scripts/cmd"
exec go run ./derive -root "$ROOT" "$@"
