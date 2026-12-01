# Application Scopes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Present managed destinations as Application Scopes, discover user Skills from both supported user directories, and automatically register existing Rootyard projects as durable directory scopes.

**Architecture:** Keep `ManagedTarget` as the persisted transaction boundary and add derived scope metadata at the service boundary. Extend injected target paths with discovery-only user Skill sources, then synchronize project paths before returning the environment document so callers always receive the authoritative revision.

**Tech Stack:** Go 1.23, Vue 3, vue-i18n, Node test runner, Wails bindings.

**Spec:** `docs/specs/2026-12-01-application-scopes-design.md`

## Global Constraints

- `environments.json` remains schema version 3.
- `~/.agents/skills` remains the only user-global publication destination in this release.
- `~/.codex/skills` is discovery-only until multi-destination atomic apply and rollback exist.
- Existing Target IDs, Wails binding names, privileged system behavior, and runtime data remain unchanged.
- Implementation is inline; the user explicitly requested no subagents.

---

### Task 1: User Skill Sources And Scope Locations

**Files:**
- Modify: `internal/projectenv/paths.go`
- Modify: `internal/projectenv/target_service.go`
- Modify: `internal/projectenv/paths_test.go`
- Modify: `internal/projectenv/target_service_test.go`

**Interfaces:**
- Produces: `TargetPaths.UserSkillSources []string` and `TargetView.Locations []TargetLocation`.
- Consumes: existing `TargetPaths.UserSkills` as the canonical publication path.

- [ ] **Step 1: Write failing path and target-view tests**

Add assertions that default user sources are exactly `~/.agents/skills` followed by `~/.codex/skills`,
that injected stores without sources fall back to `UserSkills`, and that user Target views expose one
primary plus one discovery location without normalized duplicates.

- [ ] **Step 2: Run tests and verify RED**

Run: `go test ./internal/projectenv -run 'Test(DefaultTargetPaths|ServiceSeedsBuiltInTargets)' -count=1`

Expected: FAIL because the source list and location metadata do not exist.

- [ ] **Step 3: Implement derived paths and metadata**

Add:

```go
type TargetLocation struct {
    Path string `json:"path"`
    Role string `json:"role"`
}
```

Normalize and deduplicate sources while preserving primary-first order. Directory and system views expose
their existing path as `primary`.

- [ ] **Step 4: Run focused tests and verify GREEN**

Run: `go test ./internal/projectenv -run 'Test(DefaultTargetPaths|ServiceSeedsBuiltInTargets)' -count=1`

Expected: PASS.

### Task 2: Scan Every User Skill Source

**Files:**
- Modify: `internal/projectenv/skill_scan.go`
- Modify: `internal/projectenv/skill_scan_test.go`

**Interfaces:**
- Consumes: normalized user sources from Task 1.
- Produces: direct Resource Pool imports from both user-native directories.

- [ ] **Step 1: Write a failing multi-source scan test**

Create different valid Skills under injected `.agents/skills` and `.codex/skills`, scan with
`IncludeUser: true`, and assert that both import directly, no candidate is produced, and scanning the same
content twice yields one imported/existing identity.

- [ ] **Step 2: Run the test and verify RED**

Run: `go test ./internal/projectenv -run TestResourceScanIncludesAllUserSkillSources -count=1`

Expected: FAIL because only `TargetPaths.UserSkills` is scanned.

- [ ] **Step 3: Implement source iteration**

Build known locations from every native directory for each Target. For user Targets iterate all normalized
user sources; keep system and directory behavior unchanged. Reuse the existing visited map and artifact
content identity.

- [ ] **Step 4: Run scan tests and verify GREEN**

Run: `go test ./internal/projectenv -run 'TestResourceScan' -count=1`

Expected: PASS.

### Task 3: Additive Project Scope Synchronization

**Files:**
- Modify: `internal/projectenv/target_service.go`
- Modify: `internal/projectenv/target_service_test.go`
- Modify: `app_environments.go`
- Modify: `app_environments_test.go`

**Interfaces:**
- Produces: `ProjectScope { Name, Path string }` and `Service.SyncProjectScopes(ctx, scopes) (Document, error)`.
- Consumes: `store.Config.Projects` from the Wails application store.

- [ ] **Step 1: Write failing service and app-boundary tests**

Assert that sync adds normalized unique missing paths, preserves existing names/bindings, keeps missing
directories as unavailable scopes, and that `GetEnvironmentDocument` returns the post-sync revision and
targets.

- [ ] **Step 2: Run tests and verify RED**

Run: `go test ./internal/projectenv ./ -run 'Test(SyncProjectScopes|AppEnvironmentDocumentSyncsProjects)' -count=1`

Expected: FAIL because synchronization does not exist.

- [ ] **Step 3: Implement one locked additive update**

Load the current document, precompute missing normalized paths, return it unchanged when there are no
additions, otherwise call `Store.Update` with the loaded revision and append generated `TargetDirectory`
records. `GetEnvironmentDocument` loads launcher projects first and calls this service operation.

- [ ] **Step 4: Run focused tests and verify GREEN**

Run: `go test ./internal/projectenv ./ -run 'Test(SyncProjectScopes|AppEnvironmentDocumentSyncsProjects)' -count=1`

Expected: PASS.

### Task 4: Application Scope Presentation

**Files:**
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`
- Modify: `frontend/src/projectEnvironmentUi.js`
- Modify: `frontend/src/components/environments/EnvironmentTargetManager.vue`
- Modify: `frontend/src/components/environments/EnvironmentTargetDrawer.vue`
- Modify: `frontend/src/components/environments/EnvironmentPoolScanDialog.vue`
- Modify: `frontend/src/environmentTargetUi.test.mjs`
- Modify: `frontend/src/i18n/environmentPresentation.test.mjs`

**Interfaces:**
- Consumes: `TargetView.locations` from Task 1.
- Produces: normalized `locations` for Go and JavaScript casing and the Application Scope UI.

- [ ] **Step 1: Write failing UI and localization tests**

Assert English `Application Scopes` / `Effective location`, Chinese `生效范围` / `生效位置`, scan-scope
labels that do not say Target, and drawer rows for `Primary effective location` and `Discovery source`.

- [ ] **Step 2: Run tests and verify RED**

Run: `node --test frontend/src/environmentTargetUi.test.mjs frontend/src/i18n/environmentPresentation.test.mjs`

Expected: FAIL on the old Target copy and missing location rows.

- [ ] **Step 3: Implement normalized locations and presentation copy**

Normalize both lower- and Go-cased location fields. Preserve all existing icon actions and behavior. Rename
refresh, add, details, removal, preview, history, status, and error presentation consistently without
renaming backend identifiers.

- [ ] **Step 4: Run focused tests and verify GREEN**

Run: `node --test frontend/src/environmentTargetUi.test.mjs frontend/src/i18n/environmentPresentation.test.mjs frontend/src/i18n/sourceAudit.test.mjs`

Expected: PASS.

### Task 5: Documentation And Full Verification

**Files:**
- Modify: `docs/specs/DOMAIN_MODEL.md`
- Modify: `docs/specs/FRONTEND_STYLE.md`

**Interfaces:**
- Consumes: all behavior from Tasks 1-4.
- Produces: authoritative scope, discovery-source, and project-sync documentation.

- [ ] **Step 1: Update product specifications**

Document Application Scope terminology, primary/discovery location roles, both user discovery paths,
canonical publication behavior, and additive registered-project synchronization.

- [ ] **Step 2: Run formatting and focused verification**

Run: `gofmt -w` on changed Go files, then run all focused Go and Node tests from Tasks 1-4.

Expected: PASS.

- [ ] **Step 3: Run full verification**

Run: `make test`, `npm run build` in `frontend`, and `git diff --check`.

Expected: all tests and build pass; only the existing Vite chunk-size advisory may remain.

- [ ] **Step 4: Inspect the live UI**

Use the existing desktop development server and AIPageGo to verify both locales, scope location roles,
responsive table text, and absence of console errors. Do not trigger a native apply operation.

- [ ] **Step 5: Commit and push**

Stage only tracked implementation/spec files, preserve runtime JSON/resource data, commit with
`feat: introduce application scopes`, and push the existing feature branch to update PR #76.
