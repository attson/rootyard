# Rootyard Domain Model Spec

## Document Goal

This file fixes the vocabulary and aggregate boundaries used by Rootyard. Code changes, UI labels, and
AI-generated plans must use these terms consistently.

## 1. Problem Domain

Rootyard manages local project launchability and project environments: it turns filesystem directories
into persisted launch targets and runtime processes while centrally resolving repository-local Git and
Codex intent. Docker, files, logs, groups, environments, and updates remain in one desktop app.

## 2. Terminology

| Term | Code Identifier | Meaning | Code Location |
|------|-----------------|---------|---------------|
| Project | `store.Project` | Persisted local directory with launch configuration and detection metadata | `internal/store/model.go` |
| Launch Command | `store.LaunchCommand` | One runnable command configuration under a project | `internal/store/model.go` |
| Launch Group | `store.LaunchGroup` | Persisted list of project command references for batch start/stop | `internal/store/model.go` |
| Workspace | `Config.Workspaces` | Root directory scanned for project candidates | `internal/store/model.go` |
| Run ID | `runner.Spec.ID` | Runtime identity used for status and logs | `internal/runner/runner.go`, `app.go` |
| Detection Option | `store.DetectionOption` | Alternative detected type/command for one directory | `internal/store/model.go` |
| Compose Service | `docker.ComposeService` | Runtime aggregate view of one docker compose service | `internal/docker/docker.go` |
| Container State | `docker.ContainerState` | Runtime snapshot from `docker ps -a` | `internal/docker/docker.go` |
| File Entry | `filetree.Entry` | Direct child item in a project directory | `internal/filetree/filetree.go` |
| Editor Tab | `editorTabs` state | One open file in the project file editor, with its dirty flag and view mode | `frontend/src/components/fileExplorer/editorTabs.js` |
| Branch | `git.Branches` | Local/remote branch list plus worktree status for one project | `internal/git/git.go` |
| Control State | `control.State` | Runtime-only localhost control discovery for CLI/MCP | `internal/control/protocol.go` |
| App Settings | `store.AppSettings` | Cross-project language, shell, and log typography preferences | `internal/store/model.go` |
| Configuration Pool Item | `projectenv.PoolItem` | Deduplicated Git, Codex, Claude or Antigravity field value reusable through exact references | `internal/projectenv/model.go` |
| Environment Preset | `projectenv.Preset` | Named, reusable Git and Codex field intents independent of filesystem paths | `internal/projectenv/model.go` |
| Directory Rule | `projectenv.Rule` | Canonical directory path, match/discovery scope, optional preset, and inline overrides | `internal/projectenv/model.go` |
| Application Scope | `projectenv.ManagedTarget` | Durable user-global, system-global, or directory location where one Preset can take effect | `internal/projectenv/model.go` |
| Rule Scope | `projectenv.RuleScopeView` | Common operational view of a protected native rule, Global Defaults, or Directory Rule and its exact targets/capabilities | `internal/projectenv/rule_scope.go` |
| Global Redistribution | `projectenv.GlobalRedistributionResult` | Durable batch that reclaims all selected native configuration, proves the empty barrier, then republishes current effective rules | `internal/projectenv/global_redistribution.go` |
| Resolved Environment | `projectenv.ResolvedEnvironment` | Effective field intents and source provenance for one repository path | `internal/projectenv/model.go` |
| Change Plan | `projectenv.ChangePlan` | Immutable, fingerprint-bound preview of native adapter operations for one canonical target | `internal/projectenv/adapter.go` |

### Terminology Constraints

- Use "command" for persisted `LaunchCommand`; do not call it a "script" in config-facing code.
- Use "project" only for persisted launchable directories. A detected scan result becomes a project only
  after it is added to the store.
- Use "run ID" for runtime log/status IDs. Project IDs and command IDs are stable configuration IDs.
- Use "compose service" for Docker compose children. They are not `LaunchCommand` values.
- Use "environment preset" for reusable values and "directory rule" for path matching. Neither save
  operation implies repository mutation.
- A discovered repository is not a launcher `Project`; it becomes an Application Scope independently.

## 3. Bounded Contexts

### 3.1 Core Domain

The core domain is project launch management: `Project`, `LaunchCommand`, `LaunchGroup`, runtime
`runner.Status`, and ring-buffered logs.

### 3.2 Supporting Domains

| Context | Collaboration | Description |
|---------|---------------|-------------|
| Detection | Feeds store with suggested project type and command | Does not persist by itself |
| Docker | Provides runtime state and lifecycle for containers/compose | Does not write project config except compose detection metadata |
| File Browser | Reads and mutates files under a project root | Does not alter launch semantics |
| Git Branch | Reports and switches the project's git branch | Read-only toward launch config; local git operations only, never network |
| Updater | Manages application binary update state | Does not touch project config |
| Tray | Displays runtime count and exit controls | Delegates process state to runner/app |
| Local Control | Lets CLI/MCP call desktop runtime operations | Does not own business state |
| Project Environment | Resolves presets/rules and orchestrates repository plans | Separate authoritative config; Wails additively projects launcher Projects into scopes while the core service stays independent |
| Git Environment Adapter | Maps resolved intent to native Git inspection and apply | Owns Git layout and system `git`; resolver stays adapter-agnostic |
| Codex Environment Adapter | Maps resolved intent to project-level Codex TOML | Owns worktree identity, minimal TOML edits, and atomic replacement |

### 3.3 Generic Domains

| Context | Collaboration | Description |
|---------|---------------|-------------|
| Command Parsing | Used by detection and command edit save paths | Pure parser/serializer boundary |
| Theme System | Used by all frontend components | CSS variable contract, no business state |

### 3.4 Boundary Constraints

- `internal/store` owns persisted project/group/config shape. Runtime-only Docker/service/status values
  must not be added to config unless they become explicit product requirements.
- `internal/runner` owns process lifecycle. UI components must use Wails methods/events rather than
  assuming OS process behavior.
- `internal/filetree` always operates relative to a project root. It must not accept arbitrary absolute
  user paths from the frontend.
- `internal/projectenv` owns `environments.json` and rebuildable `environment-state.json`, not launcher
  `config.json`. Its core is independent of Wails and the desktop process.
- `internal/projectenv/gitadapter` alone interprets common directories, config origins, fingerprints,
  signing tools, and native Git mutations.
- `internal/projectenv/codexadapter` alone interprets `.codex/config.toml`, validates safe paths and
  managed values, and supplies parser-validated minimal text edits for project and native user/system
  files. Native settings publication is owned by the scope transaction, with system writes restricted to the privileged helper.

## 4. Aggregates

### 4.1 Project

| Attribute | Type | Meaning |
|-----------|------|---------|
| `ID` | string | `sha1(normalizedPath)` hex; de-duplication key |
| `Name` | string | Display name, usually directory basename |
| `Path` | string | Normalized absolute project root |
| `Command`, `Args`, `Cwd`, `Env` | legacy fields | Mirror default command for backward compatibility |
| `DetectedType` | string | Detector-selected type, for UI and compose mode |
| `AutoDetected` | bool | Whether type/command came from detector |
| `Commands` | `[]LaunchCommand` | Multi-command configuration |
| `ComposeFile` | string | Optional compose file path relative to project root |
| `DetectionOptions` | `[]DetectionOption` | Alternative project modes available in UI |

#### State Machine

```text
scan candidate -> persisted project -> missing project
```

| State | Meaning | Constraint |
|-------|---------|------------|
| scan candidate | Detector output not yet saved | May be discarded without config changes |
| persisted project | Exists in config | Must have stable `ID` and normalized command model |
| missing project | Config path no longer exists | Config is preserved until user removes it |

#### Unique Key Rules

| Condition | Participating Fields | Formula |
|-----------|----------------------|---------|
| Project de-duplication | normalized absolute path | `store.IDForPath(path)` |
| Store add idempotency | project ID | Existing path updates are not duplicated |

### 4.2 LaunchCommand

| Attribute | Type | Meaning |
|-----------|------|---------|
| `ID` | string | `default` for default command, otherwise 12-char stable hash |
| `Name` | string | Display label in command picker |
| `Command` | string | Executable token |
| `Args` | `[]string` | Argument tokens |
| `Cwd` | string | Working directory; empty is allowed in legacy data |
| `Env` | `map[string]string` | Environment overrides |
| `IsDefault` | bool | Exactly one normalized command should be default |

#### State Machine

```text
new command -> normalized command -> selected runtime command
```

| State | Meaning | Constraint |
|-------|---------|------------|
| new command | Frontend form row, may have empty ID | Save path assigns ID |
| normalized command | Stored command after `NormalizeProjectCommands` | One default; default ID is `default` |
| selected runtime command | User-selected command for start/log/status | Run ID includes project ID and command ID |

#### Unique Key Rules

| Condition | Participating Fields | Formula |
|-----------|----------------------|---------|
| Default command | default status | `ID == "default"` |
| Non-default command | project ID, command name, command token | first 12 chars of `IDForPath("command:"+projectID+":"+name+":"+line)` |
| Legacy upgrade | old `Project.Command` fields | converted into one default command |

### 4.3 LaunchGroup

| Attribute | Type | Meaning |
|-----------|------|---------|
| `ID` | string | Group identity |
| `Name` | string | Display label |
| `Items` | `[]GroupItem` | References to project command pairs |

| Associated Entity | Type | Load Mode | Meaning |
|-------------------|------|-----------|---------|
| `GroupItem.ProjectID` | string | Resolved at start/stop time | Target project |
| `GroupItem.CommandID` | string | Resolved at start/stop time | Target command |

#### State Machine

```text
saved -> starting -> partially started/running -> stopped
```

| State | Meaning | Constraint |
|-------|---------|------------|
| saved | Group exists in config | Items are references, not embedded command copies |
| starting | `StartGroup` iterates items | Result list reports per-item success/failure |
| running | One or more referenced run IDs are running | Group does not own process lifecycle beyond referenced runs |
| stopped | `StopGroup` stops referenced run IDs | Missing project/command references are skipped or reported by app layer |

### 4.4 Runtime Process

Runtime processes are not persisted aggregates. They are identified by run ID and represented by
`runner.Status`.

```text
stopped -> running -> exited
stopped -> error
running -> error
```

| State | Meaning | Constraint |
|-------|---------|------------|
| stopped | No known running process | Unknown run IDs return stopped |
| running | Process started and PID is known | Duplicate `Start` for same running ID is rejected |
| exited | Process returned an exit code | Runner appends an exit marker to logs |
| error | Start or wait failed outside ordinary exit code | Error status is reported through status event |

### 4.5 Managed Resources, Presets, And Application Scopes

`environments.json` schema version 3 owns `resources.settings`, `resources.ignoredSettings`,
`resources.skills`, `resources.skillPackages`, optional project-relative `skillDiscoveryPaths`, Global Defaults, Presets, Directory Rules, and durable Application Scopes stored as
`ManagedTarget` records. The built-in user scope may additionally persist an optional `skillSource`
and optional per-client `mcpSources` selections without changing the schema version. Version 1/2 are
migration inputs, never new-write formats. Migration atomically replaces the document under its lock,
deduplicates legacy concrete preset values, preserves IDs/references, and adds the built-in scopes.
It creates no separate backup; a failure before replacement preserves the original document. Launcher config and
rebuildable state keep their independent schema versions.

A **Resource** is a **Setting**, **Skill**, or structured **MCPServer**. MCP resources are selected
through `Preset.tools` or the built-in user scope's explicit per-client MCP source; `Preset.launchEnv`
holds an optional command-variable snapshot in the same Preset.
Legacy top-level `LaunchEnvPreset` records migrate into Presets without overwriting existing data.
Their detailed ownership and reference contracts are in `ENVIRONMENT_TOOLS.md`. A Setting preserves its
real source field and the first discovered non-secret source `{kind,id,label}`. Identity is the exact
`(adapter, field, canonical value)` tuple; ignored identities use the same tuple. Equal values discovered
from different source instances collapse to one Setting within an adapter, while different fields remain
distinct. Source metadata is provenance only and is not backfilled for legacy Settings.
The compatibility Go/API name `PoolItem` and persisted `poolItemId` field remain in use for Settings.
Setting usage is derived from Presets and their effective bindings; it is never persisted. In-use values
cannot be deleted/ignored. Replacement migrates only explicitly selected Preset references atomically.
Tool configurations also hold exact field-to-resource references in `poolItemIds`; cached direct values
may coexist, but referenced values win during resolution. Defaults, rules and targets protect their inline
references. A whole-client inline override suppresses inherited tool references. Structured tool values
use canonical JSON identity; native discovery and typed reference rules are defined in `ENVIRONMENT_TOOLS.md`.
Optional `settingFields` owns user-selected built-in fields and custom typed native keys for all four
adapters. Disabling a definition preserves resources/references; used custom definitions protect their
key, type and sensitivity. Missing registry data enables Git identity (`user.name`, `user.email`) and
AI clients' supported real connection fields; connection roles are derived from `adapter + field` only at
validation/launch time and are not persisted as `connection.*` or capability metadata. Other built-ins
remain available but unchecked. Explicit saved selections take precedence.

A **Skill** is an immutable, copied artifact identified by normalized name plus content hash. Metadata
contains an opaque ID, name, description, SHA256 hash, relative artifact path, sorted file inventory and
creation time. The authoritative copy lives at `environment-resources/skills/<id>/`; `SKILL.md` contains
validated name/description frontmatter. Import may resolve the selected native folder link once, but
nested links must stay within the artifact. Unsafe links, special files, traversal and over-limit content
are rejected. Reads use held directory handles and reject link traversal. Planning and publication checks
verify all canonical bytes, executable modes and the exact file inventory against the stored version;
edited content requires a new import. Scanning does not execute any
Skill script. Same-name different-content artifacts coexist; a Preset cannot select conflicting native
link names. In-use Skills cannot be removed.

Project Skill discovery always combines built-in `.agents/skills` and `.claude/skills` with the ordered
custom paths in `Config.skillDiscoveryPaths`. The persisted field contains custom values only; missing
data means no custom paths. Paths are normalized project-relative directory names and are shared by
resource scans, read-only target inspection and available Token estimates. Discovery directory containers
must not be links except for the exact same-project `.agents/skills -> ../.claude/skills` alias. Resolved
sources deduplicate, while publication remains fixed to `.agents/skills`.

Token estimates are derived read-only views, not Skill metadata or configuration resources. Skill views
separate catalog entry, body and optional additional text; scope views aggregate the selected managed
Skill versions and resolved AI configuration. Native `available` views instead aggregate observed
Skill paths and separately count non-sensitive native Codex settings; they require no Preset binding.
They carry the document revision, local estimation method, completeness and skipped-file information.
Managed projections do not assert installed state, and neither view measures actual model usage.
Bounds, exclusions and resolution are specified in `ENVIRONMENT_TOOLS.md`.

A **Skill Package** is a durable relationship over independently managed Skill resources, not a separate
resource pool or native directory. Its stable ID is derived from an authoritative recognizer's canonical
source identity; package source and member names are unique, and each installed member references one exact
immutable Skill ID. Expected but unavailable members retain their names with an empty `skillId`. Deleting an
otherwise unused Skill clears that reference without deleting the package member. Package metadata is stored
in `resources.skillPackages`; immutable Skill content remains stored and published through
`resources.skills` and `environment-resources/skills/<id>/`.

Rootyard creates verified package relationships only from built-in authoritative recognizers. Recognizers
use the fixed read-only Lark CLI catalog, with the Lark CLI installation lock as the user-scope fallback
when the executable is absent from the desktop process path (`cli:lark-cli`), the marked Codex bundled
`.system` container (`codex:system`), and explicitly enabled Codex plugin caches
(`codex-plugin:<plugin>@<marketplace>`).
Codex plugin packages are recognized only after the selected cache version and manifest identity are
validated. Prefixes, descriptions, timestamps, shared dependencies, and commands declared inside a Skill
never establish package identity. A failed recognizer preserves the last verified relationship.

A **Preset** has a stable opaque ID, display name, optional description, independent Git/Codex FieldMaps,
and an exact `skillIds` set. It has no path and does not inherit another Preset. Setting `set` intents
reference a matching `poolItemId`; Global Defaults, rule inline overrides and session fields remain
concrete. Presets referenced by defaults, rules or Application Scopes cannot be deleted.
Selecting a Skill Package while editing a Preset expands the currently installed package members into these
exact Skill IDs. Presets never store a dynamic package reference, so later package scans or updates do not
silently rewrite an existing Preset.

An **Application Scope** is a durable user-global, system-global, or directory destination. The persisted
compatibility type remains `ManagedTarget`, and `target_user` plus `target_system` always exist with fixed
IDs. Built-in scopes cannot be removed or renamed. User-level Skill discovery reads both
`~/.agents/skills` and `~/.codex/skills`: the former is the primary publication location, while the latter
is a discovery-only source during ordinary publication and rollback. The explicit rule-reclaim lifecycle
is the exception: it imports and clears every configured user Skill source, including additional discovery
paths, so a verified user-scope reclaim leaves no unmanaged native Skill copy behind. System Skills use `/etc/codex/skills`
(Windows: ProgramData/Codex/skills). Directory scopes have opaque IDs and canonical paths, need not be Git
repositories, and survive missing folders. Directories support local Codex plus Skills; Git is available
only for a valid repository. Built-in user and system scopes are protected native rules: both bind a Preset
and concrete inline Git/Codex overrides. The system scope always follows its Preset Skill source. The user
scope may instead persist a `custom` exact Skill ID set or `unmanaged`; a missing selection is legacy
`inherit`, which publishes the selected Preset Skills and remains unmanaged when no Preset is selected.
An explicitly empty custom set is still managed and plans removal of all native user Skills. No other
Application Scope, Directory Rule or Global Default accepts this override. The user scope may also persist
an independent MCP source for each of Codex, Claude and Antigravity: `inherit` reads that client's Preset
IDs incrementally, `custom` is an exact set including an explicitly destructive empty set, and `unmanaged`
leaves native MCP data untouched while other client settings remain applicable. A missing client entry is
the legacy whole-client incremental behavior; it is not silently migrated. Saving never applies native changes.
User Git selects `GIT_CONFIG_GLOBAL`, otherwise the native `.gitconfig`/existing XDG write location;
user Codex uses `$CODEX_HOME/config.toml` or `~/.codex/config.toml`. Native system Git/Codex paths are
platform-owned (`/etc/gitconfig`, `/etc/codex/config.toml` on Unix), never document-selected. Git rules
edit only the scope's main file; includes remain intact and are never modified. Native runtime loading
and precedence remain the responsibility of Git/Codex. Preview reads never create files or folders.
All providers use exact previews and retained rollback archives; system files cross the same privileged
transaction as Skills with separate fixed file destinations and archive slots. Ancestor links, special
files, oversized inputs and unapproved path changes are rejected.

Read-only repository inspection aggregates valid native Skill metadata from the project directory
(and its ancestors bounded by the nearest repository root), all configured user Skill sources, the
existing system directory, and the marked Codex built-in container. Each observed Skill carries its
scope, name, description and actual path. Missing locations are empty observations, never proposed
installation paths. Same-name sources are retained without inferring runtime precedence. This API
performs no artifact imports, native writes, or Preset/rule resolution. Observations include package IDs
and only the package metadata used by actual members. Membership uses the retained verified user catalog,
exact published artifact links, or the marked Codex built-in container; unverified project copies and
similar name prefixes remain standalone. Repository inspection never executes catalog commands.

Before the desktop boundary returns the environment document, persisted launcher Projects are normalized,
deduplicated, and additively synchronized into directory scopes. Synchronization reuses matching paths,
adds missing paths with the Project name, and retains missing directories as unavailable scopes. It never
removes scopes or overwrites existing names and Preset bindings when Projects change.

Directory-rule repository scans also synchronize discovered paths additively into ManagedTargets.
Rule preview performs discovery automatically and can register the rule directory itself when it contains
no Git repositories, supporting local Codex/Skills. These metadata operations never write native configs.
Rule planning validates every selected destination against the source rule (or the exact protected
user/system destination). Omitted selection discovers all eligible paths; an explicitly empty selection
returns no plans. Empty rule matches never fall through to the all-target planning API.

An explicit Application Scope `presetId` selects exactly that Preset and takes precedence over every rule/default
setting. Otherwise a directory uses the deepest matching Directory Rule and its normal resolution;
built-ins never inherit Directory Rules or directory defaults. Native inline settings override their selected
Preset, and can be managed without binding a Preset. An unbound Skill scope is unmanaged; inline settings
without a Preset never imply emptying the Skill directory. Empty legacy directory defaults are hidden
from the primary rule list; populated legacy defaults retain a compatibility editor and history.
A bound Preset with an empty `skillIds` is a deliberate empty strict set: every existing native Skill is
archived. User/directory scopes create or replace artifact links. System scopes publish independent
administrator-owned, hash-verified regular directories with readable files; matching snapshot content
remains unchanged. Every
unselected native entry is archived. No unmanaged native Skill is silently retained in a bound strict set.

A **Directory Rule** owns one canonical path; it can match that path alone or descendants when recursive.
It can select a Preset and override Setting fields inline. `AutoDiscover` authorizes discovery only.
Legacy setting resolution expands references, applies defaults, matching rules shallowest-to-deepest,
and request-scoped session fields. Manual scope binding bypasses these inherited layers.

A **Rule Scope** is the common lifecycle boundary for the protected user/system rules, populated Global
Defaults and each Directory Rule. It resolves exact Target IDs and native locations and reports Settings,
Skills and MCP inspect/reclaim/publish capabilities. Rule kind changes authorization and supported
resources only; it does not select a different lifecycle implementation. Reclaim imports safe native
configuration into Resources before physical clearing, including every configured user Skill source.
Publish consumes a one-shot fingerprint-bound authorization. Both retain parent operation history plus
authoritative Target/Tool child history and support reverse-order restore without overwriting outside edits.

A **Global Redistribution** is a durable orchestration batch over all deduplicated Application Scopes. It
reclaims each native location once, persists and verifies a global empty-state barrier, recomputes current
effective configuration using Defaults → shallow rule → deep rule → explicit Target priority, then
publishes. Whole-client tool resolution uses the last effective configured layer, with explicit Target
configuration taking precedence. Any failure restores publication children before reclaim children; an
unresolved external-edit guard leaves the batch `recovery_required` while imported Resource copies remain.
`environment-state.json.ruleOperations` and `.globalRedistributions` are derived durable coordination
records; Target/Tool archives and histories remain the recovery authority.

A resource scan imports supported Settings/Skills/MCP and registers discovered repositories and safe
native-configuration directories as durable ManagedTargets in the same revision-checked publication.
Registration preserves existing names and bindings, never creates launcher Projects, and never writes
native configuration. New scan-created scopes carry `pendingSkillImport` across rescans and restarts;
their Skills remain pending until explicit acceptance imports only the checked Skills and clears that
marker. Dismissing a candidate leaves its registered directory visible without importing its Skills.
Resource scans include configured user-global sources and every registered directory scope. User-global
paths are not registered as directories. Additional recorded folders are optional inputs; bounded
recursive traversal defaults to depth three. Discovery covers Git, native Codex/Claude settings, Skills
and supported client MCP files. A user-global scan also reads explicit enabled plugin entries from the
Codex user configuration, selects the highest valid semantic version from each matching plugin cache,
validates its manifest identity, and scans its conventional `skills/` directory without executing or
modifying the plugin. Plugin failures produce isolated warnings; disabled plugins and stale cache versions
are ignored. Unsafe links are rejected; stale, failed or canceled scans register nothing. Same-name MCP
resources are retained with conflict warnings.

A **TargetPlan** binds a config revision, target identity, effective Preset, ordered Setting plans and one
Skill plan to a content fingerprint. It includes warnings, blockers and `authorizationRequired`. Preview
and confirmation display exactly this object; apply rechecks it and never silently substitutes a new plan.
Each target is an independent transaction: Git, Codex, then Skills publish under target/native locks.
Failures compensate only owned publications; outside edits are preserved. Other targets can succeed.

An **ApplicationBatch** groups one explicit rule/global application. It snapshots source identity/name,
timestamp, destination paths and effective Preset identity/name before invoking the unchanged exact-plan
transaction engine. It records each PlanID, returned ApplyID and result, including rejected attempts.
Authoritative target history and archives remain responsible for rollback; batch metadata never replaces
transaction validation or retries native writes. If interrupted before result linking, PlanID can recover
the authoritative result from target history. Later rule/Preset edits never rewrite these snapshots.
The additive `applicationBatches` field lives in state schema version 2 alongside `targetHistory`.
The UI presents this history within Directory Rules; Repository Status is the directory inspection view.

A **TargetInspection** reports native Settings and installed Skills independently of rule resolution.
It contains no desired fields, preview fingerprint or apply authorization. Git observations include inherited
values and their native origins; Codex observations explicitly describe the directory-local configuration.
Repository readability and application history are separate facts, never a comparison with unapplied rules.

An **ArchiveManifest** records previous native paths, bytes/trees, modes, link text, absent entries,
created-parent markers, selected Skill IDs and transaction identity. Archives live at
`environment-resources/archives/<applyId>/<targetId>/`; history retains their relative manifest paths.
Rollback creates a new safety archive and restores the selected successful apply without consuming it.
It verifies every actual displaced provider object against that safety archive before publication and
verifies its own restored output before compensation, preserving outside edits regardless of locks.
A failed apply is also recoverable when it records a started publication, incomplete compensation and
a verified retained archive. A stale error alone does not imply that publication never began.
System publication and rollback use the same result/history shape through the privileged writer.
Authorization denial yields `authorization_denied` and changes no native/archive/history state.
The helper result explicitly carries publication and compensation state plus a retained administrator
recovery path when needed. History persistence recovery may replace only its own published fingerprint;
an outside edit stays intact for explicit recovery.
Unix native/archive objects retain their trusted reader group and read-only ACL policy through system
publication and rollback. The helper derives this policy from captured administrator-owned objects;
staged metadata is not authority to widen native access.
Installed system Skills are unchanged only when their canonical content and recursive administrator
security policy both match. Safe reader groups/ACLs are allowed; unsafe or unverifiable policy requires
authorized snapshot replacement. Preview fingerprints include owner/group/mode/ACL metadata, and the
helper verifies the expected native security fingerprint again after capturing the actual object.
System rollback restores the captured, verified administrator-controlled original archive object and
retains an independent archive copy. Its preexisting link text, including external links, is preserved
without reading link targets. New desired system snapshots never link to caller-owned artifacts.

#### Field Intent

| Intent | Resolution meaning | Final adapter behavior |
|--------|--------------------|------------------------|
| `inherit` | Preserve lower-layer intent | Unmanaged if no lower layer manages it |
| `set(value or poolItemId)` | Replace intent and provenance | Preset references a Setting; concrete layers use validated values |
| `clear` | Explicit removal | Remove the project-local assignment |

Git supports `user.name`, `user.email`, `user.signingKey`, `commit.gpgSign`, `tag.gpgSign`, `gpg.format`.
Codex supports `model`, `model_reasoning_effort`, `sandbox_mode`, `approval_policy`, `web_search`.
Model/reasoning values are non-empty free-form strings. Sandbox values are `read-only`, `workspace-write`,
`danger-full-access`; approval values are `untrusted`, `on-failure`, `on-request`, `granular`, `never`;
web search values are `disabled`, `cached`, `indexed`, `live`.

The native Git adapter identity is the canonical common directory; linked worktrees share one config.
Conflicting alias resolutions block with `shared_target_conflict`. Codex identity is the canonical
worktree root and `<worktree>/.codex/config.toml`. Native adapter `Target` is distinct from the durable
`ManagedTarget`. Fingerprints distinguish missing files, empty files, modes and raw malformed content
so rollback can recover native bytes even when current semantic parsing fails.

### 4.6 App Settings

`AppSettings.Language` is persisted in `config.json.settings.language` and accepts exactly
`system`, `zh-CN`, or `en`. Missing, zero-value, and unknown values normalize to `system`; this
backward-compatible migration keeps config schema version 1. The backend-normalized settings
returned by Wails are authoritative. `rootyard.settings.language` in browser storage is only a
non-authoritative startup cache used before backend settings load; it must not override the loaded
backend preference.

`App.FactoryReset` is an explicit destructive local operation behind a second Settings confirmation. It
deletes only Rootyard-owned launcher/environment files, retained environment resources and update cache;
the frontend then removes its exact Rootyard browser preference keys and quits. Launcher config is removed
last so partial failures remain retryable. Repositories, native AI/Git configuration, CC Switch data,
Docker containers and the config parent directory are never reset. The backend blocks new environment
scans and update downloads, cancels and waits for active work before deleting, and restores the local
control server when a partial failure leaves the application running.

## 5. Value Objects

| Value Object | Attributes | Notes |
|--------------|------------|-------|
| `runner.Spec` | `ID`, `Command`, `Args`, `Dir`, `Env` | One start request |
| `runner.LogLine` | `ID`, `Stream`, `Text` | `Stream` is `stdout` or `stderr` |
| `docker.Info` | `Available`, `Version`, `Reason` | Availability probe result |
| `filetree.FileBytes` | `Data`, `ModTime`, `IsBinary`, `TruncatedAt` | Used for editor/preview bytes |
| `projectenv.ResourceSource` | `Kind`, `ID`, `Label` | Non-secret source-instance provenance; kinds are manual, native, process-env and cc-switch |
| `projectenv.PoolItem` | `ID`, `Source`, `Adapter`, `Field`, `Value`, `Name`, `Description`, timestamps | Active reusable value with source-aware identity |
| `projectenv.IgnoredPoolItem` | `Source`, `Adapter`, `Field`, `Value`, `IgnoredAt` | Long-lived source-aware scan suppression identity |
| `projectenv.ManagedTarget` | `ID`, `Kind`, `Path`, `PresetID`, `SkillSource`, `MCPSources`, timestamps | Internal durable representation of an Application Scope; only `target_user` may persist independent Skill and per-client MCP sources |
| `projectenv.ResourceSelection` | `Mode`, `ResourceIDs` | User resource source: custom is an exact set including empty; unmanaged leaves that native resource kind untouched; missing Skill means inherit while a missing MCP client retains legacy incremental behavior |
| `projectenv.TargetLocation` | `Path`, `Role` | Derived primary publication or discovery-only location metadata |
| `projectenv.TargetPlan` | revision, target, Setting plans, Skill plan, fingerprint | Exact confirmed transaction input |
| `projectenv.FieldIntent` | `Mode`, `Value`, `PoolItemID` | Preset `set` uses `PoolItemID`; concrete `set` uses `Value`; other modes carry neither |
| `projectenv.Snapshot` | `Target`, `Fingerprint`, `Values`, `Issues`, `Exists` | Current adapter-native state and blockers |
| `projectenv.Target` | `ID`, `WorktreePath`, `CommonDir`, `ConfigPath` | Canonical adapter target plus an access path |
| `projectenv.TextEdit` | `Start`, `End`, `Replacement` | Exact parser-guided Codex edit stored in a displayed plan |

## 6. Data Mapping

| Storage | Entity | Description |
|---------|--------|-------------|
| `config.json.workspaces[]` | Workspace | Scan roots |
| `config.json.projects[]` | Project + LaunchCommand | Project config and commands |
| `config.json.groups[]` | LaunchGroup | Batch start/stop definitions |
| runner maps | Runtime Process | In-memory only |
| docker CLI snapshots | ContainerState, ComposeService | Runtime only |
| `<config>.control.json` | Control State | Runtime-only discovery, removed on shutdown |
| `config.json.settings` | App Settings | Cross-project runtime and log display preferences |
| `config.json.environmentPoolScanSources[]` | Optional Settings scan preferences | Selected source IDs only; defaults empty and never stores discovered credentials |
| `environments.json.resources.settings[]` | Setting Resource | Authoritative deduplicated active values referenced by presets |
| `environments.json.resources.ignoredSettings[]` | Ignored Setting identity | Authoritative long-lived identities excluded from manual import |
| `environments.json.resources.skills[]` | Skill Resource | Immutable artifact metadata |
| `environments.json.skillDiscoveryPaths[]` | Skill discovery configuration | Ordered custom project-relative read locations; built-ins are not persisted |
| `environments.json.targets[]` | Managed Target / Application Scope | Durable built-in and directory destinations; `target_user` alone may carry optional `skillSource` and per-client `mcpSources` selections |
| `environment-state.json.targetHistory` | TargetApplyResult | Apply/rollback records with retained archive references |
| `environment-resources/skills/<id>` | Skill artifact | Owned immutable content |
| `environment-resources/archives/<applyId>/<targetId>` | Archive | Native recovery data and manifest |
| `environments.json.defaults` | Global Defaults | First environment resolution layer |
| `environments.json.presets[]` | Environment Preset | Authoritative reusable intents whose `set` values reference pool item IDs |
| `environments.json.rules[]` | Directory Rule | Authoritative path-scoped field intents |
| `environment-state.json.repositories[]` | Repository records, aliases, and per-adapter states | Rebuildable version 2 scan/apply status; never resolution input; valid version 1 state migrates into the Git adapter entry |

## 7. Extension Registry

| Field | Scenario | Affects Unique Key | Purpose |
|-------|----------|--------------------|---------|
| `Project.ComposeFile` | Compose file disambiguation | No | Pass `-f` relative file to compose |
| `Project.DetectionOptions` | Switch between compose and ordinary command modes | No | UI type switch |
| `LaunchCommand.Env` | Per-command environment overrides | No | Launch-time env overlay |
| `LaunchCommand.Cwd` | Per-command working directory | No | Launch-time working dir |
