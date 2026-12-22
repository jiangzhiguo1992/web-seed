#!/bin/sh
# macOS Gatekeeper 会把 Go 临时编译出的未签名二进制标记为 quarantine（例如从 SourceTree
# 启动的 git hook 中运行的 go run），导致 gen_i18n_usage 等生成工具被系统拦截。
# Go 的 -exec 包装在真正启动临时二进制前清除该属性。
if [ "$(uname -s)" = "Darwin" ] && [ -n "$1" ]; then
  /usr/bin/xattr -d com.apple.quarantine -- "$1" 2>/dev/null || true
fi
exec "$@"
