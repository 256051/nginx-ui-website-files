// Command packmode preserves the signed payload while assigning portable tar
// permissions to the files produced by nginx-ui plugin pack on Windows.
package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	if len(os.Args) != 4 {
		panic("usage: packmode plugin.json input.tar.gz output.tar.gz")
	}
	var plugin struct {
		Server struct{ Executables map[string]string }
	}
	b, err := os.ReadFile(os.Args[1])
	must(err)
	must(json.Unmarshal(b, &plugin))
	executables := map[string]bool{}
	for _, p := range plugin.Server.Executables {
		executables[p] = true
	}
	if len(executables) == 0 {
		panic("no executable declared")
	}
	in, err := os.Open(os.Args[2])
	must(err)
	defer in.Close()
	gz, err := gzip.NewReader(in)
	must(err)
	defer gz.Close()
	tr := tar.NewReader(gz)
	out, err := os.OpenFile(os.Args[3], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	must(err)
	defer out.Close()
	enc := gzip.NewWriter(out)
	tw := tar.NewWriter(enc)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		must(e)
		switch h.Typeflag {
		case tar.TypeDir:
			h.Mode = 0755
		case tar.TypeReg:
			h.Mode = 0644
			if executables[h.Name] {
				h.Mode = 0755
				delete(executables, h.Name)
			}
		default:
			panic(fmt.Sprintf("unexpected entry %q", h.Name))
		}
		must(tw.WriteHeader(h))
		_, e = io.Copy(tw, tr)
		must(e)
	}
	if len(executables) != 0 {
		panic("missing executable")
	}
	_, err = io.Copy(io.Discard, gz)
	must(err)
	must(tw.Close())
	must(enc.Close())
	must(out.Close())
}
