# Application Scopes Design

## Goal

Replace the user-facing Target abstraction with Application Scopes while preserving the existing
Target transaction, preview, apply, history, rollback, and authorization guarantees. User-level Skill
discovery must include both `~/.agents/skills` and `~/.codex/skills`, and registered Rootyard projects
must become durable directory scopes without requiring duplicate registration.

## Terminology

- **Resource Pool** answers what reusable Settings and Skills exist.
- **Preset** answers which exact Resources should be used together.
- **Directory Rule** answers which Preset is selected automatically for matching directories.
- **Application Scope** answers where a Preset takes effect.
- **Managed Target** remains the internal persisted and transactional representation of one Application
  Scope. Existing JSON field names, Wails bindings, Go types, error codes, and history records remain
  compatible.

The UI must not expose Target as the primary concept. Chinese uses `生效范围`; English uses
`Application Scopes`. The first table column is `生效位置` / `Effective location`.

## Scope Types

Rootyard exposes three scope categories:

1. **User global** is built in, cannot be renamed or removed, and binds one Preset. Its canonical Skill
   publication location remains `~/.agents/skills`.
2. **System global** is built in, cannot be renamed or removed, and binds one Preset. Its publication
   location remains the platform system Skill directory and retains the existing privileged transaction.
3. **Directory** is durable, can be renamed or removed, and binds one Preset. Registered Rootyard projects
   are added automatically; arbitrary existing directories can still be added manually.

A scope binds at most one Preset. Unsupported Resource kinds are not silently applied; existing capability
checks and preview behavior remain authoritative.

## Native Locations

`TargetView` gains derived `locations` metadata. A location has a path and role:

- `primary`: the canonical publication destination used by the current transaction engine.
- `discovery`: an additional read-only native source used during resource scanning.

User global reports `~/.agents/skills` as primary and `~/.codex/skills` as discovery. Duplicate normalized
paths are omitted. System and directory scopes report only their existing primary location.

This release does not publish or archive entries inside the discovery-only `~/.codex/skills` directory.
Writing multiple native Skill directories requires a future multi-destination atomic archive/apply/rollback
transaction. The UI must state the role through labels and must not imply that a discovery source is a
managed publication destination.

## Resource Scanning

Selecting user global in the unified scan inspects every configured user Skill source. Both sources are
known locations, so valid Skills import directly into the Resource Pool rather than becoming pending
directory candidates. Existing content-hash identity prevents duplicate artifacts from being added twice.
Warnings retain the concrete source path.

Directory-root traversal continues to discover only repository-native `.agents/skills` directories.
Adding a scan root never causes arbitrary `.codex/skills` descendants to be treated as repository Skills.

## Registered Projects

Before `GetEnvironmentDocument` returns, the Wails boundary loads Rootyard projects and asks the environment
service to add missing directory scopes in one locked update. Sync behavior is additive:

- Normalize and deduplicate project paths.
- Reuse an existing Target with the same path.
- Add a new durable directory Target for a missing path, using the project name.
- Do not remove a scope when a project is removed; it may contain a binding or history and remains a valid
  manually manageable directory scope.
- Do not overwrite an existing scope name or binding.
- Missing project directories are retained and reported unavailable by existing capability checks.

The sync runs before the environment document is returned, so the caller receives the new authoritative
revision and cannot immediately create a stale write.

## Interface

- Navigation label: `Application Scopes` / `生效范围`.
- Toolbar: search scopes, refresh status, add a custom scope.
- Columns: effective location, Preset binding, capabilities, status.
- Built-in labels: user global and system global.
- Drawer: scope details, native locations with role labels, Preset binding, effective source, Resources,
  issues, and history.
- Scan dialog: user-native Skills and registered directory scopes are automatic. The machine-wide Skill source
  is automatic only when its native directory exists. The primary controls manage additional folders and start
  the scan; bounded recursion depth remains under collapsed advanced options.

No explanatory onboarding panel is added. Existing icon controls and drawer interaction remain unchanged.

## Compatibility And Safety

- `environments.json` stays at schema version 3.
- Existing built-in and directory Target IDs and paths do not change.
- Existing Wails method names remain unchanged.
- Project synchronization never deletes or rewrites a Target.
- The system privileged path, fingerprint validation, authorization, archive, rollback, and link-safety
  behavior are unchanged.
- Runtime data under the worktree is never committed.

## Verification

- Go tests cover default user source paths, source deduplication, scanning both user sources, derived
  location metadata, and additive project synchronization.
- App boundary tests prove projects are synchronized before the returned environment revision.
- Frontend tests prove Chinese and English scope terminology, location roles, and unchanged binding/apply
  behavior.
- Full `make test`, frontend production build, and `git diff --check` must pass.
