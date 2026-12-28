package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nginxui/plugin-sdk-go/protocol"
)

type testCatalog struct {
	enabled bool
	calls   int
	raw     string
}

func newTestCatalog(root string) *testCatalog {
	return &testCatalog{enabled: true, raw: fmt.Sprintf(`
 server {server_name new.example.com; root "%s"; set $private SECRET;}
 server {server_name hidden.example.com;root /unapproved/SECRET;}
 `, root)}
}
func (f *testCatalog) SitesList(context.Context) ([]protocol.HostSite, error) {
	f.calls++
	if !f.enabled {
		return nil, nil
	}
	return []protocol.HostSite{
		{Name: "new", Status: "enabled", ConfigFile: "sites-available/new"},
		{Name: "off", Status: "disabled", ConfigFile: "sites-available/off"},
		{Name: "bad", Status: "enabled", ConfigFile: "nginx.conf"},
		{Name: "../outside", Status: "enabled", ConfigFile: "sites-available/../outside"},
	}, nil
}
func (f *testCatalog) NginxConfigGet(_ context.Context, file string) (string, error) {
	if file != "sites-available/new" {
		panic(file)
	}
	return f.raw, nil
}

func TestStaticMappings(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	a, b := dir+"/site one/public", dir+"/site-two/public"
	raw := fmt.Sprintf(`
 # server { root /ignore; server_name bad.example.com; }
 server { listen 80; server_name plain.example.com www.example.com;
 location ^~ /.well-known/acme-challenge/ { root '%[1]s'; }
 location / {return 301 https://plain.example.com$request_uri;} }
 server {
  server_name PLAIN.example.com. "alias.example.com" *.example.com _ 127.0.0.1 ~^foo;
  root "%[1]s/";
  rewrite ^/news/old/?$ /news/new permanent;
  rewrite ^/(about|products/[a-z0-9-]+|help(?:/[a-z0-9-]+)*)/?$ /$1/index.html last;
  add_header X-Text "abc; # } {";
  location /api { proxy_pass http://backend; }
  location = / {try_files /index.html =404;}
  location / { try_files $uri $uri/ ${uri}.html =404; }
 }
 server { server_name two.example.com; root "%[1]s"; location ^~ / {root "%[2]s";} }
 server { server_name two.example.com; root "%[1]s"; }
 server { server_name www.example.com; root "%[1]s"; return 301 https://plain.example.com; }
 server { server_name www.example.com; root "%[1]s"; rewrite ^/(.*)$ https://plain.example.com/$1 permanent; }
 server { server_name www.example.com; root "%[1]s"; location / {rewrite ^/ https://plain.example.com permanent;} }
 server { server_name www.example.com; root "%[1]s"; location = / {return 301 https://plain.example.com;} }
 server { server_name www.example.com; root "%[1]s"; rewrite ^/(?!api) /app last; }
 server { server_name proxy.example.com; root "%[1]s"; location / { proxy_pass http://backend; } }
 server { server_name alias-only.example.com; location / { alias "%[1]s"; } }
 server { server_name no.example.com; root /srv/$host; }
 server { server_name no.example.com; root ../site; }
 server { server_name no.example.com; root "%[1]s"; include other.conf; }
 server { server_name no.example.com; location /special { root "%[1]s"; } }
 `, a, b)
	want := []siteConfig{{"plain.example.com", a}, {"alias.example.com", a}, {"two.example.com", b}, {"two.example.com", a}}
	if got := staticMappings(raw); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if len(staticMappings(raw+"server {")) != 0 {
		t.Fatal("accepted incomplete input")
	}
	f := newTestCatalog(a)
	f.raw = raw + raw
	h := handler{catalog: f, policy: &managementPolicy{Roots: []string{b}}}
	got := h.discover(context.Background())
	if len(got.Sites) != 1 || got.Sites[0].siteConfig != want[2] {
		t.Fatalf("wrong filter %v", got)
	}
}
