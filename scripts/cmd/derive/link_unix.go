//go:build unix

package main

import (
	"os"
	"syscall"
)

// hasMultipleLinks 判断文件是否被硬链接到其他路径；硬链接无法判断目标是否在仓库内，
// 因此派生时跳过，避免改写仓库外的同一 inode。
func hasMultipleLinks(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}

// openNoFollow 以 O_NOFOLLOW 打开文件，避免路径在读取后被替换为符号链接。
func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|syscall.O_NOFOLLOW, 0)
}
