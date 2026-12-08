<!-- Parent: ../AGENTS.md -->

# update

## Purpose
Replace the current `iroha` binary with the latest GitHub Release asset for this OS and CPU.

## Key Files
| File | Description |
|------|-------------|
| `update.go` | Release JSON, archive name, sha256 check, tar extract, and atomic replace. `iroha update --check` stops before download |

## For AI Agents
- Archive names match GoReleaser: `iroha_<version>_<os>_<arch>.tar.gz` for linux/darwin and amd64/arm64. The tag keeps its `v`; the archive name does not.
- Download URLs are built from the tag and asset name. `checksums.txt` must contain the sha256 of that archive. A mismatch leaves the current binary in place.
- Redirects are limited to GitHub and `githubusercontent.com` hosts, plus the original request host so tests can use `httptest`.
- This does not call `go install`. A `dev` build is not treated as up to date.

### Testing Requirements
- `go test -race ./pkg/update/`
- Tests use an `httptest` server and a fixture archive. They do not call the public GitHub API.
