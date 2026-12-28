package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type administrator struct {
	UserID   string   `json:"user_id"`
	Username string   `json:"username"`
	Sites    []string `json:"sites"`
}

type siteConfig struct {
	Domain string `json:"domain"`
	Root   string `json:"root"`
}

type configuration struct {
	UserID   string          `json:"user_id,omitempty"`
	Username string          `json:"username,omitempty"`
	Users    []administrator `json:"users,omitempty"`
	Sites    []siteConfig    `json:"sites"`
}

// The old format grants its single account all configured sites. In the new
// format every account must name its sites, including any sites added later.
func (cfg configuration) permissions(domains []string, legacy bool) map[identity][]string {
	if legacy {
		cfg.Users = []administrator{{cfg.UserID, cfg.Username, domains}}
	}
	check(len(cfg.Users) > 0, configError)
	allowed := make(map[identity][]string)
	ids, names := map[string]bool{}, map[string]bool{}
	for _, user := range cfg.Users {
		id, name := user.UserID, user.Username
		check(uid.MatchString(id) && name != "" && strings.TrimSpace(name) == name, configError)
		check(!ids[id] && !names[name] && len(user.Sites) > 0, configError)
		ids[id], names[name] = true, true
		selected := map[string]bool{}
		for _, d := range user.Sites {
			check(!selected[d], configError)
			selected[d] = true
		}
		key := identity{id, name}
		for _, d := range domains {
			if selected[d] {
				allowed[key] = append(allowed[key], d)
				delete(selected, d)
			}
		}
		check(len(selected) == 0, configError)
	}
	return allowed
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var uid = regexp.MustCompile("^[1-9][0-9]*$")

const configError issue = "请检查插件数据目录下的 sites.json 及目录权限"

func overlaps(a, b string) bool {
	a = pathKey(filepath.Clean(a)) + string(filepath.Separator)
	b = pathKey(filepath.Clean(b)) + string(filepath.Separator)
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// Without an explicit server-side management policy, retain file-only access.
func configuredHandler(data string) (result *handler) {
	defer func() {
		if recover() != nil {
			result = nil
		}
	}()
	check(filepath.IsAbs(data), configError)
	dir, e := os.OpenRoot(data)
	require(e)
	defer dir.Close()
	b := readPrivate(dir, "sites.json", 65536)
	h := parseSites(data, b)
	h.data = data
	h.revision = fingerprint(b)
	h.policy = loadPolicy(dir, h)
	return h
}

func strictJSON(b []byte, target any) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	require(dec.Decode(target))
	check(dec.Decode(new(any)) == io.EOF, configError)
}

func parseSites(data string, b []byte) *handler {
	check(len(b) <= 65536, configError)
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	var cfg configuration
	strictJSON(b, &cfg)
	// Explicit null/empty users must never fall back to a legacy grant.
	var fields map[string]json.RawMessage
	require(json.Unmarshal(b, &fields))
	for k := range fields {
		check(k == "user_id" || k == "username" || k == "sites" || k == "users", configError)
	}
	_, multi := fields["users"]
	check(!multi || (fields["user_id"] == nil && fields["username"] == nil), configError)
	check(len(cfg.Sites) > 0, configError)
	h := &handler{sites: map[string]website{}}
	var domains []string
	for _, item := range cfg.Sites {
		d := item.Domain
		check(len(d) <= 253 && strings.Contains(d, "."), configError)
		for _, l := range strings.Split(d, ".") {
			check(label.MatchString(l), configError)
		}
		_, exists := h.sites[d]
		check(!exists, configError)
		root := siteRoot(filepath.ToSlash(item.Root))
		base := filepath.Dir(root)
		check(filepath.Dir(base) != base && !overlaps(data, base), configError)
		for _, s := range h.sites {
			check(!overlaps(base, s.base), configError)
		}
		for p := root; filepath.Dir(p) != p; p = filepath.Dir(p) {
			info, e := os.Lstat(p)
			require(e)
			trusted(info)
			check(info.IsDir(), configError)
		}
		h.sites[d] = website{base, filepath.Base(root)}
		domains = append(domains, d)
	}
	h.allowed = cfg.permissions(domains, !multi)
	if !multi {
		cfg.Users = []administrator{{cfg.UserID, cfg.Username, domains}}
		cfg.UserID, cfg.Username = "", ""
	}
	h.config = cfg
	return h
}
