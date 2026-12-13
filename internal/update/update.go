// Package update finds the latest lazytree release on GitHub and replaces the
// running binary with it. It has no UI dependency; the HTTP client and API
// base URL are parameters so tests can point it at httptest.
package update

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	// Repo is the GitHub repository that publishes releases.
	Repo = "ninjanazal/lazytree"
	// APIBase is the GitHub API root.
	APIBase = "https://api.github.com"

	binaryName   = "lazytree"
	checksumFile = "checksums.txt"
	// maxBinary bounds the extracted binary so a hostile archive can't fill the disk.
	maxBinary = 256 << 20
	// maxText bounds JSON / checksums downloads.
	maxText = 1 << 20
)

// Release is the part of a GitHub release this package needs.
type Release struct {
	Tag    string  `json:"tag_name"`
	Assets []Asset `json:"assets"`
}

// Asset is one downloadable file of a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Latest returns the latest non-prerelease release of repo ("owner/name").
func Latest(ctx context.Context, client *http.Client, apiBase, repo string) (Release, error) {
	var rel Release
	body, err := get(ctx, client, apiBase+"/repos/"+repo+"/releases/latest", maxText)
	if err != nil {
		return rel, fmt.Errorf("latest release: %w", err)
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return rel, fmt.Errorf("latest release: decode: %w", err)
	}
	if rel.Tag == "" {
		return rel, errors.New("latest release: no tag in response")
	}
	return rel, nil
}

// IsNewer reports whether latest is a strictly newer release than current.
// A leading "v" is ignored. Unparsable versions ("dev", pre-releases such as
// "1.2.0-rc1") never count as newer, nor does anything compare against them.
func IsNewer(current, latest string) bool {
	c, ok1 := ParseVersion(current)
	l, ok2 := ParseVersion(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range c {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// ParseVersion parses "X.Y.Z" or "vX.Y.Z"; ok is false for anything else
// ("dev", pre-releases).
func ParseVersion(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// ArchiveName is the release asset for a platform, matching .goreleaser.yaml.
func ArchiveName(tag, goos, goarch string) string {
	return fmt.Sprintf("lazytree_%s_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), goos, goarch)
}

// Supported reports whether release archives exist for the platform.
func Supported(goos, goarch string) bool {
	return goos == "linux" && (goarch == "amd64" || goarch == "arm64")
}

// Apply downloads rel's archive for the current platform, verifies it against
// the release's checksums.txt and atomically replaces the executable at
// exe. exe is left untouched on any error.
func Apply(ctx context.Context, client *http.Client, rel Release, exe string) error {
	if !Supported(runtime.GOOS, runtime.GOARCH) {
		return fmt.Errorf("no prebuilt release for %s/%s; update with: go install github.com/eurico-martins/lazytree/cmd/lazytree@latest", runtime.GOOS, runtime.GOARCH)
	}
	return apply(ctx, client, rel, runtime.GOOS, runtime.GOARCH, exe)
}

func apply(ctx context.Context, client *http.Client, rel Release, goos, goarch, exe string) error {
	name := ArchiveName(rel.Tag, goos, goarch)
	archiveURL, sumsURL := "", ""
	for _, a := range rel.Assets {
		switch a.Name {
		case name:
			archiveURL = a.URL
		case checksumFile:
			sumsURL = a.URL
		}
	}
	if archiveURL == "" {
		return fmt.Errorf("release %s has no asset %s", rel.Tag, name)
	}
	if sumsURL == "" {
		return fmt.Errorf("release %s has no %s; refusing to install unverified", rel.Tag, checksumFile)
	}

	sums, err := get(ctx, client, sumsURL, maxText)
	if err != nil {
		return fmt.Errorf("download %s: %w", checksumFile, err)
	}
	want, ok := checksumFor(sums, name)
	if !ok {
		return fmt.Errorf("%s has no entry for %s; refusing to install unverified", checksumFile, name)
	}
	archive, err := get(ctx, client, archiveURL, maxBinary)
	if err != nil {
		return fmt.Errorf("download %s: %w", name, err)
	}
	got := sha256.Sum256(archive)
	if !strings.EqualFold(hex.EncodeToString(got[:]), want) {
		return fmt.Errorf("checksum mismatch for %s; not installing", name)
	}
	bin, err := extract(archive)
	if err != nil {
		return fmt.Errorf("unpack %s: %w", name, err)
	}
	return replace(exe, bin)
}

// checksumFor finds name in a `sha256sum`-style file ("<hex>  <file>").
func checksumFor(sums []byte, name string) (string, bool) {
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0], true
		}
	}
	return "", false
}

// extract returns the contents of the `lazytree` file in a tar.gz.
func extract(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(strings.NewReader(string(archive)))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("no %s file in archive", binaryName)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || filepath.Base(h.Name) != binaryName {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxBinary+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxBinary {
			return nil, errors.New("binary in archive is too large")
		}
		return data, nil
	}
}

// replace writes data next to exe (so the rename stays on one filesystem) and
// renames it over exe. The running process keeps its old inode, so this is
// safe while lazytree is running.
func replace(exe string, data []byte) error {
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".lazytree-update-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("%s is not writable (try again with the permissions needed to write there): %w", dir, err)
		}
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("write %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("write %s: %w", tmpName, err)
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		cleanup()
		return fmt.Errorf("chmod %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, exe); err != nil {
		cleanup()
		return fmt.Errorf("replace %s: %w", exe, err)
	}
	return nil
}

func get(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "lazytree-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("GET %s: response too large", url)
	}
	return data, nil
}
