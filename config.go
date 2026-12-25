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

type configuration struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Sites    []struct {
		Domain string `json:"domain"`
		Root   string `json:"root"`
	} `json:"sites"`
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var uid = regexp.MustCompile("^[1-9][0-9]*$")

const configError issue = "请检查插件数据目录下的 sites.json 及目录权限"

func overlaps(a, b string) bool {
	a = strings.ToLower(filepath.Clean(a)) + "\\"
	b = strings.ToLower(filepath.Clean(b)) + "\\"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// Load once from the host's private data directory. Never derive roots from HTTP input.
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
	f := safeOpen(dir, "sites.json")
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	require(e)
	check(len(b) <= 65536, configError)
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
	dec.DisallowUnknownFields()
	var cfg configuration
	require(dec.Decode(&cfg))
	check(dec.Decode(new(any)) == io.EOF, configError)
	check(uid.MatchString(cfg.UserID) && strings.TrimSpace(cfg.Username) != "" && len(cfg.Sites) > 0, configError)
	h := &handler{userID: cfg.UserID, username: cfg.Username, sites: map[string]website{}}
	for _, item := range cfg.Sites {
		d := item.Domain
		check(len(d) <= 253 && strings.Contains(d, "."), configError)
		for _, l := range strings.Split(d, ".") {
			check(label.MatchString(l), configError)
		}
		_, exists := h.sites[d]
		check(!exists, configError)
		raw := filepath.ToSlash(item.Root)
		check(filepath.IsAbs(raw) && len(filepath.VolumeName(raw)) == 2 && len(raw) > 3 && raw[1:3] == ":/", configError)
		clean(raw[3:], false)
		root := filepath.Clean(raw)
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
		h.domains = append(h.domains, d)
	}
	return h
}
