# Skill Package Recognition Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Persist authoritative Skill Package relationships, recognize Lark CLI and Codex system packages during scans, and expose package grouping and selection in the Resource Pool and Presets.

**Architecture:** Add additive version-3 package metadata referencing immutable Skill IDs. Trusted backend recognizers produce authoritative catalogs and scanning maps those catalogs to imported resources atomically. Frontend helpers normalize and group packages while Presets continue saving exact `skillIds`.

**Tech Stack:** Go 1.23, Wails 2, Vue 3, Vue I18n, Node test runner.

**Spec:** `docs/superpowers/specs/2026-12-01-skill-package-recognition-design.md`

## Global Constraints

- Keep configuration schema version 3 and normalize missing `skillPackages` to `[]`.
- Never infer verified packages from prefixes, timestamps, descriptions, or arbitrary Skill commands.
- Only the built-in Lark recognizer may execute fixed `lark-cli` read commands, without a shell.
- Preserve exact immutable `skillIds` in Presets; package selection is an editing convenience only.
- Never modify native Skill directories during scanning.
- Preserve all untracked runtime data files.
- Do not use subagents.

---

### Task 1: Package Domain Model And Validation

**Files:**
- Modify: `internal/projectenv/model.go`
- Modify: `internal/projectenv/store.go`
- Modify: `internal/projectenv/validate.go`
- Test: `internal/projectenv/validate_test.go`
- Test: `internal/projectenv/store_test.go`

**Interfaces:**
- Produces: `SkillPackageMember`, `SkillPackage`, `Resources.SkillPackages`.
- Produces: normalized non-nil package/member collections and validation against `Resources.Skills`.

- [ ] **Step 1: Write failing model persistence tests**

Add tests constructing packages with installed and missing members, asserting deterministic JSON round trips,
normalization of absent `skillPackages`, duplicate source/name rejection, missing Skill ID rejection, and member
name/resource-name mismatch rejection.

- [ ] **Step 2: Run focused tests and verify RED**

Run: `SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test.*(SkillPackage|ConfigCollections)'`

Expected: compile failures because package types and fields do not exist.

- [ ] **Step 3: Implement model, normalization, and validation**

Add:

```go
type SkillPackageMember struct { Name, SkillID string }
type SkillPackage struct { ID, Name, Source, Version string; Members []SkillPackageMember }
```

Normalize missing slices, validate unique IDs/sources/member names, require referenced Skills to exist and
match normalized member names, and prevent one Skill ID from being claimed by multiple packages.

- [ ] **Step 4: Run focused tests and verify GREEN**

Run the focused command from Step 2 and require exit 0.

- [ ] **Step 5: Commit**

Commit message: `feat: add skill package resource model`

### Task 2: Trusted Package Recognizers And Container Expansion

**Files:**
- Create: `internal/projectenv/skill_package.go`
- Test: `internal/projectenv/skill_package_test.go`
- Modify: `internal/projectenv/service.go`
- Modify: `internal/projectenv/skill_scan.go`
- Test: `internal/projectenv/skill_scan_test.go`

**Interfaces:**
- Produces: `skillPackageCatalog(ctx) ([]recognizedSkillPackage, []Issue)` dependency on `Service`.
- Produces: fixed Lark catalog provider using `lark-cli --version` and `lark-cli skills list`.
- Consumes: discovered Skill path/name/content hash and maps package members to exact imported IDs.

- [ ] **Step 1: Write failing recognizer and scan tests**

Cover literal Lark JSON parsing, duplicate/blank names, version parsing, timeout/output-limit errors, injected
catalog mapping, partial packages, retention after recognizer failure, and `.system` marker expansion with no
container-level frontmatter warning. Include one invalid `.system` child beside a valid child.

- [ ] **Step 2: Run focused tests and verify RED**

Run: `SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test.*(Lark|SkillPackage|SystemSkillContainer)'`

Expected: compile/assertion failures because recognizers and expansion are absent.

- [ ] **Step 3: Implement the fixed-command recognizer**

Use `exec.CommandContext` directly, three-second child contexts, bounded writers capped at one MiB, strict JSON
decoding, and stable package IDs derived from source identity. Make the catalog function injectable for tests;
production only registers the Lark provider.

- [ ] **Step 4: Implement scan mapping and `.system` expansion**

Expand only `<configured Codex source>/.system` with the marker file. Import each child normally, build the
Codex system package from inspected children, map successful Lark catalog members to imported/reused IDs, and
upsert packages in the existing store transaction. Return recognized packages in `ResourceScanResult`.

- [ ] **Step 5: Run focused tests and verify GREEN**

Run the focused command from Step 2 and require exit 0.

- [ ] **Step 6: Commit**

Commit message: `feat: recognize authoritative skill packages`

### Task 3: Package Relationship Maintenance

**Files:**
- Modify: `internal/projectenv/resource_service.go`
- Test: `internal/projectenv/resource_service_test.go`
- Modify: `docs/specs/DOMAIN_MODEL.md`

**Interfaces:**
- Consumes: `Resources.SkillPackages`.
- Produces: deletion cleanup that clears member `skillId` while retaining expected names.

- [ ] **Step 1: Write failing deletion and relationship tests**

Delete an unused packaged Skill and assert package membership remains with an empty `skillId`; assert existing
Preset usage rules still block deletion before cleanup.

- [ ] **Step 2: Run focused tests and verify RED**

Run: `SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk /Users/attson/sdk/go1.23.12/bin/go test ./internal/projectenv -run 'Test.*SkillResource'`

Expected: package member retains a dangling Skill ID.

- [ ] **Step 3: Implement cleanup and update domain documentation**

Clear matching member references inside the same revision-checked update. Document package identity,
authoritative recognition, exact-Preset expansion, and storage mapping.

- [ ] **Step 4: Run focused tests and verify GREEN**

Run the focused command from Step 2 and require exit 0.

- [ ] **Step 5: Commit**

Commit message: `feat: maintain skill package relationships`

### Task 4: Frontend Package Normalization And Selection Helpers

**Files:**
- Modify: `frontend/src/projectEnvironmentUi.js`
- Test: `frontend/src/projectEnvironmentUi.test.mjs`

**Interfaces:**
- Produces: normalized `resources.skillPackages`.
- Produces: `skillPackageGroups(document, search)`, `skillPackageSelection(skillIds, package, checked)`, and package lookup for a Skill.

- [ ] **Step 1: Write failing helper tests**

Assert Go/JSON field normalization, installed/missing member grouping, search, checked/partial/unchecked states,
select-all expansion to exact IDs, and removal limited to package members.

- [ ] **Step 2: Run focused test and verify RED**

Run: `node --test frontend/src/projectEnvironmentUi.test.mjs`

Expected: missing normalized field/helper exports.

- [ ] **Step 3: Implement minimal pure helpers**

Keep package behavior immutable and deterministic. Never change `selectSkillVersion`; compose package selection
around exact member IDs.

- [ ] **Step 4: Run focused test and verify GREEN**

Run the command from Step 2 and require exit 0.

- [ ] **Step 5: Commit**

Commit message: `feat: model skill packages in frontend`

### Task 5: Resource Pool Package Presentation

**Files:**
- Modify: `frontend/src/components/environments/EnvironmentResourcePoolManager.vue`
- Modify: `frontend/src/components/environments/EnvironmentSkillDrawer.vue`
- Test: `frontend/src/environmentPoolUi.test.mjs`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`
- Test: `frontend/src/i18n/environmentPresentation.test.mjs`

**Interfaces:**
- Consumes: normalized package helpers and existing Skill usage.
- Produces: collapsible verified-package rows, installed count, source/version, member rows, and drawer metadata.

- [ ] **Step 1: Write failing component and translation tests**

Mount a document containing one complete package, one missing member, and one ungrouped Skill. Assert package
metadata, expand/collapse, member drawer navigation, ungrouped visibility, search, and both locales.

- [ ] **Step 2: Run focused tests and verify RED**

Run: `node --test frontend/src/environmentPoolUi.test.mjs frontend/src/i18n/environmentPresentation.test.mjs`

Expected: package labels and grouping are absent.

- [ ] **Step 3: Implement package rows and drawer metadata**

Use lucide chevrons for expand/collapse with tooltips, keep package/member rows un-nested visually, and preserve
the existing responsive table/drawer behavior.

- [ ] **Step 4: Run focused tests and verify GREEN**

Run the command from Step 2 and require exit 0.

- [ ] **Step 5: Commit**

Commit message: `feat: display skill packages in resource pool`

### Task 6: Preset Package Selection

**Files:**
- Modify: `frontend/src/components/environments/EnvironmentPresetManager.vue`
- Modify: `frontend/src/components/environments/EnvironmentPresetSkills.vue`
- Test: `frontend/src/environmentPresetSkillsUi.test.mjs`
- Modify: `frontend/src/i18n/messages/en.js`
- Modify: `frontend/src/i18n/messages/zh-CN.js`

**Interfaces:**
- Consumes: `skills`, `skillPackages`, and package selection helpers.
- Produces: tri-state package checkbox and exact `skillIds` emission.

- [ ] **Step 1: Write failing Preset UI tests**

Assert select-all emits installed package member IDs, partial state after one member removal, unselect preserves
unrelated IDs, missing members are disabled, version replacement remains exact, and Save sends no package IDs.

- [ ] **Step 2: Run focused test and verify RED**

Run: `node --test frontend/src/environmentPresetSkillsUi.test.mjs`

Expected: package checkbox and package prop are absent.

- [ ] **Step 3: Implement package selection UI**

Pass packages from manager to selector, render package fieldsets before ungrouped groups, set native checkbox
`indeterminate` state, and reuse existing exact-version controls for installed members.

- [ ] **Step 4: Run focused test and verify GREEN**

Run the command from Step 2 and require exit 0.

- [ ] **Step 5: Commit**

Commit message: `feat: select skill packages in presets`

### Task 7: Bindings, Full Verification, And Live Smoke Test

**Files:**
- Regenerate: `frontend/wailsjs/go/models.ts`
- Modify only if needed: site demo Wails mock files.

**Interfaces:**
- Consumes: final Go models and Wails application.
- Produces: generated TypeScript bindings and verified live scan behavior.

- [ ] **Step 1: Regenerate Wails bindings and clean generator-only whitespace/mode churn**

Run the repository's Wails generation path, retain `SkillPackage` model changes, restore unrelated runtime file
modes, and require `git diff --check` to pass.

- [ ] **Step 2: Run full backend and frontend verification**

Run:

```text
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk /Users/attson/sdk/go1.23.12/bin/go test ./...
node --test $(find frontend/src -name '*.test.mjs' | sort)
node --test site/docs/.vitepress/theme/components/mockWailsCoverage.test.mjs
npm run build  # from frontend/
```

Expected: all commands exit 0; only the existing Vite chunk-size warning may remain.

- [ ] **Step 3: Live smoke test**

Use the running Wails app to scan user Skills. Verify the old `.system` warning is absent, `Lark CLI` reports
25/25 members with version `1.0.100`, `Codex System Skills` contains its valid children, package expansion works,
Preset package selection emits exact member IDs, and the browser console has no errors.

- [ ] **Step 4: Commit and push**

Commit generated binding changes as `chore: refresh skill package bindings`, push
`feat/environment-pool-scan-scope`, and wait for every PR #76 check to finish without merging or releasing.
