package main

import (
	"io"
	"os"
	"path"
)

// All pending content lives beside the document root. The common parent
// allows os.Root to commit across siblings without opening an absolute path.
type workspace struct {
	parent, live, store *os.Root
	release             string
}

func openWorkspace(parent, live *os.Root, release string) workspace {
	makeDirPrivate(parent)
	return workspace{parent, live, sub(parent, private), release}
}

func makeDirPrivate(parent *os.Root) {
	if _, err := parent.Lstat(private); os.IsNotExist(err) {
		require(parent.Mkdir(private, 0700))
	}
}

// Recheck both pinned roots and all destination components after a slow write.
// Never fall back to a partial copy in a public directory on a cross-device error.
func (w workspace) commit(tmp, dest string, exclusive bool) {
	for name, dir := range map[string]*os.Root{private: w.store, w.release: w.live} {
		actual := inspect(w.parent, name)
		pinned, err := dir.Stat(".")
		require(err)
		check(os.SameFile(actual, pinned), invalid)
	}
	inspect(w.live, path.Dir(dest))
	inspect(w.store, tmp)
	w.prepareAccess(tmp, dest)
	src := path.Join(private, tmp)
	dst := path.Join(w.release, dest)
	if exclusive {
		require(w.parent.Link(src, dst))
	} else {
		require(w.parent.Rename(src, dst))
	}
}

func (w workspace) put(p string, src io.Reader, replace bool, limit int64) {
	tmp := ".upload-" + tempID()
	writePrivate(w.store, tmp, src, limit)
	defer w.store.Remove(tmp)
	w.commit(tmp, p, !replace)
}
