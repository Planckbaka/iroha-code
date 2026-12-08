package version

import "strings"
import "testing"

func TestStringIsNonEmptyForDevBuild(t *testing.T) {
	if strings.TrimSpace(String()) == "" {
		t.Fatal("version string is empty")
	}
}

func TestStringIncludesInjectedVersion(t *testing.T) {
	oldVersion, oldCommit := Version, Commit
	t.Cleanup(func() {
		Version = oldVersion
		Commit = oldCommit
	})
	Version = "v1.2.3"
	Commit = "abc123"
	got := String()
	if !strings.Contains(got, "v1.2.3") || !strings.Contains(got, "abc123") {
		t.Fatalf("String() = %q", got)
	}
}
