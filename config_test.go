package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func TestConfiguration(t *testing.T) {
	tmp := t.TempDir()
	data := filepath.Join(tmp, "data")
	require(os.Mkdir(data, 0700))
	name := filepath.Join(data, "sites.json")
	file, e := os.ReadFile("testdata/legacy.json")
	require(e)
	body := strings.ReplaceAll(string(file), "D:/Sites", filepath.ToSlash(tmp))
	for _, d := range []string{"www", "docs"} {
		require(os.MkdirAll(filepath.Join(tmp, d, "public"), 0755))
	}
	query := func(h *handler, path, user, id string) (int, string) {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set(sdk.HeaderUser, user)
		r.Header.Set(sdk.HeaderUserID, id)
		w := httptest.NewRecorder()
		h.serve(w, r)
		return w.Code, w.Body.String()
	}
	if status, _ := query(configuredHandler(data), "/sites", "web-editor", "42"); status != 503 {
		t.Fatal("missing config")
	}
	for _, s := range []string{
		"{}",
		strings.Replace(body, "docs.example.com", "www.example.com", 1),
		strings.Replace(body, "docs/public", "www/public", 1),
		strings.Replace(body, "docs/public", "www/../docs/public", 1),
		strings.Replace(body, "www.example.com", "example.com/unsafe", 1),
		strings.Replace(body, "docs/public", "absent", 1),
		strings.Replace(body, "user_id", "wrong_field", 1),
		strings.Replace(body, "web-editor", " ", 1),
		strings.Replace(body, "42", "0", 1),
		strings.Replace(body, "{", `{"users":null,`, 1),
		strings.Replace(body, "{", `{"users":[],`, 1),
		strings.Replace(body, "docs/public", "data", 1),
		body + "{}",
	} {
		require(os.WriteFile(name, []byte(s), 0600))
		if configuredHandler(data) != nil {
			t.Fatal("bad config accepted", s)
		}
	}
	require(os.WriteFile(name, []byte(body), 0600))
	h := configuredHandler(data)
	if h == nil {
		t.Fatal("valid example rejected")
	}
	if status, _ := query(h, "/sites", "web-editor", "1"); status != 403 {
		t.Fatal("wrong ID")
	}
	if status, _ := query(h, "/sites", "other", "42"); status != 403 {
		t.Fatal("wrong username")
	}
	status, res := query(h, "/sites", "web-editor", "42")
	var names []string
	require(json.Unmarshal([]byte(res), &names))
	if status != 200 || strings.Join(names, ",") != "www.example.com,docs.example.com" {
		t.Fatal("domain list")
	}
	for _, s := range names {
		if status, _ := query(h, "/list?site="+s, "web-editor", "42"); status != 200 {
			t.Fatal("cannot list allowed site")
		}
	}
	if status, _ := query(h, "/list?site=unknown.example.com", "web-editor", "42"); status != 403 {
		t.Fatal("unexpected site")
	}
}
