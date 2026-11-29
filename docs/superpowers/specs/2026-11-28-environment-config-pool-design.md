# Environment Configuration Pool Design

**Date:** 2026-11-28

**Status:** Ready for written-spec review

**Phase:** Project Environments configuration reuse

## 1. Summary

Rootyard will add a persistent Configuration Pool to Project Environments. The pool stores unique,
whitelisted Git and Codex setting values discovered from project-local configuration or created by the
user. Environment Presets reference pool items instead of copying values. Global Defaults, Directory
Rule overrides, and request-scoped session overrides remain concrete because they are contextual
overrides rather than reusable configuration.

The authoritative `environments.json` format moves from version 1 to version 2. A version 1 document is
migrated atomically on first load: reusable preset values are deduplicated into pool items, preset
`set` intents become references, and existing default/rule behavior is preserved. Pool usage is derived
from current preset and rule relationships and is never persisted as a counter.

Scanning for pool values is an explicit manual action. It reuses repository discovery and the existing
Git/Codex adapters, reads only the approved project-local settings, and never writes native Git or Codex
configuration. Automatic repository scans continue to update only rebuildable discovery state.

## 2. Goals

- Keep one durable, deduplicated catalog of reusable Git and Codex setting values.
- Make every preset `set` intent reference a pool item with the same adapter and field.
- Show how many presets reference an item and which Directory Rules use those presets.
- Import safe values from discovered repositories without importing unknown settings or provenance.
- Support manual create, metadata edit, copy-as-new, delete, ignore, restore, and reference replacement.
- Preserve revision checks, strict JSON, resolution provenance, preview, fingerprints, dangerous-setting
  confirmation, and atomic native apply behavior.
- Migrate existing version 1 configuration without changing its resolved environments.
- Keep all new visible UI text in the global Simplified Chinese and English localization system.

## 3. Non-goals

- Arbitrary Git keys, arbitrary Codex TOML keys, secrets, environment variables, or launcher command
  variables.
- Repository provenance, first-seen paths, scan history, or per-repository copies on pool items.
- Direct pool references from Global Defaults, Directory Rules, or session overrides.
- Persisted usage counters or cached relationship indexes.
- Automatic native apply after scanning, pool edits, preset edits, or migration.
- Continuous filesystem watching, scheduled pool imports, or startup pool imports.
- Pool-to-pool inheritance, preset-to-preset inheritance, or multiple presets on one rule.
- A new CLI command family for pool administration in this phase.

## 4. Confirmed Product Model

### 4.1 Relationship graph

The only persisted relationship path is:

```text
PoolItem -> EnvironmentPreset -> Global Defaults or Directory Rule -> ResolvedEnvironment
```

A preset may reference one pool item per managed adapter/field. Defaults and Directory Rules still
reference at most one preset, then apply their concrete inline overrides. A Directory Rule never
references a pool item directly.

`inherit` and `clear` are intent operations, not reusable values, so they never create pool items.

### 4.2 Uniqueness

A pool item's identity key is the exact tuple `(adapter, field, value)`. Adapter and field names are
case-sensitive canonical identifiers. Values are compared exactly after JSON decoding; validation
requires a non-whitespace value but does not silently change user content. The supported adapters are
`git` and `codex`, and a field must belong to the existing whitelist for its adapter.

Two active items cannot have the same identity key. Display name, description, ID, and timestamps do
not affect uniqueness. Scanning and version 1 migration reuse an existing item for the same key.

### 4.3 Usage meaning

Usage is calculated from the current configuration on every read or render:

- **Preset usage:** distinct presets containing a direct `poolItemId` reference.
- **Global Defaults usage:** true when Global Defaults references one of those presets and its inline
  field does not replace the referenced field with `set` or `clear`.
- **Directory Rule usage:** rules that reference one of those presets and whose inline field does not
  replace the referenced field with `set` or `clear`.

The UI lists each matching preset and each matching rule's name and path. It does not claim that every
repository under a rule ultimately resolves to the item, because a deeper matching rule or session
override may replace it. Repository-effective usage remains available through the existing resolver
and preview, not through a persisted pool counter.

An item is considered **in use** for mutation safety whenever any preset references it, even if every
current rule later overrides that field.

## 5. Authoritative Schema Version 2

### 5.1 Complete example

```json
{
  "version": 2,
  "pool": {
    "items": [
      {
        "id": "pool_f65a9bdc",
        "adapter": "git",
        "field": "user.email",
        "value": "dev@company.example",
        "name": "Company email",
        "description": "Primary company identity",
        "createdAt": "2026-11-28T09:00:00Z",
        "updatedAt": "2026-11-28T09:00:00Z"
      },
      {
        "id": "pool_16ad9801",
        "adapter": "codex",
        "field": "sandbox_mode",
        "value": "workspace-write",
        "createdAt": "2026-11-28T09:01:00Z",
        "updatedAt": "2026-11-28T09:01:00Z"
      }
    ],
    "ignored": [
      {
        "adapter": "codex",
        "field": "model",
        "value": "retired-model",
        "ignoredAt": "2026-11-28T09:02:00Z"
      }
    ]
  },
  "defaults": {
    "presetId": "preset_company",
    "git": {
      "commit.gpgSign": { "mode": "set", "value": "true" }
    }
  },
  "presets": [
    {
      "id": "preset_company",
      "name": "Company",
      "description": "Company project defaults",
      "git": {
        "user.email": { "mode": "set", "poolItemId": "pool_f65a9bdc" },
        "tag.gpgSign": { "mode": "clear" }
      },
      "codex": {
        "sandbox_mode": { "mode": "set", "poolItemId": "pool_16ad9801" }
      }
    }
  ],
  "rules": [
    {
      "id": "rule_company",
      "name": "Company projects",
      "path": "/Users/example/Projects/Company",
      "recursive": true,
      "autoDiscover": true,
      "presetId": "preset_company",
      "git": {
        "user.email": { "mode": "set", "value": "team@company.example" }
      }
    }
  ]
}
```

`pool.items` and `pool.ignored` are always serialized as arrays, including when empty. Unknown fields,
trailing JSON, unsupported versions, duplicate IDs, duplicate active identity keys, duplicate ignored
identity keys, and an identity present in both active and ignored collections are rejected.

### 5.2 Domain types

The domain model adds these concepts:

```go
type AdapterName string

const (
    AdapterGit   AdapterName = "git"
    AdapterCodex AdapterName = "codex"
)

type PoolItem struct {
    ID          string      `json:"id"`
    Adapter     AdapterName `json:"adapter"`
    Field       string      `json:"field"`
    Value       string      `json:"value"`
    Name        string      `json:"name,omitempty"`
    Description string      `json:"description,omitempty"`
    CreatedAt   string      `json:"createdAt"`
    UpdatedAt   string      `json:"updatedAt"`
}

type IgnoredPoolItem struct {
    Adapter   AdapterName `json:"adapter"`
    Field     string      `json:"field"`
    Value     string      `json:"value"`
    IgnoredAt string      `json:"ignoredAt"`
}

type Pool struct {
    Items   []PoolItem        `json:"items"`
    Ignored []IgnoredPoolItem `json:"ignored"`
}

type FieldIntent struct {
    Mode       Mode   `json:"mode"`
    Value      string `json:"value,omitempty"`
    PoolItemID string `json:"poolItemId,omitempty"`
}
```

Timestamps are UTC RFC 3339 Nano strings. IDs remain opaque and stable. The service generates new IDs
with the `pool_` prefix; clients never construct semantic IDs.

### 5.3 Context-specific field validation

Validation distinguishes preset fields from concrete fields:

| Context | `set` requirement | Forbidden on `set` |
|---------|-------------------|--------------------|
| Preset persisted in v2 | matching `poolItemId` | `value` |
| Defaults, rule, session | valid concrete `value` | `poolItemId` |
| Preset save request | matching `poolItemId` or valid concrete `value` | both together |

For every context, `inherit` and `clear` must contain neither `value` nor `poolItemId`. A referenced
pool item must exist and its adapter and field must match the map containing the reference. The pool
item value is validated by the same existing Git or Codex field validator used for concrete values.

Allowing a concrete value in a preset save request preserves the offline CLI contract. The service
atomically upserts that value into the pool and persists only the resulting reference. Desktop UI
preset saves use `poolItemId` directly.

## 6. Version 1 Migration

The store recognizes only versions 1 and 2. Loading version 1 performs the following operation while
holding the existing configuration file lock:

1. Strictly decode and validate the complete version 1 document with version 1 rules.
2. Walk presets in stored order, Git whitelist order, then Codex whitelist order.
3. For each preset `set` intent, deduplicate `(adapter, field, value)` and create one pool item.
4. Replace that preset intent's `value` with the new item's `poolItemId`.
5. Leave preset `inherit` and `clear` intents unchanged.
6. Leave all Global Defaults and Directory Rule concrete fields unchanged.
7. Set `version` to 2, initialize empty ignored entries, and validate the complete v2 result.
8. Atomically replace `environments.json` using the existing `0600`, flush, rename, and directory-sync
   behavior before returning the migrated document and its new revision.

Migration pool IDs are generated through the same opaque ID generator as normal items. All migrated
items receive the same migration timestamp for `createdAt` and `updatedAt`. Migration failure leaves
the version 1 file untouched and returns a structured error. The migration is idempotent because a
successfully written document is version 2 on the next load.

Tests compare `Resolve` output before and after migration for representative defaults, multiple
presets, nested rules, `inherit`, `set`, and `clear` combinations. Migration never reads or writes a
repository's native configuration.

## 7. Pool Operations

All mutations require the current document revision and use the existing locked `Store.Update` path.
A stale revision returns `environment_stale` without changing the pool or references.

### 7.1 Create and edit

`SavePoolItem` creates an item when `id` is empty and edits an existing item otherwise. Create requires
adapter, field, and value. A matching ignored identity is removed because manual creation is an
explicit decision to restore it. A matching active identity returns `duplicate_pool_item` with the
existing item ID.

Name and description may always be edited. Adapter, field, or value may be edited in place only when
no preset references the item. Identity edits still enforce whitelist validation and uniqueness.
Editing updates `updatedAt` but preserves `createdAt`.

The UI's **Copy** command opens a new unsaved form prefilled from an item. The user must change at
least one identity component before saving because exact copies violate uniqueness.

### 7.2 Replace and migrate references

Editing the identity of an in-use item uses one atomic `ReplacePoolItem` operation. The request
contains the source ID, the replacement item data, the preset IDs whose direct references should
migrate, and whether to delete the source after migration.

The operation creates a new replacement item or reuses an existing item with the requested identity,
then rewrites only confirmed preset references from source ID to replacement ID. It rejects unknown
preset IDs and presets that do not reference the source. When `deleteSource` is true, every source
reference must be included; otherwise the request returns `pool_item_in_use` and changes nothing.
The source is not automatically ignored. This preserves history without preventing a future scan from
finding the old value again after explicit deletion.

### 7.3 Delete, ignore, and restore

- **Delete** removes an active item only when no preset references it. A later scan may add it again.
- **Ignore** requires an unused active item, removes it, and stores its identity plus `ignoredAt` in
  `pool.ignored`. Later scans count and skip it.
- **Restore** removes an ignored identity and creates a new active item with a new opaque ID. Manual
  metadata may be supplied at restore time.

Ignored entries appear in a dedicated UI filter and can be restored. They do not participate in
preset selection or usage calculations.

### 7.4 Error codes

The service adds these stable structured codes:

| Code | Meaning |
|------|---------|
| `pool_item_not_found` | Active pool ID does not exist |
| `pool_item_in_use` | Mutation or deletion would invalidate preset references |
| `duplicate_pool_item` | Active identity key already exists |
| `pool_reference_mismatch` | Referenced item adapter/field does not match its preset field |
| `ignored_pool_item_not_found` | Restore target does not exist in ignored entries |

Validation errors that are not pool-specific continue to use `invalid_environment`. Stale writes
continue to use `environment_stale`.

## 8. Scanning and Import

### 8.1 Explicit import entry point

The desktop adds:

```go
func (a *App) StartEnvironmentPoolScan(ruleIDs []string, revision string) (string, error)
```

It uses the existing cancellable scan event lifecycle but sends `ScanRequest{CollectPool: true,
Revision: revision}`. `StartEnvironmentScan` and automatic scans keep `CollectPool: false`, so existing
repository discovery remains read-only toward authoritative configuration.

The pool scan first discovers repositories for the selected rules. For each canonical repository and
each registered adapter it calls `Identify` and `Inspect`; it does not call `Plan`, `Apply`, or native
write helpers.

### 8.2 Import eligibility

An inspected value is eligible only when all conditions hold:

- adapter is exactly `git` or `codex`;
- field is on that adapter's existing whitelist;
- origin is the adapter's main project-local configuration (`MainConfig == true`);
- value is non-empty and passes existing field validation;
- the exact identity is neither already active nor ignored.

For Git, included local files are excluded even though inspection reports them. For Codex, only
root-level assignments from `<worktree>/.codex/config.toml` are inspected by the existing adapter.
Multiple project-local values for one Git key are considered independently and deduplicated by exact
identity.

Unknown settings are never requested from adapters. Inspection or validation failures become scan
warnings associated with the repository/adapter and do not stop independent repositories.

### 8.3 Commit behavior and result

Candidates are accumulated in memory and sorted by adapter, field, then value. If canceled, the scan
does not mutate the pool. Otherwise one revision-checked `Store.Update` upserts all candidates. A
stale revision adds no pool items and returns `environment_stale`; repository discovery state may
still have been refreshed because `environment-state.json` is an independent rebuildable file.

`ScanResult` gains an optional `poolImport` object:

```json
{
  "addedItemIds": ["pool_..."],
  "existing": 4,
  "ignored": 2,
  "invalid": 1
}
```

The completion event retains its current `scanId`, `result`, and optional `error` envelope. After a
successful pool import, the workspace reloads the environment document rather than splicing event
data into its local draft. Automatic scans never include `poolImport`.

## 9. Resolution and Safety

`Resolve` validates the v2 configuration, looks up each preset reference, and expands it to the same
concrete `FieldIntent{Mode: set, Value: ...}` currently consumed by the resolver and adapters. A
`ResolvedField` continues to report the preset as its source; pool metadata is catalog information,
not a new resolution layer.

All later behavior remains unchanged:

- matching rules are applied shallowest to deepest;
- each rule applies its referenced preset before inline overrides;
- session overrides apply last;
- preview shows concrete desired values and existing provenance;
- dangerous Codex combinations are evaluated from final concrete values;
- fingerprints and displayed `ChangePlan` values are checked again on apply;
- native Git and Codex files are changed only after explicit confirmation.

Pool mutations and preset reference changes can make repositories pending or drifted after the next
inspection, but they never invoke native apply.

## 10. Service and Binding Contracts

The core service adds revision-checked request types and methods for:

- `SavePoolItem`
- `ReplacePoolItem`
- `DeletePoolItem`
- `IgnorePoolItem`
- `RestoreIgnoredPoolItem`

Wails exposes one generated binding for each method using the existing `Environment` naming pattern.
The frontend calls generated bindings only. Exported Go type or App method changes require regenerating
`frontend/wailsjs/go/main/App.js`, `App.d.ts`, and `models.ts` with Wails.

Existing `SavePreset`, `ClonePreset`, `DeletePreset`, `SaveDefaults`, `SaveRule`, and resolution/plan/
apply method names remain stable. Clone copies pool references; it does not duplicate pool items.
Deleting a preset removes only its references and never deletes now-unused pool items.

The offline `rootyard env preset set --git-set/--codex-set` flags remain compatible: concrete request
values are atomically upserted and stored as references. CLI reads, diff, doctor, and apply continue to
receive concrete resolved values. New pool administration commands are deferred.

## 11. Desktop Experience

### 11.1 Navigation and layout

The Environments workspace sidebar becomes:

```text
Overview
Configuration Pool
Presets
Directory Rules
Repositories
```

The application-level Projects / Containers / Environments navigation and top bar do not move. The
pool view follows the existing quiet, work-focused environment manager layout: compact filters and
list on the left, one unframed detail/editor surface on the right. Mobile and narrow desktop layouts
preserve readable controls without overlapping the application navigation.

### 11.2 Pool list and detail

The list supports search plus adapter, field, usage, and Active/Ignored filters. Active rows show a
field label, value, optional name, and preset usage count. Selecting an active row shows:

- adapter, field, value, name, and description;
- number and names of referencing presets;
- Global Defaults usage when applicable;
- Directory Rule names and paths that use the reference without a same-field inline override;
- Edit metadata, Copy, Replace, Delete, and Ignore actions as permitted by usage.

Selecting an ignored row shows its adapter/field/value and a Restore action. Discovery provenance is
not displayed because it is not authoritative after import.

The toolbar provides manual create, multi-select, add to preset, and **Scan local configurations**.
Pool scan uses the current document revision, shows existing progress/cancel behavior, then reports
added, existing, ignored, and invalid counts.

### 11.3 Preset integration

Preset field mode controls remain `inherit`, `set`, and `clear`. For `set`, the editor displays a pool
selector filtered to the exact adapter and field. It also offers **Create pool item** inline; a
successful creation updates the revision and selects the new item without native apply.

Multi-select **Add to preset** requires no more than one selected item for each adapter/field. The user
selects an existing preset or creates one. If the preset already references a different item for that
field, the UI lists the conflicts and requires explicit replacement confirmation before one atomic
preset save. Non-conflicting fields are added together.

An in-use identity edit opens the replacement flow. It shows affected presets, allows selecting which
references to migrate, and offers source retention or deletion. Source deletion is disabled until all
references are selected. The confirmation describes saved configuration changes only and never
suggests that repositories were applied.

### 11.4 Localization and accessibility

All labels, empty states, errors, confirmations, filter options, usage descriptions, and scan summaries
are message keys in both `zh-CN` and `en`. Dynamic adapter, field, preset, and path values remain data.
Icon-only actions use Lucide icons and localized tooltips/accessible names. Tabs, filters, dialogs,
checkboxes, and selection states retain keyboard and screen-reader semantics.

## 12. Compatibility and Long-Lived Documentation

- Version 1 is accepted only as migration input; all writes produce version 2.
- Version 2 remains strict and rejects unknown fields rather than dropping them on write.
- `environment-state.json` stays rebuildable version 2 and is not a pool source of truth.
- Existing repository discovery, startup auto-scan, preview, apply, Doctor, and Wails event names stay
  compatible unless explicitly extended above.
- The implementation updates `docs/specs/DOMAIN_MODEL.md`, `RUNTIME_CONTRACTS.md`, `ARCHITECTURE.md`,
  and `FRONTEND_STYLE.md` so the pool contract is not left only in this dated design document.

## 13. Testing and Verification

### 13.1 Go domain and persistence

Focused tests cover:

- strict v2 decoding and normalization of empty collections;
- atomic v1 migration, deduplication, timestamps, and resolution equivalence;
- duplicate active/ignored identities and active-versus-ignored conflicts;
- preset reference existence and adapter/field matching;
- concrete defaults/rules/session validation;
- resolver expansion with preset provenance;
- manual create/edit/delete/ignore/restore and stale revisions;
- in-use mutation protection and atomic replacement/reference migration;
- concrete preset request upsert for CLI compatibility;
- pool usage including same-field inline override exclusion;
- scan import whitelist, main-project origin filtering, deduplication, ignored identities, cancellation,
  per-repository warnings, and stale completion;
- unchanged preview, dangerous-combination, fingerprint, and apply behavior.

### 13.2 Frontend

Pure `node:test` helpers cover document normalization, pool identity, filtering, usage derivation,
selection conflict detection, preset request creation, and bilingual error presentation. Mounted Vue
tests cover pool navigation, manual creation, scan completion reload, in-use replacement, ignored-item
restore, preset selection, multi-add conflicts, stale revision recovery, and narrow-layout behavior.

The global localization source audit must pass with no new visible literal allowlist entries.

### 13.3 Required final commands

```bash
/Users/attson/sdk/go1.23.12/bin/go test ./... -count=1
/Users/attson/sdk/go1.23.12/bin/go test -race ./internal/projectenv/...
cd frontend && npm test
cd frontend && npm run build
```

After implementation, run Wails binding generation before the final Go/frontend suites. Inspect the
live app at 1440x900 and 1024x768 in both languages, and verify the compact layout at a mobile-width
viewport. Confirm that the Configuration Pool view does not move or obscure top-level navigation and
that pool/preset changes never write native repository configuration without preview and apply.
