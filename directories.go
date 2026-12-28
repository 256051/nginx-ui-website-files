package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Only the operator can choose the dedicated parent of the per-site folders.
// Decisions live in sites.json so grants, roots and audit history roll back together.
type directoryScope struct {
	Base     string `json:"base"`
	revision string
}
type directoryRules struct {
	Approved []string `json:"approved"`
	Rejected []string `json:"rejected"`
}

const scopeFile = "directory-policy.json"
const unsafeDirectory issue = "只可审批服务器指定范围内的独立静态网站目录"
const unavailableDirectory issue = "站点未启用、根目录已变更或目录不安全，请刷新列表后重试"

func readScope(dir *os.Root) directoryScope {
	if _, err := dir.Lstat(scopeFile); errors.Is(err, fs.ErrNotExist) {
		return directoryScope{}
	}
	b := readPrivate(dir, scopeFile, 4096)
	s := directoryScope{revision: fingerprint(b)}
	strictJSON(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &s)
	base := siteRoot(s.Base)
	check(filepath.ToSlash(base) == s.Base && filepath.Dir(base) != base && !overlaps(dir.Name(), base), unsafeDirectory)
	verifyDirectory(base)
	return s
}

func verifyDirectory(root string) {
	for p := root; filepath.Dir(p) != p; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		require(err)
		trusted(info)
		check(info.IsDir(), configError)
	}
}

var reservedDirectory = regexp.MustCompile(`(?i)(^|[-_. ])(backup[s]?|bak|archive[s]?|keys?|certs?|certificates?|ssl|tls|pki|private|secrets?|credentials?|acme|letsencrypt|nginx|nginxui|panel|conf|config|plugins?|state|logs?|system32|windows|programdata|recovery|system|websites?-files)([-_. ]|$)`)

// Require exactly <base>/<site>/<document root>. Its parent owns the
// private backup folder. Never treat the base or a site parent as a web root.
func (s directoryScope) contains(raw string) bool {
	if s.Base == "" || !strings.HasPrefix(raw, s.Base+"/") || strings.ContainsAny(strings.TrimPrefix(raw, s.Base+"/"), "\\:$~") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(raw, s.Base+"/"), "/")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.TrimSpace(part) != part || reservedDirectory.MatchString(part) {
			return false
		}
	}
	return true
}

// A missing, inaccessible or linked candidate cannot break other entries.
func (p *managementPolicy) eligible(raw string) (ok bool) {
	if !p.scope.contains(raw) {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	root := siteRoot(raw)
	if filepath.ToSlash(root) != raw {
		return false
	}
	verifyDirectory(root)
	backup := filepath.Join(filepath.Dir(root), private)
	if _, err := os.Lstat(backup); !errors.Is(err, fs.ErrNotExist) {
		verifyDirectory(backup)
	}
	return true
}

func (p *managementPolicy) rules(c configuration) *directoryRules {
	if p.scope.Base == "" {
		return nil
	}
	if c.Directories != nil {
		return c.Directories
	}
	return &directoryRules{Approved: p.initial, Rejected: []string{}}
}

func (p *managementPolicy) applyRules(d *directoryRules) {
	p.Roots = p.initial
	if d == nil {
		if p.scope.Base == "" {
			return
		}
		d = &directoryRules{Approved: p.initial}
	}
	check(p.scope.Base != "" && len(d.Approved) > 0, unsafeDirectory)
	seen := map[string]bool{}
	for _, list := range [][]string{d.Approved, d.Rejected} {
		for _, root := range list {
			key := pathKey(root)
			check(!seen[key] && p.scope.contains(root) && filepath.ToSlash(siteRoot(root)) == root, unsafeDirectory)
			seen[key] = true
		}
	}
	parents := map[string]bool{}
	for _, root := range d.Approved {
		parent := pathKey(filepath.Dir(root))
		check(!parents[parent], "每个网站必须使用独立的备份父目录")
		parents[parent] = true
	}
	p.Roots = d.Approved
}

func (h *handler) validateDirectories(ctx context.Context, next configuration, restore bool) (*managementPolicy, []string) {
	p := *h.policy
	p.applyRules(next.Directories)
	var choices *siteChoices
	current := func() []siteChoice {
		if choices == nil {
			choices = h.discoverSites(ctx, p.scope.Base != "")
		}
		return choices.Sites
	}
	var changes []string
	old, newRules := h.policy.rules(h.config), p.rules(next)
	if newRules != nil {
		for _, op := range []struct {
			before, after  []string
			added, removed string
		}{
			{old.Approved, newRules.Approved, "批准目录", "移除目录"},
			{old.Rejected, newRules.Rejected, "拒绝目录", "撤销拒绝"},
		} {
			for _, root := range op.before {
				if !slices.Contains(op.after, root) {
					if !restore {
						check(!slices.ContainsFunc(h.config.Sites, func(s siteConfig) bool { return s.Root == root }), "目录正在使用，请先解除站点映射并保存")
					}
					changes = append(changes, op.removed+" · "+root)
				}
			}
			for _, root := range op.after {
				if !slices.Contains(op.before, root) {
					check(slices.ContainsFunc(current(), func(c siteChoice) bool { return c.Root == root }) && p.eligible(root), unavailableDirectory)
					changes = append(changes, op.added+" · "+root)
				}
			}
		}
	}
	for _, site := range next.Sites {
		check(slices.Contains(p.Roots, site.Root), deniedPolicy)
		if slices.Contains(h.config.Sites, site) {
			continue
		}
		if restore && slices.Contains(h.policy.Roots, site.Root) {
			continue
		}
		check(slices.ContainsFunc(current(), func(c siteChoice) bool { return c.siteConfig == site }), unavailableDirectory)
	}
	return &p, changes
}
