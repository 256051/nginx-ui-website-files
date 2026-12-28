package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	sdk "github.com/nginxui/plugin-sdk-go"
)

type website struct{ base, release string }
type identity struct{ id, name string }
type handler struct {
	catalog        siteReader
	data, revision string
	config         configuration
	policy         *managementPolicy
	allowed        map[identity][]string
	sites          map[string]website
	mu             sync.Mutex
	transfers      map[string]*transfer
}

const private = ".website-files"
const maxFile = 128 << 20
const maxTree = 512 << 20
const maxItems = 10000

func main() {
	h := configuredHandler(os.Getenv("NGINX_UI_PLUGIN_DATA_DIR"))
	sdk.Serve(sdk.Plugin{HTTP: http.HandlerFunc(h.serve)})
}

type issue string

func (e issue) Error() string { return string(e) }

const invalid issue = "不允许的路径或文件类型"
const conflict issue = "目标已存在或文件已变更，请刷新后重试"
const tooLarge issue = "超出大小或数量限制"

func require(err error) {
	if err != nil {
		panic(err)
	}
}
func check(ok bool, e issue) {
	if !ok {
		panic(e)
	}
}
func report(w http.ResponseWriter) {
	if v := recover(); v != nil {
		if v == http.ErrAbortHandler {
			panic(v)
		}
		msg := "操作未完成，请检查目录、权限或文件占用"
		code := 400
		if e, ok := v.(error); ok {
			var known issue
			switch {
			case errors.As(e, &known):
				msg = string(known)
			case errors.Is(e, fs.ErrNotExist):
				msg = "文件或目录不存在"
				code = 404
			case errors.Is(e, fs.ErrExist):
				msg = string(conflict)
				code = 409
			}
		}
		http.Error(w, string(msg), code)
	}
}
func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
func clean(p string, empty bool) string {
	if empty && p == "" {
		return "."
	}
	check(len(p) <= 600 && p != "." && fs.ValidPath(p) && filepath.IsLocal(p) && !strings.ContainsAny(p, "\\:*?\"<>|") && !strings.ContainsRune(p, 96), invalid)
	for _, s := range strings.Split(p, "/") {
		check(len(s) <= 210 && !strings.HasPrefix(s, ".") && strings.TrimSpace(s) == s && !strings.HasSuffix(s, ".") && !strings.Contains(s, "~") && !strings.ContainsAny(s, "\u202e\u202d"), invalid)
		device := strings.ToUpper(strings.TrimSpace(strings.SplitN(s, ".", 2)[0]))
		switch device {
		case "CON", "CONIN$", "CONOUT$", "PRN", "AUX", "NUL", "CLOCK$":
			panic(invalid)
		}
		if strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT") {
			check(!strings.Contains("0123456789¹²³", device[3:]) || device[3:] == "", invalid)
		}
		for _, ch := range s {
			check(ch >= 32 && ch != 127, invalid)
		}
	}
	return p
}
func leaf(s string) string { check(!strings.Contains(s, "/"), invalid); return clean(s, false) }

// Every user path is relative to a pinned root. Also reject junctions, aliases and hard links.
func inspect(r *os.Root, p string) fs.FileInfo {
	var f fs.FileInfo
	current := "."
	for _, s := range strings.Split(p, "/") {
		current = path.Join(current, s)
		var e error
		f, e = r.Lstat(current)
		require(e)
		trusted(f)
	}
	return f
}
func absent(r *os.Root, p string) {
	inspect(r, path.Dir(p))
	_, e := r.Lstat(p)
	check(errors.Is(e, fs.ErrNotExist), conflict)
}
func safeOpen(r *os.Root, p string) *os.File {
	f := inspect(r, p)
	check(f.Mode().IsRegular(), invalid)
	fd, e := r.Open(p)
	require(e)

	if !singleLink(fd) {
		fd.Close()
		panic(invalid)
	}
	return fd
}
func sub(r *os.Root, p string) *os.Root {
	check(inspect(r, p).IsDir(), invalid)
	child, e := r.OpenRoot(p)
	require(e)
	return child
}
func makeDir(r *os.Root, p string) {
	if _, e := r.Lstat(p); errors.Is(e, fs.ErrNotExist) {
		require(r.Mkdir(p, 0755))
	}
	check(inspect(r, p).IsDir(), invalid)
}
func tempID() string { return time.Now().UTC().Format("20060102-150405.000000000") }
func copyLimited(w io.Writer, src io.Reader, limit int64) int64 {
	n, e := io.Copy(w, io.LimitReader(src, limit+1))
	require(e)
	check(n <= limit, tooLarge)
	return n
}

// writePrivate is called only with a private workspace or a directory inside it.
func writePrivate(r *os.Root, tmp string, src io.Reader, limit int64) {
	f, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	require(e)
	defer func() {
		if v := recover(); v != nil {
			_ = r.Remove(tmp)
			panic(v)
		}
	}()
	defer f.Close()
	copyLimited(f, src, limit)
	require(f.Sync())
	require(f.Close())
}

type entry struct {
	Name string
	Dir  bool
	Size int64
	Time int64
	Tag  string
}

func tag(f fs.FileInfo) string { return fmt.Sprintf("%x-%x", f.ModTime().UnixNano(), f.Size()) }
func listing(r *os.Root, p string) []entry {
	dir := sub(r, p)
	defer dir.Close()
	files, e := fs.ReadDir(dir.FS(), ".")
	require(e)
	out := []entry{}
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".") {
			continue
		}
		f, e := file.Info()
		require(e)
		trusted(f)
		out = append(out, entry{f.Name(), f.IsDir(), f.Size(), f.ModTime().UnixMilli(), tag(f)})
	}
	slices.SortStableFunc(out, func(a, b entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}
func (h *handler) serve(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	u := sdk.UserFromRequest(req)
	if h == nil {
		http.Error(w, string(configError), 503)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	actor := identity{u.ID, u.Name}
	domains := h.allowed[actor]
	if u.ID == "" || u.Name == "" || len(domains) == 0 {
		http.Error(w, "仅限站点管理员", 403)
		return
	}
	defer report(w)
	if req.URL.Path == "/session" && req.Method == "GET" {
		send(w, map[string]any{"sites": domains, "manage": h.canManage(actor)})
		return
	}
	if strings.HasPrefix(req.URL.Path, "/management") {
		h.manage(w, req, actor)
		return
	}
	if req.URL.Path == "/sites" && req.Method == "GET" {
		send(w, domains)
		return
	}
	q := req.URL.Query()
	// Authorize before opening the site, backup store or any pending transfer.
	domain := q.Get("site")
	site, ok := h.sites[domain]
	if len(q["site"]) != 1 || !ok || !slices.Contains(domains, domain) {
		http.Error(w, "无权管理该站点", http.StatusForbidden)
		return
	}
	op := strings.Trim(req.URL.Path, "/")
	chunked := op == "publish-part" || op == "upload-part"
	if chunked {
		op = strings.TrimSuffix(op, "-part")
	}
	read := op == "list" || op == "download" || op == "versions" || op == "zip" || op == "backup-download"
	check((read && req.Method == "GET") || (!read && req.Method == "POST" && req.Header.Get("X-Website-Files") == "1"), invalid)
	for p := filepath.Clean(site.base); filepath.Dir(p) != p; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		require(e)
		trusted(info)
	}
	parent, e := os.OpenRoot(site.base)
	require(e)
	defer parent.Close()
	r := sub(parent, site.release)
	defer r.Close()
	p := clean(q.Get("path"), op == "list" || op == "zip" || op == "versions" || op == "backup" || op == "restore" || op == "publish" || op == "backup-download" || op == "backup-remove")
	name := q.Get("name")
	match := func() fs.FileInfo { f := inspect(r, p); check(q.Get("tag") == tag(f), conflict); return f }
	protect := func() { check(pathKey(p) != "index.html", "首页只能编辑或通过版本发布替换") }
	if chunked {
		if op == "publish" {
			check(q.Get("confirm") == q.Get("site"), "请确认域名")
		} else {
			absent(r, p)
		}
		part := h.receivePart(w, req, parent, op, p, actor)
		if part == nil {
			return
		}
		defer part.close()
		req.Body = part.file
	}
	switch op {
	case "list":
		send(w, map[string]any{"items": listing(r, p)})
		return
	case "download":
		download(w, req, r, p)
		return
	case "zip":
		downloadZip(w, r, p)
		return
	case "upload":
		absent(r, p)
		work := openWorkspace(parent, r, site.release)
		defer work.store.Close()
		work.put(p, req.Body, false, maxFile)
	case "edit":
		check(!match().IsDir(), invalid)
		in := safeOpen(r, p)
		in.Close()
		b, e := io.ReadAll(io.LimitReader(req.Body, (2<<20)+1))
		require(e)
		check(len(b) <= 2<<20 && utf8.Valid(b), tooLarge)
		check(pathKey(p) != "index.html" || len(strings.TrimSpace(string(b))) > 0, invalid)
		match()
		work := openWorkspace(parent, r, site.release)
		defer work.store.Close()
		work.put(p, strings.NewReader(string(b)), true, 2<<20)
	case "mkdir":
		absent(r, p)
		require(r.Mkdir(p, 0755))
	case "rename":
		protect()
		match()
		dest := path.Join(path.Dir(p), leaf(name))
		absent(r, dest)
		require(r.Rename(p, dest))
	case "remove":
		protect()
		match()
		require(r.Remove(p))
	case "unzip", "backup", "restore", "publish", "versions", "backup-download", "backup-remove":
		archiveAction(w, req, op, parent, r, site.release, p)
		return
	default:
		panic(invalid)
	}
	send(w, map[string]bool{"ok": true})
}
func download(w http.ResponseWriter, req *http.Request, r *os.Root, p string) {
	f := safeOpen(r, p)
	defer f.Close()
	st, e := f.Stat()
	require(e)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(p)}))
	http.ServeContent(w, req, path.Base(p), st.ModTime(), f)
}
