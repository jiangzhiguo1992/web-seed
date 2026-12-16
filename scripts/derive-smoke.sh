#!/usr/bin/env bash
# 派生烟雾测试：复制工作树到临时目录，执行 derive 后校验契约、生成物与文档。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/derive-smoke.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

tar -C "$ROOT" \
  --exclude=.git \
  --exclude=node_modules --exclude='*/node_modules' \
  --exclude=dist --exclude='*/dist' \
  --exclude=coverage --exclude='*/coverage' \
  --exclude='*/test-results' --exclude='*/playwright-report' \
  --exclude=.cache --exclude='*/.cache' \
  --exclude=.playwright-mcp --exclude=.idea --exclude=.ruff_cache --exclude=.cortexkit \
  --exclude=build \
  --exclude=.pnpm-store \
  -cf - . | tar -C "$TMP" -xf -

cd "$TMP"
make derive project=demo-smoke module=github.com/example/demo-smoke/apps/api scope=@demo-smoke >/dev/null
make contract-check
make gen-check-core
(cd scripts/cmd && go test ./... -count=1)
pnpm -C apps/web install --frozen-lockfile
pnpm -C apps/web -r --if-present typecheck
./scripts/check-docs.sh

# 模板标识必须被替换；正则加方括号避免 smoke 脚本自身被 derive 改写后误报。
if grep -RIl --exclude-dir=.git --exclude-dir=node_modules --exclude='.env*' \
  -e '@web[s]eed' -e 'github[.]com/yourorg/web[-]seed' .; then
  echo "derive-smoke: template identifiers remain" >&2
  exit 1
fi

echo "derive-smoke: ok"
