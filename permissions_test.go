package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func TestSitePermissions(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "data")
	require(os.Mkdir(data, 0700))
	for _, dir := range []string{"www", "docs"} {
		require(os.MkdirAll(filepath.Join(base, dir, "public"), 0755))
	}
	file, prefix := "sites.example.json", "D:/Sites"
	if runtime.GOOS == "linux" {
		file, prefix = "sites.linux.example.json", "/srv/sites"
	}
	raw, err := os.ReadFile(file)
	require(err)
	cfg := strings.ReplaceAll(string(raw), prefix, filepath.ToSlash(base))
	load := func(body string) *handler {
		require(os.WriteFile(filepath.Join(data, "sites.json"), []byte(body), 0600))
		return configuredHandler(data)
	}
	h := load(cfg)
	if h == nil {
		t.Fatal("example config rejected")
	}
	first, second := identity{"42", "web-editor"}, identity{"57", "docs-editor"}
	const www = "www.example.com"
	const docs = "docs.example.com"
	both := []string{www, docs}
	query := func(actor identity, method, url string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, url, strings.NewReader("sample"))
		req.Header.Set(sdk.HeaderUserID, actor.id)
		req.Header.Set(sdk.HeaderUser, actor.name)
		req.Header.Set("X-Website-Files", "1")
		w := httptest.NewRecorder()
		h.serve(w, req)
		if w.Code != status {
			t.Fatalf("%s %s %s got %d, want %d: %s", actor.name, method, url, w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	expectSites := func(actor identity, want []string) {
		t.Helper()
		var got []string
		require(json.Unmarshal([]byte(query(actor, "GET", "/sites", 200)), &got))
		if !slices.Equal(got, want) {
			t.Fatalf("%v got %v, want %v", actor, got, want)
		}
	}
	expectSites(first, both)
	expectSites(second, []string{docs})
	for _, actor := range []identity{{"42", "docs-editor"}, {"57", "web-editor"}, {"58", "new-admin"}, {"", ""}, {"42", ""}, {"", "docs-editor"}} {
		query(actor, "GET", "/sites", 403)
		query(actor, "POST", "/upload?site="+docs+"&path=denied.txt", 403)
	}
	for _, op := range []string{"list", "download", "versions", "zip", "backup-download"} {
		query(second, "GET", "/"+op+"?site="+www, 403)
	}
	for _, op := range []string{"upload", "edit", "mkdir", "rename", "remove", "unzip", "publish", "backup", "restore", "backup-remove", "upload-part", "publish-part"} {
		query(second, "POST", "/"+op+"?site="+www+"&path=denied.txt&confirm="+www, 403)
	}
	query(second, "GET", "/list?site="+docs+"&site="+www, 403)
	query(second, "GET", "/list?site="+www+"&site="+docs, 403)
	for _, dir := range []string{"www", "docs"} {
		files, err := os.ReadDir(filepath.Join(base, dir, "public"))
		require(err)
		if len(files) != 0 {
			t.Fatal("denied write modified site")
		}
		if _, err := os.Stat(filepath.Join(base, dir, private)); !os.IsNotExist(err) {
			t.Fatal("denied request created storage")
		}
	}
	query(second, "POST", "/upload?site="+docs+"&path=test.txt", 200)
	if query(first, "GET", "/download?site="+docs+"&path=test.txt", 200) != "sample" {
		t.Fatal("shared site")
	}
	// Both accounts can also be granted the same two sites, in either order.
	h = load(strings.Replace(cfg, `["docs.example.com"]`, `["docs.example.com","www.example.com"]`, 1))
	for _, actor := range []identity{first, second} {
		expectSites(actor, both)
		for _, d := range both {
			query(actor, "GET", "/list?site="+d, 200)
			query(actor, "POST", "/upload?site="+d+"&path="+actor.id+".txt", 200)
		}
	}
	for _, bad := range []string{
		strings.Replace(cfg, `"users":`, `"user_id":"1","username":"legacy","users":`, 1),
		strings.Replace(cfg, `"users":`, `"users":null,"other":`, 1),
		strings.Replace(cfg, `"57"`, `"42"`, 1),
		strings.Replace(cfg, `"57"`, `"0"`, 1),
		strings.Replace(cfg, `"docs-editor"`, `"web-editor"`, 1),
		strings.Replace(cfg, `"docs-editor"`, `""`, 1),
		strings.Replace(cfg, `"docs-editor"`, `"docs-editor","all":true`, 1),
		strings.Replace(cfg, `"sites": ["docs.example.com"]`, `"sites":[]`, 1),
		strings.Replace(cfg, `["docs.example.com"]`, `["*"]`, 1),
		strings.Replace(cfg, `["docs.example.com"]`, `["docs.example.com","docs.example.com"]`, 1),
		strings.Replace(cfg, `["docs.example.com"]`, `["not-listed.example.com"]`, 1),
	} {
		if load(bad) != nil {
			t.Fatal("accepted invalid config", bad)
		}
	}
}
