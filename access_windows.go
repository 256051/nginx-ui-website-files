package main

import (
	"os"
	"path"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi               = windows.NewLazySystemDLL("advapi32.dll")
	createChildSecurity  = advapi.NewProc("CreatePrivateObjectSecurityEx")
	destroyChildSecurity = advapi.NewProc("DestroyPrivateObjectSecurity")
	setObjectSecurity    = advapi.NewProc("SetKernelObjectSecurity")
)

func fileAccess(root *os.Root, name string) *windows.SECURITY_DESCRIPTOR {
	inspect(root, name)
	f, err := root.Open(name)
	require(err)
	defer f.Close()
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require(err)
	return sd
}

// The OS projects the parent's inheritable ACEs for a new file or directory,
// including creator substitution, inherit-only flags and generic access masks.
func withChildAccess(parent *windows.SECURITY_DESCRIPTOR, directory bool, use func(*windows.SECURITY_DESCRIPTOR)) {
	const autoInheritDACL = 1
	mapping := [4]uint32{windows.FILE_GENERIC_READ, windows.FILE_GENERIC_WRITE, windows.FILE_GENERIC_EXECUTE, windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff}
	var isDir uintptr
	if directory {
		isDir = 1
	}
	var child *windows.SECURITY_DESCRIPTOR
	ok, _, err := createChildSecurity.Call(
		uintptr(unsafe.Pointer(parent)), 0, uintptr(unsafe.Pointer(&child)), 0, isDir,
		autoInheritDACL, uintptr(windows.GetCurrentProcessToken()), uintptr(unsafe.Pointer(&mapping)))
	runtime.KeepAlive(parent)
	if ok == 0 {
		require(err)
	}
	defer func() { destroyChildSecurity.Call(uintptr(unsafe.Pointer(&child))) }()
	use(child)
}

// Change only the DACL of the exact staged object. Never walk up from a
// temporary path to modify the private directory, live root or a backup.
func setStagedAccess(root *os.Root, name string, sd *windows.SECURITY_DESCRIPTOR) {
	acl, _, err := sd.DACL()
	require(err)
	check(acl != nil, invalid)
	info := inspect(root, name)
	// Open one existing leaf relative to its pinned directory. os.Root.Open
	// does not request WRITE_DAC, and ReOpenFile fails on directory handles.
	parent, err := root.Open(path.Dir(name))
	require(err)
	defer parent.Close()
	leaf, err := windows.NewNTUnicodeString(path.Base(name))
	require(err)
	attrs := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(parent.Fd()), ObjectName: leaf, Attributes: windows.OBJ_DONT_REPARSE}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var h windows.Handle
	var status windows.IO_STATUS_BLOCK
	require(windows.NtCreateFile(&h, windows.WRITE_DAC|windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES,
		&attrs, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT, 0, 0))
	f := os.NewFile(uintptr(h), name)
	defer f.Close()
	actual, err := f.Stat()
	require(err)
	trusted(actual)
	check(os.SameFile(info, actual), invalid)
	if !info.IsDir() {
		check(singleLink(f), invalid)
	}
	// NTFS requires the request flag together with AUTO_INHERITED when
	// persisting a descriptor that already contains inherited entries.
	control, _, err := sd.Control()
	require(err)
	if control&windows.SE_DACL_AUTO_INHERITED != 0 {
		require(sd.SetControl(windows.SE_DACL_AUTO_INHERIT_REQ, windows.SE_DACL_AUTO_INHERIT_REQ))
	}
	ok, _, err := setObjectSecurity.Call(f.Fd(), windows.DACL_SECURITY_INFORMATION, uintptr(unsafe.Pointer(sd)))
	runtime.KeepAlive(sd)
	if ok == 0 {
		require(err)
	}
}

func (w workspace) prepareAccess(tmp, dest string) {
	isDir := inspect(w.store, tmp).IsDir()
	if info, err := w.live.Lstat(dest); err == nil {
		trusted(info)
		check(!isDir && !info.IsDir(), conflict)
		setStagedAccess(w.store, tmp, fileAccess(w.live, dest))
		return
	} else if !os.IsNotExist(err) {
		require(err)
	}
	parent := fileAccess(w.live, path.Dir(dest))
	withChildAccess(parent, isDir, func(sd *windows.SECURITY_DESCRIPTOR) { setStagedAccess(w.store, tmp, sd) })
	if !isDir {
		return
	}
	// An extracted tree is moved in one rename. Prepare its nested objects
	// in parent-first order before any of them is visible at the destination.
	tree := sub(w.store, tmp)
	defer tree.Close()
	for _, p := range walk(tree) {
		dir := inspect(tree, p).IsDir()
		withChildAccess(fileAccess(tree, path.Dir(p)), dir, func(sd *windows.SECURITY_DESCRIPTOR) { setStagedAccess(tree, p, sd) })
	}
}
