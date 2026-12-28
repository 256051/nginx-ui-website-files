package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func TestRootDecisions(t *testing.T) {
	parent := filepath.ToSlash(t.TempDir())
	base, data := parent+"/sites", parent+"/panel"
	a, b := base+"/one/public", base+"/two/public"
	for _, d := range []string{a, b, data, base + "/other/public", base + "/certs/private", base + "-bad/two/public"} {
		require(os.MkdirAll(d, 0755))
	}
	owner := administrator{"1", "owner", []string{"one.example.com"}}
	member := administrator{"2", "member", owner.Sites}
	encode := func(v any) []byte { raw, e := json.Marshal(v); require(e); return raw }
	write := func(name string, raw []byte) { require(os.WriteFile(data+"/"+name, raw, 0600)) }
	original := configuration{Users: []administrator{owner, member}, Sites: []siteConfig{{"one.example.com", a}}}
	policy := encode(managementPolicy{ID: "1", Name: "owner", Roots: []string{a}})
	write("management.json", policy)
	write("sites.json", encode(original))
	host := newTestCatalog(b)
	h := configuredHandler(data)
	h.catalog = host
	call := func(who administrator, method, path string, body any, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/management"+path, bytes.NewReader(encode(body)))
		r.Header.Set(sdk.HeaderUserID, who.UserID)
		r.Header.Set(sdk.HeaderUser, who.Username)
		r.Header.Set("X-Website-Files", "1")
		w := httptest.NewRecorder()
		h.serve(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w.Body.Bytes()
	}
	edit := editRequest{Revision: h.revision, Users: original.Users, Sites: original.Sites, Directories: &directoryRules{Approved: []string{a, b}}}
	call(owner, "GET", "/directories", nil, 400)
	call(owner, "POST", "", edit, 400)
	scope := encode(directoryScope{Base: base})
	write(scopeFile, scope)
	call(owner, "GET", "", nil, 400)
	h = configuredHandler(data)
	h.catalog = host
	call(member, "GET", "/directories", nil, 403)
	call(member, "POST", "", edit, 403)
	call(owner, "POST", "/directories", edit, 400)
	if host.calls != 0 {
		t.Fatal("unauthorized config read")
	}
	if bytes.Contains(call(owner, "GET", "/sites", nil, 200), []byte(b)) {
		t.Fatal("pending available as approved")
	}
	rows := call(owner, "GET", "/directories", nil, 200)
	if !bytes.Contains(rows, []byte(b)) || bytes.Contains(rows, []byte("SECRET")) {
		t.Fatalf("wrong choices %s", rows)
	}
	for _, root := range []string{base, base + "/two", base + "/two/public/nested", base + "-bad/two/public", base + "/certs/private", base + "/two/.website-files", base + "/two/../one", base + "/two/BACKUP", base + "/windows/system32", base + "/nginx-ui/conf", base + "/a/ssl", base + "/two/private.key", base + "/two/ABC~1", base + "/two/public:stream", data} {
		if h.policy.eligible(root) {
			t.Fatalf("unsafe root %s", root)
		}
		edit.Directories.Approved = []string{a, root}
		call(owner, "POST", "", edit, 400)
	}
	if e := os.Symlink(b, base+"/other/link"); e == nil && h.policy.eligible(base+"/other/link") {
		t.Fatal("symlink")
	}
	// Existing but not reported by the panel.
	edit.Directories.Approved = []string{a, base + "/other/public"}
	call(owner, "POST", "", edit, 400)
	edit.Directories.Approved = []string{a}
	edit.Directories.Rejected = []string{b}
	call(owner, "POST", "", edit, 200)
	call(owner, "POST", "", edit, 400)
	edit.Revision = h.revision
	edit.Directories.Rejected = nil
	edit.Directories.Approved = []string{a, b}
	edit.Sites = append(slices.Clone(original.Sites), siteConfig{"new.example.com", b})
	edit.Users = slices.Clone(original.Users)
	edit.Users[0].Sites = []string{"one.example.com", "new.example.com"}
	host.enabled = false
	call(owner, "POST", "", edit, 400)
	host.enabled = true
	call(owner, "POST", "", edit, 200)
	h = configuredHandler(data)
	if h == nil || !slices.Equal(h.policy.Roots, []string{a, b}) {
		t.Fatal("approval lost on restart")
	}
	h.catalog = host
	var view struct{ History []change }
	require(json.Unmarshal(call(owner, "GET", "", nil, 200), &view))
	if len(view.History) != 2 || view.History[0].By != "owner (#1)" || !slices.Contains(view.History[0].Changes, "批准目录 · "+b) {
		t.Fatal("missing directory audit")
	}
	edit.Revision = h.revision
	edit.Directories.Approved = []string{a}
	call(owner, "POST", "", edit, 400)
	edit.Sites, edit.Users = original.Sites, original.Users
	call(owner, "POST", "", edit, 400)
	call(owner, "POST", "", editRequest{Revision: h.revision, Restore: view.History[0].ID}, 200)
	if !slices.Equal(h.policy.Roots, []string{a}) || !slices.Equal(h.config.Directories.Rejected, []string{b}) {
		t.Fatal("restore lost rules")
	}
	edit.Revision = h.revision
	edit.Directories.Approved = []string{a, b}
	call(owner, "POST", "", edit, 200)
	edit.Revision = h.revision
	edit.Directories.Approved = []string{a}
	call(owner, "POST", "", edit, 200)
	if _, err := os.Stat(b); err != nil {
		t.Fatal("revocation deleted directory")
	}
	for name, want := range map[string][]byte{"management.json": policy, scopeFile: scope} {
		raw, err := os.ReadFile(data + "/" + name)
		if err != nil || !bytes.Equal(raw, want) {
			t.Fatal("modified server policy")
		}
	}
	write(scopeFile, append(scope, ' '))
	call(owner, "GET", "/directories", nil, 400)
}
