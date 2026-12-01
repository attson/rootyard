# Managed Resources And Skills Design

**Date:** 2026-11-30

**Status:** Approved for implementation

**Phase:** Unified configuration resources, managed targets, and Codex Skills

## 1. Summary

Rootyard will evolve Project Environments from a Git/Codex setting manager into a unified local
resource manager. Users interact with one Resource Pool, one Preset model, one Target inventory, and
one preview/apply/rollback workflow. The pool contains two resource kinds:

- setting values, currently the existing whitelisted Git and Codex values;
- immutable Skill versions, each backed by a complete copied Skill directory.

The implementation keeps type-specific executors behind that unified product model. Setting executors
continue to plan and write native Git/Codex configuration. The Skill executor scans, imports, versions,
links, archives, and restores Skill directories. Rootyard never invents a runtime loading mechanism:
after apply, Codex discovers Skills through its native `.agents/skills` and system/user locations.

Presets reference both setting values and exact Skill versions. A preset may be applied to the user
scope, system scope, or any number of registered repository or ordinary-directory targets. Every target
has one effective preset. An explicit target binding overrides a Directory Rule result. Within one
target, setting and Skill changes apply atomically; across a batch, targets are independent and partial
success is allowed.

## 2. Confirmed Product Decisions

1. The existing Configuration Pool becomes the **Resource Pool**. It presents Settings and Skills as
   resource kinds in one searchable/filterable surface.
2. Settings and Skills remain different internal payload types. Users do not manage separate pools.
3. A single Preset contains Git settings, Codex settings, and exact Skill-version references.
4. The same Preset can be assigned to user, system, and multiple directory targets.
5. Every target has at most one effective Preset. Exact manual binding wins over Directory Rules.
6. A managed directory may be a Git repository or an ordinary directory. Capabilities are detected;
   unsupported resource types are shown as not applicable, not treated as failures.
7. User and system targets are built in. Directory targets are durable records and can be added by a
   folder picker or accepted from scan results.
8. Scanning unknown roots produces candidates first. A directory becomes durable only after explicit
   user confirmation.
9. Skill resources are deduplicated by canonical content. Same-name, different-content Skills are
   retained as separate versions. One target cannot select two versions with the same Skill name.
10. Settings not selected by a Preset remain unmanaged. Clearing a setting is explicit. Skills use
    strict-set semantics: after apply, the target's native Skill directory contains only the selected
    set, while removed entries remain recoverable in Rootyard's archive.
11. Skill content is inspected in Rootyard but edited in an external editor or file manager during this
    phase.
12. System scans and previews require no elevation. System apply uses native operating-system
    authorization. Denial changes nothing and returns a blocked result.

## 3. Native Codex Contract

The implementation follows the current official Codex Skill contract:

- a Skill is a directory containing `SKILL.md`, with optional scripts, references, assets, and agent
  metadata;
- repository Skills are read from `.agents/skills` in each directory from the current working directory
  up to the repository root;
- user Skills are read from `$HOME/.agents/skills`;
- administrator Skills are read from `/etc/codex/skills` on supported Unix systems;
- symlinked Skill folders are supported and the link target is followed;
- native user-level enable/disable selectors live in `~/.codex/config.toml`, but Rootyard does not use
  those global selectors to simulate per-repository selection.

Rootyard applies repository selection by controlling links in the target's own `.agents/skills`
directory. It leaves bundled/system discovery rules and unknown Codex configuration intact.

## 4. Unified Domain Model

### 4.1 Resources

The authoritative configuration moves to strict schema version 3. Version 2 is migration input only.

```go
type ResourceKind string

const (
    ResourceSetting ResourceKind = "setting"
    ResourceSkill   ResourceKind = "skill"
)

type SkillResource struct {
    ID          string   `json:"id"`
    Name        string   `json:"name"`
    Description string   `json:"description,omitempty"`
    ContentHash string   `json:"contentHash"`
    Artifact    string   `json:"artifact"`
    Files       []string `json:"files"`
    CreatedAt   string   `json:"createdAt"`
}

type Resources struct {
    Settings        []PoolItem        `json:"settings"`
    IgnoredSettings []IgnoredPoolItem `json:"ignoredSettings"`
    Skills          []SkillResource   `json:"skills"`
}
```

Existing version 2 `pool.items` migrate to `resources.settings`; `pool.ignored` migrates to
`resources.ignoredSettings`. IDs and preset references remain stable. Skills are immutable versions:
editing imported files never mutates an existing resource. Rescanning changed content imports a new
version with a new ID and content hash.

Canonical Skill hashing includes normalized relative paths, file modes relevant to executability,
symlink-safe resolved file bytes, and the required `SKILL.md`. The Skill name comes from `SKILL.md`
metadata. Two resources with the same name and hash are one resource; the same name with another hash
is another version. Discovery paths are scan result metadata, not resource identity or authoritative
provenance.

### 4.2 Presets

```go
type Preset struct {
    ID          string   `json:"id"`
    Name        string   `json:"name"`
    Description string   `json:"description,omitempty"`
    Git         FieldMap `json:"git,omitempty"`
    Codex       FieldMap `json:"codex,omitempty"`
    SkillIDs    []string `json:"skillIds"`
}
```

`SkillIDs` is always serialized and contains exact immutable versions. Duplicate IDs, missing
resources, or two resources with the same Skill name are invalid. Settings preserve existing
`inherit | set | clear` behavior. Skill selection is the full desired set for an applicable target.

### 4.3 Targets And Bindings

```go
type TargetKind string

const (
    TargetUser      TargetKind = "user"
    TargetSystem    TargetKind = "system"
    TargetDirectory TargetKind = "directory"
)

type ManagedTarget struct {
    ID        string     `json:"id"`
    Kind      TargetKind `json:"kind"`
    Path      string     `json:"path"`
    Name      string     `json:"name,omitempty"`
    PresetID  string     `json:"presetId,omitempty"`
    CreatedAt string     `json:"createdAt"`
}
```

The user and system targets have stable reserved IDs and resolved native paths. Directory targets use
opaque IDs and normalized absolute paths. Duplicate directory paths are rejected. A missing directory
record remains visible so the user can restore the path or remove the record.

An exact `ManagedTarget.PresetID` is the effective preset when non-empty. Otherwise directory targets
use the existing shallow-to-deep Directory Rule resolver. User and system targets have no Directory
Rule fallback. A target with no effective preset is inspectable but has no desired changes.

### 4.4 Capabilities

Target inspection returns capabilities rather than forcing every resource type onto every target:

| Target | Settings | Skills |
|--------|----------|--------|
| User | none in this phase | `$HOME/.agents/skills` |
| System | none in this phase | native administrator Skill directory |
| Git repository | Git and Codex | `<target>/.agents/skills` |
| Ordinary directory | Codex where supported | `<target>/.agents/skills` |

The data model permits future user-level Codex setting support without changing the UI abstraction.

## 5. Storage Layout

Metadata remains in the authoritative `environments.json`. Large Skill content and recovery material
live beside it under a Rootyard-owned directory:

```text
<config-dir>/
  environments.json
  environment-state.json
  environment-resources/
    skills/<skill-resource-id>/...
    archives/<apply-id>/<target-id>/manifest.json
    archives/<apply-id>/<target-id>/entries/...
```

Artifact paths persisted in JSON are relative to `environment-resources`; absolute and escaping paths
are rejected. Artifact import uses a same-filesystem temporary directory, validates the complete copy,
flushes it, and atomically renames it. An authoritative document is updated only after the artifact is
durable. Failed metadata writes remove the unpublished artifact where possible.

Archives contain a manifest of original native entries, link targets, permissions, and the applied
resource IDs. Retention is long-lived. A future explicit cleanup feature may prune archives; automatic
age-based deletion is out of scope.

## 6. Scanning And Import

### 6.1 Scan scopes

The Resource Pool scan dialog exposes:

- built-in user and system Skill locations;
- all registered directory targets;
- saved custom scan roots;
- one-time folders chosen for the current scan.

Scanning a directory checks the directory's effective `.agents/skills` location and, when requested as
a discovery root, searches descendants using bounded traversal. It does not follow arbitrary directory
symlinks. A Skill folder itself may be a symlink; Rootyard resolves its target once, validates it, and
copies a safe snapshot.

### 6.2 Candidate handling

Known user/system/registered targets can import discovered Skills directly into the pool. A Skill found
under an unregistered directory produces a pending target candidate containing directory kind, path,
detected capabilities, and Skill summaries. The scan never silently registers it. Accepting a candidate
creates the durable target and imports its selected valid resources in one revision-checked operation.

Malformed `SKILL.md`, unreadable files, escaping links, duplicate names within one native directory, and
oversized artifacts produce structured warnings. Valid siblings continue importing. Scanning never
changes a native Skill directory.

## 7. Planning, Apply, And Rollback

### 7.1 Unified plan

A target plan contains provider subplans and one combined summary:

```text
TargetPlan
  target + effective preset + revision/fingerprint
  setting changes (Git/Codex)
  Skill changes (add link / replace link / archive native entry / unchanged)
  blockers + authorization requirement
```

Preview reads actual native state immediately before presenting the plan. The UI groups changes by
resource kind but confirms one target plan. Applying a stale plan is rejected; Rootyard never silently
replans during apply.

### 7.2 Target transaction

One target is the transaction boundary:

1. Recheck document revision, target identity, fingerprints, and blockers.
2. Create and flush an archive of every native entry that may change.
3. Stage setting files and the complete desired Skill link directory.
4. Atomically publish staged changes in deterministic provider order.
5. If any publish fails, restore all already-published providers from the archive.
6. Persist one target result containing provider results and rollback status.

Directory targets use user permissions. System targets perform the same preflight and staging without
elevation, then invoke a narrowly scoped platform helper for the final system-owned archive and swap.
The helper receives explicit source/destination paths and never executes a shell-composed command.
Authorization denial returns `authorization_denied`, changes no native state, and keeps the preview.

Batch apply processes targets independently. One target failure does not roll back successful targets.

### 7.3 Strict Skill set

For an applicable target, every native Skill entry not selected by the effective Preset moves into the
apply archive. Selected resources appear as links named by a collision-safe normalized Skill name and
pointing to Rootyard's immutable artifact. Existing correct links are unchanged. Conflicting filesystem
names, duplicate selected Skill names, broken links, and unarchivable entries block apply.

Rollback is an explicit operation on a successful apply record. It creates a new safety archive of the
current target, restores the chosen prior manifest atomically, and records a rollback result. Rollback
also uses native authorization for system targets.

## 8. User Experience

### 8.1 Resource Pool

The existing pool view is renamed Resource Pool. A segmented kind filter switches between Settings and
Skills without separate navigation pages. Skill rows show name, version/hash abbreviation, files,
preset count, and target count. The detail drawer shows description, exact hash, file tree, read-only
`SKILL.md`, scripts/references/assets inventory, referenced Presets, and effective targets.

Resource scan uses the existing scope dialog pattern and adds user/system/registered-directory scopes.
Pending directory candidates appear in the completion drawer with explicit Register and Ignore actions.

### 8.2 Presets

The existing Preset editor gains a Skills section with search, name grouping, exact-version choice, and
same-name conflict prevention. Settings and Skills save together under one revision. Preset list rows
show setting and Skill counts.

### 8.3 Targets

The current Repositories view becomes **Targets** (`目标` in Chinese). It lists built-in user/system
targets plus registered Git repositories and ordinary directories. Users can add a folder directly,
remove a durable directory target, bind/unbind one Preset, rescan, inspect effective resources, preview,
apply, and open apply history. Git status is a capability badge, not a prerequisite for registration.

Target details use a drawer. The primary list remains dense and full-width. Preview continues to use the
existing diff area, extended with Skill operations and rollback status.

### 8.4 Safety and accessibility

- Scans, imports, preset saves, and target registration never apply native changes.
- Apply always requires the displayed current plan and explicit confirmation.
- System authorization is requested only after confirmation.
- Long paths and hashes truncate visually but remain available through titles and accessible labels.
- All visible/accessibility copy is present in Simplified Chinese and English with exact key parity.
- Keyboard navigation covers kind filters, Skill selection, target binding, plan confirmation, and
  drawer close behavior.

## 9. Error Model

Stable codes include:

- `skill_not_found`, `invalid_skill`, `duplicate_skill`, `skill_name_conflict`;
- `skill_artifact_unavailable`, `skill_link_unsafe`, `skill_archive_failed`;
- `target_not_found`, `duplicate_target`, `target_unavailable`, `target_not_applicable`;
- `authorization_required`, `authorization_denied`;
- `resource_plan_stale`, `resource_apply_failed`, `resource_rollback_failed`.

Application-owned codes are localized at the UI boundary. Native paths, Skill names, parser details,
and operating-system errors remain raw diagnostic data.

## 10. Migration And Compatibility

On first load of version 2, the store performs an atomic version 3 migration under the existing file
lock:

1. Strictly validate the version 2 document.
2. Move pool arrays into `resources` without changing IDs or references.
3. Initialize every Preset with an empty `skillIds` array.
4. Initialize built-in user/system targets and an empty directory-target list.
5. Preserve Defaults, Directory Rules, setting resolution, and revision semantics.
6. Validate and atomically replace the document.

Version 1 still migrates through the existing version 1-to-2 conversion and then immediately to version
3 while holding the same lock. Existing `environment-state.json` remains rebuildable. Repository records
found only in state do not automatically become durable targets; they remain scan-derived until the user
registers them or binds a Preset.

Generated Wails APIs remain additive where possible. Existing setting pool operations continue through
compatibility methods while the frontend moves to resource terminology.

## 11. Testing Strategy

### Backend

- strict v2-to-v3 and v1-to-v3 migration equivalence;
- Skill parsing, canonical hashing, deduplication, executable modes, symlink safety, and atomic import;
- target CRUD, path normalization, built-in targets, missing paths, and manual-over-rule precedence;
- Preset Skill reference validation and same-name conflict rejection;
- scan scope behavior, pending candidates, partial warnings, and cancellation;
- plan operations for correct links, native directories, replacements, strict removals, and blockers;
- target transaction failure injection at every stage proving full rollback;
- stale plan rejection, batch partial success, rollback history, and authorization denial;
- race tests for store, scan, apply, and rollback paths.

### Frontend

- Resource Pool kind filters, Skill rows/drawer, scan candidates, and relationship counts;
- Preset exact-version selection and conflict prevention;
- Target add/remove/bind, capability display, manual precedence, preview, apply, and rollback;
- Chinese/English parity, reactive locale changes, accessible labels, and narrow/desktop layouts;
- generated binding integration and stale-revision recovery.

### End-to-end fixtures

Use temporary fake HOME, repository, ordinary directory, system root, and resource-store paths. No test
touches the developer's actual `~/.agents`, `~/.codex`, or `/etc/codex`. A fake privileged writer proves
authorization and transaction behavior; a small platform smoke test verifies argument construction only.

## 12. Delivery Order

1. Version 3 resource/preset/target schema and migration.
2. Immutable Skill artifact store and scanner.
3. Durable targets and effective-Preset resolution.
4. Unified target planning, atomic apply, archive, and rollback.
5. Wails bindings and Resource Pool UI.
6. Unified Preset Skills editor and Targets UI.
7. Platform authorization adapter, full regression, desktop visual verification, and release review.

Each step ships with tests before implementation. The desktop application remains usable for existing
setting workflows throughout development.
