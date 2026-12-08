// Package update installs the latest GitHub Release binary for this OS and CPU.
// It checks checksums.txt from that release before replacing the current executable.
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultRepo is the GitHub repository that publishes iroha releases.
	DefaultRepo = "Planckbaka/iroha-code"
	// DefaultAPIBase is the GitHub API origin used to read the latest release.
	DefaultAPIBase = "https://api.github.com"
	// DefaultDownloadBase is the origin used to download release assets.
	DefaultDownloadBase = "https://github.com"

	binaryName      = "iroha"
	maxArchiveBytes = 100 << 20
	maxBinaryBytes  = 80 << 20
)

// Options controls a check or an install. Empty repo and URL fields use the defaults.
type Options struct {
	CurrentVersion string
	GOOS           string
	GOARCH         string
	TargetPath     string
	CheckOnly      bool
	Repo           string
	APIBase        string
	DownloadBase   string
	HTTPClient     *http.Client
	Stdout         io.Writer
	Stderr         io.Writer
}

// ParseArgs accepts `iroha update` and `iroha update --check`.
func ParseArgs(args []string) (checkOnly bool, err error) {
	switch {
	case len(args) == 0:
		return false, nil
	case len(args) == 1 && args[0] == "--check":
		return true, nil
	default:
		return false, errors.New("usage: iroha update [--check]")
	}
}

// AssetName is the GoReleaser archive name for a tag, OS, and architecture.
// The tag may include a leading v. The archive version does not.
func AssetName(tag, goos, goarch string) (string, error) {
	if err := checkPlatform(goos, goarch); err != nil {
		return "", err
	}
	ver := strings.TrimPrefix(strings.TrimSpace(tag), "v")
	if ver == "" {
		return "", errors.New("release tag is empty")
	}
	return fmt.Sprintf("iroha_%s_%s_%s.tar.gz", ver, goos, goarch), nil
}

// SameRelease reports whether current and tag name the same release.
// dev, empty, and other non-release strings are never the same as a tag.
func SameRelease(current, tag string) bool {
	cur := normalizeVersion(current)
	latest := normalizeVersion(tag)
	if cur == "" || cur == "dev" || latest == "" {
		return false
	}
	return cur == latest
}

// ParseChecksum finds the sha256 for assetName in a checksums.txt body.
func ParseChecksum(body, assetName string) (string, error) {
	assetName = path.Base(assetName)
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if path.Base(name) != assetName {
			continue
		}
		if len(sum) != sha256.Size*2 || !isHex(sum) {
			return "", fmt.Errorf("checksum for %s is not sha256", assetName)
		}
		return sum, nil
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", assetName)
}

// Run fetches the latest release. CheckOnly prints the result and does not download.
// Otherwise it verifies checksums.txt and replaces TargetPath.
func Run(ctx context.Context, opts Options) error {
	opts = opts.withDefaults()
	if err := checkPlatform(opts.GOOS, opts.GOARCH); err != nil {
		return err
	}
	doc, err := fetchLatest(ctx, opts)
	if err != nil {
		return err
	}
	current := displayVersion(opts.CurrentVersion)
	if SameRelease(opts.CurrentVersion, doc.TagName) {
		fmt.Fprintf(opts.Stdout, "current: %s\nlatest:  %s\nstatus:  up to date\n", current, doc.TagName)
		return nil
	}
	asset, err := AssetName(doc.TagName, opts.GOOS, opts.GOARCH)
	if err != nil {
		return err
	}
	if !releaseHas(doc, asset) {
		return fmt.Errorf("release %s has no %s; see https://github.com/%s/releases/tag/%s", doc.TagName, asset, opts.Repo, doc.TagName)
	}
	if !releaseHas(doc, "checksums.txt") {
		return fmt.Errorf("release %s has no checksums.txt", doc.TagName)
	}
	if opts.CheckOnly {
		fmt.Fprintf(opts.Stdout, "current: %s\nlatest:  %s\nasset:   %s\nstatus:  update available\n", current, doc.TagName, asset)
		return nil
	}
	if opts.TargetPath == "" {
		return errors.New("target path is empty")
	}
	fmt.Fprintf(opts.Stderr, "downloading %s\n", asset)

	archiveURL := opts.DownloadBase + "/" + opts.Repo + "/releases/download/" + doc.TagName + "/" + asset
	sumURL := opts.DownloadBase + "/" + opts.Repo + "/releases/download/" + doc.TagName + "/checksums.txt"
	archive, err := getBytes(ctx, opts, archiveURL, maxArchiveBytes)
	if err != nil {
		return err
	}
	sums, err := getBytes(ctx, opts, sumURL, 1<<20)
	if err != nil {
		return err
	}
	want, err := ParseChecksum(string(sums), asset)
	if err != nil {
		return err
	}
	got := sha256.Sum256(archive)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("checksum mismatch for %s", asset)
	}
	bin, err := extractBinary(archive)
	if err != nil {
		return err
	}
	if err := replaceFile(opts.TargetPath, bin); err != nil {
		return err
	}
	fmt.Fprintf(opts.Stdout, "updated %s to %s\npath: %s\n", binaryName, doc.TagName, opts.TargetPath)
	return nil
}

func (o Options) withDefaults() Options {
	if o.Repo == "" {
		o.Repo = DefaultRepo
	}
	if o.APIBase == "" {
		o.APIBase = DefaultAPIBase
	}
	if o.DownloadBase == "" {
		o.DownloadBase = DefaultDownloadBase
	}
	if o.HTTPClient == nil {
		o.HTTPClient = defaultClient()
	}
	if o.Stdout == nil {
		o.Stdout = io.Discard
	}
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	o.APIBase = strings.TrimRight(o.APIBase, "/")
	o.DownloadBase = strings.TrimRight(o.DownloadBase, "/")
	return o
}

func defaultClient() *http.Client {
	return &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if !allowedHost(req.URL.Host, via[0].URL.Host) {
				return fmt.Errorf("redirect host %q is not allowed", req.URL.Host)
			}
			return nil
		},
	}
}

func allowedHost(host, original string) bool {
	host = hostOnly(host)
	original = hostOnly(original)
	if host == original {
		return true
	}
	switch host {
	case "github.com", "api.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	}
	return strings.HasSuffix(host, ".githubusercontent.com")
}

func hostOnly(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport
	}
	return host
}

func checkPlatform(goos, goarch string) error {
	switch goos {
	case "linux", "darwin":
	default:
		return fmt.Errorf("unsupported OS %q; release binaries are linux and darwin (go install github.com/Planckbaka/iroha-code/cmd/iroha@latest)", goos)
	}
	switch goarch {
	case "amd64", "arm64":
	default:
		return fmt.Errorf("unsupported architecture %q; release binaries are amd64 and arm64 (go install github.com/Planckbaka/iroha-code/cmd/iroha@latest)", goarch)
	}
	return nil
}

func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, " \t("); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return strings.TrimPrefix(v, "v")
}

func displayVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "dev"
	}
	return v
}

type releaseDoc struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

func fetchLatest(ctx context.Context, opts Options) (releaseDoc, error) {
	url := opts.APIBase + "/repos/" + opts.Repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return releaseDoc{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "iroha-update")
	resp, err := opts.HTTPClient.Do(req)
	if err != nil {
		return releaseDoc{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return releaseDoc{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return releaseDoc{}, fmt.Errorf("GitHub releases returned %s", resp.Status)
	}
	var doc releaseDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return releaseDoc{}, fmt.Errorf("parse GitHub release: %w", err)
	}
	if strings.TrimSpace(doc.TagName) == "" {
		return releaseDoc{}, errors.New("GitHub release has no tag_name")
	}
	return doc, nil
}

func releaseHas(doc releaseDoc, name string) bool {
	for _, asset := range doc.Assets {
		if asset.Name == name {
			return true
		}
	}
	return false
}

func getBytes(ctx context.Context, opts Options, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "iroha-update")
	resp, err := opts.HTTPClient.Do(req)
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
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return data, nil
}

func extractBinary(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("read release archive: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read release archive: %w", err)
		}
		name := hdr.Name
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
			return nil, fmt.Errorf("archive path %q is not allowed", hdr.Name)
		}
		clean := path.Clean(name)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("archive path %q is not allowed", hdr.Name)
		}
		if hdr.FileInfo().IsDir() || path.Base(clean) != binaryName {
			continue
		}
		if hdr.Size > maxBinaryBytes {
			return nil, errors.New("iroha binary in the archive is too large")
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxBinaryBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > maxBinaryBytes || len(data) == 0 {
			return nil, errors.New("iroha binary in the archive is empty or too large")
		}
		return data, nil
	}
	return nil, errors.New("archive did not contain an iroha binary")
}

func replaceFile(target string, data []byte) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".iroha-update-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	backup := target + ".bak"
	_ = os.Remove(backup)
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("backup current binary: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		if _, statErr := os.Stat(backup); statErr == nil {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("replace binary: %w", err)
	}
	success = true
	_ = os.Remove(backup)
	return nil
}

func isHex(s string) bool {
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		default:
			return false
		}
	}
	return true
}
