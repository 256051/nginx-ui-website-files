package main

import (
	"archive/zip"
	"io/fs"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

func walk(r *os.Root) []string {
	paths := []string{}
	var bytes int64
	require(fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, e error) error {
		require(e)
		if p == "." {
			return nil
		}
		clean(p, false)
		f := inspect(r, p)
		if !f.IsDir() {
			bytes += f.Size()
			check(f.Size() <= maxFile, tooLarge)
		}
		check(len(paths) < maxItems && bytes <= maxTree, tooLarge)
		paths = append(paths, p)
		return nil
	}))
	return paths
}
func compress(src, dst *os.Root, name string) {
	tmp := ".archive-" + tempID()
	f, e := dst.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	require(e)
	defer dst.Remove(tmp)
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, p := range walk(src) {
		info := inspect(src, p)
		head, e := zip.FileInfoHeader(info)
		require(e)
		head.Name = p
		if info.IsDir() {
			head.Name += "/"
		} else {
			head.Method = zip.Deflate
		}
		out, e := zw.CreateHeader(head)
		require(e)
		if !info.IsDir() {
			func() { in := safeOpen(src, p); defer in.Close(); copyLimited(out, in, maxFile) }()
		}
	}
	require(zw.Close())
	require(f.Sync())
	require(f.Close())
	require(dst.Rename(tmp, name))
}
func unpack(src *os.Root, name string, dst *os.Root) {
	f := safeOpen(src, name)
	defer f.Close()
	info, e := f.Stat()
	require(e)
	check(info.Size() <= maxTree+(8<<20), tooLarge)
	a, e := zip.NewReader(f, info.Size())
	check(e == nil, "ZIP 格式无效")
	check(len(a.File) <= maxItems, tooLarge)
	seen := map[string]bool{}
	var total uint64
	for _, z := range a.File {
		p := clean(strings.TrimSuffix(z.Name, "/"), false)
		k := pathKey(p)
		check(!seen[k] && !z.NonUTF8 && (z.Mode().IsRegular() || z.Mode().IsDir()), invalid)
		seen[k] = true
		check(z.UncompressedSize64 <= maxFile, tooLarge)
		total += z.UncompressedSize64
		check(total <= maxTree, tooLarge)
		if z.Mode().IsDir() {
			require(dst.MkdirAll(p, 0755))
			continue
		}
		require(dst.MkdirAll(path.Dir(p), 0755))
		func() {
			in, e := z.Open()
			require(e)
			defer in.Close()
			put(dst, p, in, false, int64(z.UncompressedSize64))
		}()
	}
}
func saveVersion(r, store *os.Root) string {
	items := listing(store, ".")
	check(len(items) < 30, "备份已达 30 份，请先下载并整理历史备份")
	n := time.Now().Format("20060102-150405.000") + ".zip"
	absent(store, n)
	compress(r, store, n)
	return n
}
func copyEntry(from, to *os.Root, p string) {
	if inspect(from, p).IsDir() {
		makeDir(to, p)
		return
	}
	f := safeOpen(from, p)
	defer f.Close()
	put(to, p, f, true, maxFile)
}

// Write assets before index.html and remove stale files only after the new entry point is ready.
func syncTree(src, dst *os.Root) {
	add := walk(src)
	prior := walk(dst)
	keep := map[string]bool{}
	for _, p := range add {
		k := pathKey(p)
		keep[k] = true
		if k != "index.html" {
			copyEntry(src, dst, p)
		}
	}
	copyEntry(src, dst, "index.html")
	slices.Reverse(prior)
	for _, p := range prior {
		if !keep[pathKey(p)] {
			require(dst.Remove(p))
		}
	}
}
func publish(src, live, store *os.Root) (n string) {
	for _, d := range []*os.Root{src, live} {
		f, e := d.Lstat("index.html")
		check(e == nil && f.Mode().IsRegular() && f.Size() > 0, "发布包根目录必须含有有效的 index.html")
	}
	walk(src)
	n = saveVersion(live, store)
	old := ".original-" + tempID()
	require(store.Mkdir(old, 0700))
	defer store.RemoveAll(old)
	orig := sub(store, old)
	defer orig.Close()
	unpack(store, n, orig)
	defer func() {
		if e := recover(); e != nil {
			func() {
				defer func() {
					if recover() != nil {
						panic(issue("自动还原未完成，请从备份恢复 " + n))
					}
				}()
				syncTree(orig, live)
			}()
			panic(issue("发布未完成，已恢复原版本"))
		}
	}()
	syncTree(src, live)
	return n
}
func archiveAction(w http.ResponseWriter, req *http.Request, op string, parent, r *os.Root, p string) {
	if _, err := parent.Lstat(private); os.IsNotExist(err) {
		require(parent.Mkdir(private, 0700))
	}
	check(inspect(parent, private).IsDir(), invalid)
	store := sub(parent, private)
	defer store.Close()
	q := req.URL.Query()
	if op == "versions" {
		send(w, listing(store, "."))
		return
	}
	if op == "backup" {
		send(w, saveVersion(r, store))
		return
	}
	if op == "backup-remove" {
		name := leaf(q.Get("name"))
		f := inspect(store, name)
		check(!f.IsDir() && strings.HasSuffix(name, ".zip") && tag(f) == q.Get("tag") && q.Get("confirm") == q.Get("site"), invalid)
		require(store.Remove(name))
		send(w, true)
		return
	}
	if op == "backup-download" {
		download(w, req, store, leaf(q.Get("name")))
		return
	}
	if op == "zip" {
		dir := sub(r, p)
		defer dir.Close()
		n := ".download-" + tempID() + ".zip"
		compress(dir, store, n)
		defer store.Remove(n)
		download(w, req, store, n)
		return
	}
	tmp := ".stage-" + tempID()
	require(store.Mkdir(tmp, 0700))
	defer store.RemoveAll(tmp)
	stage := sub(store, tmp)
	defer stage.Close()
	switch op {
	case "unzip":
		check(strings.EqualFold(path.Ext(p), ".zip"), invalid)
		unpack(r, p, stage)
		dst := path.Join(path.Dir(p), leaf(q.Get("name")))
		absent(r, dst)
		// Keep staging files outside the live directory until validation succeeds.
		hidden := path.Join(path.Dir(p), tmp)
		require(r.Mkdir(hidden, 0755))
		defer r.RemoveAll(hidden)
		target := sub(r, hidden)
		defer target.Close()
		for _, x := range walk(stage) {
			copyEntry(stage, target, x)
		}
		require(target.Close())
		require(r.Rename(hidden, dst))
		send(w, true)
		return
	case "publish":
		archive := ".release-" + tempID()
		put(store, archive, req.Body, false, maxFile)
		defer store.Remove(archive)
		unpack(store, archive, stage)
	case "restore":
		unpack(store, leaf(q.Get("name")), stage)
	default:
		panic(invalid)
	}
	check(q.Get("confirm") == q.Get("site"), "请确认域名")
	send(w, publish(stage, r, store))
}
