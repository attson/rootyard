# Launch ENV presets and native AI tools

## Ownership and launch behavior

`internal/projectenv` owns additive schema-v3 `Preset.launchEnv`, `resources.mcpServers`,
`Preset.tools`, and the built-in user target's optional `skillSource` plus per-client `mcpSources` in
`environments.json`. Existing documents without these optional fields remain valid.
The offline environment service can read/save these records; launch configuration remains owned by
`internal/store` and native tool operations remain behind generated Wails bindings in the desktop UI.

A Preset can contain a string-valued launch environment map alongside Git, Codex, Skills and tools.
`launchEnv: null` means unconfigured; `{}` means an explicit empty snapshot and survives reload/clone.
ENV-enabled Presets have unique trimmed single-line names.
Keys follow `[A-Za-z_][A-Za-z0-9_]*`; values support empty strings and literal `=`
but reject NUL and line breaks. Every mutation uses the document revision and existing config lock.

The Environment workspace edits ENV under Presets → Fields → ENV, beside Git and Codex. There is no
separate ENV sidebar entry. Existing top-level `launchEnvPresets` records migrate into normal Presets
in memory on read; the next explicit config mutation persists the unified document. Reads preserve
disk bytes and their revision. ID/name collisions receive deterministic suffixes without overwriting
either record. Compatibility ENV save updates only name/ENV; compatibility deletion clears ENV and
preserves other Preset fields. Ordinary Preset deletion retains existing reference protection.
Omitting ENV in a normal Preset save preserves it; an explicitly provided map replaces it.

The existing `CommandRow` textarea has a preset
selector and save-as action. Choosing a preset replaces its text with a sorted, independent snapshot;
users can keep editing. Save-as stores the current variables without rewriting the textarea or saving
the command. Command save still round-trips through `LaunchCommand.Env` and the existing parser,
including its whitespace trimming. Preset edits/deletion never change existing command variables.
This flow never reads/writes project `.env` files and adds no runtime preset reference or project-detail
environment selector. Existing runner environment precedence and expansion are unchanged.

## MCP resources and tool configurations

Field presentation and interaction follow the **Environment field editor consistency contract** in
`FRONTEND_STYLE.md`, using the existing Git/Codex row editors as the reference. Client-specific native
formats do not justify a different form layout. Current tool settings are direct JSON values and inline
overrides replace a whole client configuration; they do not implement per-field FieldIntent inheritance
or native clear operations. Adding those controls requires a matching saved-data and exact-plan contract,
not a cosmetic dropdown. The shared row UI supports Not managed / Set: omitting a key preserves native content; it does not
clear native content or inherit that field independently from a Preset. Native observations are not
available for these client fields and the UI labels that state explicitly.

`MCPServer` is inert configuration: stable ID, unique portable native name (letters, digits, `_`, `-`),
description, transport, command/args/env or HTTP(S) URL/headers. Transports are `stdio` and `http`;
irrelevant transport fields must be empty. Environment variables and HTTP header names/values are
validated. Import, planning and application never run a server or probe remote endpoints.

`Preset.tools` maps `codex`, `claude`, or `antigravity` to a `ToolConfiguration`: exact MCP resource IDs
and a JSON settings object. Connection values are stored only under their real source field names in that
settings object; there is no separate persisted connection object. Clone/save preserve the complete configuration. Referenced MCP resources
cannot be deleted. Missing/duplicate references block saving. Existing Settings/Skills resource
relationships remain available alongside MCP relationships. Presets expose Fields, Skills, MCP and
Usage tabs. Client settings and API connections stay under Fields; those client tabs do not repeat MCP
choices. The MCP tab is a matrix with MCP Servers as rows and Codex, Claude Code and Antigravity as
columns, including per-client selected counts and row-only search. It has no Server-internal tool
enablement and does not probe `tools/list`. Viewing, searching or switching tabs does not create a tool
configuration; the first cell edit does. Clearing the last MCP choice retains an explicit empty selection.
Unavailable selected resource IDs remain visible per client and are not removed by other matrix edits.
Invalid settings drafts still block Preset save even before a tool configuration has been created.

Resource Pool → MCP provides resource CRUD and the shared Scan resources action. The primary surface
is a full-width table with name, description, transport, command/URL and distinct Preset reference count.
The toolbar matches Settings/Skills with search and scan, plus manual Add. Clicking a row or Add opens
a right-side editor drawer; no editor permanently consumes table width. The drawer traps focus, closes
with Escape/backdrop/Close and restores focus to its opener; pending mutations disable dismissal.
Save failures retain drafts; referenced resources cannot be deleted. Compact tables hide secondary
description/endpoint columns while keeping names, transports and reference counts accessible.
The UI has no separate native-import action or tool/scope selector; discovery uses the shared scan
dialog. The compatibility native-import binding remains available. Imports are revision checked,
preserve native files, and keep an existing same-name resource. Presets edit MCP client selections in
the dedicated MCP matrix; its empty state opens Resource Pool → MCP. Directory Rules → AI tools / MCP selects one saved Preset,
tool and destination, previews native files, requires confirmation, then applies that exact preview.
Existing Directory Rules application continues to cover its stated Git/Codex/Skills providers;
tool configuration uses the explicit AI tools application flow. MCP has no separate sidebar entry;
the sidebar remains Resource Pool, Presets, Directory Rules and Repository Status.

The shared Scan resources action is available from Settings, Skills and MCP. Its native resource
phase reads MCP for all three clients from the included user scope, selected registered directory
scopes and bounded traversal of explicitly selected roots (same depth/exclusions as Skill discovery).
It reuses native tool path resolution, including CODEX_HOME and CLAUDE_CONFIG_DIR, and the bounded,
link-rejecting reader. Missing files are skipped; malformed/unsafe files and invalid servers produce
MCP warnings while other files continue. Scanning never executes servers or changes native files.
Project Skill discovery checks `.agents/skills` and `.claude/skills` first, followed by the ordered
project-relative paths persisted in optional `Config.skillDiscoveryPaths`. Values are normalized to
slash-separated relative paths and reject absolute/volume/UNC paths, empty/current/parent segments,
globs and duplicates. Missing directories are empty sources. Every existing container component must
be a real directory; the only container-link exception is the exact same-project alias
`.agents/skills -> ../.claude/skills`, which resolves to a real unlinked `.claude/skills` directory
and deduplicates by its resolved source. Other container links produce an unsafe-location issue.
Resource scanning, Repository Status and `available` Token estimates consume this same policy. Directly
selected configured Skill directories are mapped back to their project root using platform-aware path
identity. Import sources may vary, but preview/apply/rollback continue publishing directory Skills only
to `.agents/skills`.
For a user-scope scan, the Lark Skill Package recognizer first uses the fixed read-only
`lark-cli --version` and `lark-cli skills list` commands. If and only if `lark-cli` is absent from the
desktop process path, it falls back to the fixed `~/.agents/.skill-lock.json` installation record. The
fallback accepts schema v3 members only when their source, well-known type, base URL and member archive URL
all identify the official Lark CLI Skill catalog; it never infers membership from a `lark-*` prefix. The
lock is read through a link-rejecting handle with a 1 MiB limit. A missing lock or a lock without Lark
members is an empty source; malformed, unsafe or inconsistent records produce an isolated warning. CLI
execution failures do not use the fallback and preserve the last verified package relationship. Lock-based
packages retain the stable `cli:lark-cli` identity and leave the unavailable CLI version empty. Neither
path writes the CLI, lock file or native Skills.
When the user scope is included, Skill discovery also reads explicit
`[plugins."<plugin>@<marketplace>"] enabled = true` entries from the Codex user configuration. It scans
only the highest valid semantic-version cache whose manifest name/version match, using the conventional
`skills/` directory even when the manifest omits that property. Each verified plugin publishes a stable
`codex-plugin:<plugin>@<marketplace>` Skill Package over the immutable imported Skills. Disabled plugins,
older cache versions and plugins without Skills are skipped; a missing cache, invalid manifest or invalid
Skill produces an isolated warning and does not block native sources or other plugins. The scan never
installs, updates, enables, disables or writes a plugin.
Discovered MCP resources publish with Skills in one revision-checked environment update; cancellation
or stale revisions before publication import nothing. Existing same-name resources are retained;
different configurations produce a conflict warning. Safe native MCP/configuration directories and discovered repositories register as ManagedTargets atomically with scan publication. New scan-created directories retain pending Skill-import consent across rescans/restarts; acceptance clears that marker and imports only checked Skills. Global native sources do not become directory targets.
Results expose `mcpImported`, `mcpExisting` and `mcpWarnings` alongside existing Skill results. The
dialog shows separate Settings, Skills and MCP results, names/transports and warnings; it omits secret
ENV/header values. Skills and MCP share one native scan job and its lifecycle status.
The offline `rootyard env resource scan` command invokes the same revision-checked resource scan and
persisted discovery policy. It accepts repeatable `--root` and `--target`, `--include-user`, and
`--max-depth 1..6`; it may import resources or register/publish pending Application Scopes, but never
writes project-native configuration or a discovery source.

## Local context Token estimates

`EstimateEnvironmentTokens` is a read-only estimate of Skill artifacts, saved managed projections, or
observed native context. It accepts exact resource IDs or one Application Scope ID plus an optional
document revision. Repository Current configuration uses `scope: "available"`; an omitted scope retains
the managed projection API. Unsupported scopes fail. It never walks repository source files, invokes a
model, executes Skill code, publishes native settings, or reads credential stores.

Skill estimates separate the name/description catalog entry, `SKILL.md` body without frontmatter,
and additional readable text files. Additional files form an explicit all-files scenario; they do
not imply that an agent loads every file on each request. Binary files are excluded and reported.
Unavailable, changed or over-limit artifacts produce an incomplete result rather than measured zero.
Reads retain the artifact path protections and are bounded to 32 MiB per artifact, 64 MiB per request
and 256 distinct Skill IDs or observed native paths.

Repository `available` estimates use the same actual project/user/system/built-in Skill paths as
Current configuration, including unbound repositories. Distinct same-name paths remain separate; no
runtime precedence is inferred. Full text reads happen lazily on Skills selection and use held no-follow
directory handles after resolving only the Skill root. Native metadata/source changes, unsafe inner
links and unavailable or over-limit trees produce incomplete results. No import or configuration
migration is persisted. Native Codex non-sensitive observed settings are estimated separately from
Skills; native Git identity is excluded. Responses identify this source as `available` and carry
path/scope/description alongside each Skill estimate. UI checks target, revision and observed metadata
before displaying results and ignores responses after refresh or selection changes.

Repository Status first requests one metrics-only batch for all listed repositories. The batch reuses
common Skill roots, reads each `SKILL.md` within the metadata size limit to parse its name and description,
and returns the observed available Skill count plus the corresponding Skill-entry Token estimate. It does
not traverse additional Skill files or estimate `SKILL.md` bodies, additional text or native configuration.
The list publishes these metrics before the background Git/Codex inspection finishes. Rows show the entry
estimate rather than the all-text total, and Token sorting uses it immediately without starting full
estimates. Skill count and Token support ascending/descending sort, with unavailable values kept last.
List mode sorts all matching rows; directory-tree mode sorts only sibling repository nodes and retains the
path hierarchy.

Hover or keyboard focus requests the full `available` estimate through an in-memory queue with at most
three requests in flight. The resulting tooltip exposes entry, body, additional text, native AI/MCP
configuration and all-text total using compact K/M values; localized exact counts remain available through
titles and accessible labels. A failed detail request leaves the batch entry estimate visible in the row.
Full-estimate cache identity includes document revision, target ID and the observed Skill snapshot, and no
list estimate is persisted.

The retained managed projection resolves the selected Skill source and exact resource references. For
the built-in user target, this may be its exact custom set, no managed Skills, or inherited Preset Skills;
other scopes continue to use `EffectivePreset`. An explicit scope binding selects only its Preset and scope overrides. Otherwise managed
AI configuration is projected from Defaults followed by matching Directory Rules in resolver order,
applying each layer's Preset then whole-client inline overrides; this projection does not establish
what was last applied to native files. Legacy Codex FieldIntents retain resolver precedence and count even when Defaults/rules do not select a Preset; they do not select Skills or imply native publication. Each
client's configuration text is shown separately. Git identity, launch ENV, connection credentials,
sensitive custom settings, MCP environment/header values and URL credentials/query strings are
excluded. MCP settings text is not an estimate of tools/list schemas, which require a live server.

Method `local-text-v1` is an offline multilingual heuristic: ASCII characters count as one quarter
of a token, CJK characters as 1.5, and other Unicode as half their UTF-8 byte length, rounded once
per text. It is not a model tokenizer or a measurement of request usage. Responses contain counts,
resource identifiers and status only. No estimate is persisted into configuration or artifact hashes.

## Native locations and supported fields

### Settings resource discovery and references

The Settings pool's **Managed fields** drawer selects built-in fields and registers custom native keys
for Git, Codex, Claude and Antigravity. Optional `Config.settingFields` stores adapter/key/type/enabled/
sensitive/custom metadata. Without a saved selection, only Git `user.name`/`user.email` and the three
AI clients' supported real connection fields are enabled. These include `OPENAI_*`, `ANTHROPIC_*`,
`GEMINI_*`/`GOOGLE_GEMINI_*` and supported native `auth.*`, `env.*`, `config.*` paths. Other built-ins
remain available and unchecked by default; explicit saved selections take precedence. Built-in identities, types and
sensitivity are fixed; enabled selection is editable. Custom values support string, boolean, number and
JSON, with explicit sensitivity. Git uses valid native section keys, including subsections; AI clients
use dot-separated object paths. Arrays are values, not indexable path segments. Duplicate, overlapping,
reserved MCP paths, built-in overlaps and unsafe JavaScript object keys are rejected. Git section/variable
aliases cannot create duplicate managed fields.
Typed browser edits reject numbers that would change when serialized, including unsafe integers,
decimal precision loss and underflow; invalid number/JSON text stays in the draft. Pool metadata edits
retain canonical numeric text without passing it through JavaScript floating-point conversion.

Selection saves managed data only. Disabled fields are omitted from subsequent scans and unconfigured
form rows; existing resources, Preset references and inline values remain intact and editable. The pool
defaults to managed fields, with an All fields scope for retained resources. A used custom definition
cannot be removed or change its type/sensitivity while active/ignored values or inline references exist.
Saving is revision checked and stale/invalid drafts remain open. No registry save writes native files.

Custom Git values use existing FieldIntents and exact repository/user plans. Custom Codex values use
typed `ToolConfiguration.settings`, alongside the unchanged five legacy Codex FieldIntents. Claude and
Antigravity custom values use the same typed tool configuration and reference mechanism. Native JSON
updates only the chosen object paths and preserves siblings. Codex custom writes replace selected TOML
value spans or insert missing assignments while preserving unrelated bytes/comments; ambiguous inline
parents and array-table paths block preview. TOML-unrepresentable nulls and integers beyond signed
64-bit range also block preview. Additional custom keys still use the documented native scopes; agy
CLI settings remain user-only. Custom keys never change the files or credential stores being scanned.

Resource Pool → Settings supports Git, Codex, Claude and Antigravity, with all four adapters always
available in filters. Claude and Antigravity use supported native field names; existing Git/Codex
FieldIntents remain unchanged. Connection Settings recognize source fields such as `OPENAI_API_KEY`,
`auth.OPENAI_API_KEY`, `env.ANTHROPIC_AUTH_TOKEN` and
`config.model_providers.<provider>.base_url`. Manually selected tool Settings retain the exact client
field. New scan candidates instead persist the corresponding launch ENV Key and keep the source field in
their provenance name. Runtime validation derives the API Key, Token or Base URL role from
`adapter + field`; that role is neither persisted nor displayed as a second field. Strings remain literal
strings, booleans use `true`/`false`, and structured values are canonical JSON objects.
Connection values must be nonempty; API Key and Token are mutually exclusive and Base URLs are HTTP(S).

`ToolConfiguration.poolItemIds` maps fields to exact matching resource IDs. During preview and editing,
references override cached direct values. Manual edits detach only the edited reference, including
individual changed fields in advanced JSON. Inline overrides replace a whole client configuration and
suppress that client's inherited references. Presets, defaults, rules and targets all protect referenced
resources against deletion, ignoring or identity changes. Replacement migrates only selected Presets;
inline references must be changed explicitly before deleting their resource.

Settings scans include native user sources, registered directories, discovered repositories and bounded
traversal of selected roots (up to three levels). The advanced scan-depth option is labeled for Skills/MCP
and applies only to that phase. Claude reads user `settings.json`, directory `.claude/settings.json` and
`settings.local.json`; recognized ANTHROPIC connection entries are extracted from its native `env`.
Antigravity reads only user `~/.gemini/antigravity-cli/settings.json`. Codex reads the root configuration
and the selected `model_providers[model_provider]` connection fields; user `auth.json` contributes only
`OPENAI_API_KEY`. Unselected native providers, OAuth stores, keychains and project `.env` files are not
scanned. Readers reject symlinks and oversized files; missing sources add no invented values, while
malformed/unsafe sources produce value-free warnings. Settings publication and discovered directory
registration use the existing revision-checked additive scan update.

The scan dialog also exposes optional `process-env` and `cc-switch` connection sources. Both are off when
the launcher preference is absent; starting a scan persists the complete selected source-ID set in
launcher `config.json`, and reopening the dialog restores it. The Settings scan request carries those
IDs explicitly and rejects unknown IDs before reading an optional source. Merely opening the dialog,
changing a control or using the offline `rootyard env` command does not read either source.

`process-env` performs exact lookups only for `OPENAI_API_KEY`, `OPENAI_BASE_URL`,
`ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, `GEMINI_API_KEY` and
`GOOGLE_GEMINI_BASE_URL`; it never enumerates the environment. It reads the current process first. On
Unix it then runs one system-discovered zsh and bash in interactive, non-login mode so their normal
`~/.zshrc` and `~/.bashrc` configuration can contribute the same whitelist. The child inheritance removes
those seven variables, shell paths come only from `/etc/shells` or fixed system locations, and each shell
has a five-second timeout, 64 KiB stdout limit, discarded stderr and process-group cancellation. Windows
does not start Unix shells. Missing shells are empty; malformed, oversized, failed or timed-out shell
results produce value-free warnings and do not block other sources.

`cc-switch` opens the first existing platform-default CC Switch database in SQLite read-only mode,
rejects linked paths and unsupported provider schemas, and reads connection fields from `claude`,
`codex` and `gemini` Provider records. Provider types without a matching Rootyard adapter are skipped.
Every new discovered connection Setting persists its final launch Key, such as `OPENAI_API_KEY`, plus the
first discovered non-secret source `{kind,id,label}`; a differing raw source path remains in the Setting
name. Identity is `adapter + final Key + canonical value`: equal values from ENV, native files,
repositories or CC Switch Providers collapse to one Setting within the adapter, while different values
remain independent. Rescanning retains the existing Setting ID, metadata and first source label. Legacy
Settings are not backfilled or rewritten; old raw fields, `connection.*` fields and source-distinct
duplicates are not migrated. Neither optional source creates Presets, and CC Switch is never written or
switched. Record-level parse or validation failures produce value-free warnings without blocking other
records or selected sources.

Every pool surface, including scan results, titles and confirmation dialogs, masks connection and
structured configuration values by default. Explicit reveal is scoped to the current editor; changing
selection resets it. A scan remains read-only toward native configuration and never activates credentials.

| Tool | Current user | Directory |
| --- | --- | --- |
| Codex MCP | `$CODEX_HOME/config.toml`, otherwise `~/.codex/config.toml` | `.codex/config.toml` |
| Claude MCP | `~/.claude.json` | `.mcp.json` |
| Claude settings | `~/.claude/settings.json` | `.claude/settings.local.json` |
| Antigravity MCP | `~/.gemini/config/mcp_config.json` | `.agents/mcp_config.json` |

Absolute `CLAUDE_CONFIG_DIR` uses `<dir>/.claude.json` and `<dir>/settings.json`; relative overrides
block. System publication is unsupported for these tools. Native formats/scopes were checked against
[Claude configuration](https://code.claude.com/docs/en/claude-directory),
[Claude MCP](https://code.claude.com/docs/en/mcp), and
[Antigravity MCP](https://antigravity.google/docs/mcp) on 2026-12-03.

Claude supports `model`, `env`, `permissions`, `hooks`, `language`, `alwaysThinkingEnabled`, and
`effortLevel`, with JSON type validation. Other keys block preview. Codex settings retain the existing
field editor and transaction; its new tool configuration manages MCP only. Antigravity CLI user settings support model, modelProvider (gemini), agentMode, toolPermission,
artifactReviewPolicy, enableTerminalSandbox, allowNonWorkspaceAccess, notifications, verbosity and
validated permission rule arrays. They publish to `~/.gemini/antigravity-cli/settings.json` independently
of MCP. Directory settings are unsupported; these are CLI settings, not IDE preferences. This feature does not publish Skills into additional client-native directories.

JSON uses `mcpServers`; Antigravity HTTP uses `serverUrl`; Codex TOML uses `mcp_servers` and
`http_headers`. Legacy and inherited incremental sources preserve unselected entries; custom exact
sources remove unselected MCP entries while unrelated settings survive. Selected entries preserve
client-specific fields while owned transport fields change. Unselected TOML bytes/comments remain
unchanged. Selected inline/dotted TOML layouts block rather than silently rewrite unrelated data.
Malformed/duplicate JSON keys, unsafe paths and unavailable destinations block.

### User rule Skill source

Only the built-in user rule can select a Skill source independently of its Preset. Its Skills tab offers
`inherit`, `custom`, and `unmanaged` while retaining the same Preset, Git, Codex and inline tool drafts.
The system rule, directory rules and Global Defaults do not expose or accept this selector.

A missing persisted `skillSource` is legacy `inherit`: a selected Preset contributes its exact Skill IDs;
without a Preset, user Skills are unmanaged. `custom` persists an exact immutable Skill ID set and manages
that set even when it is empty. The empty custom state remains visibly destructive because its eventual
plan archives every currently managed native user Skill. `unmanaged` creates no Skill changes and leaves
native user Skills untouched. Returning to `inherit` removes the persisted field.

One domain resolver supplies the normalized mode, exact IDs, managed flag and source evidence to target
planning, resource relationships, deletion protection and managed Token projection. A custom reference
therefore prevents deletion of its Skill resource; unmanaged and inherit-without-Preset establish no Skill
reference. Preview identifies the resolved source even when it produces no native Skill changes. Apply
continues to consume only the displayed revision- and fingerprint-bound plan, so changing or saving the
source invalidates older previews and never mutates native files by itself.

### User rule MCP sources

Only the built-in user rule may select MCP independently for Codex, Claude and Antigravity. Each client
persists its own optional `mcpSources[client]` selection, separate from that client's Settings and pool
references. System and directory targets, Directory Rules and Global Defaults do not
accept this field. Saving a source clears only the same client's legacy `mcpServerIds`; an otherwise empty
inline client is removed, while its Settings and pool references remain unchanged.

A missing client entry is the legacy whole-client source and retains incremental merge behavior. Explicit
`inherit` reads only the current Preset client's MCP IDs and also merges incrementally; without such a
Preset configuration it selects nothing and preserves native MCP. `custom` stores an exact immutable ID
set: selected native entries retain client extension fields while Rootyard-owned transport fields are
replaced, unselected entries are removed, and an empty set removes the client's entire native MCP section.
`unmanaged` does not add, update or remove MCP, but separately saved client settings can still be applied.

The domain resolver returns Settings data with legacy MCP IDs removed plus one
`ResolvedMCPSource` containing mode, IDs, source evidence and incremental/exact/unmanaged policy. Tool
planning, resource relationships, `mcp_in_use` deletion protection and managed Token projection consume
that single result. `ToolPlan` includes the evidence in its digest and preview; Apply re-resolves the saved
source and rejects a changed source before consuming the displayed native file plan. Exact empty plans
still read and diff the native MCP file, while unmanaged plans never create an MCP file change.

JSON exact-empty removes the empty `mcpServers` object. Codex exact mode removes safely located
`[mcp_servers.*]` tables and preserves unrelated TOML bytes; inline or dotted layouts that cannot be
located unambiguously block instead of partially deleting. Existing exact preview, explicit confirmation,
history and rollback contracts apply to all three clients.

## Exact preview, publication and rollback

`ToolPlan` binds its ID, config revision, destination/Preset/tool, resolved MCP source, canonical files, original existence,
mode, content/fingerprint, missing parents, exact proposed content and blockers. An in-memory digest
authorizes only the exact displayed plan. It expires when consumed or when the service restarts;
users must preview again. A changed destination, Preset, document revision or superseding UI request
invalidates the frontend preview and confirmation.

Apply holds the environment config lock and sorted adapter/path transaction locks. Codex settings
and MCP use a shared canonical-file lock. It verifies the document, native bytes/modes and parent
state again, then publishes through the existing guarded atomic native writer. New files use `0600`.
Each native file is an independent transaction with an independently reported outcome; there is no
cross-file atomicity claim. No hidden re-plan substitutes for displayed content.

Private retained records in `environment-resources/tool-history` capture the original plan/bytes/mode
before native writes. Pending records allow recovery after a crash/history update failure. History
survives restart. Explicit rollback revalidates allowed paths, archives and current published content;
later external changes block restoration. It restores original files, removes originally absent files,
and removes only recorded empty parent directories. Symlinks and special paths are rejected.

## Unified rule lifecycle and global redistribution

Protected user/system rules, populated Global Defaults and custom Directory Rules share one `RuleScope`
contract. The contract exposes resolved targets, native locations, authorization requirements and
per-resource inspect/reclaim/publish capabilities; unsupported combinations are explicit capability
reasons, not separate rule-only implementations. The Directory Rules UI therefore offers the same
inspect, reclaim, publish, history and restore lifecycle for every rule kind. A dirty rule draft or changed
target selection invalidates its preview and one-shot authorization.

Reclaim first discovers Settings, Skills and MCP from the exact scope, imports safe values into the
resource pool, archives native bytes, then physically clears the owned native locations. User reclaim
covers Settings, all configured user Skill sources and all three clients' MCP files. Publication resolves
the saved rule/Preset sources again and applies only the fingerprint-bound preview. Both operations write
durable parent history before native publication, retain the Target/Tool child histories as recovery
authority, and restore children in reverse order. Automatic recovery accepts a child's published state or
an already compensated original state; a third-party native edit produces `recovery_required` and is not
overwritten. Imported pool copies remain available even when native recovery is required.

Global redistribution deduplicates every user, system and directory target/native location, imports and
reclaims each location once, and replans after each write so linked Git worktrees sharing a common config
cannot duplicate a mutation. It persists the phase sequence `importing → reclaiming → empty_verified →
publishing → verified`. Publication cannot begin until a fresh reclaim plan proves every selected native
location empty and the `empty_verified` phase is durable. It then recomputes effective Settings, Skills and
whole-client tool sources from the current Defaults/rule/target priority and publishes the resulting exact
plans. Failure restores publish children to the empty state first, then reclaim children to the pre-batch
state; restart recovery uses the retained child histories and is idempotent.

## Verification

Focused Go tests exercise revision/reference safety, official-format fixtures, preservation, forged
plans, native/config/parent staleness, unsafe links, permissions, restart recovery and rollback.
Mounted Vue tests cover editable command snapshots, save-as, stale saves, exact-plan confirmation and
superseded requests. Generated bindings preserve arbitrary JSON settings and existing history arrays.
Both locales and themes must remain usable at 1440x900, 1024x768 and 640x800.

## Inline tools and connection ENV

Defaults, Directory Rules and ManagedTargets also hold optional per-client `tools` overrides. An omitted
map preserves saved data; a supplied map replaces it. In rule mode, the saved rule/default tool entry
overrides its selected Preset per client. Preview binds RuleID, inferred PresetID, destination and exact
saved source; destinations must be authorized by that rule. Dirty drafts require saving before preview.
All inline MCP references participate in deletion protection. The built-in user target is the sole
exception that may separate each client's MCP source from the rest of its inline tool configuration, as
defined above.

The editor presents API Key, Token and HTTP(S) Base URL as runtime roles, while showing and persisting the
actual client field selected for each role. Key and token are mutually exclusive. These Settings never
modify project `.env`, shell profiles or system credential stores.
Codex exports OPENAI_API_KEY / OPENAI_BASE_URL; Claude exports ANTHROPIC_API_KEY or
ANTHROPIC_AUTH_TOKEN and ANTHROPIC_BASE_URL; Antigravity exports GEMINI_API_KEY /
GOOGLE_GEMINI_BASE_URL. Antigravity key export requires modelProvider=gemini; custom OAuth token
activation is unsupported because account tokens belong to its keyring.
ENV snapshots can be copied or merged into Preset launch ENV, replacing that client's prior auth fields
while preserving other variables. Native Apply never claims to activate process ENV; an ENV-only plan
has no native Apply action. ToolPlan environment snapshots are digest-bound.

Official Antigravity CLI settings and auth references checked 2026-12-03:
https://antigravity.google/schemas/v1/settings.json,
https://antigravity.google/docs/settings/?tab=cli,
https://antigravity.google/docs/install/#using-a-gemini-api-key.

## 决策记录

### 2026-12-08 用户规则 MCP 自定义来源采用精确集合

用户规则把每个客户端的 MCP 来源从整客户端配置中解耦；legacy 与 inherit 保持增量兼容，custom 则以资源池 ID 构成精确集合并允许空集合清空。这样牺牲了 custom 的默认保留行为，以换取可预览、可回滚且不会被未登记原生项稀释的确定配置。

### 2026-12-08 连接设置保留真实字段并按适配器去重

Setting 不再持久化 `connection.*`、`ToolConfiguration.connection` 或 capability 别名，而是保存来源真实字段并仅在运行时推导连接角色；资源身份使用 `adapter + field + canonical value`，来源仅保留首个发现位置用于溯源。该选择拒绝旧连接字段和来源级同值副本，以避免第二套字段语义与同一适配器资源膨胀；旧数据不迁移，可通过恢复出厂设置清理。

### 2026-12-09 扫描连接资源按最终启动 Key 归一化

取代 2026-12-08〈连接设置保留真实字段并按适配器去重〉中“新扫描资源以来源字段作为身份”的部分：扫描结果保存最终启动 Key，并以 `adapter + final Key + canonical value` 去重，原始字段只保留在来源名称中。这样牺牲来源字段作为资源 Key 的直接映射，以换取跨原生配置、ENV 与 CC Switch 的同目标配置统一；不引入 capability 别名，也不迁移旧资源。
