# Skill Package Recognition Design

**Date:** 2026-12-01

**Status:** Product direction approved; written details pending review

## 1. Summary

Rootyard will add durable Skill Package relationships to the existing unified Resource Pool. A package
groups independently managed immutable Skill resources without introducing a separate pool or changing
Codex's native loading rules. The first authoritative recognizers cover the locally installed Lark CLI
catalog and Codex's bundled `.system` Skill container.

Package recognition is evidence-based. Rootyard may persist a package only when a trusted built-in
recognizer supplies an authoritative member list. Name prefixes, descriptions, timestamps, and shared
binary dependencies may assist discovery but never establish a verified package by themselves.

## 2. Product Behavior

1. The Resource Pool remains the only resource surface. Packages appear as collapsible groups within
   the Skills view; ungrouped Skills remain ordinary rows.
2. A package shows its display name, source, package version when available, installed member count,
   expected member count, and current member Skills.
3. Selecting a package in a Preset selects every currently installed package member. The Preset still
   stores the resulting exact immutable `skillIds`; it does not retain a dynamic package reference.
4. Users may deselect individual members after selecting a package. Applying a Preset continues to use
   existing strict-set Skill semantics.
5. A later package update may import new Skill versions and update the package's current membership, but
   it never rewrites an existing Preset. The user explicitly chooses the updated package members when
   editing that Preset.
6. Package relationships are retained across restarts and scans. Failure to run a recognizer leaves the
   last verified package relationship unchanged and reports a non-blocking scan warning.
7. Package rows are presentation groups, not nested native directories. Apply still publishes one native
   directory per selected Skill using the host program's own discovery rules.

## 3. Domain Model

Schema version 3 receives additive optional collections; the version does not change because existing
version 3 documents remain valid after collection normalization.

```go
type SkillPackageMember struct {
    Name    string `json:"name"`
    SkillID string `json:"skillId,omitempty"`
}

type SkillPackage struct {
    ID      string               `json:"id"`
    Name    string               `json:"name"`
    Source  string               `json:"source"`
    Version string               `json:"version,omitempty"`
    Members []SkillPackageMember `json:"members"`
}

type Resources struct {
    Settings        []PoolItem        `json:"settings"`
    IgnoredSettings []IgnoredPoolItem `json:"ignoredSettings"`
    Skills          []SkillResource   `json:"skills"`
    SkillPackages   []SkillPackage    `json:"skillPackages"`
}
```

Package IDs are stable hashes of the recognizer's canonical source identity. The Lark source identity is
`cli:lark-cli`; the bundled Codex source identity is `codex:system`. Member names are unique within one
package. A non-empty `skillId` must reference an existing Skill resource whose normalized name equals the
member name. Multiple packages may not claim the same non-empty Skill resource ID.

`Members` contains the recognizer's authoritative expected names. `skillId` is empty when a catalog member
is not installed in a scanned native source, allowing the UI to show partial installation such as 20/25.
Packages do not own Skill artifacts and cannot make an otherwise unused Skill undeletable. Deleting a Skill
resource clears its package member reference while retaining the expected member name.

## 4. Authoritative Recognizers

### 4.1 Lark CLI

The built-in Lark recognizer runs only during an explicit user-level Skill scan. It invokes these fixed,
read-only commands directly without a shell:

```text
lark-cli --version
lark-cli skills list
```

The process has a three-second timeout per command and a one-MiB combined output limit. Rootyard parses the
version string and the JSON `skills[]` catalog, requires a unique non-empty name for every member, and
matches catalog members to Skills discovered during the same user-level scan. It does not execute commands
declared by `SKILL.md`, and no arbitrary binary name may enter this path.

The resulting package is named `Lark CLI`, uses source `cli:lark-cli`, records the CLI version, and lists
the catalog's authoritative members. If the binary is absent, no Lark package is created. If an existing
verified Lark package is present and the command later fails or returns invalid data, Rootyard retains the
existing relationship and adds a non-blocking warning.

### 4.2 Codex Bundled System Skills

Within the configured Codex discovery source `~/.codex/skills`, a direct `.system` directory carrying
`.codex-system-skills.marker` is an authoritative container, not a Skill. Rootyard scans each direct child
that contains a valid root `SKILL.md`, ignores the marker as container metadata, and creates a package named
`Codex System Skills` with source `codex:system`.

Rootyard does not generalize this behavior to arbitrary `.system` directories in repository, custom, or
administrator scan roots. A missing marker preserves ordinary direct-child scan behavior. Invalid children
produce child-specific warnings while valid siblings continue importing. The container itself never emits
the misleading `SKILL.md requires leading YAML frontmatter` warning.

## 5. Scan And Persistence Flow

1. Scan known native locations and safely inspect immutable Skill candidates as today.
2. Expand only recognized container directories before artifact inspection.
3. Run trusted package recognizers for the selected scan scope.
4. Import or reuse immutable Skill resources under the existing revision-checked transaction.
5. Map recognized member names and discovered content hashes to the exact imported/reused Skill IDs.
6. Upsert each successfully recognized package by stable source-derived ID in the same configuration
   transaction. Preserve unrelated and temporarily unavailable packages.
7. Return imported, existing, candidate, warning, and recognized-package summaries for scan-result preview.

No package operation writes to a native Skill directory. Recognition does not alter the installed Lark CLI,
Codex bundled files, or user-authored Skills.

## 6. UI And Presets

The Resource Pool Skills table renders package headers with expandable member rows. Search matches package
name/source and member name/description. Existing Skill details remain in the drawer; the drawer adds package
name, source, and package version when the Skill belongs to a package.

The Preset Skills tab renders packages before ungrouped Skills. A package checkbox has three states:

- unchecked when no installed members are selected;
- indeterminate when some installed members are selected;
- checked when every installed member is selected.

Checking selects the latest package-linked immutable resource for every installed member; unchecking removes
only that package's member IDs. Per-Skill version controls continue to use existing exact-version behavior.
Expected but missing package members are visible and disabled. Saving sends only the resulting `skillIds`.

All new labels and states have English and Simplified Chinese translations. The existing responsive table
and drawer layout remain intact.

## 7. Compatibility And Validation

- Missing `resources.skillPackages` normalizes to `[]`.
- Existing version 3 configurations, Presets, archives, and apply history retain their meaning.
- Strict JSON decoding continues to reject unknown fields.
- Package IDs, sources, and member names must be non-empty and unique.
- Referenced member Skill IDs must exist and match member names.
- Package membership never changes Skill content identity or target publication planning.
- Frontend normalization accepts both Go-style and JSON-style package/member fields.

## 8. Testing

Backend tests cover `.system` container expansion, absence of the old container warning, invalid siblings,
Lark catalog parsing, timeout/output limits, authoritative membership mapping, partial installation,
package retention on recognizer failure, normalization, validation, deletion cleanup, and deterministic JSON.

Frontend tests cover Go/JSON normalization, Resource Pool grouping and search, package metadata display,
Preset select-all/partial/unselect behavior, missing members, exact saved `skillIds`, and English/Chinese copy.
The full Go suite, frontend suite, site binding coverage, production build, and live scan smoke test must pass
before the branch is pushed.

## 9. Out Of Scope

- Guessing packages from prefixes, timestamps, descriptions, or shared dependencies.
- User-created manual packages or editing authoritative package membership.
- Installing, updating, or uninstalling Lark CLI or Codex bundled Skills.
- Dynamic package references that silently change existing Presets.
- Generic execution of commands declared by Skill metadata.
