#!/usr/bin/env bash
# 契约校验入口：rule_ids 与 used_by 新鲜度 + 全部契约结构与引用校验 + do_not 审查提示。
# 各校验均为只读，可并行执行；输出按固定顺序汇总，避免并发日志交错。
# 生成物（db/errors 等）由 make gen-check 单独校验；本脚本只做契约校验。

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT/scripts/cmd"

tmp="$(mktemp -d "${TMPDIR:-/tmp}/contract-check.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

# 直接 go run，避免在 SourceTree 等工具的临时目录里生成并执行未签名二进制（macOS 可能 SIGKILL）。
go run ./gen_rule_ids -check >"$tmp/rule_ids.log" 2>&1 &
pid_rule_ids=$!
go run ./gen_contract_rules -root "$ROOT" -check >"$tmp/contract_rules.log" 2>&1 &
pid_contract_rules=$!
go run ./gen_graph -root "$ROOT" -check >"$tmp/graph.log" 2>&1 &
pid_graph=$!
go run ./contract_check -root "$ROOT" >"$tmp/check.log" 2>&1 &
pid_check=$!
go run ./audit_do_not -root "$ROOT" >"$tmp/audit_do_not.log" 2>&1 &
pid_audit_do_not=$!

status=0
wait "$pid_rule_ids" || status=1
wait "$pid_contract_rules" || status=1
wait "$pid_graph" || status=1
wait "$pid_check" || status=1
wait "$pid_audit_do_not" || status=1
cat "$tmp/rule_ids.log"
cat "$tmp/contract_rules.log"
cat "$tmp/graph.log"
cat "$tmp/check.log"
cat "$tmp/audit_do_not.log"
exit "$status"
