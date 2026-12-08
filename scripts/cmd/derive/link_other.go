//go:build !unix

package main

import "os"

func hasMultipleLinks(os.FileInfo) bool { return false }

func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY, 0)
}
