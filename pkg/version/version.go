// Package version reports the iroha build version.
//
// Release builds set the variables with -X, from .goreleaser.yml:
//
//	-X github.com/Planckbaka/iroha-code/pkg/version.Version=<tag>
//	-X github.com/Planckbaka/iroha-code/pkg/version.Commit=<commit>
//	-X github.com/Planckbaka/iroha-code/pkg/version.Date=<date>
//
// A plain `go build` or `go install` leaves Version as dev.
package version

import "strings"

// Version is the release tag, for example v0.1.0. Local builds stay "dev".
var Version = "dev"

// Commit is the git commit set by a release build. Local builds leave it empty.
var Commit = ""

// Date is the build time set by a release build. Local builds leave it empty.
var Date = ""

// String returns the version, and the commit when a release build recorded one.
func String() string {
	v := strings.TrimSpace(Version)
	if v == "" {
		v = "dev"
	}
	if c := strings.TrimSpace(Commit); c != "" {
		v += " (" + c + ")"
	}
	if d := strings.TrimSpace(Date); d != "" {
		v += " " + d
	}
	return v
}
