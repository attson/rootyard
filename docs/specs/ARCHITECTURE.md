# Rootyard Architecture Spec

## Document Goal

This file is the high-level architecture map for Rootyard. Keep detailed domain rules in
`DOMAIN_MODEL.md`, runtime contracts in `RUNTIME_CONTRACTS.md`, frontend interaction/style rules in
`FRONTEND_STYLE.md`, file browser rules in `FILE_BROWSER.md`, and public site rules in `SITE.md`.

Process drafts under `docs/superpowers/` are not formal specs. Long-lived project rules belong in
`CLAUDE.md` and `docs/specs/`.

## 1. System Overview

Rootyard is a local project workspace. It turns local directories into managed projects: detect
project type, store launch commands, start or stop child processes, show logs, manage Docker/compose,
browse project files, inspect local Git state, centrally manage project Git and Codex environments,
expose AI controls, and self-update from GitHub Releases.

```text
Wails desktop process
  frontend: Vue 3 + Vite + custom CSS/theme tokens
    App.vue
    ProjectList / ProjectDetail / GroupDetail / ComposeDetail / ContainerPanel
    EnvironmentWorkspace: overview / resource pool / presets / directory rules / targets
    FileBrowser and fileExplorer preview/editor components
      calls Wails bindings and subscribes to runtime events

  backend: Go
    main.go       Wails entry, embedded frontend, ldflags
    app.go        module assembly, Wails bindings, event bridge, 70 App methods
    updater.go    GitHub release update flow, 5 update methods
    tray.go       system tray and close-to-tray behavior
    control_server.go  localhost-only control server for CLI/MCP
    cli.go        JSON CLI client for the desktop control server
    env_cli.go    offline project-environment CLI
    app_environments.go  Wails project-environment bindings and scan lifecycle
    mcp.go        stdio MCP server wrapping the same control server
    internal/     pure and stateful subsystem packages

public site: VitePress
  site/docs
    home page embeds frontend/src/App.vue with mock Wails bindings
    guide pages document user workflows and troubleshooting
    Pages build publishes under /rootyard/
```

The app is intentionally local-first. Configuration is a JSON file under the platform config
directory. There is no server-side state.

## 2. Backend Modules

| Module | Responsibility | Boundary |
|--------|----------------|----------|
| `internal/cmdparse` | Convert one command line into `command + args` using shlex rules | Pure transformation |
| `internal/detector` | Detect project type and suggested command from files | Read-only filesystem |
| `internal/scanner` | Scan workspace direct children and worktree directories | Read-only filesystem |
| `internal/store` | Persist config, normalize paths, de-duplicate projects, commands, groups | File-backed state |
| `internal/runner` | Start/stop processes, capture logs, maintain status, clean process trees | Concurrent runtime |
| `internal/docker` | Wrap docker/compose CLI, parse snapshots, aggregate service state | CLI facade, injectable exec |
| `internal/docker/files.go`, `file_stream.go` | Container directory listing, bounded editor bytes, streaming upload/download | Validated POSIX paths, content versions, cancellable CLI streams |
| `internal/filetree` | Project-scoped file listing, preview, edit, copy/move, trash, watch | Filesystem state within root |
| `internal/git` | Project branch status, branch list, checkout / create branch | `git` CLI facade, local operations only |
| `internal/projectenv` | Configuration Pool, presets, directory rules, resolution, discovery, state, plans, batch apply | Wails-independent environment core |
| `internal/projectenv/gitadapter` | Inspect, diagnose, plan, and atomically apply six local Git fields | System `git` facade; local operations only |
| `internal/projectenv/codexadapter` | Inspect, diagnose, minimally edit, and atomically apply five project Codex fields | Worktree-local `.codex/config.toml`; no global config or network |
| `internal/control` | Control state file and RPC client protocol for CLI/MCP | Runtime discovery, no business logic |
| `app.go` | Compose modules and expose Wails methods/events | Binding layer only |
| `control_server.go` | Expose selected App operations on localhost for CLI/MCP | Desktop process remains source of truth |
| `cli.go` | Parse AI/script-friendly commands and print JSON envelopes | Client of control server |
| `env_cli.go` | Parse `rootyard env` configuration, scan, diff, doctor, and apply commands | Direct consumer of project-environment service |
| `app_environments.go` | Expose environment CRUD, resolution, scan, plan, doctor, and apply | Wails binding and cancellable scan manager |
| `mcp.go` | Expose `rootyard_*` MCP tools over stdio | Wrapper around control client |
| `updater.go` | Check/download/verify/install releases | Network and installer state |
| `tray.go` | Tray menu, close-to-tray, running count, exit gate | Desktop integration |

## 3. Data Flow

```text
scanner.Scan(root)
  -> detector.Detect(dir)
  -> cmdparse.Parse(suggestedLine)
  -> store.Project{commands: []LaunchCommand}
  -> app.StartProjectCommand(projectID, commandID)
  -> runner.Spec{ID, Command, Args, Dir, Env}
  -> runner.Start
  -> bounded logs:batch and status:<runID> events
```

Docker compose projects share the project tree but do not use `runner.Spec` for lifecycle commands.
Compose lifecycle is detached through docker CLI; compose logs still reuse runner with `compose:*`
run IDs.

Project environments use a separate data flow and do not require a launcher `Project`:

```text
environments.json
  -> projectenv.Store -> expand preset poolItemId references -> Resolver -> Discovery / Service
  -> durable ManagedTargets + immutable Skill artifacts
  -> registered adapters Identify + Inspect -> immutable TargetPlan (Settings + strict Skill set)
  -> explicit confirmation -> target transaction -> native adapters / privileged system writer
  -> environment-state.json (rebuildable discovery/apply status)

consumers: rootyard env (offline) | app_environments.go -> generated Wails bindings -> Vue workspace
adapters: Git common-dir target | Codex worktree target
```

Setting Resource and Preset mutations update only `environments.json`; Skill imports also copy immutable
artifacts into `environment-resources/skills`. Discovery, resolution,
doctor, planning, and ordinary scans are read-only toward both the pool and native environment
configuration. A manual pool scan receives explicit workspace roots from the UI, discovers repositories
under those roots without consulting directory rules, imports supported Git and Codex global values once,
and then imports supported repository-local values from adapter snapshots whose `MainConfig` flag is true.
Exact pool identities are deduplicated across both sources. It does not update directory-rule discovery
state. The UI persists pool-scan root records and their selected state in `config.json`, merges them with
the current Workspace list, and excludes currently unavailable directories from the scan request while
retaining those records for later recovery. The Resource Pool presents one scan action for both payload
kinds. Its frontend coordinator runs the setting-pool import before Skill discovery and refreshes the
schema revision between phases, avoiding concurrent writes against the same revision while preserving
independent phase results and errors. Only an explicit apply may write an adapter's canonical project-local
config.

## 4. Wails Binding Surface

`app.go` exposes project, filetree, git, workspace, group, runtime, Docker, and compose methods.
`app_environments.go` adds project-environment methods for document/state access, Configuration Pool,
Preset/rule CRUD, explicit Resource scans, Target CRUD/candidate acceptance, Skill reads/opening,
resolution, planning, doctor, exact TargetPlan application, target history and rollback.
`GetEnvironmentTargets`, `AddEnvironmentTarget`, `UpdateEnvironmentTarget`, `DeleteEnvironmentTarget`,
`AcceptEnvironmentTargetCandidate`, `StartEnvironmentResourceScan`, `PlanEnvironmentTargets`,
`ApplyEnvironmentTargetPlans`, `GetEnvironmentTargetHistory`, `RollbackEnvironmentTarget`,
`ReadEnvironmentSkillFile`, `OpenEnvironmentSkillArtifact` and `PickEnvironmentTargetDirectory` form
the v3 surface. Existing adapter-plan and PoolItem APIs remain compatibility entry points. `updater.go` adds update methods. Changing exported method names, parameters,
or return types requires regenerating bindings:

```bash
export GO=/home/attson/sdk/go1.24.13/bin/go
$($GO env GOPATH)/bin/wails generate module
```

Frontend imports generated bindings from `frontend/wailsjs/go/main/App` and runtime event helpers from
`frontend/wailsjs/runtime/runtime`.

Unified rule operations add `GetEnvironmentRuleScopes`, `InspectEnvironmentRuleScope`,
`PreviewEnvironmentRuleOperation`, prepare/apply methods for rule reclaim and publish, shared operation
history/restore, and prepare/apply/history/recover methods for global redistribution. The core service
deduplicates native targets, persists parent state before child writes, requires a durable
`empty_verified` barrier before global publication, and composes the existing Target/Tool transaction
engines. Child archives remain authoritative; parent recovery runs in reverse order and refuses native
state that matches neither the child publication nor the archived original.

Environment scans emit `projectenv:scan-progress` with `{scanId,progress}` and
`projectenv:scan-complete` with `{scanId,result,error?}`. The Vue workspace does not walk directories,
invoke Git, or read environment files itself.

## 4.1 Local Control Surface

The desktop process starts a localhost-only control server during Wails startup and writes
`<config path>.control.json` with URL, bearer token, PID, and version. `rootyard cli` and
`rootyard mcp` read that file and call the desktop process. They must not create an independent
runner, Docker poller, or store writer.

The control surface exposes the same behavioral surface as the UI for workspace scanning, project
addition, detection switching, launch commands, group management, Docker containers, compose
services, and logs. CLI output is a JSON envelope:

```json
{"ok":true,"data":{}}
{"ok":false,"error":{"code":"app_not_running","message":"rootyard desktop app is not running","hint":"run: rootyard cli app start --wait"}}
```

`rootyard cli app start --wait` may launch the desktop binary when no control server is reachable.
All other commands require the desktop process to be running. Top-level `rootyard env` is the narrow
exception: project environments have no long-lived runtime owner, so it constructs the same
`projectenv.Service` directly and works while the desktop process is stopped. Cross-process locks and
revision checks coordinate it with the desktop. This exception does not extend to `rootyard cli` or
`rootyard mcp` runtime operations.

## 4.2 Product And Command Naming

`Rootyard` is the user-facing product name used for window titles, application bundles, shortcuts,
and installer UI. `rootyard` is the canonical automation command on every platform
(`rootyard.exe` on Windows). Formal installers must make that command available to a newly opened
terminal; portable tar/zip archives do not modify PATH.

Release asset filenames use the `Rootyard-` or `Rootyard_` prefix. MCP/plugin configuration must execute
`rootyard mcp` directly rather than depend on a platform shell or a display-name executable.

## 5. Runtime Events

| Event | Payload | Producer | Consumer |
|-------|---------|----------|----------|
| `logs:batch` | `{lines:[{id,stream,text}]}` | runner/app | `LogPanel`, Docker log followers |
| `status:<runID>` | `{state,pid,exitCode}` | runner/app | project and command status maps |
| `update:state` | update state object | updater/app | `UpdateBanner` |
| `docker:available` | `{available,version,reason}` | docker poller | Docker UI |
| `docker:state` | container snapshot | docker poller | project tree and container panel |
| `fs:dir-changed` | relative directory string | filetree watcher/app | `FileBrowser` |
| `projectenv:scan-progress` | `{scanId,progress}` | environment scan manager | `EnvironmentWorkspace` |
| `projectenv:scan-complete` | `{scanId,result,error?}` | environment scan manager | `EnvironmentWorkspace` |

Frontend status maps use Go-shaped keys from polling (`State`, `PID`, `ExitCode`) and normalize
event payloads from lower-case keys.

The frontend fetches initial and corrective status snapshots through one
`GetStatuses(runIDs)` binding call. Periodic status polling runs only while the document is visible.
Runner log callbacks enter a bounded batcher that emits at most every 75 ms or earlier at 200 lines.
Hidden or inactive log terminals skip xterm writes and rebuild from `GetLogs(runID)` when visible.

## 6. Configuration

The default config path is `<UserConfigDir>/rootyard/config.json`. `ROOTYARD_CONFIG` overrides the
entire path. Rootyard does not probe or migrate configuration under a previous product identity.

The config file shape is:

```json
{
  "version": 1,
  "workspaces": [],
  "projects": [],
  "groups": [],
  "environmentPoolScanRoots": []
}
```

All writes use temporary file plus rename. `store.NormalizeProjectCommands` keeps old config files
compatible with the multi-command model. Each optional `environmentPoolScanRoots` entry contains only
`path` and `selected`; workspace membership and current directory availability are derived when read.

The adjacent `<config>.control.json` file is runtime-only discovery state. It is written with `0600`
permissions by the desktop process and removed on shutdown. It must not be treated as persisted
configuration.

Project-environment files are siblings of the resolved `config.json` path:

| File | Authority | Contents |
|------|-----------|----------|
| `environments.json` | Authoritative | Strict version 3 Setting/Skill Resources, ignored identities, Defaults, Presets, rules, durable Targets |
| `environment-state.json` | Derived | Version 2 scan records, per-adapter state, target/tool history, unified rule-operation history and global redistribution batches |
| `environment-resources/skills/<id>/` | Authoritative artifact | Immutable imported Skill files |
| `environment-resources/archives/<applyId>/<targetId>/` | Recovery | Native snapshots and manifest; no automatic pruning |
| `environment-resources/staging/` | Transaction input | Prepared system publication/recovery inputs |
| `environment-resources/requests/` | Ephemeral private protocol | Single-use nonce-bound helper request/result files |

`ROOTYARD_CONFIG` and `--config` relocate the sibling files with `config.json`; the launcher schema is
unchanged. Valid version 1/2 environment documents migrate atomically under the file lock to strict
version 3 with preserved references and fixed built-in Targets. Migration creates no separate backup;
a failure before replacement leaves the original document intact. All new environment documents
and rewrites are version 3. Config updates are strict, revision checked, lock protected, and atomically
replaced. Invalid derived state is quarantined and rebuilt rather than influencing resolution.

System preview and staging run as the ordinary user. `PrivilegedWriter` is injected into Service by the
application/CLI assembly and is used only for final system archive/swap and recovery publication.
The helper mode is dispatched before Wails startup. Its typed request contains explicit source,
destination, archive and fingerprint fields, target/apply identities and exact Skill name/ID/hash
descriptors. System staging materializes regular files, so it requires no Windows symlink privilege.
User/directory targets retain artifact links. Platform launchers use
Security.framework argv on macOS, `pkexec` argv on Linux and ShellExecuteExW `runas` with tested Windows
argv encoding and process wait. No shell or arbitrary command surface is available. The helper derives
system authority independently (`/etc/codex/skills` on Unix, the Windows ProgramData known-folder API,
never a request or environment override), requires an elevated identity, revalidates paths/raw fingerprints,
consumes the nonce once, and returns a private identity-bound result. It captures input and native leaves
inside an administrator-private directory on the native filesystem before verifying the moved objects.
New publication verifies full canonical Skill hashes on captured input and independent regular-file
copies with administrator ownership and safe ACLs, so installed Skills survive caller artifact edits or
removal. Preview/publication checks also reject any edited immutable artifact. Installed snapshots count
as unchanged only after recursive no-follow owner/mode/ACL validation; production uses root on Unix
and Administrators/SYSTEM on Windows. Store defaults and helper authority use the same OS-owned
native-root resolver; Windows uses `FOLDERID_ProgramData`, never the environment, and resolution
failure blocks Store use. Only an explicit in-process Store constructor root injection grants a
simulation capability scoped to that exact non-native root. Persisted targets, plans, later path
changes and helper requests cannot grant or transfer simulated administrator ownership. Safe reader
groups/ACLs remain unchanged; unsafe or unverifiable policy requires replacement and authorization.
Security metadata is fingerprinted during preview and rechecked on the helper's captured native object.
Native parents and fresh roots remain readable/searchable to ordinary callers. Existing Unix reader groups/read-only
ACLs are preserved from the captured native root and recursively from verified prior archives during
rollback; caller-owned staging cannot supply additional reader grants. Rollback uses an allowlisted,
fingerprint-bound archive directly, verifies its administrator control recursively, retains a verified
copy at the archive path and restores the original object. Preexisting external symlink text is restored
without following it; new desired snapshots cannot contain links. Original objects retain metadata.
Held no-follow parent handles and exclusive renames prevent traversal and accidental destination replacement.
Result delivery remains inside the compensation scope. Failed multi-operation publication compensates in
reverse order. Every native publication/displacement records identity, raw content and security
metadata from the moved object. Compensation compares all three after recapture, regardless of
whether an edited ACL is safe, restores changed objects to their publication/archive paths and keeps
recovery files when it refuses. Private staging/manifest moves need only their raw guards. Explicit publication and
compensation outcomes govern cleanup and permit later rollback of verified failed publications.
The UI exposes confirmed rollback for those recoverable failures and displays their raw recovery paths.
Non-system rollback compares each actual displaced object with its safety archive before restoring it;
compensation likewise refuses an outside edit even when the adapter lock is held.
Cross-filesystem capture/archive rename fails safely; private snapshot copying is never its fallback.

## 7. Engineering Constraints

- Local Go commands must use `/home/attson/sdk/go1.24.13/bin/go`; the system `go` is too old.
- Wails dev/build on Ubuntu 24.04 must use `-tags webkit2_41`; Makefile targets already include it.
- Linux tray builds require `libayatana-appindicator3-dev`.
- Public site changes that touch the embedded home demo must follow `docs/specs/SITE.md`.
- Project-environment core changes require focused `go test ./internal/projectenv/...`; concurrency,
  locking, state, or apply changes also require `go test -race ./internal/projectenv/...`.
- Environment frontend transformations belong in `projectEnvironmentUi.js` with `node:test` coverage;
  Wails remains the only browser/backend boundary.
- Do not push directly to `main`. Use feature branch, GitHub PR, green CI, merge, then tag release from
  `main`.
- Commit messages must not include `Co-Authored-By`.

## 8. Known Limits

- Windows process tree cleanup is a process-kill fallback, not a full Job Object implementation.
- Processes that deliberately detach with a new session and no useful parent relationship can outlive
  Stop.
- Compose services are runtime children of compose projects, not persisted group items.
- `ComposeFile` stores one compose file path; multi-file override behavior is left to docker compose
  default discovery.
