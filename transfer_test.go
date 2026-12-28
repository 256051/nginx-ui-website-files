package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/nginxui/plugin-sdk-go"
)

func TestChunkedTransfer(t *testing.T) {
	base := t.TempDir()
	live := filepath.Join(base, "live")
	require(os.Mkdir(live, 0755))
	index := filepath.Join(live, "index.html")
	require(os.WriteFile(index, []byte("original"), 0644))
	h := handler{allowed: map[identity][]string{{"1", "admin"}: {"test"}, {"2", "second"}: {"test"}}, sites: map[string]website{"test": {base, "live"}}}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, item := range []struct {
		name string
		data []byte
	}{{"index.html", []byte("new release")}, {"assets/movie.dat", bytes.Repeat([]byte("x"), 10<<20)}} {
		f, e := z.CreateHeader(&zip.FileHeader{Name: item.name, Method: zip.Store})
		require(e)
		_, e = f.Write(item.data)
		require(e)
	}
	require(z.Close())
	data := buf.Bytes()
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	actor := identity{"1", "admin"}
	sendPart := func(op, id string, offset int, content []byte, status int) string {
		t.Helper()
		req := httptest.NewRequest("POST", fmt.Sprintf("/%s&site=test&offset=%d&total=%d", op, offset, len(data)), bytes.NewReader(content))
		req.Header.Set(sdk.HeaderUserID, actor.id)
		req.Header.Set(sdk.HeaderUser, actor.name)
		req.Header.Set("X-Website-Files", "1")
		req.Header.Set("X-Upload-ID", id)
		req.Header.Set("X-Upload-SHA256", digest)
		w := httptest.NewRecorder()
		h.serve(w, req)
		if w.Code != status {
			t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
		}
		if status == 200 && offset+len(content) < len(data) {
			var p struct {
				Transfer string
				Next     int
			}
			require(json.Unmarshal(w.Body.Bytes(), &p))
			if p.Next != offset+len(content) || p.Transfer == "" {
				t.Fatal("invalid acknowledgment")
			}
			return p.Transfer
		}
		return w.Body.String()
	}
	const publish = "publish-part?confirm=test"
	const upload = "upload-part?path=archive.zip"
	a, b, c := data[:partSize], data[partSize:2*partSize], data[2*partSize:]
	sendPart("publish-part?confirm=wrong", "", 0, a, 400)
	sendPart(publish, "", 0, a[:200], 400)
	id := sendPart(publish, "", 0, a, 200)
	actor = identity{"2", "second"}
	sendPart(publish, id, partSize, b, 409)
	sendPart(publish, "", 0, a, 409)
	actor = identity{"1", "admin"}
	sendPart(publish, id, 2*partSize, c, 400)
	sendPart(upload, id, partSize, b, 400)
	sendPart(publish, "wrong", partSize, b, 400)
	sendPart(publish, id, partSize, b, 200)
	bad := bytes.Clone(c)
	bad[0] ^= 1
	sendPart(publish, id, 2*partSize, bad, 400)
	if x, _ := os.ReadFile(index); string(x) != "original" {
		t.Fatal("incomplete upload modified live site")
	}
	if files, _ := os.ReadDir(filepath.Join(base, private)); len(files) != 0 {
		t.Fatal("stale parts or premature backup")
	}
	old := sendPart(publish, "", 0, a, 200)
	id = sendPart(publish, "", 0, a, 200)
	sendPart(publish, old, partSize, b, 400)
	sendPart(publish, id, partSize, b, 200)
	sendPart(publish, id, 2*partSize, c, 200)
	sendPart(publish, id, 2*partSize, c, 400)
	if x, _ := os.ReadFile(index); string(x) != "new release" {
		t.Fatal("publish failed")
	}
	id = sendPart(upload, "", 0, a, 200)
	if _, err := os.Stat(filepath.Join(live, "archive.zip")); !os.IsNotExist(err) {
		t.Fatal("partial upload exposed")
	}
	sendPart(upload, id, partSize, b, 200)
	sendPart(upload, id, 2*partSize, c, 200)
	if x, _ := os.ReadFile(filepath.Join(live, "archive.zip")); !bytes.Equal(x, data) {
		t.Fatal("uploaded content differs")
	}
	files, err := os.ReadDir(filepath.Join(base, private))
	require(err)
	if len(files) != 1 || !versionName(files[0].Name()) || len(h.transfers) != 0 {
		t.Fatal("expected one backup and no temporary files")
	}
}
