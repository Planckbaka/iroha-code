<!-- Parent: ../AGENTS.md -->

# version

## Purpose
Build version string printed by `iroha version` and `iroha --version`.

## Key Files
| File | Description |
|------|-------------|
| `version.go` | `Version`, `Commit`, and `Date`. `String()` joins them. Local builds keep `Version` as `dev` |

## For AI Agents
- GoReleaser sets the variables with `-X` in `.goreleaser.yml`. Do not hard-code a release tag in this package.
- `iroha update` compares `Version`, not `String()`, so a commit suffix does not hide a matching tag.

### Testing Requirements
- `go test ./pkg/version/`
