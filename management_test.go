package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func TestManagement(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "panel")
	require(os.Mkdir(data, 0700))
	domains := []string{"one.example.com", "two.example.com"}
	sites := []siteConfig{}
	var roots []string
	for _, domain := range append(slices.Clone(domains), "new.example.com") {
		root := filepath.Join(base, domain, "public")
		require(os.MkdirAll(root, 0755))
		require(os.WriteFile(filepath.Join(root, "index.html"), []byte("original"), 0644))
		roots = append(roots, filepath.ToSlash(root))
		sites = append(sites, siteConfig{domain, filepath.ToSlash(root)})
	}
	a := administrator{"1", "owner", domains}
	b := administrator{"2", "member", domains}
	stranger := administrator{"3", "new", nil}
	policy := managementPolicy{ID: "1", Name: "owner", Roots: roots}
	encode := func(v any) []byte { raw, e := json.Marshal(v); require(e); return raw }
	initial := encode(configuration{Users: []administrator{a, b}, Sites: sites[:2]})
	configFile := filepath.Join(data, "sites.json")
	policyFile := filepath.Join(data, "management.json")
	require(os.WriteFile(configFile, initial, 0600))
	h := configuredHandler(data)
	call := func(user administrator, method, endpoint string, body any, postHeader bool, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, endpoint, bytes.NewReader(encode(body)))
		req.Header.Set(sdk.HeaderUserID, user.UserID)
		req.Header.Set(sdk.HeaderUser, user.Username)
		if postHeader {
			req.Header.Set("X-Website-Files", "1")
		}
		w := httptest.NewRecorder()
		h.serve(w, req)
		if status != w.Code {
			t.Errorf("%s %s %s got %d, want %d: %s", user.Username, method, endpoint, w.Code, status, w.Body.String())
		}
		return w.Body.Bytes()
	}
	lookup := func(user administrator, ok bool) {
		t.Helper()
		var res struct {
			Manage bool
			Sites  []string
		}
		require(json.Unmarshal(call(user, "GET", "/session", nil, false, 200), &res))
		if ok != res.Manage || !slices.Equal(res.Sites, user.Sites) {
			t.Fatalf("session: %+v", res)
		}
	}
	lookup(a, false)
	call(a, "GET", "/management", nil, false, 403)
	require(os.WriteFile(policyFile, encode(policy), 0600))
	h = configuredHandler(data)
	catalog := newTestCatalog(roots[2])
	h.catalog = catalog
	lookup(a, true)
	lookup(b, false)
	call(b, "GET", "/management/sites", nil, false, 403)
	call(a, "POST", "/management/sites", nil, true, 400)
	if catalog.calls != 0 {
		t.Fatal("unexpected config read")
	}
	picker := call(a, "GET", "/management/sites", nil, false, 200)
	if !bytes.Contains(picker, []byte("new.example.com")) || bytes.Contains(picker, []byte("SECRET")) {
		t.Fatalf("picker %s", picker)
	}
	initialRev := h.revision
	edit := editRequest{Revision: initialRev, Users: []administrator{a, b}, Sites: sites[:2]}
	save := func(req editRequest, code int) { t.Helper(); call(a, "POST", "/management", req, true, code) }
	for _, user := range []administrator{b, stranger, {"1", "member", nil}, {"2", "owner", nil}} {
		call(user, "GET", "/management", nil, false, 403)
		call(user, "POST", "/management", edit, true, 403)
	}
	call(a, "POST", "/management", edit, false, 400)
	call(a, "DELETE", "/management", edit, true, 400)
	call(a, "POST", "/management", map[string]any{"revision": initialRev, "policy": policy}, true, 400)
	save(editRequest{Revision: initialRev, Users: []administrator{b}, Sites: sites[:2]}, 400)
	limited := a
	limited.Sites = domains[:1]
	save(editRequest{Revision: initialRev, Users: []administrator{limited, b}, Sites: sites[:2]}, 400)
	outside := filepath.Join(base, "unapproved", "public")
	require(os.MkdirAll(outside, 0755))
	bad := slices.Clone(sites[:2])
	bad[0].Root = filepath.ToSlash(outside)
	save(editRequest{Revision: initialRev, Users: edit.Users, Sites: bad}, 400)
	save(editRequest{Revision: initialRev, Restore: "../sites"}, 400)
	if _, e := os.Stat(filepath.Join(data, historyDir)); !os.IsNotExist(e) {
		t.Fatal("unauthorized change created a backup")
	}
	b.Sites = domains[1:]
	edit.Users = []administrator{a, b}
	h.transfers = map[string]*transfer{"test": {}}
	save(edit, 400)
	h.transfers = nil
	save(edit, 200)
	lookup(b, false)
	call(b, "GET", "/list?site="+domains[0], nil, false, 403)
	call(b, "POST", "/backup?site="+domains[0], nil, true, 403)
	save(edit, 400)
	h = configuredHandler(data)
	lookup(b, false)
	var view struct{ History []change }
	require(json.Unmarshal(call(a, "GET", "/management", nil, false, 200), &view))
	if len(view.History) != 1 || view.History[0].By != "owner (#1)" || len(view.History[0].Changes) == 0 {
		t.Fatal("missing audit entry")
	}
	first := view.History[0].ID
	expand := a
	expand.Sites = append(slices.Clone(domains), sites[2].Domain)
	stranger.Sites = expand.Sites[2:]
	h.catalog = catalog
	changed := slices.Clone(sites)
	changed[2].Domain = "forged.example.com"
	forged := expand
	forged.Sites = []string{domains[0], domains[1], changed[2].Domain}
	save(editRequest{Revision: h.revision, Users: []administrator{forged}, Sites: changed}, 400)
	catalog.enabled = false
	save(editRequest{Revision: h.revision, Users: []administrator{expand, stranger}, Sites: sites}, 400)
	catalog.enabled = true
	save(editRequest{Revision: h.revision, Users: []administrator{expand, stranger}, Sites: sites}, 200)
	lookup(stranger, false)
	call(b, "GET", "/sites", nil, false, 403)
	save(editRequest{Revision: h.revision, Restore: first}, 200)
	call(stranger, "GET", "/sites", nil, false, 403)
	raw, e := os.ReadFile(configFile)
	require(e)
	if !bytes.Equal(raw, initial) {
		t.Fatal("restore should preserve original bytes")
	}
	lookup(a, true)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for j := 0; j < 10; j++ {
				call(a, "GET", "/session", nil, false, 200)
			}
		})
	}
	for i := 0; i < 32; i++ {
		if i%2 == 0 {
			edit.Users = []administrator{a}
		} else {
			edit.Users = []administrator{a, b}
		}
		edit.Revision = h.revision
		save(edit, 200)
	}
	wg.Wait()
	require(json.Unmarshal(call(a, "GET", "/management", nil, false, 200), &view))
	if len(view.History) != historyLimit {
		t.Fatal("retention")
	}
	require(os.WriteFile(configFile, initial, 0600))
	save(editRequest{Revision: h.revision, Restore: view.History[0].ID}, 400)
	h = configuredHandler(data)
	require(os.WriteFile(policyFile, append(encode(policy), ' '), 0600))
	save(editRequest{Revision: h.revision, Users: []administrator{a}, Sites: sites[:2]}, 400)
	for _, root := range roots {
		content, e := os.ReadFile(filepath.Join(root, "index.html"))
		require(e)
		if string(content) != "original" {
			t.Fatal("grant changed site contents")
		}
	}
}
