# Environment Configuration Pool Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a persistent, deduplicated Git/Codex Configuration Pool whose items are referenced by Environment Presets, can be imported safely from local repositories, and expose live preset/directory usage in a bilingual desktop UI.

**Architecture:** Upgrade authoritative `environments.json` to strict schema v2, migrate v1 atomically, and resolve preset pool references into the existing concrete intents before adapter planning. Keep defaults/rules/session values concrete, derive usage from relationships, and isolate native inspection/import from pool persistence behind the existing revision lock. Add generated Wails CRUD/scan bindings and a focused Vue pool manager while preserving explicit preview/apply safety.

**Tech Stack:** Go 1.23.12, Wails v2.12, Vue 3 Composition API, vue-i18n, Lucide, Node `node:test`, existing custom-renderer Vue harness.

**Spec:** `docs/superpowers/specs/2026-11-28-environment-config-pool-design.md`

## Global Constraints

- Pool uniqueness is the exact `(adapter, field, value)` tuple; only existing Git/Codex whitelist fields are allowed.
- Preset `set` intents persist `poolItemId`; defaults, rules, and session overrides persist concrete `value`.
- `inherit` and `clear` never contain `value` or `poolItemId` and never create pool items.
- Version 1 is migration input only; every new or rewritten document is strict version 2.
- Pool import is manual and reads only `MainConfig == true` values; startup/ordinary scans never mutate the pool.
- Usage counts are derived live and never persisted.
- In-use identity changes require atomic replacement/reference migration; in-use items cannot be deleted or ignored.
- Pool/preset operations never write native Git or Codex configuration. Native writes still require displayed preview and explicit apply.
- Keep Projects / Containers / Environments top-level navigation stable.
- All new visible and accessible copy must exist in both `zh-CN` and `en`; do not add source-audit allowlist exceptions.
- Use `/Users/attson/sdk/go1.23.12/bin/go` for Go commands and regenerate Wails bindings after exported App/type changes.
- Do not add Git network operations or read/write global Codex configuration.

---

## File Structure

### Backend

- `internal/projectenv/model.go`: v2 pool, ignored identity, and reference-bearing intent types.
- `internal/projectenv/validate.go`: context-specific pool, preset-reference, and concrete-layer validation.
- `internal/projectenv/migration.go`: strict v1-only decode model and atomic v1-to-v2 conversion.
- `internal/projectenv/pool.go`: identity keys, indexes, reference expansion, usage derivation, and reference rewrites.
- `internal/projectenv/pool_service.go`: revision-checked pool CRUD, ignore/restore, and replacement operations.
- `internal/projectenv/pool_scan.go`: adapter snapshot candidate collection and import accounting.
- `internal/projectenv/store.go`: locked migration entry and v2 empty/normalized persistence.
- `internal/projectenv/service.go`: preset value upsert compatibility and scan orchestration.
- `internal/projectenv/errors.go`: stable pool error codes.
- `app_environments.go`: Wails pool mutations and explicit pool-scan entry point.
- `env_cli.go`: no new commands; existing concrete preset input continues through service upsert.

### Frontend

- `frontend/src/projectEnvironmentUi.js`: v2 normalization, pool filtering/usage/conflict/request helpers.
- `frontend/src/components/environments/EnvironmentPoolManager.vue`: pool navigation, filters, selection, usage, and action orchestration.
- `frontend/src/components/environments/EnvironmentPoolItemDialog.vue`: create/copy/edit/restore form.
- `frontend/src/components/environments/EnvironmentPoolReplaceDialog.vue`: in-use replacement and confirmed preset migration.
- `frontend/src/components/environments/EnvironmentPoolAddToPresetDialog.vue`: multi-select add/create-preset and conflict confirmation.
- `frontend/src/components/environments/EnvironmentPresetFieldEditor.vue`: preset-only pool reference selector for Git/Codex fields.
- `frontend/src/components/environments/EnvironmentPresetManager.vue`: use reference editor and inline pool creation.
- `frontend/src/components/environments/EnvironmentWorkspace.vue`: stable pool view, generated binding calls, and pool-scan completion reload.
- `frontend/src/i18n/messages/{en,zh-CN}.js`: exact-parity pool and reference copy.
- `frontend/src/environmentPoolUi.test.mjs`: mounted pool and preset workflows.

### Generated and Documentation

- `frontend/wailsjs/go/main/{App.js,App.d.ts}` and `frontend/wailsjs/go/models.ts`: regenerated Wails surface.
- `docs/specs/{ARCHITECTURE,DOMAIN_MODEL,RUNTIME_CONTRACTS,FRONTEND_STYLE}.md`: long-lived v2 pool contracts.

---

### Task 1: Schema v2 and Context-Specific Validation

**Files:**
- Modify: `internal/projectenv/model.go`
- Modify: `internal/projectenv/validate.go`
- Modify: `internal/projectenv/errors.go`
- Modify: `internal/projectenv/validate_test.go`

**Interfaces:**
- Consumes: existing `SupportedGitKeys`, `SupportedCodexKeys`, `Mode`, and concrete field validators.
- Produces: `AdapterName`, `PoolItem`, `IgnoredPoolItem`, `Pool`, `FieldIntent.PoolItemID`, strict `ValidateConfig(Config)`, and pool error codes used by every later task.

- [x] **Step 1: Add failing v2 validation tests**

```go
func TestValidateConfigAcceptsMatchingPresetPoolReference(t *testing.T) {
    cfg := Config{Version: 2, Pool: Pool{Items: []PoolItem{{
        ID: "pool_email", Adapter: AdapterGit, Field: "user.email",
        Value: "dev@example.com", CreatedAt: "2026-11-28T09:00:00Z", UpdatedAt: "2026-11-28T09:00:00Z",
    }}}, Presets: []Preset{{ID: "company", Name: "Company", Git: FieldMap{
        "user.email": {Mode: ModeSet, PoolItemID: "pool_email"},
    }}}}
    if err := ValidateConfig(cfg); err != nil { t.Fatal(err) }
}

func TestValidateConfigRejectsMismatchedPresetPoolReference(t *testing.T) {
    cfg := Config{Version: 2, Pool: Pool{Items: []PoolItem{{
        ID: "pool_model", Adapter: AdapterCodex, Field: "model", Value: "gpt-6",
        CreatedAt: "2026-11-28T09:00:00Z", UpdatedAt: "2026-11-28T09:00:00Z",
    }}}, Presets: []Preset{{ID: "company", Name: "Company", Git: FieldMap{
        "user.email": {Mode: ModeSet, PoolItemID: "pool_model"},
    }}}}
    if err := ValidateConfig(cfg); !IsCode(err, ErrPoolReferenceMismatch) { t.Fatalf("err = %v", err) }
}
```

Also add table cases for duplicate pool IDs, duplicate active identities, duplicate ignored identities,
active/ignored overlap, invalid timestamps, preset `set` with `value`, concrete default/rule `set` with
`poolItemId`, and `inherit`/`clear` carrying either payload.

- [x] **Step 2: Run focused tests and verify red**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'TestValidateConfig(AcceptsMatchingPresetPoolReference|RejectsMismatchedPresetPoolReference|RejectsDuplicatePool)' -count=1`

Expected: FAIL because the pool types, adapter constants, and `PoolItemID` do not exist.

- [x] **Step 3: Add the exact v2 domain types and errors**

```go
type AdapterName string

const (
    AdapterGit AdapterName = "git"
    AdapterCodex AdapterName = "codex"
)

type PoolItem struct {
    ID string `json:"id"`
    Adapter AdapterName `json:"adapter"`
    Field string `json:"field"`
    Value string `json:"value"`
    Name string `json:"name,omitempty"`
    Description string `json:"description,omitempty"`
    CreatedAt string `json:"createdAt"`
    UpdatedAt string `json:"updatedAt"`
}

type IgnoredPoolItem struct {
    Adapter AdapterName `json:"adapter"`
    Field string `json:"field"`
    Value string `json:"value"`
    IgnoredAt string `json:"ignoredAt"`
}

type Pool struct {
    Items []PoolItem `json:"items"`
    Ignored []IgnoredPoolItem `json:"ignored"`
}
```

Add `PoolItemID string \`json:"poolItemId,omitempty"\`` to `FieldIntent`, `Pool Pool \`json:"pool"\``
to `Config`, and error constants `ErrPoolItemNotFound`, `ErrPoolItemInUse`,
`ErrDuplicatePoolItem`, `ErrPoolReferenceMismatch`, and `ErrIgnoredPoolItemNotFound` with the exact
snake-case values from the spec.

- [x] **Step 4: Split validation by persisted context**

```go
func validatePresetFields(adapter AdapterName, fields FieldMap, pool map[string]PoolItem) error
func validateConcreteFields(adapter AdapterName, fields FieldMap) error
func validatePoolValue(adapter AdapterName, field, value string) error
func poolIdentity(adapter AdapterName, field, value string) string
```

`ValidateConfig` must require version 2, validate active/ignored identity sets and RFC3339Nano
timestamps, build the pool ID index, validate preset reference adapter/field matches, then validate
defaults/rules as concrete fields. Preserve duplicate preset/rule/path checks.

- [x] **Step 5: Upgrade existing validation fixtures to v2**

Replace version 1 constructors in `validate_test.go` with `Version: 2, Pool: Pool{Items: []PoolItem{},
Ignored: []IgnoredPoolItem{}}`. Where a test exercises preset `set`, add a matching pool item and use
`PoolItemID`; keep concrete values for defaults and rules.

- [x] **Step 6: Run validation tests and verify green**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'TestValidateConfig' -count=1`

Expected: PASS.

- [x] **Step 7: Commit the schema boundary**

```bash
git add internal/projectenv/model.go internal/projectenv/validate.go internal/projectenv/errors.go internal/projectenv/validate_test.go
git commit -m "feat(environments): add configuration pool schema"
```

### Task 2: Atomic Version 1 Migration and v2 Persistence

**Files:**
- Create: `internal/projectenv/migration.go`
- Modify: `internal/projectenv/store.go`
- Modify: `internal/projectenv/store_test.go`
- Modify: `internal/projectenv/resolver_test.go`

**Interfaces:**
- Consumes: v2 types and validation from Task 1, existing file lock and atomic writer.
- Produces: `migrateV1(data []byte, newID func(string) (string, error), now time.Time) (Config, error)`, v2 absent documents, and locked on-load migration.

- [x] **Step 1: Write failing migration and absent-document tests**

```go
func TestStoreMigratesV1PresetValuesIntoDeduplicatedPool(t *testing.T) {
    path := PathsForConfig(filepath.Join(t.TempDir(), "config.json")).Config
    input := `{"version":1,"defaults":{"git":{"user.name":{"mode":"set","value":"Default"}}},"presets":[{"id":"one","name":"One","git":{"user.email":{"mode":"set","value":"same@example.com"}}},{"id":"two","name":"Two","git":{"user.email":{"mode":"set","value":"same@example.com"}}}],"rules":[]}`
    if err := os.WriteFile(path, []byte(input), 0o600); err != nil { t.Fatal(err) }
    store := NewStore(filepath.Join(filepath.Dir(path), "config.json"))
    ids := []string{"pool_one"}
    store.idGenerator = func(string) (string, error) {
        id := ids[0]
        ids = ids[1:]
        return id, nil
    }
    store.now = func() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }
    doc, err := store.Load(context.Background())
    if err != nil { t.Fatal(err) }
    if doc.Config.Version != 2 || len(doc.Config.Pool.Items) != 1 { t.Fatalf("config = %+v", doc.Config) }
    if got := doc.Config.Presets[1].Git["user.email"].PoolItemID; got != "pool_one" { t.Fatalf("poolItemId = %q", got) }
}
```

Add tests that absent load returns version 2 without creating a file, malformed/unknown v1 remains
untouched, migration write failure preserves v1, timestamps are stable, default/rule concrete values
remain concrete, and migrated/reloaded revisions match the written bytes.

- [x] **Step 2: Run store tests and verify red**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'TestStore(MigratesV1|LoadAbsent|RejectsUnknown|RejectsTrailing)' -count=1`

Expected: FAIL because the store still creates/accepts version 1 and has no migration dependencies.

- [x] **Step 3: Add strict private v1 decode types and conversion**

```go
type configV1 struct {
    Version int `json:"version"`
    Defaults layerConfigV1 `json:"defaults"`
    Presets []presetV1 `json:"presets"`
    Rules []ruleV1 `json:"rules"`
}

type fieldIntentV1 struct {
    Mode Mode `json:"mode"`
    Value string `json:"value,omitempty"`
}
```

Define complete v1 layer/preset/rule shapes in `migration.go`, decode them with `decodeStrictJSON`,
validate using v1 concrete semantics, and convert preset `set` values in deterministic preset and
whitelist order. Use one supplied timestamp for all migrated items and only publish a v2 `Config`.

- [x] **Step 4: Lock Store.Load and atomically persist successful migration**

```go
type Store struct {
    paths Paths
    idGenerator func(string) (string, error)
    now func() time.Time
    writeFile func(string, []byte, os.FileMode) error
}
```

Initialize dependencies in `NewStore`. Make `Load` run `loadUnlocked` under `withFileLock`. In
`loadUnlocked`, inspect the version before strict typed decode; migrate version 1, validate v2,
`marshalConfig`, `s.writeFile`, and return the new revision. Production initializes `writeFile` to
`atomicWriteFile`; the migration-failure test injects a deterministic error. `emptyConfig` returns version 2 with
non-nil pool/preset/rule arrays. `normalizeConfigCollections` normalizes both pool arrays.

- [x] **Step 5: Upgrade resolver fixtures to v2 references**

Add a test helper that returns a v2 config with pool arrays and use matching pool items for preset
values. Defaults, rules, and sessions stay concrete. Do not weaken `Resolve` to accept v1.

- [x] **Step 6: Run store/resolver tests and verify green**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(Store|Resolve)' -count=1`

Expected: PASS.

- [x] **Step 7: Commit migration**

```bash
git add internal/projectenv/migration.go internal/projectenv/store.go internal/projectenv/store_test.go internal/projectenv/resolver_test.go
git commit -m "feat(environments): migrate configuration pool schema"
```

### Task 3: Reference Expansion and Live Usage Derivation

**Files:**
- Create: `internal/projectenv/pool.go`
- Create: `internal/projectenv/pool_test.go`
- Modify: `internal/projectenv/resolver.go`
- Modify: `internal/projectenv/resolver_test.go`

**Interfaces:**
- Consumes: validated v2 configuration.
- Produces: `PoolItemUsage(cfg Config, id string) (PoolUsage, error)`, preset reference expansion, and field-aware reference rewrites used by service/UI contracts.

- [x] **Step 1: Write failing resolver expansion and usage tests**

```go
func poolTestConfig(adapter, field, value string) Config {
    item := PoolItem{
        ID: "pool", Adapter: AdapterName(adapter), Field: field, Value: value,
        CreatedAt: "2026-11-28T09:00:00Z", UpdatedAt: "2026-11-28T09:00:00Z",
    }
    preset := Preset{ID: "preset", Name: "Preset", Git: FieldMap{}, Codex: FieldMap{}}
    if adapter == string(AdapterGit) {
        preset.Git[field] = FieldIntent{Mode: ModeSet, PoolItemID: item.ID}
    } else {
        preset.Codex[field] = FieldIntent{Mode: ModeSet, PoolItemID: item.ID}
    }
    return Config{
        Version: 2, Pool: Pool{Items: []PoolItem{item}, Ignored: []IgnoredPoolItem{}},
        Presets: []Preset{preset}, Rules: []Rule{},
    }
}

func TestResolveExpandsPresetPoolReferenceWithPresetSource(t *testing.T) {
    cfg := poolTestConfig("git", "user.email", "dev@example.com")
    cfg.Defaults.PresetID = "preset"
    resolved, err := Resolve(cfg, t.TempDir(), EnvironmentFields{})
    if err != nil { t.Fatal(err) }
    field := resolved.Git["user.email"]
    if field.Intent.Value != "dev@example.com" || field.Intent.PoolItemID != "" || field.Source.Kind != SourcePreset {
        t.Fatalf("field = %+v", field)
    }
}

func TestPoolItemUsageExcludesSameFieldInlineOverrides(t *testing.T) {
    cfg := poolTestConfig("git", "user.email", "dev@example.com")
    cfg.Rules = []Rule{
        {ID: "uses", Name: "Uses", Path: "/work/uses", PresetID: "preset"},
        {ID: "overrides", Name: "Overrides", Path: "/work/overrides", PresetID: "preset", Git: FieldMap{"user.email": {Mode: ModeClear}}},
    }
    usage, err := PoolItemUsage(cfg, "pool")
    if err != nil { t.Fatal(err) }
    if len(usage.Presets) != 1 || len(usage.Rules) != 1 || usage.Rules[0].ID != "uses" { t.Fatalf("usage = %+v", usage) }
}
```

Cover defaults same-field override exclusion, cross-adapter fields, unused items, and missing IDs.

- [x] **Step 2: Run tests and verify red**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(ResolveExpandsPresetPoolReference|PoolItemUsage)' -count=1`

Expected: FAIL because preset references are not expanded and `PoolItemUsage` is undefined.

- [x] **Step 3: Implement focused pool relationship helpers**

```go
type PoolPresetUsage struct { ID string `json:"id"`; Name string `json:"name"` }
type PoolRuleUsage struct { ID string `json:"id"`; Name string `json:"name"`; Path string `json:"path"` }
type PoolUsage struct {
    Presets []PoolPresetUsage `json:"presets"`
    Defaults bool `json:"defaults"`
    Rules []PoolRuleUsage `json:"rules"`
}

func poolItemsByID(cfg Config) map[string]PoolItem
func expandPresetFields(fields FieldMap, adapter AdapterName, items map[string]PoolItem) FieldMap
func fieldUsesPoolItem(fields FieldMap, id string) bool
func PoolItemUsage(cfg Config, id string) (PoolUsage, error)
```

Usage includes a default/rule only when its selected preset directly references the item and its
same adapter/field inline intent is missing or `inherit`.

- [x] **Step 4: Expand references only at resolver application**

Before applying a preset in `Resolve`, call `expandPresetFields` for Git and Codex. The expanded intent
must be `{Mode: ModeSet, Value: item.Value}` with an empty `PoolItemID`; keep the preset source object.
Do not change concrete layer application.

- [x] **Step 5: Run relationship and resolver suites**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test(Resolve|PoolItemUsage)' -count=1`

Expected: PASS.

- [x] **Step 6: Commit relationship logic**

```bash
git add internal/projectenv/pool.go internal/projectenv/pool_test.go internal/projectenv/resolver.go internal/projectenv/resolver_test.go
git commit -m "feat(environments): resolve pool item references"
```

### Task 4: Atomic Pool CRUD and Preset Compatibility

**Files:**
- Create: `internal/projectenv/pool_service.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/service_test.go`
- Modify: `env_cli_test.go`

**Interfaces:**
- Consumes: `PoolItemUsage`, pool identity/validation helpers, `Store.Update`, service ID/clock dependencies.
- Produces: revision-checked pool request types/methods and concrete preset request upsert compatibility.

- [x] **Step 1: Write failing CRUD and replacement tests**

```go
func adapterPointer(value AdapterName) *AdapterName { return &value }

func newDeterministicPoolService(t *testing.T) *Service {
    t.Helper()
    service := NewService(filepath.Join(t.TempDir(), "config.json"))
    next := 0
    service.idGenerator = func(prefix string) (string, error) {
        next++
        return fmt.Sprintf("%s%d", prefix, next), nil
    }
    service.now = func() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }
    return service
}

func TestServicePoolLifecycleAndIgnoreRestore(t *testing.T) {
    service := newDeterministicPoolService(t)
    doc, _ := service.GetDocument(context.Background())
    created, err := service.SavePoolItem(context.Background(), SavePoolItemRequest{
        Revision: doc.Revision, Adapter: adapterPointer(AdapterGit), Field: stringPointer("user.email"),
        Value: stringPointer("dev@example.com"), Name: stringPointer("Company email"),
    })
    if err != nil { t.Fatal(err) }
    id := created.Config.Pool.Items[0].ID
    ignored, err := service.IgnorePoolItem(context.Background(), IgnorePoolItemRequest{Revision: created.Revision, ID: id})
    if err != nil { t.Fatal(err) }
    restored, err := service.RestoreIgnoredPoolItem(context.Background(), RestoreIgnoredPoolItemRequest{
        Revision: ignored.Revision, Adapter: AdapterGit, Field: "user.email", Value: "dev@example.com",
    })
    if err != nil || len(restored.Config.Pool.Items) != 1 || len(restored.Config.Pool.Ignored) != 0 { t.Fatalf("restored = %+v err=%v", restored, err) }
}
```

Add tests for duplicate create, metadata edit, unused identity edit, stale revision, in-use edit/delete/
ignore rejection, partial replacement with retained source, full replacement/delete, reuse of an
existing target identity, invalid preset migration IDs, and all-or-nothing failure.

- [x] **Step 2: Write failing preset concrete-value compatibility test**

```go
func TestServiceSavePresetUpsertsConcreteRequestValueAsReference(t *testing.T) {
    service := newDeterministicPoolService(t)
    doc, _ := service.GetDocument(context.Background())
    saved, err := service.SavePreset(context.Background(), SavePresetRequest{
        Revision: doc.Revision, Name: stringPointer("Company"),
        Git: FieldMap{"user.email": {Mode: ModeSet, Value: "dev@example.com"}},
    })
    if err != nil { t.Fatal(err) }
    intent := saved.Config.Presets[0].Git["user.email"]
    if intent.Value != "" || intent.PoolItemID == "" || len(saved.Config.Pool.Items) != 1 { t.Fatalf("saved = %+v", saved.Config) }
}
```

- [x] **Step 3: Run focused tests and verify red**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'TestService(Pool|SavePresetUpserts)' -count=1`

Expected: FAIL because pool service methods and request types do not exist.

- [x] **Step 4: Define exact mutation request contracts**

```go
type SavePoolItemRequest struct {
    Revision string `json:"revision"`; ID string `json:"id,omitempty"`
    Adapter *AdapterName `json:"adapter,omitempty"`; Field *string `json:"field,omitempty"`; Value *string `json:"value,omitempty"`
    Name *string `json:"name,omitempty"`; Description *string `json:"description,omitempty"`
}
type ReplacePoolItemRequest struct {
    Revision string `json:"revision"`; ID string `json:"id"`
    Adapter AdapterName `json:"adapter"`; Field string `json:"field"`; Value string `json:"value"`
    Name string `json:"name,omitempty"`; Description string `json:"description,omitempty"`
    PresetIDs []string `json:"presetIds"`; DeleteSource bool `json:"deleteSource"`
}
type DeletePoolItemRequest struct { Revision string `json:"revision"`; ID string `json:"id"` }
type IgnorePoolItemRequest struct { Revision string `json:"revision"`; ID string `json:"id"` }
type RestoreIgnoredPoolItemRequest struct {
    Revision string `json:"revision"`; Adapter AdapterName `json:"adapter"`; Field string `json:"field"`; Value string `json:"value"`
    Name string `json:"name,omitempty"`; Description string `json:"description,omitempty"`
}
```

- [x] **Step 5: Implement pool mutations in one Store.Update each**

Use private helpers `findPoolItemIndex`, `findPoolIdentity`, `poolReferencePresetIDs`,
`newPoolItem`, and `rewritePoolReferences`. Manual create removes a matching ignored tombstone.
Replacement validates every requested preset reference before editing anything, creates/reuses the
target, rewrites confirmed references, and only deletes the source when no source references remain.

- [x] **Step 6: Normalize concrete preset request values before persistence**

Inside the same `SavePreset` update callback, convert every request `set` value into a matching active
pool item (create with service ID/clock when absent), then persist `{Mode: set, PoolItemID: id}`. Accept
an existing valid `PoolItemID`; reject both payloads or a mismatched reference. Clone copies references.

- [x] **Step 7: Preserve CLI behavior with an end-to-end test**

Extend `TestRunEnvCLIPresetDefaultsAndRuleCRUD` to save a concrete Git/Codex preset through CLI, load
the document, assert v2 pool items/references, then run diff/resolve and assert the concrete desired
values are unchanged.

- [x] **Step 8: Run service and CLI tests**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv . -run 'Test(Service|RunEnvCLI)' -count=1`

Expected: PASS.

- [x] **Step 9: Commit pool mutations**

```bash
git add internal/projectenv/pool_service.go internal/projectenv/service.go internal/projectenv/service_test.go env_cli_test.go
git commit -m "feat(environments): manage configuration pool items"
```

### Task 5: Safe Repository Scan Import

**Files:**
- Create: `internal/projectenv/pool_scan.go`
- Modify: `internal/projectenv/discovery.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/service_test.go`

**Interfaces:**
- Consumes: existing `Adapter.Identify/Inspect`, discovery results, pool identity/upsert helpers, revision lock.
- Produces: `ScanRequest.CollectPool`, `ScanRequest.Revision`, `PoolImportResult`, and optional `ScanResult.PoolImport`.

- [x] **Step 1: Extend the service fake and write failing import tests**

Add `snapshots map[string]Snapshot` to `serviceAdapter` and make its `Inspect` return the matching
snapshot before its current empty fallback:

```go
if snapshot, ok := a.snapshots[target.ID]; ok {
    snapshot.Target = target
    return snapshot, nil
}
```

Then test:

```go
func newPoolScanService(t *testing.T, snapshots map[string]Snapshot) (*Service, string, string) {
    t.Helper()
    root := t.TempDir()
    repo := filepath.Join(root, "repo")
    if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil { t.Fatal(err) }
    gitTarget := Target{Adapter: "git", ID: "git-target", WorktreePath: repo, ConfigPath: filepath.Join(repo, ".git", "config")}
    codexTarget := Target{Adapter: "codex", ID: "codex-target", WorktreePath: repo, ConfigPath: filepath.Join(repo, ".codex", "config.toml")}
    gitAdapter := &serviceAdapter{name: "git", targets: map[string]Target{repo: gitTarget}, snapshots: snapshots}
    codexAdapter := &serviceAdapter{name: "codex", targets: map[string]Target{repo: codexTarget}, snapshots: snapshots}
    service := NewService(filepath.Join(t.TempDir(), "config.json"), gitAdapter, codexAdapter)
    next := 0
    service.idGenerator = func(prefix string) (string, error) {
        next++
        return fmt.Sprintf("%s%d", prefix, next), nil
    }
    service.now = func() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }
    doc, err := service.GetDocument(context.Background())
    if err != nil { t.Fatal(err) }
    name := "Root"
    rulePath := root
    recursive := true
    doc, err = service.SaveRule(context.Background(), SaveRuleRequest{
        Revision: doc.Revision, Name: &name, Path: &rulePath, Recursive: &recursive,
    })
    if err != nil { t.Fatal(err) }
    return service, root, doc.Revision
}

func TestServiceScanImportsOnlyWhitelistedMainConfigValues(t *testing.T) {
    service, root, revision := newPoolScanService(t, map[string]Snapshot{
        "git-target": {Values: map[string][]OriginValue{
            "user.email": {{Value: "main@example.com", MainConfig: true}, {Value: "included@example.com", MainConfig: false}},
        }},
        "codex-target": {Values: map[string][]OriginValue{
            "sandbox_mode": {{Value: "workspace-write", MainConfig: true}},
        }},
    })
    result, err := service.Scan(context.Background(), ScanRequest{Revision: revision, CollectPool: true}, nil)
    if err != nil { t.Fatal(err) }
    if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 2 { t.Fatalf("result = %+v", result) }
    _ = root
}
```

Add cases for exact dedupe, ignored identities, invalid values, per-adapter inspect error warnings,
cancellation with no pool mutation, stale revision with no pool additions, and ordinary/automatic scans
leaving authoritative config unchanged.

- [x] **Step 2: Run scan tests and verify red**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'TestServiceScan(Imports|Skips|Rejects|DoesNot)' -count=1`

Expected: FAIL because scan requests/results do not expose pool import.

- [x] **Step 3: Add import result types**

```go
type PoolImportResult struct {
    AddedItemIDs []string `json:"addedItemIds"`
    Existing int `json:"existing"`
    Ignored int `json:"ignored"`
    Invalid int `json:"invalid"`
}

type ScanRequest struct {
    RuleIDs []string `json:"ruleIds,omitempty"`; AutoOnly bool `json:"autoOnly,omitempty"`
    CollectPool bool `json:"collectPool,omitempty"`; Revision string `json:"revision,omitempty"`
}
```

Add `PoolImport *PoolImportResult \`json:"poolImport,omitempty"\`` to `ScanResult`.

- [x] **Step 4: Implement candidate inspection without native writes**

```go
type poolCandidate struct { Adapter AdapterName; Field string; Value string }
func (s *Service) collectPoolCandidates(ctx context.Context, repos []RepositoryCandidate) ([]poolCandidate, []Issue)
func snapshotPoolCandidates(adapter AdapterName, snapshot Snapshot) ([]poolCandidate, []Issue)
```

Process repositories in path order and adapters in registration order, accept only adapters named
`git` or `codex`, whitelist keys, `MainConfig`, nonblank validated values, and sort/dedupe candidates
by identity before persistence. Convert independent inspect/validation failures to non-blocking
`scan_warning` issues with repository path, adapter detail, and key when available.

- [x] **Step 5: Persist import once with the starting revision**

After discovery and derived state reconciliation, return early without pool update when canceled.
For `CollectPool`, use one `Store.Update(ctx, request.Revision, ...)` to classify active/ignored/new
identities and append new timestamped items. Set `result.PoolImport`; propagate stale errors with no
pool changes.

- [x] **Step 6: Run scan/service tests**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'TestServiceScan' -count=1`

Expected: PASS.

- [x] **Step 7: Commit safe scan import**

```bash
git add internal/projectenv/pool_scan.go internal/projectenv/discovery.go internal/projectenv/service.go internal/projectenv/service_test.go
git commit -m "feat(environments): import pool items from repositories"
```

### Task 6: Wails Pool API and Generated Bindings

**Files:**
- Modify: `app_environments.go`
- Modify: `app_environments_test.go`
- Regenerate: `frontend/wailsjs/go/main/App.js`
- Regenerate: `frontend/wailsjs/go/main/App.d.ts`
- Regenerate: `frontend/wailsjs/go/models.ts`

**Interfaces:**
- Consumes: service requests/methods from Tasks 4-5.
- Produces: desktop `Save/Delete/Ignore/Restore/ReplaceEnvironmentPoolItem` and `StartEnvironmentPoolScan` bindings.

- [x] **Step 1: Write failing App delegation and pool-scan request tests**

```go
func TestStartEnvironmentPoolScanPassesRevisionAndCollectionFlag(t *testing.T) {
    app := newTestApp(t)
    app.ctx = context.Background()
    app.environmentScanID = func() (string, error) { return "scan_pool", nil }
    app.environmentEmit = func(string, any) {}
    requests := make(chan projectenv.ScanRequest, 1)
    app.environmentScan = func(_ context.Context, got projectenv.ScanRequest, _ func(projectenv.ScanProgress)) (projectenv.ScanResult, error) {
        requests <- got
        return projectenv.ScanResult{}, nil
    }
    if _, err := app.StartEnvironmentPoolScan([]string{"rule"}, "rev-1"); err != nil { t.Fatal(err) }
    got := <-requests
    if !got.CollectPool || got.Revision != "rev-1" || !reflect.DeepEqual(got.RuleIDs, []string{"rule"}) { t.Fatalf("request = %+v", got) }
}
```

Add delegation tests for each pool mutation against a real temporary service, including stale error
propagation.

- [x] **Step 2: Run App tests and verify red**

Run: `/Users/attson/sdk/go1.23.12/bin/go test . -run 'Test(StartEnvironmentPoolScan|EnvironmentPool)' -count=1`

Expected: FAIL because the App methods do not exist.

- [x] **Step 3: Add exported App methods**

```go
func (a *App) SaveEnvironmentPoolItem(request projectenv.SavePoolItemRequest) (projectenv.Document, error)
func (a *App) ReplaceEnvironmentPoolItem(request projectenv.ReplacePoolItemRequest) (projectenv.Document, error)
func (a *App) DeleteEnvironmentPoolItem(request projectenv.DeletePoolItemRequest) (projectenv.Document, error)
func (a *App) IgnoreEnvironmentPoolItem(request projectenv.IgnorePoolItemRequest) (projectenv.Document, error)
func (a *App) RestoreIgnoredEnvironmentPoolItem(request projectenv.RestoreIgnoredPoolItemRequest) (projectenv.Document, error)
func (a *App) StartEnvironmentPoolScan(ruleIDs []string, revision string) (string, error)
```

Each mutation delegates through `a.environmentContext()`. The pool scan calls the existing private
scan lifecycle with `CollectPool: true`; ordinary and automatic scans stay unchanged.

- [x] **Step 4: Run App and Go suites before generation**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./... -count=1`

Expected: PASS.

- [x] **Step 5: Regenerate Wails bindings**

Run: `$(/Users/attson/sdk/go1.23.12/bin/go env GOPATH)/bin/wails generate module`

Expected: generated App functions and projectenv model classes include every new request/type and
`FieldIntent.poolItemId`.

- [x] **Step 6: Verify generated signatures and build graph**

Run: `rg -n 'EnvironmentPool|StartEnvironmentPoolScan|poolItemId|class PoolItem' frontend/wailsjs/go/main frontend/wailsjs/go/models.ts`

Expected: all mutation/scan names and model properties are present exactly once.

- [x] **Step 7: Commit App surface**

```bash
git add app_environments.go app_environments_test.go frontend/wailsjs/go/main/App.js frontend/wailsjs/go/main/App.d.ts frontend/wailsjs/go/models.ts
git commit -m "feat(environments): expose configuration pool bindings"
```

### Task 7: Frontend v2 Normalization and Pool Relationship Helpers

**Files:**
- Modify: `frontend/src/projectEnvironmentUi.js`
- Modify: `frontend/src/projectEnvironmentUi.test.mjs`

**Interfaces:**
- Consumes: Wails v2 JSON shapes.
- Produces: normalized pool/reference data, filtering/usage/conflict helpers, and preset request transformations used by Vue components.

- [x] **Step 1: Write failing pure helper tests**

```js
test('normalizes v2 pool items and preset references from Go casing', () => {
  const document = normalizeEnvironmentDocument({ Config: { Version: 2, Pool: {
    Items: [{ ID: 'pool', Adapter: 'git', Field: 'user.email', Value: 'dev@example.com' }], Ignored: [],
  }, Presets: [{ ID: 'preset', Name: 'Company', Git: { 'user.email': { Mode: 'set', PoolItemID: 'pool' } } }], Rules: [] } })
  assert.equal(document.config.pool.items[0].id, 'pool')
  assert.equal(document.config.presets[0].git['user.email'].poolItemId, 'pool')
})

test('derives pool usage and excludes same-field inline override', () => {
  const usage = poolItemUsage(poolFixture(), 'pool')
  assert.deepEqual(usage.rules.map((rule) => rule.id), ['uses'])
  assert.equal(usage.presets.length, 1)
})
```

Define the fixture in the same test file so every relationship is explicit:

```js
function poolFixture() {
  return normalizeEnvironmentDocument({ config: {
    version: 2,
    pool: { items: [{ id: 'pool', adapter: 'git', field: 'user.email', value: 'dev@example.com' }], ignored: [] },
    defaults: { presetId: '' },
    presets: [{ id: 'preset', name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: 'pool' } }, codex: {} }],
    rules: [
      { id: 'uses', name: 'Uses', path: '/work/uses', presetId: 'preset', git: {}, codex: {} },
      { id: 'overrides', name: 'Overrides', path: '/work/overrides', presetId: 'preset', git: { 'user.email': { mode: 'clear' } }, codex: {} },
    ],
  }, revision: 'rev-1' })
}
```

Add cases for Active/Ignored search and adapter/field/usage filters, duplicate selection conflicts,
add-to-preset replacements, model suggestions dereferenced from pool items, and stale error detection.

- [x] **Step 2: Run pure tests and verify red**

Run: `cd frontend && node --test src/projectEnvironmentUi.test.mjs`

Expected: FAIL because v2 pool normalization and helper exports are absent.

- [x] **Step 3: Normalize v2 collections and references**

`normalizeIntent` returns `{mode, value, poolItemId}`. Add `normalizePoolItem`,
`normalizeIgnoredPoolItem`, and `config.pool = {items, ignored}` with empty-array fallbacks. Default
version becomes 2. Preserve lower/upper Go casing support.

- [x] **Step 4: Add exact pure helper APIs**

```js
export function poolIdentity(item)
export function poolItemUsage(document, poolItemID)
export function filterPoolEntries(document, { search, adapter, field, usage, status })
export function poolSelectionConflicts(items)
export function applyPoolItemsToPreset(preset, items, confirmReplacements = false)
export function poolItemsForField(document, adapter, field)
```

`applyPoolItemsToPreset` returns `{preset, conflicts}` and never silently replaces a different
reference unless `confirmReplacements` is true. Update `codexModelSuggestions` to dereference preset
model pool items while still reading concrete rule/default/plan values. Update preset validation to
require `poolItemId` for `set`.

- [x] **Step 5: Run pure frontend tests**

Run: `cd frontend && node --test src/projectEnvironmentUi.test.mjs`

Expected: PASS.

- [x] **Step 6: Commit frontend data contracts**

```bash
git add frontend/src/projectEnvironmentUi.js frontend/src/projectEnvironmentUi.test.mjs
git commit -m "feat(environments): add pool presentation helpers"
```

### Task 8: Pool Workspace, CRUD, Ignore/Restore, and Scan UI

**Files:**
- Create: `frontend/src/components/environments/EnvironmentPoolManager.vue`
- Create: `frontend/src/components/environments/EnvironmentPoolItemDialog.vue`
- Create: `frontend/src/environmentPoolUi.test.mjs`
- Modify: `frontend/src/components/environments/EnvironmentWorkspace.vue`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`
- Modify: `frontend/src/environmentWorkspaceUi.test.mjs`

**Interfaces:**
- Consumes: generated pool bindings and Task 7 helpers.
- Produces: stable Configuration Pool view with manual lifecycle, live usage, and explicit pool import.

- [x] **Step 1: Write failing mounted navigation and lifecycle tests**

Compile/mount `EnvironmentPoolManager.vue` with the existing harness and binding callbacks. Assert:

```js
function poolDocument() {
  return normalizeEnvironmentDocument({ config: {
    version: 2,
    pool: {
      items: [{ id: 'pool-email', adapter: 'git', field: 'user.email', value: 'dev@example.com', name: 'Company' }],
      ignored: [{ adapter: 'git', field: 'user.email', value: 'old@example.com', ignoredAt: '2026-11-28T09:00:00Z' }],
    },
    defaults: { presetId: '' },
    presets: [],
    rules: [],
  }, revision: 'rev-1' })
}

const poolManagerDependencies = {
  vue,
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../ui/AppButton.vue': compileComponent(read('./components/ui/AppButton.vue'), { vue }),
  '../ui/AppIcon.vue': compileComponent(read('./components/ui/AppIcon.vue'), { vue }),
  './EnvironmentPoolItemDialog.vue': compileComponent(read('./components/environments/EnvironmentPoolItemDialog.vue'), {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../ui/AppButton.vue': compileComponent(read('./components/ui/AppButton.vue'), { vue }),
    '../ui/AppIcon.vue': compileComponent(read('./components/ui/AppIcon.vue'), { vue }),
  }),
}

function mountPoolManager(document, callbacks) {
  const component = compileComponent(read('./components/environments/EnvironmentPoolManager.vue'), poolManagerDependencies)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  return mountVueComponent(component, { props: { document, ...callbacks }, i18n })
}

test('pool manager creates, ignores, and restores through revisioned callbacks', async () => {
  const calls = { save: [], ignore: [], restore: [] }
  const callbacks = {
    saveItem: async (request) => { calls.save.push(request); return poolDocument() },
    ignoreItem: async (request) => { calls.ignore.push(request); return poolDocument() },
    restoreItem: async (item) => { calls.restore.push(item); return poolDocument() },
  }
  const host = mountPoolManager(poolDocument(), callbacks)
  host.state.openCreate()
  await host.state.saveItem({ adapter: 'git', field: 'user.email', value: 'dev@example.com', name: 'Company' })
  assert.equal(calls.save[0].revision, 'rev-1')
  await host.state.ignoreItem('pool-email')
  await host.state.restoreItem({ adapter: 'git', field: 'user.email', value: 'old@example.com' })
  assert.deepEqual(calls.ignore, [{ revision: 'rev-1', id: 'pool-email' }])
  host.unmount()
})
```

Add mounted tests for filters, usage names/paths, used-item delete/ignore disabled state, scan start,
scan summary, localized accessible names, and stale callback error. Extend workspace source tests to
assert pool navigation is between overview and presets while the App top-level tabs remain before
summary content.

- [x] **Step 2: Run UI tests and verify red**

Run: `cd frontend && node --test src/environmentPoolUi.test.mjs src/environmentWorkspaceUi.test.mjs`

Expected: FAIL because the components and pool view do not exist.

- [x] **Step 3: Implement the focused item dialog**

`EnvironmentPoolItemDialog.vue` accepts `open`, `item`, `mode`, and `saving`; emits `save` and `close`.
Use adapter and field selects, value/name/description inputs, filtered field options, Lucide save/close
icons, localized labels, and `box-sizing: border-box` on full-width padded controls. Copy mode clears
ID and requires an identity different from the source.

- [x] **Step 4: Implement pool manager list and detail**

Use compact search/select filters and Active/Ignored segmented controls. The active detail surface
renders metadata, preset names, defaults status, rule names/paths, and action buttons. Create/copy/edit
uses the item dialog. Delete/ignore require unused items and explicit confirmation. Ignored detail has
Restore only. Keep list and editor unframed; do not nest cards.

- [x] **Step 5: Wire revisioned Workspace operations**

Import all generated pool bindings and add wrappers through `acceptDocumentMutation`. Add a `pool`
view with a Lucide `Library` icon between overview and presets. Pass normalized document and callbacks
to the manager. Add `startPoolScan(ruleIDs)` that calls `StartEnvironmentPoolScan(ruleIDs,
document.value.revision)` through the existing scan lifecycle, records that the active scan imports
pool data, reloads document/state on completion, and exposes `result.poolImport` summary.

- [x] **Step 6: Add exact-parity bilingual messages**

Add `environments.views.pool` and `environments.pool.*` keys for filters, form fields, actions,
confirmations, usage, scan progress/summary, empty states, duplicate/in-use/reference/stale errors, and
accessible labels in both catalogs. Application-owned error codes map to localized messages; raw
paths, values, and diagnostics stay raw.

- [x] **Step 7: Run pool UI, workspace, catalog parity, and source audit tests**

Run: `cd frontend && node --test src/environmentPoolUi.test.mjs src/environmentWorkspaceUi.test.mjs src/i18n/messages.test.mjs src/i18n/sourceAudit.test.mjs`

Expected: PASS with no new allowlist entry.

- [x] **Step 8: Commit pool workspace**

```bash
git add frontend/src/components/environments/EnvironmentPoolManager.vue frontend/src/components/environments/EnvironmentPoolItemDialog.vue frontend/src/components/environments/EnvironmentWorkspace.vue frontend/src/environmentPoolUi.test.mjs frontend/src/environmentWorkspaceUi.test.mjs frontend/src/i18n/messages/en.js frontend/src/i18n/messages/zh-CN.js
git commit -m "feat(environments): add configuration pool workspace"
```

### Task 9: Preset Reference Editor, Replacement, and Multi-Add

**Files:**
- Create: `frontend/src/components/environments/EnvironmentPresetFieldEditor.vue`
- Create: `frontend/src/components/environments/EnvironmentPoolReplaceDialog.vue`
- Create: `frontend/src/components/environments/EnvironmentPoolAddToPresetDialog.vue`
- Modify: `frontend/src/components/environments/EnvironmentPoolManager.vue`
- Modify: `frontend/src/components/environments/EnvironmentPresetManager.vue`
- Modify: `frontend/src/components/environments/EnvironmentWorkspace.vue`
- Modify: `frontend/src/environmentPoolUi.test.mjs`
- Modify: `frontend/src/projectEnvironmentUi.test.mjs`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`

**Interfaces:**
- Consumes: pool items/document mutations and conflict helpers from Tasks 7-8.
- Produces: relationship-only preset editing, inline item creation, confirmed reference migration, and multi-select add-to-preset.

- [x] **Step 1: Write failing mounted preset-reference tests**

Test that preset `set` mode renders only same adapter/field pool options, persists `poolItemId` with no
value, inline create selects the returned item, `inherit`/`clear` remove both payloads, and clone keeps
the same references. Test multi-select conflict detection and confirmation. Test replacement dialog
disables source deletion until every referencing preset is selected.

```js
function mountPresetFieldEditor(props) {
  let emitted = {}
  const component = compileComponent(read('./components/environments/EnvironmentPresetFieldEditor.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': compileComponent(read('./components/ui/AppButton.vue'), { vue }),
    '../ui/AppIcon.vue': compileComponent(read('./components/ui/AppIcon.vue'), { vue }),
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, {
    props: { ...props, modelValue: props.fields, 'onUpdate:modelValue': (value) => { emitted = value } },
    i18n,
  })
  return { ...host, emitted: () => emitted }
}

test('preset field editor emits a pool reference instead of copied value', async () => {
  const emailItem = { id: 'pool-email', adapter: 'git', field: 'user.email', value: 'dev@example.com' }
  const host = mountPresetFieldEditor({ adapter: 'git', fields: {}, poolItems: [emailItem] })
  host.state.setMode('user.email', 'set')
  host.state.selectPoolItem('user.email', 'pool-email')
  assert.deepEqual(host.emitted(), { 'user.email': { mode: 'set', poolItemId: 'pool-email' } })
  host.unmount()
})
```

Keep the field editor real in mounted tests; only the generated Wails boundary is replaced by callback
props in the parent manager tests.

- [x] **Step 2: Run focused tests and verify red**

Run: `cd frontend && node --test src/environmentPoolUi.test.mjs src/projectEnvironmentUi.test.mjs`

Expected: FAIL because reference components/workflows are missing.

- [x] **Step 3: Implement preset-only reference editor**

The component accepts `modelValue`, `adapter`, `keys`, `poolItems`, and field metadata. For every key,
render mode select plus a pool select for `set`, filtered by exact adapter/field. Emit intents with
`poolItemId` only. Provide a localized inline-create icon button that emits `{adapter, field}`; the
manager opens the existing item dialog and selects the returned ID after save.

- [x] **Step 4: Replace concrete editors only inside Preset Manager**

Keep `EnvironmentFieldEditor` and `CodexEnvironmentFieldEditor` for defaults/rules. In
`EnvironmentPresetManager`, use `EnvironmentPresetFieldEditor` for both tabs, pass pool items and
field metadata, and emit inline-create requests to Workspace. Preserve name/description/usage/clone/
delete behavior and stale reload.

- [x] **Step 5: Implement atomic in-use replacement dialog**

The dialog receives source item and `poolItemUsage`, collects replacement identity/metadata, selectable
referencing preset IDs, and `deleteSource`. Submit the exact `ReplacePoolItemRequest`. Disable deletion
unless selected IDs equal all referencing preset IDs. The manager refreshes selection to the target
item returned by the document.

- [x] **Step 6: Implement multi-select add-to-preset dialog**

Add row checkboxes to active pool list. Disable opening when `poolSelectionConflicts` reports two
selected items for one adapter/field. The dialog selects an existing preset or creates a named draft,
previews conflicts from `applyPoolItemsToPreset`, and requires a confirmation checkbox before replacing
existing references. Submit one `SaveEnvironmentPreset` request; never apply repositories.

- [x] **Step 7: Add bilingual reference-flow messages**

Add exact-parity keys for pool selection, create-inline, selected count, target preset, field conflicts,
replacement preset list, retain/delete source, and saved-without-apply status. Keep visible copy in
catalogs and localized `title`/`aria-label` values.

- [x] **Step 8: Run pure, mounted, i18n, and source-audit tests**

Run: `cd frontend && node --test src/projectEnvironmentUi.test.mjs src/environmentPoolUi.test.mjs src/i18n/messages.test.mjs src/i18n/sourceAudit.test.mjs`

Expected: PASS.

- [x] **Step 9: Commit relationship UI**

```bash
git add frontend/src/components/environments/EnvironmentPresetFieldEditor.vue frontend/src/components/environments/EnvironmentPoolReplaceDialog.vue frontend/src/components/environments/EnvironmentPoolAddToPresetDialog.vue frontend/src/components/environments/EnvironmentPoolManager.vue frontend/src/components/environments/EnvironmentPresetManager.vue frontend/src/components/environments/EnvironmentWorkspace.vue frontend/src/environmentPoolUi.test.mjs frontend/src/projectEnvironmentUi.test.mjs frontend/src/i18n/messages/en.js frontend/src/i18n/messages/zh-CN.js
git commit -m "feat(environments): edit presets through pool references"
```

### Task 10: Long-Lived Contracts and Regression Coverage

**Files:**
- Modify: `docs/specs/ARCHITECTURE.md`
- Modify: `docs/specs/DOMAIN_MODEL.md`
- Modify: `docs/specs/RUNTIME_CONTRACTS.md`
- Modify: `docs/specs/FRONTEND_STYLE.md`
- Modify: `frontend/src/projectEnvironmentUi.test.mjs`
- Modify: `frontend/src/environmentWorkspaceUi.test.mjs`

**Interfaces:**
- Consumes: completed backend/frontend behavior.
- Produces: durable subsystem contract and explicit regression evidence for navigation/safety.

- [ ] **Step 1: Add failing source-level contract assertions**

Assert the workspace has exactly five environment views in order, the top-level App navigation still
precedes summary content, ordinary/automatic scans do not pass `CollectPool`, pool scan does, preset
manager no longer imports concrete field editors, and apply still receives displayed plans unchanged.

- [ ] **Step 2: Run regression tests and verify any missing assertions fail**

Run: `cd frontend && node --test src/projectEnvironmentUi.test.mjs src/environmentWorkspaceUi.test.mjs`

Expected: tests expose any missing stable-navigation or relationship-only invariant before docs close.

- [ ] **Step 3: Update domain and architecture specs**

Document Configuration Pool as an authoritative value object, v2 relationship graph, ignored
identities, v1 migration, manual import flow, service/Wails bindings, and five environment views.
Update the architecture data-flow diagram to place pool reference expansion before adapters.

- [ ] **Step 4: Update runtime and frontend contracts**

State strict v2 validation, locked migration, usage derivation, revisioned pool mutations, main-config
scan filtering, and no native writes outside apply. Add pool manager/preset selector layout,
localization, responsive, and top-level navigation requirements to `FRONTEND_STYLE.md`.

- [ ] **Step 5: Run contract and formatting checks**

Run: `git diff --check && rg -n 'Configuration Pool|poolItemId|version 2|MainConfig' docs/specs/*.md`

Expected: no whitespace errors and all four long-lived specs describe the new contract.

- [ ] **Step 6: Run focused regression tests**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv . -count=1 && cd frontend && node --test src/projectEnvironmentUi.test.mjs src/environmentPoolUi.test.mjs src/environmentWorkspaceUi.test.mjs src/i18n/messages.test.mjs src/i18n/sourceAudit.test.mjs`

Expected: PASS.

- [ ] **Step 7: Commit durable contracts**

```bash
git add docs/specs/ARCHITECTURE.md docs/specs/DOMAIN_MODEL.md docs/specs/RUNTIME_CONTRACTS.md docs/specs/FRONTEND_STYLE.md frontend/src/projectEnvironmentUi.test.mjs frontend/src/environmentWorkspaceUi.test.mjs
git commit -m "docs: specify configuration pool contracts"
```

### Task 11: Full Verification, Live UI Inspection, and Review

**Files:**
- Modify only files required by verified failures.

**Interfaces:**
- Consumes: all implemented tasks.
- Produces: clean full suites, race evidence, production build, visual evidence, and review-ready branch.

- [ ] **Step 1: Run generated-binding and source audits**

Run: `rg -n 'EnvironmentPool|StartEnvironmentPoolScan|poolItemId' frontend/wailsjs/go/main frontend/wailsjs/go/models.ts && cd frontend && node --test src/i18n/sourceAudit.test.mjs src/i18n/messages.test.mjs`

Expected: generated contracts are present and localization audits pass.

- [ ] **Step 2: Run the full Go suite uncached**

Run: `/Users/attson/sdk/go1.23.12/bin/go test ./... -count=1`

Expected: PASS; existing macOS linker-version warnings are non-failing.

- [ ] **Step 3: Run project-environment race tests**

Run: `/Users/attson/sdk/go1.23.12/bin/go test -race ./internal/projectenv/...`

Expected: PASS with no races.

- [ ] **Step 4: Run all frontend tests**

Run: `cd frontend && npm test`

Expected: every Node/Vue test passes, including pool mounted behavior and global i18n source audit.

- [ ] **Step 5: Build the production frontend**

Run: `cd frontend && npm run build`

Expected: Vite production build completes without unresolved generated bindings or template errors.

- [ ] **Step 6: Start the Wails/Vite development app for inspection**

Run: `make dev`

Expected: the app starts on the reported local URL with no startup migration or console error. Keep
the process handle live until visual inspection completes.

- [ ] **Step 7: Inspect interactive behavior with the browser skill**

At 1440x900 and 1024x768, in `zh-CN` and `en`, verify pool filters, create/copy/edit, ignore/restore,
scan summary, usage paths, multi-add conflict, replacement selection, preset pool selector, and no
native apply. At mobile width verify no overlap and icon tooltips. Check light and dark themes and
confirm Projects / Containers / Environments navigation remains stable. Capture screenshots for the
review record.

- [ ] **Step 8: Run final diff and requirement audit**

Run: `git status --short && git diff origin/main...HEAD --check && git log --oneline origin/main..HEAD`

Map every goal/non-goal and testing item in the design spec to code, tests, docs, generated bindings,
or visual evidence. Treat missing evidence as incomplete and fix it before review.

- [ ] **Step 9: Request code review and fix findings**

Use `superpowers:requesting-code-review` against `origin/main...HEAD`. Resolve all correctness,
migration, safety, i18n, UI, and missing-test findings, rerun the affected focused tests, then rerun
Steps 1-5.

- [ ] **Step 10: Commit verification-driven fixes**

```bash
git add -u
git commit -m "fix(environments): address configuration pool review"
```

Skip this commit only when review produces no file changes. Do not create an empty commit.

- [ ] **Step 11: Finish the feature branch**

Use `superpowers:finishing-a-development-branch` after all required verification is green. Present
merge/PR choices, never push directly to `main`, and do not tag a release from the feature branch.
