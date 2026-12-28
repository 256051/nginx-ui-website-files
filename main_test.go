package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func zipped(p, s string) string {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, e := z.Create(p)
	require(e)
	_, e = w.Write([]byte(s))
	require(e)
	require(z.Close())
	return b.String()
}
func TestSites(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "live")
	require(os.Mkdir(dir, 0755))
	index := filepath.Join(dir, "index.html")
	require(os.WriteFile(index, []byte("original"), 0644))
	secret := filepath.Join(root, "outside")
	require(os.WriteFile(secret, []byte("outside"), 0644))
	h := handler{allowed: map[identity][]string{{"1", "admin"}: {"test"}}, sites: map[string]website{"test": {root, "live"}}}
	call := func(op, p, extra, body string, success bool) string {
		t.Helper()
		method := "POST"
		switch op {
		case "list", "download", "versions", "zip", "backup-download":
			method = "GET"
		}
		r := httptest.NewRequest(method, "/"+op+"?site=test&path="+url.QueryEscape(p)+extra, bytes.NewBufferString(body))
		r.Header.Set(sdk.HeaderUserID, "1")
		if extra != "&anonymous" {
			r.Header.Set(sdk.HeaderUser, "admin")
		}
		if extra != "&csrf" {
			r.Header.Set("X-Website-Files", "1")
		}
		w := httptest.NewRecorder()
		h.serve(w, r)
		if (w.Code == 200) != success {
			t.Fatalf("unexpected %s %s %d %.140s", op, p, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	tagFor := func(n string) string { f, e := os.Stat(filepath.Join(dir, n)); require(e); return "&tag=" + tag(f) }
	call("list", "", "", "", true)
	call("versions", "", "", "", true)
	checkZip := func() {
		t.Helper()
		b := call("zip", "", "", "", true)
		z, err := zip.NewReader(strings.NewReader(b), int64(len(b)))
		require(err)
		if len(z.File) != 1 || z.File[0].Name != "index.html" {
			t.Fatal("unexpected public archive")
		}
		in, err := z.File[0].Open()
		require(err)
		defer in.Close()
		data, err := io.ReadAll(in)
		require(err)
		if string(data) != "original" {
			t.Fatal("bad download")
		}
	}
	checkZip()
	call("backup-download", "", "&name=20261124-153012.845.zip", "", false)
	call("publish", "", "&confirm=wrong", zipped("index.html", "bad"), false)
	if _, err := os.Stat(filepath.Join(root, private)); !os.IsNotExist(err) {
		t.Fatal("unexpected backup directory")
	}
	// Even an inaccessible workspace must not prevent a streamed download.
	require(os.WriteFile(filepath.Join(root, private), []byte("blocked"), 0600))
	checkZip()
	call("upload", "new.txt", "", "never public", false)
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("public fallback")
	}
	require(os.Remove(filepath.Join(root, private)))
	require(os.Mkdir(filepath.Join(root, private), 0700))
	unrelated := filepath.Join(root, private, "unrelated.zip")
	require(os.WriteFile(unrelated, []byte("private"), 0600))
	if bytes.Contains([]byte(call("versions", "", "", "", true)), []byte("unrelated")) {
		t.Fatal("unrelated item listed")
	}
	call("backup-download", "", "&name=unrelated.zip", "", false)
	call("backup-remove", "", "&name=unrelated.zip&confirm=test"+tagFor("../"+private+"/unrelated.zip"), "", false)
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatal(err)
	}
	call("list", "", "&anonymous", "", false)
	other := httptest.NewRequest("GET", "/list?site=other.example.com", nil)
	other.Header.Set(sdk.HeaderUserID, "1")
	other.Header.Set(sdk.HeaderUser, "admin")
	denied := httptest.NewRecorder()
	h.serve(denied, other)
	if denied.Code != 403 {
		t.Fatal("unknown site")
	}
	call("mkdir", "abc", "&csrf", "", false)
	for _, p := range []string{"../outside", "C:/outside", "..\\bad", "//server", "./x", ".hidden", "file:stream", "NUL", "COM1.txt", "x./a", "PROGRA~1", "x/../b"} {
		call("upload", p, "", "", false)
	}
	require(os.Link(secret, filepath.Join(dir, "link")))
	call("zip", "", "", "", false)
	call("download", "link", "", "", false)
	call("edit", "link", tagFor("link"), "oops", false)
	require(os.Remove(filepath.Join(dir, "link")))
	call("remove", "index.html", tagFor("index.html"), "", false)
	call("edit", "index.html", tagFor("index.html"), " ", false)
	call("mkdir", "文档", "", "", true)
	p := "文档/a.txt"
	call("upload", p, "", "original", true)
	call("upload", p, "", "duplicate", false)
	call("edit", p, "&tag=wrong", "bad", false)
	call("edit", p, tagFor(p), "changed", true)
	if call("download", p, "", "", true) != "changed" {
		t.Fatal("read")
	}
	call("rename", p, tagFor(p)+"&name=../oops", "", false)
	call("rename", p, tagFor(p)+"&name=b.txt", "", true)
	call("remove", "文档/b.txt", tagFor("文档/b.txt"), "", true)
	call("remove", "文档", tagFor("文档"), "", true)
	call("upload", "file.zip", "", zipped("path/sub.txt", "ok"), true)
	call("unzip", "file.zip", "&name=extract", "", true)
	call("unzip", "file.zip", "&name=extract", "", false)
	if call("download", "extract/path/sub.txt", "", "", true) != "ok" {
		t.Fatal("unpack")
	}
	call("zip", "", "", "", true)
	call("versions", "", "", "", true)
	var version string
	require(json.Unmarshal([]byte(call("backup", "", "", "", true)), &version))
	call("backup-download", "", "&name="+version, "", true)
	call("publish", "", "&confirm=test", zipped("../outside", "bad"), false)
	call("publish", "", "&confirm=test", zipped("missing", "bad"), false)
	call("publish", "", "&confirm=wrong", zipped("index.html", "bad"), false)
	// A file in the package collides with an existing directory after a write.
	var conflictZip bytes.Buffer
	zw := zip.NewWriter(&conflictZip)
	for _, name := range []string{"a-new.txt", "extract", "index.html"} {
		entry, err := zw.Create(name)
		require(err)
		_, err = entry.Write([]byte("new"))
		require(err)
	}
	require(zw.Close())
	failure := call("publish", "", "&confirm=test", conflictZip.String(), false)
	if !bytes.Contains([]byte(failure), []byte("已恢复原版本")) {
		t.Fatalf("rollback: %s", failure)
	}
	call("download", "a-new.txt", "", "", false)
	if call("download", "index.html", "", "", true) != "original" {
		t.Fatal("incomplete rollback")
	}
	call("publish", "", "&confirm=test", zipped("index.html", "new"), true)
	if call("download", "index.html", "", "", true) != "new" {
		t.Fatal("publish")
	}
	call("restore", "", "&name="+version+"&confirm=test", "", true)
	if call("download", "index.html", "", "", true) != "original" || call("download", "extract/path/sub.txt", "", "", true) != "ok" {
		t.Fatal("restore")
	}
	backupQuery := "&name=" + version + tagFor("../"+private+"/"+version)
	call("backup-remove", "", backupQuery, "", false)
	call("backup-remove", "", backupQuery+"&confirm=test", "", true)
	call("backup-download", "", "&name="+version, "", false)
	b, e := os.ReadFile(secret)
	require(e)
	if string(b) != "outside" {
		t.Fatal("escape")
	}
	files, err := os.ReadDir(filepath.Join(root, private))
	require(err)
	for _, file := range files {
		if file.Name() != "unrelated.zip" && !versionName(file.Name()) {
			t.Fatal("leftover staging entry", file.Name())
		}
	}
}

type interruptedBody struct{ check func() }

func (b interruptedBody) Read(p []byte) (int, error) {
	b.check()
	return copy(p, "unfinished"), io.ErrUnexpectedEOF
}

func TestUploadStaysPrivate(t *testing.T) {
	base := t.TempDir()
	live := filepath.Join(base, "public")
	require(os.Mkdir(live, 0755))
	h := handler{allowed: map[identity][]string{{"42", "operator"}: {"test"}}, sites: map[string]website{"test": {base, "public"}}}
	seen := false
	body := interruptedBody{func() {
		seen = true
		files, err := os.ReadDir(live)
		require(err)
		if len(files) != 0 {
			t.Fatal("partial file in document root")
		}
		staged, err := os.ReadDir(filepath.Join(base, private))
		require(err)
		if len(staged) != 1 || !strings.HasPrefix(staged[0].Name(), ".upload-") {
			t.Fatal("not staged privately")
		}
	}}
	for _, identity := range [][2]string{{"", ""}, {"42", ""}, {"", "operator"}, {"42", "operator"}} {
		r := httptest.NewRequest("POST", "/upload?site=test&path=test.txt", body)
		r.Header.Set(sdk.HeaderUserID, identity[0])
		r.Header.Set(sdk.HeaderUser, identity[1])
		r.Header.Set("X-Website-Files", "1")
		w := httptest.NewRecorder()
		h.serve(w, r)
		if identity[0] == "" || identity[1] == "" {
			if w.Code != 403 || seen {
				t.Fatal("empty user header accepted")
			}
		} else if !seen || w.Code == 200 {
			t.Fatal("expected interrupted write")
		}
	}
	for _, d := range []string{live, filepath.Join(base, private)} {
		files, err := os.ReadDir(d)
		require(err)
		if len(files) != 0 {
			t.Fatal("abandoned upload", files)
		}
	}
}
