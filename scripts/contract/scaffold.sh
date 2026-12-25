#!/usr/bin/env bash
# 按 contracts/_meta 字段规范生成契约骨架。
#
# 用法（命名参数，不接受位置参数）：
#   type=data.entities name=note table=account summary="备注" ./scripts/contract/scaffold.sh
#   make contract-new type=data.entities name=note table=account summary="备注"
#
# type/name 必填；module 默认 name；summary 默认 name；table 默认 name。
# data.entities 的 module/column_type 忽略；data.queries 的 column_type 忽略。
#
# 字段树来自 _meta/<type>.yaml；本脚本只负责参数与输出路径。

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

usage() {
  echo "usage: type=<type> name=<name> [module=<module>] [summary=<text>] [column_type=<family>] [table=<stem>] [service=<biz.services.*.*>] [path=<business>] [http_method=<verb>] [preset=<preset>] $0" >&2
  echo "       make contract-new type=<type> name=<name> [module=...] [summary=...] [service=...] [path=...] [preset=...]" >&2
  echo "  type: data.tables | data.enums | data.entities | data.queries | biz.services | biz.lifecycles | biz.queues | biz.routes | biz.protocols.http | biz.protocols.external | plug.errors | plug.i18n | plug.inits | plug.configs | view.flows | view.pages | view.iframes | view.popups" >&2
  exit 2
}

if [[ $# -gt 0 ]]; then
  echo "positional arguments are not supported; use named parameters." >&2
  usage
fi

type="${type:-}"
name="${name:-}"
module="${module:-${name}}"
summary="${summary:-${name}}"
column_type="${column_type:-}"
table="${table:-${name}}"
service="${service:-}"
path="${path:-${name}}"
http_method="${http_method:-get}"
preset="${preset:-empty}"

[[ -n "$type" && -n "$name" ]] || usage
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "invalid name: $name (snake_case required)" >&2; exit 2; }

cd "$ROOT/scripts/cmd"

case "$type" in
  data.tables)
    if [[ -n "$column_type" ]]; then
      go run ./contract_new -root "$ROOT" -type data.tables -name "$name" -module "$module" -summary "$summary" -column-type "$column_type" -out auto
    else
      go run ./contract_new -root "$ROOT" -type data.tables -name "$name" -module "$module" -summary "$summary" -out auto
    fi
    ;;

  data.enums)
    go run ./contract_new -root "$ROOT" -type data.enums -name "$name" -module "$module"
    ;;

  data.entities)
    go run ./contract_new -root "$ROOT" -type data.entities -name "$name" -table "$table" -summary "$summary" -out auto
    ;;

  data.queries)
    go run ./contract_new -root "$ROOT" -type data.queries -name "$name" -module "$module" -table "$table" -summary "$summary" -out auto
    ;;

  biz.services)
    go run ./contract_new -root "$ROOT" -type biz.services -name "$name" -module "$module" -summary "$summary" -out auto
    ;;

  view.flows)
    go run ./contract_new -root "$ROOT" -type view.flows -name "$name" -module "$module" -summary "$summary" -out auto
    ;;

  view.pages)
    go run ./contract_new -root "$ROOT" -type view.pages -name "$name" -summary "$summary" -preset "$preset" -out auto
    ;;

  biz.lifecycles)
    go run ./contract_new -root "$ROOT" -type biz.lifecycles -name "$name" -module "$module" -summary "$summary" -out auto
    ;;

  biz.routes)
    go run ./contract_new -root "$ROOT" -type biz.routes -name "$name" -summary "$summary"
    ;;

  plug.inits)
    go run ./contract_new -root "$ROOT" -type plug.inits -name "$name" -summary "$summary"
    ;;

  plug.configs)
    go run ./contract_new -root "$ROOT" -type plug.configs -name "$name" -summary "$summary"
    ;;

  biz.protocols.external)
    go run ./contract_new -root "$ROOT" -type biz.protocols.external -name "$name" -module "$module" -summary "$summary" -out auto
    ;;

  plug.errors)
    go run ./contract_new -root "$ROOT" -type plug.errors -name "$name" -module "$module" -summary "$summary" -out auto
    ;;

  plug.i18n)
    go run ./contract_new -root "$ROOT" -type plug.i18n -name "$name" -module "$module" -summary "$summary" -out auto
    ;;

  view.iframes)
    go run ./contract_new -root "$ROOT" -type view.iframes -name "$name" -summary "$summary" -out auto
    ;;

  view.popups)
    go run ./contract_new -root "$ROOT" -type view.popups -name "$name" -summary "$summary" -out auto
    ;;

  biz.queues)
    go run ./contract_new -root "$ROOT" -type biz.queues -name "$name" -module "$module" -summary "$summary"
    ;;

  biz.protocols.http)
    [[ -n "$service" ]] || { echo "biz.protocols.http requires service=biz.services.*.*" >&2; exit 2; }
    go run ./contract_new -root "$ROOT" -type biz.protocols.http -name "$name" -module "$module" -summary "$summary" -service "$service" -path "$path" -http-method "$http_method" -out auto
    ;;

  *)
    usage
    ;;
esac
