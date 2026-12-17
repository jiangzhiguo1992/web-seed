#!/usr/bin/env bash
# 部署资产校验：Dockerfile 构建上下文静态检查 + docker compose config（+ 可选实际 docker build）。
# 用法：./scripts/check-deploys.sh [--build]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BUILD=0
if [[ "${1:-}" == "--build" ]]; then
  BUILD=1
elif [[ $# -gt 0 ]]; then
  echo "usage: $0 [--build]" >&2
  exit 2
fi

echo "== static deploy check =="
(cd scripts/cmd && go run ./deploy_check -root "$ROOT")

if ! command -v docker >/dev/null 2>&1; then
  echo "check-deploys: skipped docker checks (docker CLI not found)"
  if [[ "$BUILD" == "1" ]]; then
    echo "check-deploys: --build requires docker" >&2
    exit 1
  fi
  exit 0
fi

echo "== docker tool versions =="
(cd scripts/cmd && go run ./versions_report -root "$ROOT" -check-tools)

echo "== docker compose config =="
docker compose --profile core -f deploys/compose.yaml config -q

if [[ "$BUILD" == "0" ]]; then
  echo "check-deploys: OK (compose config; use --build / make deploy-build for image builds)"
  exit 0
fi

# 构建器状态放临时目录，避免受限环境下写入 ~/.docker/buildx 失败，也不污染仓库根目录。
export BUILDX_CONFIG="${BUILDX_CONFIG:-${TMPDIR:-/tmp}/web-seed-buildx}"
mkdir -p "$BUILDX_CONFIG"

if ! docker info >/dev/null 2>&1; then
  echo "check-deploys: --build requires a running Docker daemon" >&2
  exit 1
fi

echo "== docker build api =="
docker build -f deploys/api/Dockerfile -t web-seed-api:local apps/api

echo "== docker build web =="
docker build -f deploys/web/Dockerfile -t web-seed-web:local apps/web

echo "check-deploys: OK (static + compose config + docker build)"
