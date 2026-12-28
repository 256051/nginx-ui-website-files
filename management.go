package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// This file is provisioned by the server operator. No HTTP method can write it.
type managementPolicy struct {
	ID       string   `json:"user_id"`
	Name     string   `json:"username"`
	Roots    []string `json:"allowed_roots"`
	revision string
}

const historyDir = "access-history"
const historyLimit = 30

var snapshotName = regexp.MustCompile(`^change-[0-9]{8}-[0-9]{6}\.[0-9]{9}-[A-Za-z0-9_-]+\.json$`)

const stale issue = "配置已变更，请重新加载后再操作"
const deniedPolicy issue = "必须保留超级管理员及其全部站点权限，目录仅可从服务器允许列表中选择"

func fingerprint(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func readPrivate(dir *os.Root, name string, limit int64) []byte {
	f := safeOpen(dir, name)
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	require(err)
	check(int64(len(b)) <= limit, tooLarge)
	return b
}

func loadPolicy(dir *os.Root, h *handler) *managementPolicy {
	if _, err := dir.Lstat("management.json"); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	b := readPrivate(dir, "management.json", 65536)
	p := &managementPolicy{revision: fingerprint(b)}
	strictJSON(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), p)
	p.validate(h)
	return p
}

func (p *managementPolicy) validate(h *handler) {
	check(len(h.allowed[identity{p.ID, p.Name}]) == len(h.sites), deniedPolicy)
	for _, s := range h.config.Sites {
		check(slices.Contains(p.Roots, s.Root), deniedPolicy)
	}
}
func (h *handler) canManage(a identity) bool {
	return h.policy != nil && a == (identity{h.policy.ID, h.policy.Name})
}

type change struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	By      string    `json:"by"`
	Action  string    `json:"action"`
	Changes []string  `json:"changes"`
}
type snapshot struct {
	Change change `json:"change"`
	Before []byte `json:"before"`
}
type editRequest struct {
	Revision string          `json:"revision"`
	Users    []administrator `json:"users,omitempty"`
	Sites    []siteConfig    `json:"sites,omitempty"`
	Restore  string          `json:"restore,omitempty"`
}

func historyNames(dir *os.Root) []string {
	if _, err := dir.Lstat(historyDir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	d := sub(dir, historyDir)
	defer d.Close()
	entries, err := fs.ReadDir(d.FS(), ".")
	require(err)
	var names []string
	for _, e := range entries {
		if snapshotName.MatchString(e.Name()) && e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	slices.Reverse(names)
	return names
}

func historyEntry(dir *os.Root, name string) snapshot {
	var snap snapshot
	strictJSON(readPrivate(dir, historyDir+"/"+name, 2<<20), &snap)
	check(name == "change-"+snap.Change.ID+".json", invalid)
	return snap
}

// Write and sync a private sibling before replacement. Failed writes leave
// the previous configuration in place. Nothing is staged in the web roots.
func replacePrivate(dir *os.Root, name string, b []byte) {
	tmp := "pending-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	require(err)
	defer dir.Remove(tmp)
	defer f.Close()
	_, err = f.Write(b)
	require(err)
	require(f.Sync())
	require(f.Close())
	require(dir.Rename(tmp, name))
}

func describeChanges(old, next configuration) []string {
	values := func(c configuration) map[string]string {
		m := map[string]string{}
		for _, s := range c.Sites {
			m["站点 "+s.Domain] = s.Root
		}
		for _, u := range c.Users {
			m["账号 "+u.Username+" (#"+u.UserID+")"] = strings.Join(u.Sites, "、")
		}
		return m
	}
	a, b := values(old), values(next)
	var out []string
	for key, from := range a {
		if to, ok := b[key]; !ok {
			out = append(out, "移除"+key+" · "+from)
		} else if from != to {
			out = append(out, key+" · "+from+" → "+to)
		}
	}
	for key, to := range b {
		if _, ok := a[key]; !ok {
			out = append(out, "新增"+key+" · "+to)
		}
	}
	slices.Sort(out)
	if len(out) == 0 {
		out = append(out, "调整显示顺序或配置格式")
	}
	return out
}

// Called with handler.mu held, including the authorization decision and swap.
func (h *handler) manage(w http.ResponseWriter, r *http.Request, a identity) {
	if !h.canManage(a) {
		http.Error(w, "仅限超级管理员", http.StatusForbidden)
		return
	}
	picker := r.URL.Path == "/management/sites" && r.Method == http.MethodGet
	check(r.URL.Path == "/management" || picker, invalid)
	dir, err := os.OpenRoot(h.data)
	require(err)
	defer dir.Close()
	old := readPrivate(dir, "sites.json", 65536)
	check(fingerprint(old) == h.revision && fingerprint(readPrivate(dir, "management.json", 65536)) == h.policy.revision, stale)
	if picker {
		send(w, h.discover(r.Context()))
		return
	}
	names := historyNames(dir)
	if r.Method == http.MethodGet {
		history := []change{}
		for _, name := range names[:min(len(names), historyLimit)] {
			history = append(history, historyEntry(dir, name).Change)
		}
		send(w, map[string]any{"policy": h.policy, "revision": h.revision, "users": h.config.Users, "sites": h.config.Sites, "history": history})
		return
	}
	check(r.Method == http.MethodPost && r.Header.Get("X-Website-Files") == "1", invalid)
	b, err := io.ReadAll(io.LimitReader(r.Body, 131073))
	require(err)
	check(len(b) <= 131072, tooLarge)
	var input editRequest
	strictJSON(b, &input)
	check(input.Revision == h.revision, stale)
	action := "保存授权"
	var raw []byte
	if input.Restore != "" {
		name := "change-" + input.Restore + ".json"
		check(input.Users == nil && input.Sites == nil && slices.Contains(names, name), invalid)
		snap := historyEntry(dir, name)
		raw = snap.Before
		action = "恢复至 " + snap.Change.At.Local().Format("2006-01-02 15:04:05") + " 变更前"
	} else {
		check(len(input.Users) > 0 && len(input.Sites) > 0, configError)
		for _, s := range input.Sites {
			check(slices.Contains(h.policy.Roots, s.Root), deniedPolicy)
		}
		var choices *siteChoices
		for _, s := range input.Sites {
			if slices.Contains(h.config.Sites, s) {
				continue
			}
			if choices == nil {
				choices = h.discover(r.Context())
			}
			check(slices.ContainsFunc(choices.Sites, func(c siteChoice) bool { return c.siteConfig == s }), "站点未启用、配置已变更或目录未获批准，请刷新站点列表")
		}
		raw, err = json.Marshal(configuration{Users: input.Users, Sites: input.Sites})
		require(err)
	}
	next := parseSites(h.data, raw)
	h.policy.validate(next)
	check(!bytes.Equal(raw, old), "配置没有变化")
	check(len(h.transfers) == 0, "有分片上传尚未结束，请等待上传完成或过期后重试")
	now := time.Now().UTC()
	entry := change{ID: now.Format("20060102-150405.000000000") + "-" + rand.Text(), At: now, By: a.name + " (#" + a.id + ")", Action: action, Changes: describeChanges(h.config, next.config)}
	saved, err := json.Marshal(snapshot{entry, old})
	require(err)
	check(len(saved) <= 2<<20, tooLarge)
	if _, err = dir.Lstat(historyDir); errors.Is(err, fs.ErrNotExist) {
		require(dir.Mkdir(historyDir, 0700))
	}
	history := sub(dir, historyDir)
	defer history.Close()
	file := "change-" + entry.ID + ".json"
	replacePrivate(history, file, saved)
	committed := false
	defer func() {
		if !committed {
			history.Remove(file)
		}
	}()
	check(fingerprint(readPrivate(dir, "sites.json", 65536)) == h.revision && fingerprint(readPrivate(dir, "management.json", 65536)) == h.policy.revision, stale)
	replacePrivate(dir, "sites.json", raw)
	committed = true
	h.allowed, h.sites, h.config, h.revision = next.allowed, next.sites, next.config, fingerprint(raw)
	for _, expired := range names[min(len(names), historyLimit-1):] {
		history.Remove(expired)
	}
	send(w, map[string]any{"revision": h.revision, "sites": h.allowed[a]})
}
