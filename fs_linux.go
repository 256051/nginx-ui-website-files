package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func siteRoot(raw string) string {
	check(filepath.IsAbs(raw) && filepath.Clean(raw) == raw, configError)
	clean(strings.TrimPrefix(raw, "/"), false)
	return raw
}
func pathKey(p string) string { return p }
func trusted(f fs.FileInfo) {
	check(f.Mode()&os.ModeSymlink == 0 && (f.IsDir() || f.Mode().IsRegular()), invalid)
}
func singleLink(fd *os.File) bool {
	f, err := fd.Stat()
	if err != nil || !f.Mode().IsRegular() {
		return false
	}
	stat, ok := f.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
