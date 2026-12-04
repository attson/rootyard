# Runtime Contracts Spec

## Document Goal

Launch ENV presets and the additional native MCP/Claude/Antigravity tool workflow are specified in
`ENVIRONMENT_TOOLS.md`, including exact previews, independent file transactions and retained rollback.

This file describes backend behavior that must remain stable across detector, store, runner, Docker,
updater, Wails bindings, and events.

## 1. Core Interfaces

```go
// Detection -> parse -> persistence -> runtime
detector.Detect(dir) Result
cmdparse.Parse(line) (command string, args []string, err error)
store.NormalizeProjectCommands(project) store.Project
runner.Start(runner.Spec{ID, Command, Args, Dir, Env, Shell})
```

```go
// Wails-facing runtime events
logs:batch        {lines:[{id,stream,text}]}
status:<runID>    {state,pid,exitCode}
update:state      UpdateState
docker:available  docker.Info
docker:state      []docker.ContainerState
fs:dir-changed    string // changed relative directory
projectenv:scan-progress {scanId,progress}
projectenv:scan-complete {scanId,result,error?}
```

`GetStatuses(runIDs)` returns one RunID-keyed status snapshot. Visible pages use it for initial,
periodic, and visibility-restored refreshes; hidden pages do not poll. `logs:batch` preserves emitter
receive order, flushes within 75 ms or at 200 lines, and uses a bounded queue. `GetLogs` remains the
authoritative per-RunID ring-buffer snapshot used to restore hidden or inactive terminals.

```go
// Project git branch surface (local operations only)
git.CurrentBranch(dir) string
git.GetStatus(dir) (git.Status, error)
git.ListBranches(dir) (git.Branches, error)
git.Checkout(dir, name) (git.Branches, error)
git.CheckoutNew(dir, name, startPoint) (git.Branches, error)
```

```go
// Local control discovery for CLI/MCP
control.WriteState(<config>.control.json, {url, token, pid, version})
control.Client.Call(method, params, out)
```

```go
// Project environments: shared by offline CLI and Wails bindings
projectenv.Store.Load(ctx) (projectenv.Document, error)
projectenv.Store.Update(ctx, expectedRevision, mutate) (projectenv.Document, error)
projectenv.Resolve(config, repoPath, session projectenv.EnvironmentFields) (projectenv.ResolvedEnvironment, error)
projectenv.PoolItemUsage(config, poolItemID) (projectenv.PoolUsage, error)
projectenv.Service.Plan(ctx, request) ([]projectenv.ChangePlan, error)
projectenv.Service.Apply(ctx, displayedPlans) []projectenv.ApplyResult
```

### Interface Constraints

- Detector suggestions are defaults, not hidden rules. Users can override command, args, cwd, env, and
  detection mode.
- Store normalization must keep legacy single-command configs readable and writable.
- Wails bindings are the only frontend/backend API. Do not make frontend code depend on local files
  outside Wails methods.
- CLI and MCP must call the desktop control server. They must not instantiate their own long-lived
  runner, Docker poller, or launcher-store mutation path. Top-level `rootyard env` is the only offline
  exception and may instantiate `projectenv.Service` directly.
- The environment resolver and service do not depend on Wails or native file representation. Session
  overrides use `EnvironmentFields{Git, Codex}`. Native identity, inspection, doctor, planning, and
  apply behavior stays behind registered `projectenv.Adapter` implementations.

## 2. Dispatch Rules

| Key/Condition | Implementation | Description |
|---------------|----------------|-------------|
| Project ID | `store.IDForPath(normalizedPath)` | De-duplicates project config |
| Command ID `default` | normalized default command | Mirrors legacy `Project.Command` fields |
| Run ID project default | `<projectID>:default` | Status/log identity for default command |
| Run ID project command | `<projectID>:<commandID>` | Status/log identity for non-default command |
| Run ID container logs | `container:<containerID>` | Runner-managed `docker logs -f` |
| Run ID compose logs | `compose:<projectID>[:<service>]` | Runner-managed `docker compose logs -f` |
| Compose lifecycle | docker CLI detached commands | Not persisted as runner processes |
| Control state path | `<config path>.control.json` | Runtime-only CLI/MCP discovery file |
| Environment config path | sibling `environments.json` | Authoritative strict version 3 Resources, Presets, rules and durable Targets |
| Environment state path | sibling `environment-state.json` | Rebuildable version 2 per-adapter discovery and apply state |
| Git environment target | canonical common directory | De-duplicates linked-worktree aliases |
| Codex environment target | canonical worktree root | Owns `<worktree>/.codex/config.toml` independently |

### Dispatch Constraints

- `StartProject` and `StopProject` target the normalized default command.
- `StartProjectCommand` and `StopProjectCommand` target explicit command IDs.
- `StartGroup` and `StopGroup` operate on stored `GroupItem{projectId,commandId}` references.
- Compose services are resolved from docker at runtime and must not be serialized into groups.
- Control RPC project, command, and group targets may accept IDs or names, but ambiguous name matches
  must fail and ask for an ID.
- Control RPC scan/add/switch/group-management methods must delegate to `App`/`store` helpers that
  already normalize projects, commands, detection options, and group item command IDs.
- Environment resolution expands preset `poolItemId` references first, then orders defaults,
  shallow-to-deep matching rules, and session fields. Each layer applies its referenced preset before
  its inline concrete fields.
- `rootyard env diff` and the desktop preview plan canonical adapter targets. Linked worktrees share one
  Git target through their common directory but retain separate Codex targets. Conflicting resolutions
  for aliases of one shared target block with `shared_target_conflict`.

## 3. Implementation Patterns

### 3.1 Store Write Pattern

Applicable to config changes.

1. Normalize paths before generating IDs.
2. Normalize project commands before save/list return paths.
3. Write config through temporary file plus rename.

Reference implementation: `internal/store/store.go`, `internal/store/model.go`.

### 3.2 Runner Start Pattern

Applicable to all project commands and log follow commands.

1. Build `runner.Spec` with stable run ID.
2. On Unix, wrap commands with `Spec.Shell` using `-l -i -c`. An empty shell means automatic mode:
   read the system account login shell from `/etc/passwd` because a desktop launcher may inherit a
   stale `$SHELL`, then use `$SHELL` and `/bin/sh` as fallbacks. Shell-quote each token after `~`
   expansion.
3. Build process env from `os.Environ()` plus command env overrides; expand override values with
   process env first so values like `PATH=/custom/bin:$PATH` work without executing shell syntax.
4. On Unix, re-apply valid shell variable env overrides inside the `-c` line after shell startup,
   so login/interactive rc files and version managers cannot prepend older tools ahead of a
   command-specific `PATH`.
5. Set process attributes so Stop can clean process descendants.
6. Start stdout/stderr pumps before wait.
7. Emit status/log callbacks outside the runner lock.

Reference implementation: `internal/runner/runner.go`, `internal/runner/process_unix.go`.

### 3.3 Runner Stop Pattern

Applicable to user Stop, group stop, app exit, and log follow cleanup.

1. Read managed process under lock.
2. Release lock before slow process-tree cleanup.
3. On Unix, terminate descendants first with SIGTERM, kill top interactive shell, then SIGKILL fallback.
4. Treat unknown or already-stopped run IDs as success.

Reference implementation: `internal/runner/process_unix.go`.

### 3.4 Docker Pattern

Applicable to container panel and compose detail.

1. Resolve docker CLI through PATH plus common Docker Desktop locations.
2. Use injected `execFunc` in tests; parsers stay pure.
3. Use short app-layer timeouts for detection/list/config.
4. Use lifecycle commands detached where applicable (`compose up -d`).
5. Poll snapshots and emit only meaningful availability/state updates.
6. Keep compose services in their YAML declaration order; services that are only discoverable from the
   resolved Compose model are appended in stable lexical order.

Reference implementation: `internal/docker`, `app.go`.

Container file operations are specified in `CONTAINER_FILES.md`. They use validated container IDs
and absolute POSIX paths, NUL-delimited direct-child listings, and cancellable Docker tar streams.
Editor bytes are capped at 2 MiB and saves check a SHA-256 content version. Native upload/download
dialogs select local paths; downloads only replace a local destination after a successful transfer.

### 3.5 Updater Pattern

Applicable to release checks and installs.

1. Fetch GitHub latest release state.
2. Select asset by platform/arch.
3. Expand standard GitHub release URLs through configured mirrors, with original URL as final fallback.
4. Verify `SHA256SUMS.sig` with Ed25519 public key and verify asset SHA256.
5. Linux and Windows hand off to their embedded installer scripts. macOS mounts the release DMG,
   finds its PKG, runs `/usr/sbin/installer` with authorization, and reports mount/install/detach
   failures before quitting.
6. Relaunch the installed executable only after installation succeeds. The macOS PKG installs both
   `/Applications/Rootyard.app` and `/usr/local/bin/rootyard`; its DMG does not expose a drag-copy
   App bundle.

Reference implementation: `updater.go`, `install_darwin.go`, `install_macos_package.go`,
`scripts/install-linux.sh`, `scripts/install-windows.ps1`.

### 3.6 Command Form Assist Pattern

Two `App` methods exist only to help the user fill in a `LaunchCommand`. Both are advisory: they never
mutate config and never block editing.

```go
App.PickDirectoryFrom(defaultDir string) (string, error)   // "" when the user cancels
App.ListPackageScripts(dir string) ([]PackageScript, error)
```

1. `PickDirectoryFrom` expands `~` in `defaultDir` and opens the native picker there. `PickDirectory`
   stays as the workspace-root variant; do not merge them by changing an existing signature.
2. `ListPackageScripts` reads exactly `filepath.Join(dir, "package.json")` — no traversal, no
   recursion, no other filename. `dir` is user-entered and already becomes the runner's working
   directory, so this adds no trust surface.
3. It returns `[]PackageScript{Name, Script}` sorted by name, and an empty slice with a nil error for
   every read failure (missing directory, no `package.json`, invalid JSON, no `scripts` field).
   Surfacing those as errors would fire constantly while the user is mid-typing.
4. `package.json` parsing lives in `detector.ReadScripts`. Do not add a second parser.

### 3.7 Git Branch Pattern

Applicable to `internal/git` and the `*ProjectBranch*` App methods.

1. Everything goes through the system `git` binary. No git library, no reimplementation of ref parsing.
2. Every command carries a timeout: 3s for reads, 60s for checkout. A hung git must never hang the UI.
3. `IsRepo` short-circuits on a missing `.git` entry before paying for an `exec`. Worktrees keep a
   `.git` file rather than a directory, so only existence is checked.
4. A non-repository project is a normal state, not an error: `GetStatus`/`ListBranches` return
   `Repo=false` and the UI hides the branch control.
5. `ListBranches` reads `refs/heads` and `refs/remotes` through `for-each-ref`. Remote entries are
   reduced to short names, `origin/HEAD` is dropped, and any remote branch that already has a local
   counterpart is dropped. Checking out a remote-only short name relies on git's DWIM to create the
   tracking branch.
6. Branch names are validated before being passed to git. Names starting with `-`, containing
   whitespace or `~ ^ : ? * [ \`, leading/trailing/double `/`, leading `.`, `..`, trailing `.lock`,
   or `@{` are rejected. The same rules are mirrored in `frontend/src/gitBranches.js` for immediate
   feedback; the Go side remains the enforcing gate.
7. Failures return git's own stderr verbatim. "Your local changes to the following files would be
   overwritten" is more useful than any message we could compose.
8. Scope is local-only: no `fetch`, `pull`, `push`, `merge`, or `stash`. Dirty worktrees are reported,
   not resolved — git decides whether a checkout is safe.

Reference implementation: `internal/git/git.go`, `frontend/src/components/BranchSwitcher.vue`.

### 3.8 Local Control Pattern

Applicable to `control_server.go`, `cli.go`, `mcp.go`, and `internal/control`.

1. Desktop startup opens a localhost listener on `127.0.0.1:0`.
2. The desktop process writes `<config>.control.json` with URL, token, PID, and version using `0600`
   permissions.
3. Every RPC request must include `Authorization: Bearer <token>`.
4. RPC methods delegate to existing `App` methods and preserve existing Run ID rules.
5. Project detection switching uses the same data transformation as the UI: switching to `compose`
   clears `LaunchCommand` entries; switching to an ordinary detection option creates a default
   `LaunchCommand`.
6. CLI output uses `{ok,data,error}` JSON envelopes. `--follow` log commands emit one envelope per
   update as JSON Lines.
7. MCP tools wrap the same control client and return the same envelope as text content.
8. Shutdown removes the control state file.

Reference implementation: `control_server.go`, `cli.go`, `mcp.go`, `internal/control/protocol.go`.

### 3.9 Project Environment Pattern

Applicable to `internal/projectenv`, `internal/projectenv/gitadapter`,
`internal/projectenv/codexadapter`, `env_cli.go`, and `app_environments.go`.

1. Load `environments.json` strictly. Versions 1/2 are migration inputs only: while holding the config
   lock, migrate concrete values/references and built-in Targets and atomically persist version 3.
   Migration creates no versioned backup; a failure before replacement preserves the original document. Every absent,
   newly created, or rewritten document is strict version 3. Reject unknown fields, trailing JSON,
   unsupported versions, invalid field intents, missing/mismatched pool references, duplicate active or
   ignored identities, active/ignored overlap, and duplicate canonical rule paths.
2. Serialize config mutation with a sibling file lock. Under the lock, reload and compare the caller's
   non-empty revision; a mismatch returns `environment_stale`. Write a same-directory temporary file,
   sync it, atomically rename it, and sync the directory on Unix. Lock waits are context bounded and
   report `lock_timeout`.
3. Treat `environment-state.json` as derived. Version 2 stores status, fingerprints, blockers, and apply
   results per adapter, plus target apply/rollback history with retained archive references. Lock and atomically save it separately; migrate a valid version 1 record into
   its Git adapter entry, but quarantine any other invalid state as `.corrupt-<UTC timestamp>` and
   rebuild. State never participates in resolution.
4. Every pool and preset mutation is revision checked under the same config lock. Pool identity is the
   exact `(adapter, field, value)` tuple. Usage is derived from relationships and never persisted.
   In-use items reject delete/ignore; identity changes use atomic replacement and explicit preset
   reference migration.
5. Discovery is cancellable, does not follow descendant symlinks, and never writes native environment
   configuration. Ordinary and automatic scans use directory rules and never mutate the Configuration
   Pool. Manual pool import instead scans caller-selected workspace roots directly, remains available
   when no directory rules exist, and does not reconcile rule scan state. Before inspecting repository-local
   snapshots, adapters may contribute supported global defaults once per scan. Git reads its global config
   with includes; Codex reads `$CODEX_HOME/config.toml`, defaulting to `~/.codex/config.toml`. Repository
   snapshots still contribute only values marked `MainConfig == true`. Pool import deduplicates exact
   identities, honors ignored identities, and reports added/existing/ignored/invalid counts. A global-default
   inspection failure is a non-blocking scan warning. Desktop scans emit
   `projectenv:scan-progress` and one `projectenv:scan-complete`; app shutdown cancels outstanding scans.
   The desktop stores the pool-scan root path and selected state only when the user confirms a scan. Reads
   merge stored records with current Workspaces, default newly seen Workspaces to selected, and derive
   workspace membership plus current directory availability. Custom records may be deleted; Workspace
   records reject deletion through this API. Unavailable records remain visible and persisted but are
   omitted from the scan request.
6. Before resolution, expand every preset `poolItemId` into a concrete intent and preserve preset source
   provenance. Defaults, rule inline fields, and session fields remain concrete. Then resolve aliases
   independently and identify targets through each adapter. Git uses the canonical
   common directory and main local config path, so linked worktrees share one Git target. Codex uses
   the canonical worktree root and `<worktree>/.codex/config.toml`, so linked worktrees retain separate
   Codex targets. Included local Git origins block the affected key with `external_local_origin`.
7. Preview produces a `ChangePlan` containing the inspected fingerprint, exact desired intents,
   operations, sources, aliases, warnings, and blockers. A Codex plan also stores exact `TextEdit`
   operations and a managed-field-only `NativeDiff`. UI and CLI apply the exact displayed plan; they
   must not hide a re-plan between confirmation and mutation.
8. Every apply re-identifies the target, acquires a target config lock, re-inspects, compares the
   fingerprint, and returns `stale_plan` without writing when native state changed. One failed target
   does not stop unrelated targets.
9. Git apply copies the original to a same-directory temporary config, runs bounded
   `git config --file` mutations, verifies every managed result, syncs, then atomically replaces only
   the canonical main config.
10. Codex inspect checks that `.codex` and `config.toml` are safe non-symlink paths and parses the full
   TOML document while managing only the five supported top-level assignments. Its fingerprint
   distinguishes a missing file from an empty file, so a file appearing after preview is stale. Codex
   apply replays the displayed text edits, parses and verifies the proposed TOML, creates new files with
   mode `0600`, and atomically replaces the worktree-local file while preserving unmanaged content.
11. Doctor stays offline. Git signing checks run only when commit or tag signing resolves to true and
    use configured programs or local `gpg`, `ssh-keygen`, or `gpgsm` fallbacks with timeouts. A missing
    Codex executable is a non-blocking `codex_unavailable` warning. Invalid TOML and unsafe Codex paths
    block; the `danger-full-access` plus `never` pair emits non-blocking
    `dangerous_codex_permissions` but requires a separate explicit confirmation before apply.
12. Resource scans accept explicit user/system scopes, registered Target IDs and bounded recursive roots.
    They import supported Settings and validated immutable Skill artifacts. Unregistered native Skill
    folders yield pending candidates; only explicit acceptance registers Targets/imports selected Skills.
    Candidate identity and revision are checked again on acceptance. Automatic scans never imply apply.
13. `target_user` and `target_system` are permanent native rules for Git, Codex and Skills. Their names
    and native paths are fixed; Preset bindings and concrete inline settings are editable. Native rules
    never inherit directory defaults/rules. Inline settings without a Preset leave Skills unmanaged.
    User paths follow native user environment/home-XDG conventions; system Git/Codex destinations are
    platform-owned and are not supplied by the frontend, persisted document or user environment.
    Directory Targets may be
    ordinary folders (Codex + Skills) or repositories (Git + Codex + Skills). Managed Codex targets use
    the exact directory's `.codex/config.toml`, including a non-Git directory or a repository subdirectory;
    the optional `DirectoryTargetIdentifier` is also used by rollback. Legacy repository discovery still
    uses `Adapter.Identify`. Missing directories stay
    registered and unavailable. Manual Preset binding overrides rules/defaults; otherwise the deepest
    directory rule supplies the effective Preset. Unbound means unmanaged; a bound empty Skill set means
    archive all native entries. Desired names must be unique after portable filesystem normalization.
14. Apply consumes the exact displayed TargetPlan, verifies config revision, target identity and full
    fingerprint, and holds target plus provider/native locks from final inspection through history.
    Planning and publication rechecks verify each complete immutable Skill artifact against its canonical
    content hash and file inventory, including executable bits and added/removed files. Edited artifacts
    invalidate the preview and must be imported as a new version.
    An installed system Skill is unchanged only when the root and every nested directory/regular file
    are administrator-owned and have no non-administrator mutation rights. No-follow inspection checks
    Unix owner/group/modes and access/default ACLs, or Windows owner/DACLs; links, set-ID modes and
    unsupported security policy cannot qualify. Safe reader groups/ACLs remain unchanged. Security
    metadata is part of the preview fingerprint, so metadata-only edits invalidate displayed plans.
    Store defaults and helper roots share the OS-owned resolver (`FOLDERID_ProgramData` on Windows);
    environment overrides never select system authority, and resolution errors fail closed. Simulated
    administrator ownership requires an internal capability established by explicit Store constructor
    root injection, scoped to that exact non-native root; paths or serialized data alone cannot grant it.
    Archive all changing native resources first; publish Git, Codex, then Skills; compensate started
    publications on failure. Never undo an outside edit or compensate a provider that never published.
    Native raw fingerprints include absence, mode, bytes and link text. Other targets remain independent.
15. Every archive records original files/trees, modes, links, missing paths and created-parent markers.
    Rollback validates the selected successful archive, or a verified archive from a failed publication
    whose compensation is incomplete, creates a new safety archive, then restores raw state without
    requiring valid current TOML. Each provider restoration exclusively displaces the actual native
    object and verifies it against the safety snapshot before publication. Compensation verifies its
    own restored output in the same way; native locks do not authorize overwriting outside edits.
    Neither archives nor history are automatically pruned. The UI offers confirmed rollback for a
    successful archive or a failed, not-rolled-back record with started publication and an archive,
    and preserves raw diagnostic detail, including administrator recovery paths.
16. System preview and stage construction are unprivileged. Only final system publication and
    rollback call the injected PrivilegedWriter. New system Skills stage readable regular-file snapshots,
    never symlinks; Windows requires no preauthorization symlink privilege. User/directory targets keep
    artifact links. System rollback names the retained archive directly for authorized construction.
    Denial returns `authorization_denied` without native,
    archive or history changes; private staged inputs are cleaned. Other failures explicitly report
    whether publication started and compensation completed. Cleanup requires known no-publication or
    complete compensation; uncertain delivery and incomplete compensation retain recovery input even
    when the underlying error is `stale_plan`. History persistence failure compensates via the same
    writer, accepting only the fingerprint of the publication just produced, never a later outside edit.
17. Privileged requests contain typed explicit paths/fingerprints, exact `target_system`/apply IDs and
    per-Skill normalized names/resource IDs/content hashes for new publication (including an explicit empty set);
    never a command. Before launch and inside the helper, reject relative/unclean/out-of-root paths,
    duplicate destinations, symlink/reparse parents, missing/wrong-type sources and stale fingerprints.
    Native destinations are exactly the platform-owned system Skill root and Git/Codex main files.
    Files use fixed provider archive slots, held-directory reads, bounded regular-file copies, and
    preserved administrator ownership and existing reader policy. A joint rollback removes the shared
    parent only after both settings and Skills have been restored. Storage is confined to Rootyard
    staging/archive/request roots. Only the platform-owned macOS `/etc` alias may be canonicalized.
    An originally absent native parent may be archived only after it becomes empty; unrelated siblings
    cause refusal. The elevated helper creates a private administrator-owned transaction directory on
    the native filesystem, captures each untrusted source/native leaf with an exclusive rename, and
    validates the actual captured object. The native operation also binds its expected security
    fingerprint and rechecks it after capture. New publication requires an exact regular-directory Skill set
    and verifies canonical hashes on both captured input and an independent protected copy. Installed
    files are independent of the caller's private artifact store. Caller-owned staged inodes and retained
    writable handles cannot become system directory control. Native parents/new roots and snapshot
    directories are readable/searchable (`0755` on Unix; files `0644`/`0755`;
    protected admin/SYSTEM full-control and Users read/execute DACL on Windows); staging and archives
    remain private. Existing safe native modes are preserved, group/other-writable and set-ID payloads
    are rejected on Unix, and inherited ACLs cannot grant native write/control rights. Unix reader GIDs
    and read-only ACLs come from the helper-captured administrator-owned native root on apply, or from
    the verified prior archive recursively on rollback. Staged GIDs/ACLs cannot widen access. A rollback
    request may use only the exact prior target archive entry as its source, bound to its raw fingerprint.
    After capture and recursive administrator-control verification, the helper retains an independent
    verified archive copy and publishes the original archived object. This exact restoration permits
    preexisting internal or external symlink text without following the targets; new desired snapshots
    never contain links. Caller-selected paths or link metadata cannot substitute for a trusted archive.
    Fresh roots use the fixed administrator-owned `0755` policy. Windows also
    requires the elevated token's default creation owner to be Administrators or SYSTEM and rejects
    unsupported parent ACE layouts, so copied children are protected from their creation. Original archived
    inodes preserve their ownership and metadata. Native rename bookkeeping records identity, raw
    fingerprint and owner/group/ACL/DACL metadata fingerprint before subsequent durability steps.
    Compensation recaptures and compares all three independently of policy safety. At the first
    changed object it restores that edited object to the publication/archive path, refuses the inverse
    move and retains its administrator recovery directory. Private staging/manifest moves do not
    carry a native security fingerprint. The protocol never
    exposes arbitrary copy/delete/command operations. Native parent creation is registered immediately
    after mkdir, before ownership, ACL, chmod or fsync can fail, so compensation includes partial creation.
18. Requests/results are strict JSON (unknown/duplicate fields and trailing values rejected), nonce-bound,
    singly linked, owner-matched private files (`0600`, request root `0700`; protected owner/SYSTEM/admin
    DACLs on Windows). Requests are consumed once before mutation; results must match nonce/target/apply.
    macOS uses Security.framework argv, Linux `pkexec` argv, Windows ShellExecuteExW `runas` plus tested
    CRT quoting and exit-code wait. Cancellation cannot kill a helper midway through its transaction.
    Writing the success result is inside the compensation scope: delivery failure restores the original
    state when safe and reports the final publication/compensation outcome. Cross-filesystem capture or
    archive rename is an explicit safe failure; protected copying is not a cross-filesystem fallback.
19. `rootyard env` works without the desktop. Existing `rootyard cli` and `rootyard mcp` still require
   the localhost control server for projects, processes, logs, Docker, compose, and groups.

Reference implementation: `internal/projectenv`, `internal/projectenv/gitadapter`,
`internal/projectenv/codexadapter`, `env_cli.go`, `app_environments.go`.

## 4. Allowed And Forbidden

### Allowed Changes

- Add detector rules when tests cover expected files and suggested command.
- Add frontend-only transformation helpers when covered by `node:test`.
- Add Wails methods when a frontend feature needs a clear backend boundary.
- Add docker parser support through pure parser tests with fake CLI output.
- Add environment adapters through `projectenv.Adapter` without coupling the resolver to native file
  formats.

### Forbidden Changes

- Do not bypass `cmdparse` with ad-hoc command splitting.
- Do not read/write `runner.managed.status` outside `r.mu`.
- Do not call status/log callbacks while holding `r.mu`.
- Do not run `killTree` or other slow process cleanup under `r.mu`.
- Do not remove Unix account-login-shell wrapping without solving GUI PATH and `~` expansion.
- Do not trust frontend-provided file paths outside the project root.
- Do not push release tags from a non-main commit.
- Do not let CLI/MCP bypass the desktop process for runner, Docker, project, group, or log state.
- Do not persist control URL/token/PID/version into `config.json`.
- Do not pass unvalidated branch names to `git`, and do not add network git operations
  (`fetch`/`pull`/`push`) to `internal/git`.
- Do not write native Git or Codex configuration during environment discovery, resolution,
  preset/rule save, doctor, or diff. Apply requires an explicit preview and confirmation.
- Do not fetch, pull, push, merge, commit, or stash from project-environment code.
- Do not edit included Git config origins, bypass stale fingerprint checks, or apply a plan other than
  the one shown to the user.
- Do not access native Codex configuration outside its explicit native rule preview/application flow,
  infer management of arbitrary TOML keys, follow
  symlinks for project Codex configuration, or apply the dangerous permissions pair without the
  separate high-risk confirmation.

## 5. New Implementation Checklist

### Required

- [ ] Preserve project ID and command ID stability.
- [ ] Preserve old config compatibility through normalization.
- [ ] Keep runtime-only state out of `config.json`.
- [ ] Add or update Go tests for `internal/*` behavior changes.
- [ ] Regenerate Wails bindings after exported App signature changes.
- [ ] Keep environment configuration authoritative and environment state rebuildable.
- [ ] Preserve `inherit`, `set(value)`, and `clear` intent rather than inferring clear from absence.

### Conditional

- [ ] If changing `internal/runner` concurrency, run `$GO test -race ./internal/runner/`.
- [ ] If changing Wails build commands, keep `-tags webkit2_41` for Ubuntu 24.04.
- [ ] If changing docker behavior, cover parser/command construction with fake exec tests.
- [ ] If changing updater install/download, cover cancellation, mirror fallback, and verification paths.
- [ ] If changing project-environment locking, persistence, discovery, or apply, run
      `$GO test -race ./internal/projectenv/...`.
- [ ] If changing `internal/git`, cover non-repo, detached HEAD, dirty worktree, remote-only branches,
      and hostile branch names.

### Verification

- [ ] `export GO=/home/attson/sdk/go1.24.13/bin/go`
- [ ] `$GO test ./...`
- [ ] `$GO test -race ./internal/projectenv/...` for project-environment changes.
- [ ] Frontend pure tests with `node --test ...`
- [ ] `cd frontend && npm run build` for UI or binding changes.

## 决策记录

### 2026-08-18 Separate the product display name from the automation command

Keep `Rootyard` as the desktop display name and `rootyard` as the cross-platform CLI/MCP command.
The macOS DMG carries a PKG because drag-copy installation cannot create the PATH entry; versions
using the old DMG layout require one manual install to cross this packaging change.
