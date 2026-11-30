# Managed Resources And Skills Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build one versioned Resource Pool for settings and Codex Skills, unified Presets, durable user/system/directory Targets, and previewed atomic apply/rollback through native program locations.

**Architecture:** Keep `internal/projectenv` as the authoritative domain and transaction boundary. Schema v3 stores setting metadata, immutable Skill metadata, Preset references, and durable Targets in `environments.json`; large Skill snapshots and apply archives live under `environment-resources`. Existing Git/Codex adapters remain type-specific setting executors, while a new Skill store/scanner/executor and target transaction coordinator expose one plan/apply/rollback surface through Wails and Vue.

**Tech Stack:** Go 1.23, Wails v2, Vue 3 Composition API, `node:test`, `vue-i18n`, `lucide-vue-next`, `gopkg.in/yaml.v3`, native filesystem links and platform authorization APIs.

**Spec:** `docs/superpowers/specs/2026-11-30-managed-resources-skills-design.md`

## Global Constraints

- The authoritative environment schema is exactly version `3`; versions `1` and `2` are migration inputs only.
- Resource Pool has one product surface and two payload kinds: `setting` and `skill`.
- Skill artifacts are immutable, copied into `environment-resources/skills/<skill-resource-id>`, and deduplicated by canonical content.
- Presets reference exact Skill resource IDs; one Preset cannot select two versions with the same Skill name.
- Built-in target IDs are exactly `target_user` and `target_system`; directory targets use opaque `target_` IDs and normalized absolute paths.
- Exact target binding overrides Directory Rules; user and system targets never fall back to rules.
- Settings retain `inherit | set | clear`; Skills use a strict desired set and archive unselected native entries instead of deleting them.
- Scan, import, Preset save, and target registration never write native Git/Codex/Skill state.
- Apply accepts only the displayed plan, rejects stale revisions/fingerprints, and is atomic per target; batch targets remain independent.
- System preview requires no elevation; system apply/rollback uses native OS authorization and denial changes no native state.
- All visible and accessibility copy has exact Simplified Chinese/English key parity and reacts to locale changes.
- Do not touch the developer's real `$HOME/.agents`, `$HOME/.codex`, or `/etc/codex` in tests; inject temporary roots.
- Preserve the current uncommitted Configuration Pool scan/drawer/column-width work and stage only files owned by each task.
- Local Go verification uses `SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go` on this machine.

## File Structure

- `internal/projectenv/model.go`: schema v3 resource, Preset, and target persisted types.
- `internal/projectenv/migration.go`: strict v1/v2 decode and conversion to v3.
- `internal/projectenv/validate.go`: cross-resource, Preset, target, path, and timestamp invariants.
- `internal/projectenv/paths.go`: config, resource, Skill artifact, staging, and archive paths.
- `internal/projectenv/skill_artifact.go`: safe Skill parsing, canonical hashing, copying, and immutable artifact publication.
- `internal/projectenv/skill_scan.go`: native Skill discovery, warnings, and pending target candidates.
- `internal/projectenv/target_service.go`: target CRUD, binding, capabilities, and effective Preset resolution.
- `internal/projectenv/resource_service.go`: unified resource import, usage, and compatibility setting-pool operations.
- `internal/projectenv/target_plan.go`: combined setting and Skill target plans with stale fingerprints.
- `internal/projectenv/skill_plan.go`: strict desired-set Skill operations and collision/blocker detection.
- `internal/projectenv/target_apply.go`: target transaction, archive manifest, publish compensation, apply history, and rollback.
- `internal/projectenv/privileged_writer*.go`: narrow platform authorization boundary.
- `app_environments.go`: additive Wails request/response methods and scan event bridge.
- `frontend/src/projectEnvironmentUi.js`: normalization, filtering, usage, conflicts, target presentation, and plan summaries.
- `frontend/src/components/environments/EnvironmentResourcePoolManager.vue`: unified Settings/Skills list and filters.
- `frontend/src/components/environments/EnvironmentSkillDrawer.vue`: Skill metadata, file inventory, `SKILL.md`, and relationships.
- `frontend/src/components/environments/EnvironmentPresetSkills.vue`: grouped exact-version Skill selection.
- `frontend/src/components/environments/EnvironmentTargetManager.vue`: dense target list, binding, preview/apply/history, and drawer.
- `frontend/src/i18n/messages/{en,zh-CN}.js`: exact-parity product copy.

---

### Task 1: Schema V3 And Lossless Migration

**Files:**
- Modify: `internal/projectenv/model.go`
- Modify: `internal/projectenv/validate.go`
- Modify: `internal/projectenv/store.go`
- Modify: `internal/projectenv/migration.go`
- Modify: `internal/projectenv/paths.go`
- Modify: `internal/projectenv/store_test.go`
- Modify: `internal/projectenv/validate_test.go`
- Modify: `internal/projectenv/paths_test.go`

**Interfaces:**
- Consumes: existing `PoolItem`, `IgnoredPoolItem`, `FieldMap`, strict JSON decoder, revision locking, and v1 migration helpers.
- Produces: `Config{Version, Resources, Defaults, Presets, Rules, Targets}`, `migrateV2([]byte, func(string)(string,error), time.Time, TargetPaths) (Config,error)`, and `Paths{Resources, Skills, Archives}`.

- [ ] **Step 1: Write failing schema and validation tests**

Add table tests named `TestStoreMigratesV2ToV3WithoutChangingSettingReferences`, `TestStoreMigratesV1DirectlyToV3`, `TestValidateConfigRejectsConflictingSkillVersions`, `TestValidateConfigRejectsDuplicateTargetPaths`, and `TestMarshalConfigAlwaysSerializesCollections`. Build fixtures with one setting reference, two same-name Skill versions, and reserved target IDs:

```go
cfg := Config{
    Version: 3,
    Resources: Resources{
        Settings: []PoolItem{{ID: "pool_model", Adapter: AdapterCodex, Field: "model", Value: "gpt-5", CreatedAt: now, UpdatedAt: now}},
        IgnoredSettings: []IgnoredPoolItem{},
        Skills: []SkillResource{
            {ID: "skill_review_a", Name: "review", ContentHash: strings.Repeat("a", 64), Artifact: "skills/skill_review_a", Files: []string{"SKILL.md"}, CreatedAt: now},
            {ID: "skill_review_b", Name: "review", ContentHash: strings.Repeat("b", 64), Artifact: "skills/skill_review_b", Files: []string{"SKILL.md"}, CreatedAt: now},
        },
    },
    Presets: []Preset{{ID: "preset_work", Name: "Work", SkillIDs: []string{"skill_review_a", "skill_review_b"}}},
    Targets: []ManagedTarget{builtInUserTarget(home, now), builtInSystemTarget(systemRoot, now)},
}
```

- [ ] **Step 2: Run the focused tests and confirm the version-2 model fails them**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(StoreMigratesV2ToV3WithoutChangingSettingReferences|StoreMigratesV1DirectlyToV3|ValidateConfigRejectsConflictingSkillVersions|ValidateConfigRejectsDuplicateTargetPaths|MarshalConfigAlwaysSerializesCollections)$' -count=1
```

Expected: FAIL because `Resources`, `SkillResource`, `ManagedTarget`, and schema version 3 do not exist.

- [ ] **Step 3: Introduce exact v3 persisted types and path roots**

Use these public shapes and constants:

```go
const CurrentConfigVersion = 3
const UserTargetID = "target_user"
const SystemTargetID = "target_system"

type ResourceKind string
const (
    ResourceSetting ResourceKind = "setting"
    ResourceSkill ResourceKind = "skill"
)

type SkillResource struct {
    ID string `json:"id"`
    Name string `json:"name"`
    Description string `json:"description,omitempty"`
    ContentHash string `json:"contentHash"`
    Artifact string `json:"artifact"`
    Files []string `json:"files"`
    CreatedAt string `json:"createdAt"`
}

type Resources struct {
    Settings []PoolItem `json:"settings"`
    IgnoredSettings []IgnoredPoolItem `json:"ignoredSettings"`
    Skills []SkillResource `json:"skills"`
}

type TargetKind string
const (
    TargetUser TargetKind = "user"
    TargetSystem TargetKind = "system"
    TargetDirectory TargetKind = "directory"
)

type ManagedTarget struct {
    ID string `json:"id"`
    Kind TargetKind `json:"kind"`
    Path string `json:"path"`
    Name string `json:"name,omitempty"`
    PresetID string `json:"presetId,omitempty"`
    CreatedAt string `json:"createdAt"`
}
```

Add `SkillIDs []string `json:"skillIds"`` to `Preset`; replace `Config.Pool` with `Config.Resources` and add `Targets []ManagedTarget`. Extend `PathsForConfig` with sibling `environment-resources`, `skills`, and `archives` directories.

- [ ] **Step 4: Implement strict v2/v1-to-v3 migration under the existing lock**

Define private `configV2` types that exactly match the old JSON shape. `migrateV2` moves `pool.items` to `resources.settings`, `pool.ignored` to `resources.ignoredSettings`, initializes every `Preset.SkillIDs`, and creates the two built-ins using injected `TargetPaths`:

```go
type TargetPaths struct { UserSkills, SystemSkills string }

func migrateV2(data []byte, newID func(string) (string, error), now time.Time, roots TargetPaths) (Config, error)
```

Change `migrateV1` to produce `configV2`, then call the same v2-to-v3 conversion before one atomic write. Normalize every slice to a non-nil empty array before validation and marshaling. Validate artifact paths with `filepath.IsAbs == false`, `filepath.Clean(path) == path`, and no `..` prefix.

- [ ] **Step 5: Run schema tests and the full projectenv package**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -count=1
```

Expected: PASS with all former setting-pool IDs and references unchanged after migration.

- [ ] **Step 6: Commit only schema files**

```bash
git add internal/projectenv/model.go internal/projectenv/validate.go internal/projectenv/store.go internal/projectenv/migration.go internal/projectenv/paths.go internal/projectenv/store_test.go internal/projectenv/validate_test.go internal/projectenv/paths_test.go
git commit -m "feat: migrate environment resources to schema v3"
```

### Task 2: Immutable Skill Artifact Store

**Files:**
- Create: `internal/projectenv/skill_artifact.go`
- Create: `internal/projectenv/skill_artifact_test.go`
- Modify: `internal/projectenv/errors.go`

**Interfaces:**
- Consumes: `Paths.Skills`, `SkillResource`, `atomicWriteFile`, `syncDirectory`, injected ID generator and clock.
- Produces: `SkillArtifactStore.Inspect(context.Context, string) (SkillInspection, error)`, `SkillArtifactStore.Import(context.Context, string, []SkillResource) (SkillResource, bool, error)`, and `SkillArtifactStore.ReadFile(SkillResource, string) ([]byte, error)`.

- [ ] **Step 1: Write failing parser, hash, safety, and atomicity tests**

Create tests `TestSkillArtifactInspectParsesFrontmatterAndSortsFiles`, `TestSkillArtifactHashTracksExecutableMode`, `TestSkillArtifactImportDeduplicatesCanonicalContent`, `TestSkillArtifactRejectsEscapingAndRecursiveSymlinks`, `TestSkillArtifactRejectsMissingOrMalformedSkillMarkdown`, and `TestSkillArtifactImportFailurePublishesNothing`. Fixtures use YAML frontmatter:

```markdown
---
name: review
description: Review changed code
---

# Review
```

Assert an imported resource uses `Artifact == "skills/"+resource.ID`, contains sorted slash-separated paths, and leaves no `.tmp-*` directory on injected rename or metadata failure.

- [ ] **Step 2: Run focused tests and verify missing store APIs**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run '^TestSkillArtifact' -count=1
```

Expected: FAIL because `SkillArtifactStore` is undefined.

- [ ] **Step 3: Implement safe inspection and canonical hashing**

Define:

```go
type SkillInspection struct {
    Name string
    Description string
    ContentHash string
    Files []string
}

type SkillArtifactStore struct {
    paths Paths
    newID func(string) (string, error)
    now func() time.Time
    maxBytes int64
    rename func(string, string) error
}
```

Walk without following directory symlinks. Resolve a symlinked Skill root once, require every resolved entry to stay within that root, reject special files, cap total bytes at `32 << 20`, hash `relative-path NUL normalized-mode NUL byte-length NUL bytes` in sorted order, and parse only the leading YAML frontmatter of `SKILL.md` with `yaml.v3`. Normalize modes to `0644` or `0755` based on executable bits so platform-only permission noise does not create versions.

- [ ] **Step 4: Implement durable import and safe reads**

Copy the complete inspected tree into a same-filesystem `.skill-<id>.tmp-*` directory, fsync files and directories, inspect the copy again, compare its hash, then atomically rename to `skills/<id>`. Return `(existing, false, nil)` when name and hash already exist in the authoritative resource list passed to `Import`; otherwise return the unpublished metadata and `true`. `ReadFile` accepts only a listed regular path and rejects absolute/escaping names.

- [ ] **Step 5: Run artifact tests and race tests**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run '^TestSkillArtifact' -count=1
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test -race ./internal/projectenv -run '^TestSkillArtifact' -count=1
```

Expected: PASS; unsafe links and malformed metadata return `invalid_skill` or `skill_link_unsafe`.

- [ ] **Step 6: Commit artifact store**

```bash
git add internal/projectenv/skill_artifact.go internal/projectenv/skill_artifact_test.go internal/projectenv/errors.go
git commit -m "feat: add immutable skill artifact store"
```

### Task 3: Durable Targets And Effective Preset Resolution

**Files:**
- Create: `internal/projectenv/target_service.go`
- Create: `internal/projectenv/target_service_test.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/resolver.go`
- Modify: `internal/projectenv/service_test.go`

**Interfaces:**
- Consumes: schema v3 `ManagedTarget`, `Config.Presets`, Directory Rules, `CanonicalRulePath`, injected home/system Skill roots.
- Produces: target CRUD requests, `TargetCapabilities`, `EffectivePreset`, and `Service.ListTargets`.

- [ ] **Step 1: Write failing target lifecycle and precedence tests**

Add `TestServiceSeedsBuiltInTargets`, `TestServiceAddDirectoryTargetAcceptsOrdinaryDirectory`, `TestServiceRejectsDuplicateNormalizedTargetPath`, `TestServiceKeepsMissingDirectoryTargetVisible`, `TestEffectivePresetManualBindingOverridesDirectoryRule`, and `TestEffectivePresetFallsBackToDeepestDirectoryRule`. Use a real temporary ordinary directory with no `.git` entry.

- [ ] **Step 2: Run target tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ServiceSeedsBuiltInTargets|ServiceAddDirectoryTarget|ServiceRejectsDuplicateNormalizedTargetPath|ServiceKeepsMissingDirectoryTargetVisible|EffectivePreset)' -count=1
```

Expected: FAIL because target service methods do not exist.

- [ ] **Step 3: Implement target requests and capabilities**

Use exact signatures:

```go
type AddTargetRequest struct { Revision, Path, Name string }
type UpdateTargetRequest struct { Revision, ID string; Name, PresetID *string }
type DeleteTargetRequest struct { Revision, ID string }
type TargetCapabilities struct { Git, Codex, Skills bool; Available bool }
type TargetView struct { Target ManagedTarget; Capabilities TargetCapabilities; EffectivePresetID string; EffectiveSource Source }

func (s *Service) AddTarget(context.Context, AddTargetRequest) (Document, error)
func (s *Service) UpdateTarget(context.Context, UpdateTargetRequest) (Document, error)
func (s *Service) DeleteTarget(context.Context, DeleteTargetRequest) (Document, error)
func (s *Service) ListTargets(context.Context) ([]TargetView, error)
func EffectivePreset(cfg Config, target ManagedTarget) (Preset, Source, bool, error)
```

Add `SourceTarget SourceKind = "target"`. Resolve selected paths with `filepath.Abs`, `filepath.EvalSymlinks`, and `filepath.Clean` at registration. Reject files and duplicates. Never delete built-ins. Detect Git with `.git` file/directory, Codex for available directory targets, and Skills for every built-in or available directory target.

- [ ] **Step 4: Implement exact-binding-over-rule resolution**

When `target.PresetID != ""`, return that Preset with `Source{Kind: SourceTarget, ID: target.ID}`. Otherwise call the existing shallow-to-deep rule resolver only for `TargetDirectory`; return no desired Preset for user/system targets. Binding an empty string explicitly unbinds and restores rule fallback.

- [ ] **Step 5: Run target and resolver suites**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(Service.*Target|EffectivePreset|Resolve)' -count=1
```

Expected: PASS, including missing-path visibility and manual precedence.

- [ ] **Step 6: Commit target domain**

```bash
git add internal/projectenv/target_service.go internal/projectenv/target_service_test.go internal/projectenv/service.go internal/projectenv/resolver.go internal/projectenv/service_test.go
git commit -m "feat: add durable managed targets"
```

### Task 4: Unified Preset References And Resource Relationships

**Files:**
- Create: `internal/projectenv/resource_service.go`
- Create: `internal/projectenv/resource_service_test.go`
- Modify: `internal/projectenv/pool.go`
- Modify: `internal/projectenv/pool_service.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/service_test.go`

**Interfaces:**
- Consumes: v3 Resources, `Preset.SkillIDs`, targets/effective Presets, and existing setting-pool mutation contracts.
- Produces: `ResourceUsage`, `Service.SkillResource`, extended `SavePresetRequest.SkillIDs`, and setting compatibility methods backed by `Resources.Settings`.

- [ ] **Step 1: Write failing Preset and relationship tests**

Add `TestServiceSavePresetPersistsExactSkillVersions`, `TestServiceSavePresetRejectsSameNameSkillVersions`, `TestServiceDeleteSkillRejectsReferencedResource`, `TestResourceUsageCountsPresetsAndEffectiveTargets`, and `TestPoolCompatibilityMethodsUseResourcesSettings`. Include one manual target and one rule-resolved target that share a Preset; assert target IDs are de-duplicated.

- [ ] **Step 2: Run relationship tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ServiceSavePreset.*Skill|ServiceDeleteSkill|ResourceUsage|PoolCompatibility)' -count=1
```

Expected: FAIL because `SkillIDs` is not accepted by service requests and usage only understands pool items.

- [ ] **Step 3: Extend Preset mutations with full Skill selection**

Change `SavePresetRequest` to carry a pointer so omitted compatibility calls preserve selection while an explicit empty list clears it:

```go
type SavePresetRequest struct {
    Revision string `json:"revision"`
    ID string `json:"id,omitempty"`
    Name *string `json:"name,omitempty"`
    Description *string `json:"description,omitempty"`
    Git FieldMap `json:"git,omitempty"`
    Codex FieldMap `json:"codex,omitempty"`
    SkillIDs *[]string `json:"skillIds,omitempty"`
}
```

Copy the list on write, reject duplicates/missing IDs/same-name versions through `ValidateConfig`, and copy `SkillIDs` when cloning.

- [ ] **Step 4: Implement unified relationships and compatibility setting APIs**

Define:

```go
type ResourceUsage struct {
    Presets []PresetReference `json:"presets"`
    Targets []TargetReference `json:"targets"`
}
func ResourceRelationships(cfg Config, resourceID string) (ResourceUsage, error)
func (s *Service) DeleteSkillResource(ctx context.Context, revision, id string) (Document, error)
```

For settings, keep `SavePoolItem`, `ReplacePoolItem`, ignore/restore, and `PoolItemUsage` names but read/write `cfg.Resources.Settings` and `IgnoredSettings`. For Skills, targets count only when their effective Preset selects the exact resource.

- [ ] **Step 5: Run resource and legacy setting-pool tests**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ServicePool|ServiceSavePreset|ServiceDeleteSkill|ResourceUsage|PoolItemUsage)' -count=1
```

Expected: PASS without changing legacy setting-pool behavior.

- [ ] **Step 6: Commit resource relationships**

```bash
git add internal/projectenv/resource_service.go internal/projectenv/resource_service_test.go internal/projectenv/pool.go internal/projectenv/pool_service.go internal/projectenv/service.go internal/projectenv/service_test.go
git commit -m "feat: unify preset resource relationships"
```

### Task 5: Resource Scanning And Pending Target Candidates

**Files:**
- Create: `internal/projectenv/skill_scan.go`
- Create: `internal/projectenv/skill_scan_test.go`
- Modify: `internal/projectenv/discovery.go`
- Modify: `internal/projectenv/pool_scan.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/service_test.go`

**Interfaces:**
- Consumes: `SkillArtifactStore`, built-in/registered target paths, saved custom roots from Wails, bounded discovery, and config revision.
- Produces: `ResourceScanRequest`, `ResourceScanResult`, `PendingTargetCandidate`, and atomic candidate acceptance.

- [ ] **Step 1: Write failing scope, warning, and candidate tests**

Create `TestResourceScanIncludesBuiltInsAndRegisteredTargets`, `TestResourceScanRootFindsNestedAgentsSkillsWithinDepth`, `TestResourceScanDoesNotFollowDirectorySymlinks`, `TestResourceScanImportsKnownTargetSkills`, `TestResourceScanReturnsUnknownDirectoryCandidate`, `TestResourceScanContinuesAfterMalformedSibling`, `TestAcceptTargetCandidateRegistersAndImportsAtomically`, and `TestResourceScanCancellationPublishesNothing`.

- [ ] **Step 2: Run focused scan tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ResourceScan|AcceptTargetCandidate)' -count=1
```

Expected: FAIL because unified resource scan types do not exist.

- [ ] **Step 3: Implement bounded Skill discovery with structured warnings**

Use these shapes:

```go
type ResourceScanRequest struct {
    Revision string `json:"revision"`
    IncludeUser bool `json:"includeUser"`
    IncludeSystem bool `json:"includeSystem"`
    TargetIDs []string `json:"targetIds"`
    Roots []string `json:"roots"`
    MaxDepth int `json:"maxDepth"`
}
type DiscoveredSkill struct { Path, Name, Description, ContentHash string; Files []string }
type PendingTargetCandidate struct { ID, Path string; Capabilities TargetCapabilities; Skills []DiscoveredSkill }
type ResourceScanResult struct { Imported, Existing []SkillResource; Candidates []PendingTargetCandidate; Warnings []Issue; Canceled bool }
```

Clamp depth to `1..6`, default `3`, prune `.git`, `node_modules`, vendor/build caches, and never descend into directory symlinks. A child of `.agents/skills` may be a symlink and is passed to the artifact inspector for one safe resolution.

- [ ] **Step 4: Import known scopes and accept unknown candidates transactionally**

Implement:

```go
func (s *Service) ScanResources(context.Context, ResourceScanRequest, func(ScanProgress)) (ResourceScanResult, error)
func (s *Service) AcceptTargetCandidate(context.Context, AcceptTargetCandidateRequest) (Document, error)
```

Import artifacts first, then publish all new metadata in one revision-checked `Store.Update`; if metadata fails, remove only artifacts created by this operation. Candidate IDs are opaque scan-local IDs. Acceptance re-inspects selected paths, registers the normalized directory, and publishes selected resource metadata under one config lock.

- [ ] **Step 5: Run scan, cancellation, and race tests**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ResourceScan|AcceptTargetCandidate)' -count=1
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test -race ./internal/projectenv -run 'Test(ResourceScan|AcceptTargetCandidate)' -count=1
```

Expected: PASS with valid siblings imported and no native Skill directory mutated.

- [ ] **Step 6: Commit unified scanning**

```bash
git add internal/projectenv/skill_scan.go internal/projectenv/skill_scan_test.go internal/projectenv/discovery.go internal/projectenv/pool_scan.go internal/projectenv/service.go internal/projectenv/service_test.go
git commit -m "feat: scan settings and skills into resource pool"
```

### Task 6: Unified Target Planning And Skill Operations

**Files:**
- Create: `internal/projectenv/skill_plan.go`
- Create: `internal/projectenv/skill_plan_test.go`
- Create: `internal/projectenv/target_plan.go`
- Create: `internal/projectenv/target_plan_test.go`
- Modify: `internal/projectenv/adapter.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/errors.go`

**Interfaces:**
- Consumes: effective Preset resolution, setting adapters, immutable artifacts, target capabilities, actual native Skill directory.
- Produces: `TargetPlan`, `SkillPlan`, strict Skill operations, blockers, authorization marker, and deterministic fingerprint.

- [ ] **Step 1: Write failing plan operation and stale-input tests**

Add `TestSkillPlanLeavesCorrectLinksUnchanged`, `TestSkillPlanAddsAndReplacesLinks`, `TestSkillPlanArchivesUnselectedNativeEntries`, `TestSkillPlanBlocksBrokenAndCollidingEntries`, `TestTargetPlanGroupsSettingsAndSkills`, `TestTargetPlanMarksUnsupportedProvidersNotApplicable`, and `TestTargetPlanFingerprintChangesWithNativeStateOrRevision`.

- [ ] **Step 2: Run plan tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(SkillPlan|TargetPlan)' -count=1
```

Expected: FAIL because combined plans and Skill operations are undefined.

- [ ] **Step 3: Implement Skill inspection and strict-set operations**

Define:

```go
type SkillOperation string
const (
    SkillUnchanged SkillOperation = "unchanged"
    SkillAddLink SkillOperation = "add_link"
    SkillReplaceLink SkillOperation = "replace_link"
    SkillArchiveEntry SkillOperation = "archive_entry"
)
type SkillChange struct { Name, Path, ResourceID, LinkTarget string; Operation SkillOperation }
type SkillPlan struct { NativePath, Fingerprint string; DesiredIDs []string; Changes []SkillChange; Warnings, Blockers []Issue }
```

Normalize link names to the validated Skill name, compare existing symlink targets after clean absolute resolution, include every native entry in the fingerprint, and block duplicate names, filesystem name collisions, escaping/broken links, special files, or unreadable entries.

- [ ] **Step 4: Implement one combined target plan**

Use exact public shapes:

```go
type TargetPlanRequest struct { TargetIDs []string `json:"targetIds"` }
type TargetPlan struct {
    ID, Revision, Fingerprint string
    Target ManagedTarget
    EffectivePresetID string
    SettingPlans []ChangePlan
    Skills SkillPlan
    Warnings, Blockers []Issue
    AuthorizationRequired bool
}
func (s *Service) PlanTargets(context.Context, TargetPlanRequest) ([]TargetPlan, error)
```

Read the config once, inspect actual provider state immediately, sort providers `git`, `codex`, `skills`, hash the config revision plus target identity plus provider fingerprints, and never turn unavailable capability into a failure when it is not applicable.

- [ ] **Step 5: Run target-plan and existing adapter-plan suites**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv/... -run 'Test(SkillPlan|TargetPlan|Plan)' -count=1
```

Expected: PASS and existing Git/Codex change plans remain byte-for-byte applicable.

- [ ] **Step 6: Commit planning layer**

```bash
git add internal/projectenv/skill_plan.go internal/projectenv/skill_plan_test.go internal/projectenv/target_plan.go internal/projectenv/target_plan_test.go internal/projectenv/adapter.go internal/projectenv/service.go internal/projectenv/errors.go
git commit -m "feat: plan unified target resources"
```

### Task 7: Atomic Target Apply, Archive, Stale Detection, And Rollback

**Files:**
- Create: `internal/projectenv/target_apply.go`
- Create: `internal/projectenv/target_apply_test.go`
- Create: `internal/projectenv/archive.go`
- Create: `internal/projectenv/archive_test.go`
- Modify: `internal/projectenv/state.go`
- Modify: `internal/projectenv/state_test.go`
- Modify: `internal/projectenv/service.go`

**Interfaces:**
- Consumes: displayed `TargetPlan`, adapters, Skill artifacts, `Paths.Archives`, config revision, and native fingerprints.
- Produces: per-target transaction result/history, strict Skill link publication, explicit rollback, and batch partial success.

- [ ] **Step 1: Write failure-injection transaction tests**

Create table test `TestApplyTargetRestoresEveryPublishedProviderOnFailure` with injected failure after archive, Git publish, Codex publish, and Skill publish. Add `TestApplyTargetRejectsStaleRevisionAndFingerprint`, `TestApplyTargetsAllowsPartialTargetSuccess`, `TestApplySkillsArchivesUnselectedEntries`, `TestRollbackCreatesSafetyArchiveAndRestoresManifest`, and `TestApplyHistoryPersistsLongTerm`.

- [ ] **Step 2: Run apply tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ApplyTarget|ApplyTargets|ApplySkills|Rollback|ApplyHistory)' -count=1
```

Expected: FAIL because target transactions and manifests do not exist.

- [ ] **Step 3: Implement flushed archive manifests and safe restoration**

Define:

```go
type ArchiveEntry struct { Provider, NativePath, StoredPath, LinkTarget string; Mode uint32; Existed, Symlink bool }
type ArchiveManifest struct { ApplyID, TargetID, CreatedAt string; SelectedSkillIDs []string; Entries []ArchiveEntry }
type TargetApplyStatus string
const (
    TargetApplySuccess TargetApplyStatus = "success"
    TargetApplyUnchanged TargetApplyStatus = "unchanged"
    TargetApplyStale TargetApplyStatus = "stale"
    TargetApplyBlocked TargetApplyStatus = "blocked"
    TargetApplyFailed TargetApplyStatus = "failed"
    TargetApplyRolledBack TargetApplyStatus = "rolled_back"
)
type TargetApplyResult struct { ApplyID, TargetID string; Status TargetApplyStatus; ProviderResults []ApplyResult; Issues []Issue; RolledBack bool }
```

Archive every setting config and native Skill entry that may change into `archives/<apply-id>/<target-id>/entries`, write `manifest.json` last with `0600`, fsync the tree, and restore by exact explicit paths only after validating they belong to the planned target roots.

- [ ] **Step 4: Implement deterministic publish and compensation**

Expose:

```go
func (s *Service) ApplyTargetPlans(context.Context, []TargetPlan) []TargetApplyResult
func (s *Service) RollbackTarget(context.Context, RollbackTargetRequest) TargetApplyResult
func (s *Service) TargetHistory(context.Context, string) ([]TargetApplyResult, error)
```

For each target independently: re-load revision, re-plan only for comparison, require exact plan ID/fingerprint equality, archive, apply Git then Codex, stage the complete Skill link directory beside the native path, rename it into place, and restore all published providers in reverse order on any error. Do not silently substitute the new plan. Record success, failure, stale status, provider results, and rollback outcome in rebuildable state while retaining archive manifests indefinitely.

- [ ] **Step 5: Run apply suites, race detector, and filesystem leak checks**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ApplyTarget|ApplyTargets|ApplySkills|Rollback|ApplyHistory)' -count=1
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test -race ./internal/projectenv -run 'Test(ApplyTarget|Rollback)' -count=1
```

Expected: PASS; injected failures reproduce original bytes, modes, links, and directory contents with no staging leftovers.

- [ ] **Step 6: Commit transaction layer**

```bash
git add internal/projectenv/target_apply.go internal/projectenv/target_apply_test.go internal/projectenv/archive.go internal/projectenv/archive_test.go internal/projectenv/state.go internal/projectenv/state_test.go internal/projectenv/service.go
git commit -m "feat: apply and rollback target resources atomically"
```

### Task 8: Wails APIs And Generated Bindings

**Files:**
- Modify: `app_environments.go`
- Modify: `app_environments_test.go`
- Modify: `app_test.go`
- Modify: `frontend/wailsjs/go/main/App.d.ts`
- Modify: `frontend/wailsjs/go/main/App.js`
- Modify: `frontend/wailsjs/go/models.ts`
- Modify: `site/docs/.vitepress/theme/components/mockWailsApp.mjs`
- Modify: `site/docs/.vitepress/theme/components/mockWails.test.mjs`

**Interfaces:**
- Consumes: Tasks 3-7 service methods and current cancellable scan manager.
- Produces: generated frontend calls for resources, targets, plans, apply, history, rollback, folder picking, and external reveal/open.

- [ ] **Step 1: Write failing Wails surface tests**

Add compile/runtime tests for `GetEnvironmentTargets`, `AddEnvironmentTarget`, `UpdateEnvironmentTarget`, `DeleteEnvironmentTarget`, `StartEnvironmentResourceScan`, `AcceptEnvironmentTargetCandidate`, `PlanEnvironmentTargets`, `ApplyEnvironmentTargetPlans`, `GetEnvironmentTargetHistory`, `RollbackEnvironmentTarget`, `ReadEnvironmentSkillFile`, and `OpenEnvironmentSkillArtifact`. Assert folder selection delegates to the current Wails dialog adapter and does not register automatically.

- [ ] **Step 2: Run binding-layer tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test . -run 'Test.*Environment(Target|Resource|Skill)' -count=1
```

Expected: FAIL because the new App methods are missing.

- [ ] **Step 3: Add thin App methods and reuse scan cancellation events**

Each App method calls `a.envService` with `a.environmentContext()` and returns domain values unchanged. `StartEnvironmentResourceScan(request)` uses the existing scan registry and emits the same `projectenv:scan-progress` / `projectenv:scan-complete` envelope; its result is `ResourceScanResult`. External open accepts only an existing authoritative Skill resource ID and resolves through the artifact store.

Keep the binding signatures request-object based and additive:

```go
func (a *App) GetEnvironmentTargets() ([]projectenv.TargetView, error)
func (a *App) AddEnvironmentTarget(projectenv.AddTargetRequest) (projectenv.Document, error)
func (a *App) UpdateEnvironmentTarget(projectenv.UpdateTargetRequest) (projectenv.Document, error)
func (a *App) DeleteEnvironmentTarget(projectenv.DeleteTargetRequest) (projectenv.Document, error)
func (a *App) StartEnvironmentResourceScan(projectenv.ResourceScanRequest) (string, error)
func (a *App) PlanEnvironmentTargets(projectenv.TargetPlanRequest) ([]projectenv.TargetPlan, error)
func (a *App) ApplyEnvironmentTargetPlans([]projectenv.TargetPlan) []projectenv.TargetApplyResult
```

- [ ] **Step 4: Regenerate bindings and update the embedded demo mock**

Run:

```bash
GO=/Users/attson/sdk/go1.23.12/bin/go
$($GO env GOPATH)/bin/wails generate module
```

Then extend `mockWailsApp.mjs` with in-memory schema-v3 resources and targets so public demo tests do not fail on missing binding names.

- [ ] **Step 5: Verify backend and mock binding parity**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test . -run 'Test.*Environment' -count=1
node --test site/docs/.vitepress/theme/components/mockWails.test.mjs
```

Expected: PASS and generated JS/TS contains every new exported method.

- [ ] **Step 6: Commit binding surface**

```bash
git add app_environments.go app_environments_test.go app_test.go frontend/wailsjs/go/main/App.d.ts frontend/wailsjs/go/main/App.js frontend/wailsjs/go/models.ts site/docs/.vitepress/theme/components/mockWailsApp.mjs site/docs/.vitepress/theme/components/mockWails.test.mjs
git commit -m "feat: expose managed resources through wails"
```

### Task 9: Resource Pool Settings And Skills UI

**Files:**
- Create: `frontend/src/components/environments/EnvironmentResourcePoolManager.vue`
- Create: `frontend/src/components/environments/EnvironmentSkillDrawer.vue`
- Modify: `frontend/src/components/environments/EnvironmentPoolScanDialog.vue`
- Modify: `frontend/src/components/environments/EnvironmentWorkspace.vue`
- Modify: `frontend/src/projectEnvironmentUi.js`
- Modify: `frontend/src/projectEnvironmentUi.test.mjs`
- Modify: `frontend/src/environmentPoolUi.test.mjs`
- Modify: `frontend/src/environmentPoolColumns.test.mjs`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`

**Interfaces:**
- Consumes: normalized schema v3 document, scan result/candidates, Wails resource methods, current drawer and resizable-column patterns.
- Produces: one Resource Pool with Settings/Skills segmented filter, Skill relationships/detail drawer, and candidate registration completion flow.

- [ ] **Step 1: Write failing pure helper and component-contract tests**

Add tests named `normalizes v3 resources and targets`, `filters resources by kind and search`, `counts skill preset and effective target relationships`, `groups same-name skill versions`, `resource pool switches settings and skills without navigation`, `skill drawer renders file inventory and raw markdown`, and `scan completion exposes register and ignore candidate actions`.

- [ ] **Step 2: Run frontend tests and verify failure**

Run:

```bash
node --test frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentPoolUi.test.mjs frontend/src/environmentPoolColumns.test.mjs
```

Expected: FAIL because v3 resources, Skill rows, and the kind segmented control are absent.

- [ ] **Step 3: Normalize v3 while accepting Go casing and v2 compatibility fixtures**

Return this stable frontend shape:

```js
{
  revision,
  config: {
    version: 3,
    resources: { settings: [], ignoredSettings: [], skills: [] },
    presets: [{ id, name, description, git, codex, skillIds: [] }],
    targets: [{ id, kind, path, name, presetId, createdAt }],
    defaults,
    rules,
  },
}
```

Keep `config.pool.items/ignored` aliases derived from resources until all existing Pool child components have moved, so the current dirty scan/drawer tests remain usable.

- [ ] **Step 4: Build the unified dense list and Skill drawer**

Use a two-option segmented control, not a new navigation route. Settings render the existing list/actions. Skill rows show name, 12-character hash, file count, Preset count, and target count. Reuse the current full-height drawer pattern; render description, exact hash, file tree, raw read-only `SKILL.md`, scripts/references/assets inventory, Presets, targets, and icon buttons with localized titles for open/reveal.

- [ ] **Step 5: Extend scan scopes and candidate completion**

The scan dialog includes user, system, registered targets, saved custom roots, and one-time roots. Unavailable roots remain visible/disabled. Completion renders candidates with checkboxes for valid Skill imports plus explicit Register and Ignore commands; closing without registering leaves config unchanged.

- [ ] **Step 6: Verify frontend tests and production build**

Run:

```bash
node --test frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentPoolUi.test.mjs frontend/src/environmentPoolColumns.test.mjs frontend/src/i18n/messages.test.mjs
cd frontend && npm run build
```

Expected: PASS with no horizontal growth at the compact list contract.

- [ ] **Step 7: Commit Resource Pool UI**

```bash
git add frontend/src/components/environments/EnvironmentResourcePoolManager.vue frontend/src/components/environments/EnvironmentSkillDrawer.vue frontend/src/components/environments/EnvironmentPoolScanDialog.vue frontend/src/components/environments/EnvironmentWorkspace.vue frontend/src/projectEnvironmentUi.js frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentPoolUi.test.mjs frontend/src/environmentPoolColumns.test.mjs frontend/src/i18n/messages/en.js frontend/src/i18n/messages/zh-CN.js
git commit -m "feat: show settings and skills in resource pool"
```

### Task 10: Preset Skills Editor

**Files:**
- Create: `frontend/src/components/environments/EnvironmentPresetSkills.vue`
- Modify: `frontend/src/components/environments/EnvironmentPresetManager.vue`
- Modify: `frontend/src/projectEnvironmentUi.js`
- Modify: `frontend/src/projectEnvironmentUi.test.mjs`
- Create: `frontend/src/environmentPresetSkillsUi.test.mjs`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`

**Interfaces:**
- Consumes: Preset `skillIds`, Skill resources grouped by name/hash, `SaveEnvironmentPreset` pointer semantics.
- Produces: searchable exact-version selection with one version per name and combined settings/Skills save.

- [ ] **Step 1: Write failing selection and save-contract tests**

Test `groups versions by skill name`, `selecting a new version replaces the same-name version`, `clearing selection sends an explicit empty skillIds list`, `preset row reports setting and skill counts`, and `keyboard selection exposes checked state and version label`.

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
node --test frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentPresetSkillsUi.test.mjs
```

Expected: FAIL because Preset Skills helpers/component do not exist.

- [ ] **Step 3: Implement pure immutable selection helpers**

Export:

```js
export function groupSkillVersions(skills = [])
export function selectSkillVersion(skillIds, selectedId, skills)
export function presetResourceCounts(preset)
```

`selectSkillVersion` removes any ID whose resource has the selected resource's name, appends the exact selected ID, and returns a new sorted array. Missing resource IDs are retained for diagnostic display but block Save.

- [ ] **Step 4: Add Skills tab and combined Save payload**

Add a `Skills` tab beside setting fields and usage. Use search plus name groups with a native radio group for exact version and a checkbox/toggle for inclusion. The existing Save button sends Git, Codex, and `skillIds` in one revision-checked request; no selection action calls apply.

- [ ] **Step 5: Verify Preset and i18n tests**

Run:

```bash
node --test frontend/src/environmentPresetSkillsUi.test.mjs frontend/src/projectEnvironmentUi.test.mjs frontend/src/i18n/messages.test.mjs frontend/src/i18n/sourceAudit.test.mjs
cd frontend && npm run build
```

Expected: PASS in both locales with exact catalog parity.

- [ ] **Step 6: Commit Preset Skills UI**

```bash
git add frontend/src/components/environments/EnvironmentPresetSkills.vue frontend/src/components/environments/EnvironmentPresetManager.vue frontend/src/projectEnvironmentUi.js frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentPresetSkillsUi.test.mjs frontend/src/i18n/messages/en.js frontend/src/i18n/messages/zh-CN.js
git commit -m "feat: select exact skill versions in presets"
```

### Task 11: Targets UI, Binding, Preview, Apply, And History

**Files:**
- Create: `frontend/src/components/environments/EnvironmentTargetManager.vue`
- Create: `frontend/src/components/environments/EnvironmentTargetDrawer.vue`
- Create: `frontend/src/components/environments/EnvironmentTargetHistory.vue`
- Modify: `frontend/src/components/environments/EnvironmentWorkspace.vue`
- Modify: `frontend/src/components/environments/EnvironmentDiffPanel.vue`
- Modify: `frontend/src/projectEnvironmentUi.js`
- Modify: `frontend/src/projectEnvironmentUi.test.mjs`
- Modify: `frontend/src/environmentWorkspaceUi.test.mjs`
- Create: `frontend/src/environmentTargetUi.test.mjs`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`

**Interfaces:**
- Consumes: target CRUD/list, effective binding metadata, `TargetPlan[]`, target apply results/history/rollback, folder picker, existing explicit confirmation flow.
- Produces: renamed Targets view with built-ins and directories, manual binding, capabilities, plan/apply, history, and rollback.

- [ ] **Step 1: Write failing target presentation and workflow tests**

Test `targets view replaces repositories navigation`, `target rows show user system git and ordinary capabilities`, `manual binding label overrides rule source`, `folder pick does not persist before confirmation`, `blocked and unavailable targets cannot apply`, `apply sends the displayed plans unchanged`, `stale target keeps preview for re-preview`, and `history rollback requires explicit confirmation`.

- [ ] **Step 2: Run target UI tests and verify failure**

Run:

```bash
node --test frontend/src/environmentTargetUi.test.mjs frontend/src/environmentWorkspaceUi.test.mjs frontend/src/projectEnvironmentUi.test.mjs
```

Expected: FAIL because repository-only UI has no durable target commands.

- [ ] **Step 3: Implement target normalization and summaries**

Export pure helpers:

```js
export function normalizeTargetView(value)
export function targetStatus(target, plan, result)
export function targetPlanSummary(plan)
export function canApplyTarget(plan)
export function mergeTargetHistory(history, result)
```

Manual source is rendered from stable code `target`; rule source includes raw rule name/path; user/system never display rule fallback. Worst blocker/status semantics remain consistent with the existing repository UI.

- [ ] **Step 4: Build dense full-width Targets list and detail drawer**

List built-in targets first, then directories by name/path. Actions use icons for add, rescan, open, preview, apply, history, and remove. The drawer contains editable name, Preset select with unbind option, effective source, capabilities, desired resources, current issues, and history. Built-ins cannot be removed or renamed.

- [ ] **Step 5: Extend preview/apply/history interaction**

Group the diff by Settings and Skills inside each target. Display `add_link`, `replace_link`, and `archive_entry`, authorization requirement, blockers, and rollback status. Require the existing exact-plan confirmation before apply, plus native authorization only after confirmation. Keep the exact `TargetPlan` objects in component state and pass them unchanged to Wails.

- [ ] **Step 6: Verify target UI, localization, and build**

Run:

```bash
node --test frontend/src/environmentTargetUi.test.mjs frontend/src/environmentWorkspaceUi.test.mjs frontend/src/projectEnvironmentUi.test.mjs frontend/src/i18n/messages.test.mjs frontend/src/i18n/sourceAudit.test.mjs
cd frontend && npm run build
```

Expected: PASS, with long paths truncated by CSS and available in `title`/accessible labels.

- [ ] **Step 7: Commit Targets UI**

```bash
git add frontend/src/components/environments/EnvironmentTargetManager.vue frontend/src/components/environments/EnvironmentTargetDrawer.vue frontend/src/components/environments/EnvironmentTargetHistory.vue frontend/src/components/environments/EnvironmentWorkspace.vue frontend/src/components/environments/EnvironmentDiffPanel.vue frontend/src/projectEnvironmentUi.js frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentWorkspaceUi.test.mjs frontend/src/environmentTargetUi.test.mjs frontend/src/i18n/messages/en.js frontend/src/i18n/messages/zh-CN.js
git commit -m "feat: manage and apply resource targets"
```

### Task 12: System Authorization, Documentation, And Full Verification

**Files:**
- Create: `internal/projectenv/privileged_writer.go`
- Create: `internal/projectenv/privileged_writer_darwin.go`
- Create: `internal/projectenv/privileged_writer_linux.go`
- Create: `internal/projectenv/privileged_writer_windows.go`
- Create: `internal/projectenv/privileged_writer_test.go`
- Create: `system_helper.go`
- Modify: `main.go`
- Modify: `docs/specs/ARCHITECTURE.md`
- Modify: `docs/specs/DOMAIN_MODEL.md`
- Modify: `docs/specs/RUNTIME_CONTRACTS.md`
- Modify: `docs/specs/FRONTEND_STYLE.md`
- Modify: `README.md`

**Interfaces:**
- Consumes: target apply/rollback archive requests with explicit sources/destinations and system authorization requirement.
- Produces: native platform authorization adapter, narrow helper mode, denied/no-change guarantee, long-lived contracts, and release-quality verification evidence.

- [ ] **Step 1: Write failing authorization boundary tests**

Add `TestSystemApplyDenialChangesNothing`, `TestPrivilegedRequestRejectsRelativeAndOutOfRootPaths`, `TestPrivilegedRequestContainsNoShellCommand`, `TestSystemHelperAppliesOnlyDeclaredArchiveSwap`, and `TestSystemRollbackUsesAuthorization`. Use a fake `PrivilegedWriter` for state behavior and temporary roots for helper validation.

- [ ] **Step 2: Run authorization tests and verify failure**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv . -run 'Test(System|Privileged)' -count=1
```

Expected: FAIL because the privileged writer is undefined.

- [ ] **Step 3: Implement the narrow cross-platform authorization interface**

Define:

```go
type PrivilegedOperation struct { Source, Destination, Archive string; ExpectedFingerprint string }
type PrivilegedRequest struct { TargetID, ApplyID string; Operations []PrivilegedOperation }
type PrivilegedWriter interface { Apply(context.Context, PrivilegedRequest) error }
```

Validate every path before authorization: absolute, clean, inside configured system/native or Rootyard staging/archive roots, and free of symlink parent traversal. Serialize the request to a `0600` file and pass only its path plus a one-time nonce to the helper. Map user cancellation to `authorization_denied` and leave the staged source/archive untouched.

- [ ] **Step 4: Implement platform launchers without shell-composed commands**

On macOS call Security.framework authorization APIs from `privileged_writer_darwin.go` and execute the current binary as `system-helper --request <absolute-file> --nonce <value>` with an argv array. On Linux invoke `pkexec` with the same argv array. On Windows invoke `ShellExecuteExW` with verb `runas`, a securely quoted argv generated by a tested Windows argument encoder, and wait for the helper exit code. The helper parses strict JSON, revalidates roots/fingerprints, performs only archive-and-rename operations, writes a nonce-bound result file, and never accepts a command string.

- [ ] **Step 5: Update long-lived specifications and user documentation**

Document schema v3, Resource/Skill/Target terms, storage layout, scan candidates, manual-over-rule binding, strict Skill set, exact plan requirement, per-target transaction boundary, archives/rollback, system authorization, new Wails methods, responsive UI, and bilingual accessibility rules. Update README workflow screenshots/copy only after the live desktop layout is verified.

- [ ] **Step 6: Run all automated verification**

Run:

```bash
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test ./...
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.4.sdk /Users/attson/sdk/go1.23.12/bin/go test -race ./internal/projectenv/...
node --test $(find frontend/src -name '*.test.mjs' | sort)
node --test site/docs/.vitepress/theme/components/mockWailsCoverage.test.mjs
cd frontend && npm run build
git diff --check
```

Expected: every command exits 0; no test accesses real user/system Codex paths.

- [ ] **Step 7: Verify the running desktop at required viewports and locales**

Use the existing Wails dev app and AIPageGo browser inspection to verify `1440x900`, `1024x768`, and a compact `640x800` viewport in light/dark themes and `zh-CN`/`en`. Capture screenshots and confirm: Resource kind filter, resizable setting columns, Skill drawer, Preset Skill selection, target drawer, preview confirmation, no overlap/horizontal growth, correct `<html lang>`, and keyboard-accessible drawer close/segmented/radio controls.

- [ ] **Step 8: Commit platform integration and documentation**

```bash
git add internal/projectenv/privileged_writer.go internal/projectenv/privileged_writer_darwin.go internal/projectenv/privileged_writer_linux.go internal/projectenv/privileged_writer_windows.go internal/projectenv/privileged_writer_test.go system_helper.go main.go docs/specs/ARCHITECTURE.md docs/specs/DOMAIN_MODEL.md docs/specs/RUNTIME_CONTRACTS.md docs/specs/FRONTEND_STYLE.md README.md
git commit -m "feat: authorize system resource transactions"
```

- [ ] **Step 9: Perform final branch review and release handoff**

Review `git status --short`, `git log --oneline origin/main..HEAD`, generated binding diffs, migration fixtures, and runtime files. Do not stage `environment-state.json*` or `environments.json*`. Use `superpowers:requesting-code-review`, resolve findings with focused tests, then use `superpowers:finishing-a-development-branch` to present merge/release options without pushing directly to `main`.
