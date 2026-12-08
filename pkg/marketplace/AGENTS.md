<!-- Parent: ../AGENTS.md -->
<!-- Generated: 2026-12-08 | Updated: 2026-12-08 -->

# marketplace

## Purpose
Install and remove plugins and skills from a registry into the directories the agent already scans.

## Key Files
| File | Description |
|------|-------------|
| `registry.go` | Registry JSON (`schema_version` 1), id/kind/version checks, search |
| `install.go` | Fetch a local or same-origin HTTP registry, install, uninstall, lock file |
| `cli.go` | `iroha marketplace` subcommands and `iroha -h` usage text |

## For AI Agents
- User scope writes `~/.iroha/skills/<id>/` and `~/.iroha/plugins/<id>/`.
- Project scope writes `<project>/.iroha/skills/<id>/` and `<project>/.iroha/plugins/<id>/`.
- `SKILL.md` in those skill directories is copied into the system prompt by `SystemPromptBuilder.readSkills`. `plugin.json` is loaded on startup by `PluginManager` from `LoadAndStartPlugins`.
- The lock file is `<root>/.iroha/marketplace/installed.json`. Uninstall only removes paths recorded there.
- Default registry URL is `marketplace/registry.json` on `main`. Registry config is `~/.iroha/marketplace.json` or `IROHA_MARKETPLACE_REGISTRY`.
- Remote file URLs must stay on the registry origin. Redirects off that origin are rejected.

### Testing Requirements
- `go test -race ./pkg/marketplace/`
- Fixture registries live in the tests. The committed index is `marketplace/registry.json`.
