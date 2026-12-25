package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// A test-only SID models the separate web reader. Keep its grants out of
// the private workspace and retain a protected ACL when overwriting a file.
const readerSID = "S-1-5-21-11223344-55667788-99001122-4321"

func fixtureAccess(name, extra string) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	require(err)
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")" + extra)
	require(err)
	dacl, _, err := sd.DACL()
	require(err)
	require(windows.SetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil))
}

func TestStagedDirectoryAccess(t *testing.T) {
	base := t.TempDir()
	require(os.Mkdir(filepath.Join(base, "www"), 0755))
	fixtureAccess(filepath.Join(base, "www"), "(A;OICI;0x1200a9;;;"+readerSID+")")
	require(os.Mkdir(filepath.Join(base, private), 0700))
	fixtureAccess(filepath.Join(base, private), "")
	root, err := os.OpenRoot(base)
	require(err)
	defer root.Close()
	live := sub(root, "www")
	defer live.Close()
	w := openWorkspace(root, live, "www")
	defer w.store.Close()
	before := fileAccess(w.store, ".").String()
	require(w.store.WriteFile("snapshot.zip", []byte("zip"), 0600))
	require(live.WriteFile("expected", []byte("normal file"), 0644))
	want := fileAccess(live, "expected").String()
	if !strings.Contains(want, readerSID) {
		t.Fatal("missing reader on control file")
	}
	w.put("upload", strings.NewReader("uploaded"), false, 100)
	require(w.store.MkdirAll(".stage-test/sub", 0755))
	require(w.store.WriteFile(".stage-test/sub/test.txt", []byte("test"), 0644))
	w.commit(".stage-test", "new", false)
	for _, p := range []string{"upload", "new/sub/test.txt"} {
		if got := fileAccess(live, p).String(); got != want {
			t.Errorf("%s ACL %q want %q", p, got, want)
		}
	}
	for _, p := range []string{"new", "new/sub"} {
		if !strings.Contains(fileAccess(live, p).String(), readerSID) {
			t.Error("missing directory access", p)
		}
	}
	fixtureAccess(filepath.Join(base, "www", "upload"), "(A;;FR;;;"+readerSID+")")
	protected := fileAccess(live, "upload").String()
	w.put("upload", strings.NewReader("replacement"), true, 100)
	if got := fileAccess(live, "upload").String(); got != protected {
		t.Errorf("replaced ACL %q want %q", got, protected)
	}
	if fileAccess(w.store, ".").String() != before || strings.Contains(fileAccess(w.store, "snapshot.zip").String(), readerSID) {
		t.Fatal("private access changed")
	}
}

func TestNoAccessChangeThroughHardlink(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	require(err)
	defer root.Close()
	require(root.WriteFile("backup.zip", []byte("backup"), 0600))
	require(root.Link("backup.zip", ".upload-test"))
	before := fileAccess(root, "backup.zip").String()
	defer func() {
		if recover() != invalid {
			t.Fatal("unexpected acceptance of a linked staged file")
		}
		if fileAccess(root, "backup.zip").String() != before {
			t.Fatal("backup DACL changed")
		}
	}()
	setStagedAccess(root, ".upload-test", fileAccess(root, "."))
}
