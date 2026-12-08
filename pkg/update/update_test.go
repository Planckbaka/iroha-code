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
	"strings"
	"testing"
)

func TestAssetName(t *testing.T) {
	got, err := AssetName("v0.2.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if got != "iroha_0.2.0_linux_amd64.tar.gz" {
		t.Fatalf("asset = %q", got)
	}
	got, err = AssetName("0.2.0", "darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if got != "iroha_0.2.0_darwin_arm64.tar.gz" {
		t.Fatalf("asset = %q", got)
	}
	if _, err := AssetName("v0.2.0", "windows", "amd64"); err == nil {
		t.Fatal("windows should be rejected")
	}
	if _, err := AssetName("v0.2.0", "linux", "386"); err == nil {
		t.Fatal("386 should be rejected")
	}
}

func TestSameRelease(t *testing.T) {
	if !SameRelease("v0.1.0", "0.1.0") {
		t.Fatal("v prefix should not matter")
	}
	if SameRelease("dev", "v0.1.0") || SameRelease("", "v0.1.0") {
		t.Fatal("dev and empty are not a release")
	}
	if SameRelease("v0.1.0", "v0.2.0") {
		t.Fatal("different tags matched")
	}
}

func TestParseChecksum(t *testing.T) {
	body := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  iroha_0.2.0_linux_amd64.tar.gz\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb iroha_0.2.0_linux_arm64.tar.gz\n"
	sum, err := ParseChecksum(body, "iroha_0.2.0_linux_amd64.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if sum != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("sum = %s", sum)
	}
	if _, err := ParseChecksum(body, "missing.tar.gz"); err == nil {
		t.Fatal("missing asset should error")
	}
}

func TestRunCheckDoesNotDownloadArchive(t *testing.T) {
	var archiveHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Planckbaka/iroha-code/releases/latest":
			fmt.Fprint(w, `{"tag_name":"v0.2.0","assets":[{"name":"iroha_0.2.0_linux_amd64.tar.gz"},{"name":"checksums.txt"}]}`)
		default:
			archiveHits++
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var out bytes.Buffer
	err := Run(context.Background(), Options{
		CurrentVersion: "v0.2.0",
		GOOS:           "linux",
		GOARCH:         "amd64",
		TargetPath:     filepathJoin(t, "iroha"),
		CheckOnly:      true,
		Repo:           "Planckbaka/iroha-code",
		APIBase:        srv.URL,
		DownloadBase:   srv.URL,
		HTTPClient:     srv.Client(),
		Stdout:         &out,
		Stderr:         &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if archiveHits != 0 {
		t.Fatalf("check downloaded %d extra URLs", archiveHits)
	}
	text := out.String()
	if !strings.Contains(text, "v0.2.0") || !strings.Contains(strings.ToLower(text), "up to date") {
		t.Fatalf("check output = %q", text)
	}
}

func TestRunReplacesBinaryWhenChecksumMatches(t *testing.T) {
	payload := []byte("iroha-binary-v0.2.0")
	archive := gzipTar("iroha", payload)
	sum := sha256.Sum256(archive)
	sumHex := hex.EncodeToString(sum[:])
	asset := "iroha_0.2.0_linux_amd64.tar.gz"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Planckbaka/iroha-code/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.2.0","assets":[{"name":%q},{"name":"checksums.txt"}]}`, asset)
		case "/Planckbaka/iroha-code/releases/download/v0.2.0/" + asset:
			_, _ = w.Write(archive)
		case "/Planckbaka/iroha-code/releases/download/v0.2.0/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", sumHex, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	target := filepathJoin(t, "iroha")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		CurrentVersion: "dev",
		GOOS:           "linux",
		GOARCH:         "amd64",
		TargetPath:     target,
		Repo:           "Planckbaka/iroha-code",
		APIBase:        srv.URL,
		DownloadBase:   srv.URL,
		HTTPClient:     srv.Client(),
		Stdout:         &out,
		Stderr:         &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("binary = %q", got)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("mode = %v", info.Mode())
	}
	if !strings.Contains(out.String(), "v0.2.0") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestRunRejectsBadChecksum(t *testing.T) {
	payload := []byte("iroha-binary")
	archive := gzipTar("iroha", payload)
	asset := "iroha_0.2.0_linux_amd64.tar.gz"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Planckbaka/iroha-code/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.2.0","assets":[{"name":%q},{"name":"checksums.txt"}]}`, asset)
		case "/Planckbaka/iroha-code/releases/download/v0.2.0/" + asset:
			_, _ = w.Write(archive)
		case "/Planckbaka/iroha-code/releases/download/v0.2.0/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", strings.Repeat("ab", 32), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	target := filepathJoin(t, "iroha")
	if err := os.WriteFile(target, []byte("keep-me"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := Run(context.Background(), Options{
		CurrentVersion: "dev",
		GOOS:           "linux",
		GOARCH:         "amd64",
		TargetPath:     target,
		Repo:           "Planckbaka/iroha-code",
		APIBase:        srv.URL,
		DownloadBase:   srv.URL,
		HTTPClient:     srv.Client(),
		Stdout:         &bytes.Buffer{},
		Stderr:         &bytes.Buffer{},
	})
	if err == nil {
		t.Fatal("expected checksum error")
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "keep-me" {
		t.Fatalf("target changed to %q", got)
	}
}

func TestParseArgs(t *testing.T) {
	check, err := ParseArgs(nil)
	if err != nil || check {
		t.Fatalf("check=%v err=%v", check, err)
	}
	check, err = ParseArgs([]string{"--check"})
	if err != nil || !check {
		t.Fatalf("check=%v err=%v", check, err)
	}
	if _, err := ParseArgs([]string{"--force"}); err == nil {
		t.Fatal("unknown flag should error")
	}
}

func gzipTar(name string, payload []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(payload)),
	})
	_, _ = tw.Write(payload)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func filepathJoin(t *testing.T, name string) string {
	t.Helper()
	return t.TempDir() + "/" + name
}
