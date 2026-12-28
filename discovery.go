package main

import (
	"context"
	"net/netip"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	sdk "github.com/nginxui/plugin-sdk-go"
	"github.com/nginxui/plugin-sdk-go/protocol"
)

type siteReader interface {
	SitesList(context.Context) ([]protocol.HostSite, error)
	NginxConfigGet(context.Context, string) (string, error)
}
type siteChoice struct {
	siteConfig
	Name string `json:"name"`
}
type siteChoices struct {
	Sites   []siteChoice `json:"sites"`
	Skipped int          `json:"skipped"`
}

func (h *handler) discover(parent context.Context) *siteChoices {
	return h.discoverSites(parent, false)
}

// Read only paths returned by the host. Only the owner-only directory
// picker may include pending roots, always inside the server's fixed scope.
func (h *handler) discoverSites(parent context.Context, pending bool) *siteChoices {
	const unavailable issue = "无法读取面板站点，请检查 sites.read 和 nginx.config.read 权限后重试"
	host := h.catalog
	if host == nil {
		client := sdk.HostFromContext(parent)
		check(client.Ready(), unavailable)
		host = client
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	entries, err := host.SitesList(ctx)
	check(err == nil, unavailable)
	result := &siteChoices{Sites: []siteChoice{}}
	seen := map[siteConfig]bool{}
	approved := map[string]string{}
	for _, root := range h.policy.Roots {
		approved[filepath.ToSlash(root)] = root
	}
	for _, entry := range entries {
		if entry.Status != "enabled" {
			continue
		}
		name := entry.Name
		if name == "" || name == "." || name == ".." || path.Base(name) != name || strings.ContainsAny(name, "\\:\x00") || entry.ConfigFile != "sites-available/"+name {
			result.Skipped++
			continue
		}
		raw, err := host.NginxConfigGet(ctx, entry.ConfigFile)
		check(ctx.Err() == nil, unavailable)
		if err != nil {
			result.Skipped++
			continue
		}
		pairs := staticMappings(raw)
		for _, pair := range pairs {
			root, ok := approved[pair.Root]
			if !ok && pending && h.policy.eligible(pair.Root) {
				root, ok = pair.Root, true
			}
			if !ok {
				continue
			}
			pair.Root = root
			if !seen[pair] {
				seen[pair] = true
				result.Sites = append(result.Sites, siteChoice{pair, name})
			}
		}
	}
	return result
}

// Only inspect literal server and location / directives. Unresolved variables,
// ambiguous routing and directives in other blocks cannot supply a root.
type nginxBlock struct {
	head       []string
	directives [][]string
	children   []*nginxBlock
}

func nginxBlocks(s string) *nginxBlock {
	if len(s) > 2<<20 {
		return nil
	}
	top := &nginxBlock{}
	stack := []*nginxBlock{top}
	var words []string
	var word strings.Builder
	var quote byte
	started := false
	flush := func() {
		if started {
			words = append(words, word.String())
			word.Reset()
			started = false
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			if i+1 == len(s) {
				return nil
			}
			// Never turn an escaped path into an approved literal by stripping bytes.
			started = true
			word.WriteString(s[i : i+2])
			i++
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
			continue
		}
		if c == '$' && i+1 < len(s) && s[i+1] == '{' {
			end := strings.IndexByte(s[i+2:], '}')
			if end < 0 {
				return nil
			}
			started = true
			word.WriteString(s[i : i+end+3])
			i += end + 2
			continue
		}
		current := stack[len(stack)-1]
		switch c {
		case '"', '\'':
			quote = c
			started = true
		case '#':
			if started {
				word.WriteByte(c)
				continue
			}
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case ' ', '\t', '\n', '\r':
			flush()
		case ';':
			flush()
			if len(words) == 0 {
				return nil
			}
			current.directives = append(current.directives, words)
			words = nil
		case '{':
			flush()
			if len(words) == 0 || len(stack) > 64 {
				return nil
			}
			next := &nginxBlock{head: words}
			words = nil
			current.children = append(current.children, next)
			stack = append(stack, next)
		case '}':
			if len(stack) == 1 || started || len(words) > 0 {
				return nil
			}
			stack = stack[:len(stack)-1]
		default:
			started = true
			word.WriteByte(c)
		}
	}
	if quote != 0 || started || len(words) > 0 || len(stack) != 1 {
		return nil
	}
	return top
}

func (b *nginxBlock) staticRoot(inherited string) (string, bool) {
	root := inherited
	own := false
	for _, d := range b.directives {
		switch d[0] {
		case "rewrite":
			// Path-specific redirects and pretty URLs can coexist with a
			// static home page. Skip ambiguous PCRE or rules affecting "/".
			if len(d) < 3 || len(d[1]) > 4096 || !strings.HasPrefix(d[1], "^/") {
				return "", false
			}
			re, err := regexp.Compile(d[1])
			if err != nil || re.MatchString("/") {
				return "", false
			}
		case "alias", "return", "include", "proxy_pass", "fastcgi_pass", "uwsgi_pass", "scgi_pass", "grpc_pass", "memcached_pass", "content_by_lua", "content_by_lua_file":
			return "", false
		case "root":
			if own || len(d) != 2 {
				return "", false
			}
			root = d[1]
			own = true
		}
	}
	for _, child := range b.children {
		if child.head[0] == "if" || child.head[0] == "content_by_lua_block" {
			return "", false
		}
	}
	return root, true
}

func staticMappings(raw string) []siteConfig {
	tree := nginxBlocks(strings.TrimPrefix(raw, "\uFEFF"))
	if tree == nil {
		return nil
	}
	var out []siteConfig
	for _, server := range tree.children {
		if len(server.head) != 1 || server.head[0] != "server" {
			continue
		}
		base, ok := server.staticRoot("")
		if !ok {
			continue
		}
		root := base
		var exact *nginxBlock
		for _, loc := range server.children {
			args := loc.head
			if len(args) < 2 || args[0] != "location" {
				continue
			}
			if len(args) == 3 && args[1] == "=" && args[2] == "/" {
				exact = loc
			}
			if len(args) == 2 && args[1] == "/" || len(args) == 3 && args[1] == "^~" && args[2] == "/" {
				root, ok = loc.staticRoot(base)
				if !ok {
					break
				}
			}
		}
		if exact != nil {
			if home, static := exact.staticRoot(base); !static || strings.TrimRight(home, "/") != strings.TrimRight(root, "/") {
				continue
			}
		}
		root = strings.TrimRight(root, "/")
		if !ok || !filepath.IsAbs(root) || strings.ContainsAny(root, "$\\\x00") || filepath.ToSlash(filepath.Clean(root)) != root {
			continue
		}
		for _, d := range server.directives {
			if d[0] != "server_name" {
				continue
			}
			for _, name := range d[1:] {
				domain := strings.ToLower(strings.TrimSuffix(name, "."))
				if _, err := netip.ParseAddr(domain); err == nil || len(domain) > 253 || !strings.Contains(domain, ".") {
					continue
				}
				valid := true
				for _, part := range strings.Split(domain, ".") {
					if !label.MatchString(part) {
						valid = false
						break
					}
				}
				if valid {
					out = append(out, siteConfig{domain, root})
				}
			}
		}
	}
	return out
}
