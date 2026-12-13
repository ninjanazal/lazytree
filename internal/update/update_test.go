package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		cur, latest string
		want        bool
	}{
		{"1.0.0", "v1.0.1", true},
		{"v1.0.0", "v1.1.0", true},
		{"1.9.0", "v1.10.0", true},
		{"1.0.0", "v2.0.0", true},
		{"1.0.0", "v1.0.0", false},
		{"1.1.0", "v1.0.9", false},
		{"dev", "v9.9.9", false},
		{"1.0.0", "v1.1.0-rc1", false},
		{"", "v1.0.0", false},
		{"1.0", "v1.0.1", false},
	}
	for _, c := range cases {
		if got := IsNewer(c.cur, c.latest); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.cur, c.latest, got, c.want)
		}
	}
}

func tarGz(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// release serves an archive and a checksums file; sumOverride replaces the
// real digest to simulate a tampered download.
func release(t *testing.T, archive []byte, sumOverride string) (Release, *httptest.Server) {
	t.Helper()
	name := ArchiveName("v1.2.0", "linux", "amd64")
	sum := sumOverride
	if sum == "" {
		h := sha256.Sum256(archive)
		sum = hex.EncodeToString(h[:])
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/archive", func(w http.ResponseWriter, r *http.Request) { w.Write(archive) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, "%s  %s\n", sum, name) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return Release{Tag: "v1.2.0", Assets: []Asset{
		{Name: name, URL: srv.URL + "/archive"},
		{Name: "checksums.txt", URL: srv.URL + "/sums"},
	}}, srv
}

func TestApplyReplacesBinary(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "lazytree")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	rel, srv := release(t, tarGz(t, "lazytree", []byte("new-binary")), "")
	if err := apply(context.Background(), srv.Client(), rel, "linux", "amd64", exe); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "new-binary" {
		t.Errorf("binary = %q, want new-binary", got)
	}
	if info, _ := os.Stat(exe); info.Mode().Perm()&0o111 == 0 {
		t.Errorf("replaced binary is not executable: %v", info.Mode())
	}
	if entries, _ := os.ReadDir(filepath.Dir(exe)); len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestApplyChecksumMismatchLeavesBinary(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "lazytree")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	rel, srv := release(t, tarGz(t, "lazytree", []byte("evil")), strings.Repeat("0", 64))
	err := apply(context.Background(), srv.Client(), rel, "linux", "amd64", exe)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v, want checksum mismatch", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Errorf("binary changed to %q despite bad checksum", got)
	}
}

func TestApplyRefusesWithoutChecksumsOrBinary(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "lazytree")
	os.WriteFile(exe, []byte("old"), 0o755)

	rel, srv := release(t, tarGz(t, "lazytree", []byte("new")), "")
	noSums := Release{Tag: rel.Tag, Assets: rel.Assets[:1]}
	if err := apply(context.Background(), srv.Client(), noSums, "linux", "amd64", exe); err == nil {
		t.Error("expected error when checksums.txt is missing")
	}

	rel, srv = release(t, tarGz(t, "other", []byte("new")), "")
	if err := apply(context.Background(), srv.Client(), rel, "linux", "amd64", exe); err == nil {
		t.Error("expected error when the archive has no lazytree file")
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Errorf("binary changed to %q", got)
	}
}

func TestLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"tag_name":"v1.2.3","assets":[{"name":"checksums.txt","browser_download_url":"http://x/c"}]}`)
	}))
	defer srv.Close()
	rel, err := Latest(context.Background(), srv.Client(), srv.URL, "o/r")
	if err != nil || rel.Tag != "v1.2.3" || len(rel.Assets) != 1 {
		t.Fatalf("Latest = %+v, %v", rel, err)
	}
	if _, err := Latest(context.Background(), srv.Client(), srv.URL, "o/missing"); err == nil {
		t.Error("expected error for 404")
	}
}
