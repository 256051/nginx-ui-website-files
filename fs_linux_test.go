package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func TestLinuxFilesystem(t *testing.T) {
	tmp := t.TempDir()
	live := filepath.Join(tmp, "www/public")
	data := filepath.Join(tmp, "panel")
	require(os.MkdirAll(live, 0755))
	require(os.MkdirAll(data, 0700))
	require(os.MkdirAll(filepath.Join(tmp, "docs/public"), 0755))
	example, err := os.ReadFile("sites.linux.example.json")
	require(err)
	var c configuration
	require(json.Unmarshal(example, &c))
	for i := range c.Sites {
		rel, e := filepath.Rel("/srv/sites", c.Sites[i].Root)
		require(e)
		c.Sites[i].Root = filepath.Join(tmp, rel)
	}
	save := func() {
		b, e := json.Marshal(c)
		require(e)
		require(os.WriteFile(filepath.Join(data, "sites.json"), b, 0600))
	}
	save()
	h := configuredHandler(data)
	if h == nil {
		t.Fatal("Linux config rejected")
	}
	request := func(method, op string, success bool) string {
		t.Helper()
		r := httptest.NewRequest(method, "/"+op, nil)
		r.Header.Set(sdk.HeaderUserID, c.Users[0].UserID)
		r.Header.Set(sdk.HeaderUser, c.Users[0].Username)
		r.Header.Set("X-Website-Files", "1")
		w := httptest.NewRecorder()
		h.serve(w, r)
		if (w.Code == 200) != success {
			t.Fatalf("%s: status %d", op, w.Code)
		}
		return w.Body.String()
	}
	for _, name := range []string{"index.html", "A.txt", "a.txt"} {
		require(os.WriteFile(filepath.Join(live, name), []byte(name), 0644))
	}
	var version string
	require(json.Unmarshal([]byte(request("POST", "backup?site=www.example.com", true)), &version))
	store := filepath.Join(tmp, "www", private)
	for _, name := range []string{store, filepath.Join(store, version)} {
		st, e := os.Stat(name)
		require(e)
		if st.Mode().Perm()&0077 != 0 {
			t.Fatal("backup has excessive permissions")
		}
	}
	require(os.Remove(filepath.Join(live, "A.txt")))
	request("POST", "restore?site=www.example.com&confirm=www.example.com&name="+version, true)
	for _, name := range []string{"A.txt", "a.txt"} {
		if request("GET", "download?site=www.example.com&path="+name, true) != name {
			t.Fatal("mixed case")
		}
	}
	require(os.Symlink(data, filepath.Join(live, "other")))
	request("GET", "download?site=www.example.com&path=other/sites.json", false)
	request("POST", "upload?site=www.example.com&path=other/new.txt", false)
	if _, e := os.Stat(filepath.Join(data, "new.txt")); !os.IsNotExist(e) {
		t.Fatal("wrote outside site")
	}
	require(os.Symlink(live, filepath.Join(tmp, "www/link")))
	c.Sites[0].Root = filepath.Join(tmp, "www/link")
	save()
	if configuredHandler(data) != nil {
		t.Fatal("symlink root")
	}
}
