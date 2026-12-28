package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

// Keep each request below the panel's 10 MiB request limit. All requests run
// under handler.mu. Only the last, verified request may enter upload/publish.
const partSize = 4 << 20

type transfer struct {
	owner                identity
	op, path, id, digest string
	total, next          int64
	store                *os.Root
	file                 *os.File
	expiry               *time.Timer
}

func (t *transfer) close() {
	if t.expiry != nil {
		t.expiry.Stop()
	}
	if t.file != nil {
		t.file.Close()
		t.store.Remove(".transfer-" + t.id)
	}
	t.store.Close()
}

func (h *handler) receivePart(w http.ResponseWriter, req *http.Request, parent *os.Root, op, p string, actor identity) *transfer {
	q := req.URL.Query()
	site := q.Get("site")
	total, e := strconv.ParseInt(q.Get("total"), 10, 64)
	check(e == nil && total > partSize && total <= maxFile, tooLarge)
	offset, e := strconv.ParseInt(q.Get("offset"), 10, 64)
	check(e == nil && offset >= 0 && offset < total && offset%partSize == 0, invalid)
	digest := req.Header.Get("X-Upload-SHA256")
	_, e = hex.DecodeString(digest)
	check(e == nil && len(digest) == sha256.Size*2, invalid)
	id := req.Header.Get("X-Upload-ID")
	t := h.transfers[site]
	if t != nil && t.owner != actor {
		http.Error(w, "该站点有其他管理员正在上传，请稍后再试", http.StatusConflict)
		return nil
	}
	if offset == 0 {
		check(id == "", invalid)
		if h.transfers == nil {
			h.transfers = make(map[string]*transfer)
		}
		// One bounded private staging file per site. A new first part supersedes
		// an interrupted upload. Never derive its filename from a client string.
		if t != nil {
			delete(h.transfers, site)
			t.close()
		}
		makeDirPrivate(parent)
		t = &transfer{owner: actor, op: op, path: p, id: rand.Text(), digest: digest, total: total, store: sub(parent, private)}
		t.file, e = t.store.OpenFile(".transfer-"+t.id, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e != nil {
			t.close()
			require(e)
		}
		t.expiry = time.AfterFunc(4*time.Minute, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.transfers[site] == t {
				delete(h.transfers, site)
				t.close()
			}
		})
	} else {
		check(t != nil && t.id == id && t.path == p && t.op == op && t.total == total && t.digest == digest && t.next == offset, "上传已过期或分片顺序错误，请重新上传")
		delete(h.transfers, site)
	}
	// On a failed write or digest mismatch discard the incomplete transfer.
	keep := false
	defer func() {
		if !keep {
			t.close()
		}
	}()
	want := min(int64(partSize), total-offset)
	n := copyLimited(t.file, req.Body, want)
	check(n == want, "分片不完整，请重新上传")
	t.next += n
	if t.next < total {
		send(w, map[string]any{"transfer": t.id, "next": t.next})
		h.transfers[site] = t
		keep = true
		return nil
	}
	t.expiry.Stop()
	_, e = t.file.Seek(0, io.SeekStart)
	require(e)
	sum := sha256.New()
	check(copyLimited(sum, t.file, total) == total && hex.EncodeToString(sum.Sum(nil)) == digest, "文件校验失败，请重新上传")
	_, e = t.file.Seek(0, io.SeekStart)
	require(e)
	keep = true
	return t
}
