# CLAUDE.md

This file provides guidance to AI coding agents working in this repository.

> Always read `docs/specs/*.md` for the subsystem you touch. `AGENTS.md` is a thin cross-tool entry point that points here.

## Project Overview

Rootyard is a local project workspace built with Wails v2, Go, and Vue 3. It scans local workspaces, detects project types, stores project launch commands, starts/stops projects, shows logs, manages Docker/compose, provides file and Git tools, centrally manages project Git and Codex environments, exposes CLI/MCP controls, and self-updates from GitHub Releases.

## Required Commands

The system `go` is too old locally. Use the explicit Go binary for local Go commands:

```bash
export GO=/home/attson/sdk/go1.24.13/bin/go
$GO test ./...
$GO test -race ./internal/runner/
$GO test -race ./internal/projectenv/...
cd frontend && npm run build
node --test frontend/src/*.test.mjs frontend/src/composables/*.test.mjs frontend/src/components/fileExplorer/*.test.mjs
```

Wails build/dev on Ubuntu 24.04 must use WebKitGTK 4.1:

```bash
make dev
make build
wails build -tags webkit2_41
```

## Architecture

```text
main.go                 Wails entry, embedded frontend, Version/UpdateVerifyPublicKey ldflags
app.go                  Wails binding layer, module assembly, event bridge, 70 App methods
tray.go                 system tray, close-to-tray, running count, quit flow
updater.go              GitHub release self-update, mirrors, Ed25519 + SHA256 verification, 5 update methods
internal/
  cmdparse/             shell-like command line <-> command+args
  detector/             project type detection and suggested commands
  scanner/              workspace direct-child scan including worktrees
  store/                JSON config, path IDs, commands, groups
  runner/               process lifecycle, logs, login shell, process tree cleanup
  docker/               docker/compose CLI facade and parsers
  filetree/             project-scoped file browser, metadata, write, copy/move, trash, watch
  git/                  project branch status, branch list, checkout/create (local git CLI only)
  projectenv/           environment presets/rules, discovery, state, planning, adapter contracts
  projectenv/gitadapter Git identity/signing inspection and atomic local-config apply
  projectenv/codexadapter Worktree-local Codex TOML inspection and atomic minimal edits
frontend/src/           Vue3 app, custom UI components, theme tokens, file explorer
env_cli.go              offline `rootyard env` command surface
app_environments.go     Wails environment bindings and cancellable scan lifecycle
```

## Spec Index

| File | Content |
|------|---------|
| `docs/specs/ARCHITECTURE.md` | system overview and subsystem map |
| `docs/specs/DOMAIN_MODEL.md` | domain terms, aggregates, IDs, states |
| `docs/specs/RUNTIME_CONTRACTS.md` | detector/store/runner/docker/updater/filetree contracts |
| `docs/specs/ENVIRONMENT_TOOLS.md` | launch ENV snapshots, MCP resources, Claude/Antigravity/Codex native tool previews and recovery |
| `docs/specs/FRONTEND_STYLE.md` | UI structure, design tokens, interaction rules |
| `docs/specs/FILE_BROWSER.md` | file explorer security, editing, preview, watch behavior |
| `docs/specs/CONTAINER_FILES.md` | container directory browsing, text editing, native transfers and content-version conflicts |
| `docs/specs/SITE.md` | VitePress site, embedded app demo, mock data, screenshots, theme bridge |

## Coding Norms

- Prefer existing module boundaries and helper APIs. Do not move behavior across backend/frontend layers without a clear contract reason.
- Business logic changes in `internal/{runner,store,detector,cmdparse,scanner,docker,filetree,projectenv}` need focused tests.
- Frontend pure transformations belong in small `.js` modules with `node:test` coverage, not buried only in Vue templates.
- Regenerate Wails bindings after changing exported `App` method signatures: `$($GO env GOPATH)/bin/wails generate module`.
- Commit messages must not include `Co-Authored-By`.

## Must-Follow Rules

### Domain Terms

- Use these terms consistently: `Project`, `LaunchCommand`, `LaunchGroup`, `Workspace`, `RunID`, `ComposeService`, `ContainerState`, `FileEntry`, `EditorTab`, `Branch`, `Resource`, `Setting`, `Skill`, `Preset`, `ManagedTarget`, `ResourceSelection`, `DirectoryRule`, `ResolvedEnvironment`, `ChangePlan`, `TargetPlan`, `ToolPlan`.
- Do not call a `LaunchCommand` a "script" in persisted models; "command" means structured `command + args + cwd + env`.

### Runtime Boundaries

- `store.IDForPath(path)` is the project de-duplication key. Preserve path normalization before storing.
- Default command ID is exactly `default`. Non-default command IDs must not collide with `default`.
- `runner` status reads/writes stay under `r.mu`; callbacks run outside the lock with copied values; slow process-tree cleanup stays outside locks.
- Status polling uses one `GetStatuses(runIDs)` snapshot and pauses while the document is hidden. Runner logs cross Wails only through bounded `logs:batch` events; hidden or inactive terminals restore from `GetLogs` instead of writing xterm continuously.
- Unix process launch uses the system account's login interactive shell (with `$SHELL` only as a fallback) and process group cleanup. Preserve `-l -i -c` and `setsid` unless replacing the full contract.
- File browser APIs must resolve all relative paths inside project root and reject path traversal. Copy/move take two project IDs and resolve each side against its own root; they never overwrite (auto-rename via `filetree.UniqueName`).
- `internal/git` shells out to the system `git` for local operations only. No `fetch`/`pull`/`push`, every command has a timeout, branch names are validated before reaching git, and git's own stderr is surfaced verbatim.
- `internal/projectenv` owns `environments.json` schema v3, immutable Skill artifacts, retained transaction archives, and derived `environment-state.json`; neither belongs in launcher `config.json`. Resolution, discovery, diff, and doctor are read-only toward native Git and Codex configuration.
- Optional Settings scan sources are explicit request IDs persisted only as launcher preferences. `process-env` reads only the documented AI connection whitelist from the current process and bounded system zsh/bash interactive shells; CC Switch SQLite access is read-only and schema guarded. Neither source may create Presets or alter native, shell or CC Switch configuration, and the offline `rootyard env` command must not enable them implicitly.
- `App.FactoryReset` accepts no caller-supplied paths. It gates new scans and update downloads, cancels and waits for active work, then removes only the documented Rootyard-owned file/cache allowlist; native configuration, repositories and Docker remain untouched. A failed reset stays retryable and restores the desktop control server if it had been stopped.
- Managed Target writes require an exact TargetPlan preview plus manual apply; system publication/rollback use the narrow PrivilegedWriter. Project-environment writes require an explicit preview plus manual apply. Apply uses the displayed `ChangePlan`, checks its fingerprint, verifies the proposed native result, and atomically replaces only the adapter's canonical configuration for the selected native or project scope.
- Only `target_user` may override Skill or per-client MCP resource sources independently of its Preset. Custom sources are exact sets, including empty sets; unmanaged sources must leave the corresponding native resources untouched. Saving a source never applies native changes.
- `rootyard env` is the deliberate offline CLI exception: it creates its own project-environment service and works without the desktop process. Existing `rootyard cli` and `rootyard mcp` operations must continue through the desktop control server.

### Frontend Rules

- No third-party UI component library. Use `components/ui/*`, CSS variables, scoped CSS, and `lucide-vue-next`.
- Theme colors, spacing, radii, shadows, and typography come from `styles/tokens.css` plus `theme.light.css`/`theme.dark.css`.
- Before adding or extending a UI, inspect its existing sibling implementation and reuse its layout, controls, states and terminology. Environment field editors follow the "Environment field editor consistency contract" in `docs/specs/FRONTEND_STYLE.md`; matching tokens alone is insufficient. Read the reference Git/Codex editors before adding another client, and verify sibling tabs side by side.
- Project detail path is a full-width single-line row with `title` for hover full path. Command edit belongs on the command row.
- EditProjectDialog command forms round-trip `env` as one `KEY=value` per line; empty command `cwd` displays `project.path` as editable value.
- The file editor keeps one live `FileEditor` per open tab (`v-show`), so switching tabs must not reload the document. Editor preferences and theme are applied through CodeMirror `Compartment` reconfiguration, never by rebuilding the view.
- The Environments workspace calls generated Wails bindings only. Preset/rule edits never imply apply; repository rows must be selected, previewed, explicitly confirmed, and then applied.

### Git And Release

- Do not push directly to `main`. Use feature branch -> GitHub PR -> green CI -> merge -> tag from `main`.
- Release by annotated `v*` tag on `main`; CI builds Linux/macOS/Windows assets, signs checksums, and publishes GitHub Release.
- Keep `Rootyard` as the product display name and `rootyard` (`rootyard.exe` on Windows) as the
  installed CLI/MCP command. Formal installers must expose the command in a new terminal.
