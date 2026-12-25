package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func siteRoot(raw string) string {
	check(filepath.IsAbs(raw) && len(filepath.VolumeName(raw)) == 2 && len(raw) > 3 && raw[1:3] == ":/", configError)
	clean(raw[3:], false)
	return filepath.Clean(raw)
}
func pathKey(p string) string { return strings.ToLower(p) }
func trusted(f fs.FileInfo) {
	d, ok := f.Sys().(*syscall.Win32FileAttributeData)
	check(ok && d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0, invalid)
	check(f.Mode()&os.ModeSymlink == 0 && (f.IsDir() || f.Mode().IsRegular()), invalid)
}
func singleLink(fd *os.File) bool {
	var info windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(windows.Handle(fd.Fd()), &info) == nil && info.NumberOfLinks == 1
}
