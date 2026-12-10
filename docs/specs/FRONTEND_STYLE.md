# Frontend Style Spec

## Document Goal

Environment keeps four sidebar destinations: Resource Pool, Presets, Directory Rules and Repository Status.
MCP belongs in Resource Pool; ENV belongs in Presets → Fields beside Git/Codex; native tool apply/history
belongs in Directory Rules → AI tools / MCP. The per-command ENV selector,
tool Preset editor, exact native file preview/application and recovery flow follow
`ENVIRONMENT_TOOLS.md`. Their forms use the same tokens, generated bindings and bilingual copy.

This file constrains frontend structure, visual language, and interaction behavior for the Vue desktop
app. It is intentionally operational, not marketing-oriented.

## 1. Core Interfaces

```js
import { ListProjects, StartProjectCommand } from '../../wailsjs/go/main/App'
import { EventsOn, EventsOff } from '../../wailsjs/runtime/runtime'
```

```js
commandFormsForProject(project)
envTextToMap(text)
envMapToText(env)
normalizeEnvironmentDocument(document)
filterEnvironmentRepositories(repositories, filters)
summarizeApplyResults(results)
```

### Interface Constraints

- Vue components call Wails bindings, not Go internals or local config files.
- Pure frontend state transformations belong in small modules such as `commandForms.js`,
  `envVars.js`, `dockerState.js`, `projectTree.js`, and `projectEnvironmentUi.js` with `node:test`
  coverage.
- Event payloads from Wails use lower-case keys; frontend polling results may use Go-shaped keys.

## 2. Layout And Dispatch Rules

| Area | Component | Rule |
|------|-----------|------|
| App shell | `App.vue` | Top-level app state and Projects/Containers/Environments view switching |
| Project tree | `ProjectList`, tree node components | Navigation, scan/add/group entry points |
| Project detail | `ProjectDetail.vue` | Header, command row, logs/files tabs |
| Compose detail | `ComposeDetail.vue` | Compose lifecycle and service logs |
| Containers | `ContainerPanel.vue`, `ContainerFiles.vue` | Host container list/lifecycle, logs/files tabs, container file browser and transfers |
| File browser | `FileBrowser.vue`, `fileExplorer/*` | Project-scoped file operations |
| Dialogs | `*Dialog.vue` | Modal editing/confirmation flows |
| App settings | `SettingsDialog.vue` | Language, default shell, and live log typography preferences |
| Environments | `EnvironmentWorkspace.vue` | Resource Pool, Presets, Directory Rules, and Repository Status views |
| UI primitives | `components/ui/*` | Buttons, icons, pills, theme toggle |

### Layout Constraints

- Container Files reuses the project directory tree, header, search results and capability-based
  file actions, with the same row spacing, hierarchy, file icons and theme bridge. Search and sidebar
  collapse keep the tree mounted. Remote operations use a separate container clipboard. It uses the existing CodeMirror editor with a narrow container byte bridge, not the
  project filetree bridge. Logs/files switches retain the live editor with `v-show`. File/container
  and top-level navigation guard unsaved changes with save/discard/cancel; a failed save stays open.

- Do not introduce a third-party UI component library.
- Do not create landing-page or marketing layouts. The first screen is the usable launcher.
- Keep operational density compact: headers, command rows, tabs, and controls should use stable heights
  and tokenized spacing.
- Do not nest cards inside cards. Use framed surfaces only for dialogs, repeated items, and true tools.

## 3. Implementation Patterns

### 3.1 Theme Token Pattern

Applicable to all styled components and to the embedded site demo.

1. Define shared values in `frontend/src/styles/tokens.css`.
2. Override semantic theme variables in `theme.light.css` and `theme.dark.css`.
3. In components, reference CSS variables from scoped styles.
4. Use `lucide-vue-next` icons inside controls when an icon exists.

Reference implementation: `frontend/src/styles/*`, `components/ui/*`.

#### Content tab active state

Horizontal content tabs use the ContainerPanel Logs/Files strip as their visual reference: transparent
background, muted inactive text, normal text and a 2px accent underline for the active item. Hover
brightens text; keyboard focus has an explicit outline; disabled tabs remain visibly unavailable.
Active tabs do not add a filled surface, rounded frame, inset shadow or font-weight change.

Reuse `.app-tabs` from `frontend/src/styles/tabNavigation.css` for Project Logs/Files and Environment
resource kinds, active/ignored status, Preset sections, client fields, rule sections and drawer/dialog
tabs. The shared stylesheet owns button states; component styles own strip placement and spacing.
Tabs wrap at compact widths without clipping focus indicators. Top-level navigation, selected list
rows and form mode toggles retain their respective interaction patterns.

The VitePress home demo imports the same tokens and theme files. Its page-level `html[data-theme]`
bridge is specified in `SITE.md`; frontend components should not special-case VitePress.

### 3.2 Project Navigation View Pattern

Applicable to `ProjectList.vue`, `ProjectTreeNode.vue`, and `GroupTreeItem.vue`.

1. Project navigation offers `list` and `card` modes through an icon segmented control. The default is
   `list`; the current value is stored by the frontend in `localStorage` under
   `projectList.viewMode`. Missing, inaccessible, or unknown values normalize to `list`.
2. List mode keeps the compact existing rows and does not read Git branch metadata. Card mode uses the
   shared `ProjectCardContent.vue` for pinned, regular tree, worktree, and group-member project nodes;
   group members also retain their selected Launch Command name.
3. Right-clicking the card-view icon opens the shared checkable field menu without changing the current
   view. Project name, run status, missing state, and child count stay visible; detected type, branch,
   shortened path, and Launch Command are independently optional. The menu stays open while toggling and
   closes on outside click, `Escape`, or a view switch.
4. Optional card fields are stored as booleans under `projectList.cardFields`; all four default to visible.
   Missing or invalid fields independently normalize to visible, unknown fields are ignored, and storage
   failures keep the current in-memory choice without blocking navigation. One preference applies to
   pinned, regular tree, worktree, and group-member cards; a card without a Launch Command name renders no
   empty command row.
5. Card mode reads branches through `GetProjectBranch(project.path)` only while the branch field is
   visible, caches display state by Project ID, and limits reads to four concurrent calls. Refresh on
   entering card mode, when the project collection changes, and when the branch field is re-enabled.
   Hiding the field stops queued reads from starting and ignores results from reads already in flight. Do
   not poll or perform network Git operations. Empty branch values render `projects.card.noBranch` in
   the active locale; rejected reads render `projects.card.branchReadFailed` in the active locale.
   Raw branch names remain unchanged, and neither state blocks navigation.
6. A successful detail-view branch switch updates the matching card immediately. The event must carry
   the Project ID captured when the switch started, and an older in-flight branch read must not
   overwrite the switched value.
7. Project name, branch, path, and group command remain single-line and ellipsized in the 300px sidebar;
   each full value is available through `title`, and cards must not introduce horizontal overflow.

Reference implementation: `frontend/src/projectNavigation.js`,
`frontend/src/components/ProjectCardContent.vue`.

### 3.3 Project Detail Header Pattern

Applicable to `ProjectDetail.vue`.

1. Title line contains project name, status pill, type/switch pill, branch pill, missing pill.
2. Project path is a full-width row with monospaced text.
3. Path stays single-line with ellipsis and uses `title` so hover shows the full path.
4. Command row contains command picker, command line, and the `Edit` action.
5. Start/stop/restart controls are grouped as icon buttons.

The `Edit` action belongs on the command row because it edits command-related fields: command name,
line, cwd, and env.

### 3.4 Command Form Pattern

Applicable to `EditProjectDialog.vue` and add/edit command flows. One command renders as one
`CommandRow.vue`; the dialog owns the list (add/remove/default), the row owns a single command.

1. Build forms through `commandFormsForProject(project)`.
2. If command `cwd` is empty, display `project.path` as the input value so users can edit directly.
3. Field order inside a row is fixed: name + default/remove actions, then `cwd`, then command line,
   then env. `cwd` sits above the command line because it scopes the command.
4. The `cwd` input carries a trailing inline folder-icon button that calls `PickDirectoryFrom` with
   the current effective cwd, so the native picker opens where the user already is.
5. Round-trip env as one `KEY=value` per line.
6. On save, parse env text through `envTextToMap`.
7. Keep exactly one default command selected in the form.

Reference implementation: `frontend/src/commandForms.js`, `frontend/src/envVars.js`,
`frontend/src/components/CommandRow.vue`.

### 3.5 Script Completion Pattern

Applicable to the command-line input in `CommandRow.vue`.

1. Completion triggers only on `<pm> run <prefix>` where `<pm>` is `npm`, `pnpm`, `yarn`, or `bun`,
   and nothing follows the prefix. Bare `pnpm dev` is out of scope: separating scripts from a package
   manager's own subcommands (`install`, `add`, `build`) is ambiguous and mis-completes.
2. Candidates come from `ListPackageScripts(effectiveCwd)`, where `effectiveCwd` is the row's `cwd`
   falling back to `project.path`. Results are cached per directory for the life of the dialog.
3. Matching is case-insensitive; prefix hits sort before substring hits, each group keeping the
   backend's alphabetical order.
4. The overlay is a custom floating list rendered with `components/ui` tokens, not a native
   `<datalist>`, so it follows the theme and can show each script's actual command.
5. Keys: `ArrowUp`/`ArrowDown` move, `Enter`/`Tab` accept, `Escape` closes without bubbling to the
   dialog. Options use `@mousedown.prevent` so clicking does not blur the input.
6. Failure to read scripts closes the overlay silently. Completion never blocks or errors typing.

Reference implementation: `frontend/src/scriptComplete.js`.

### 3.6 Env Text Pattern

`envTextToMap` behavior is part of the UI contract:

- Blank lines are ignored.
- Lines without `=` are ignored.
- Empty keys are ignored.
- Keys and values are trimmed.
- Later duplicate keys overwrite earlier keys.
- Serialization sorts keys for stable display.

### 3.7 App Settings Pattern

1. The top bar gear opens `SettingsDialog.vue`; settings remain a modal tool rather than a new app view.
2. Default shell offers automatic account-shell discovery, discovered executable shells, and an
   explicit custom absolute path.
3. Log typography offers font family, font size, and non-negative character spacing with a live
   terminal preview.
4. Saved log typography applies to every mounted `LogPanel` immediately. Shell changes apply only to
   subsequently started processes.
5. Settings persist through `GetAppSettings`/`SaveAppSettings` in `config.json.settings`; frontend
   normalization lives in `appSettings.js` and has `node:test` coverage.
6. A danger section at the end exposes Factory Reset independently from Save. Its first action opens an
   inline second confirmation that names deleted data, retained user/native/Docker data and process exit.
   Only the second action emits reset. Backend failure keeps the dialog and browser preferences intact;
   success clears the exact Rootyard browser keys and then quits.

### 3.7 Project Environment Pattern

Applicable to `EnvironmentWorkspace.vue`, `components/environments/*`, and
`projectEnvironmentUi.js`.

1. Environments is a top-level operational workspace with four stable views in this order:
   Resource Pool (default), Presets, Directory Rules, and Repository Status. It is not a settings modal or a
   launcher-project subview. Projects / Containers / Environments top-level navigation remains ahead
   of page-specific summary content.
   While Environments is active, the shell header shows live Settings/Skills, Preset and Application Scope
   counts plus loading, scan, preview, apply, ready or error status. Pending counts refer to unapplied
   displayed changes; successful Scope results leave that count. Compact widths hide secondary counts
   while preserving operation status and the complete summary in a tooltip.
2. Vue calls generated Wails bindings for document/state access, CRUD, scans, planning, doctor, and
   apply. It may subscribe to `projectenv:scan-progress` and `projectenv:scan-complete`; it must not
   read environment files, walk directories, or invoke native environment tools.
3. Normalization, pool identity/filter/usage/conflict helpers, Git/Codex field editing, validation,
   status filtering, canonical-target selection, plan/result summaries, and stale/conflict detection
   stay pure in `projectEnvironmentUi.js` with `node:test` coverage.
4. The Resource Pool has a keyboard-accessible Settings/Skills/MCP kind filter. Settings provide active/ignored
   tabs, search and adapter/field/usage filters,
   create/copy/edit/delete/ignore/restore controls, manual local import, live preset/directory usage,
   multi-select add-to-preset, and in-use replacement. Conflicting selections for one adapter/field
   cannot be submitted. Its primary surface is a full-width information list: each row keeps adapter,
   field, value, display metadata, preset-reference count/names, and directory-reference count/path
   scannable without opening details. Clicking a row opens a right-side detail drawer containing the
   complete relationship lists and item actions; the drawer overlays rather than permanently consuming
   list width. Replacement requires explicit preset selection, and source deletion remains disabled
   until every referencing preset is selected. Settings, Skills and MCP expose the same Scan Resources action
   and full-scope dialog. Advanced options show the fixed `.agents/skills` and `.claude/skills` project
   discovery paths as read-only Built-in rows, followed by ordered custom project-relative path inputs.
   Add focuses the new input; remove is an icon action with a localized accessible name. Empty, absolute,
   volume/UNC, dot/parent/empty-segment, globbed and duplicate drafts show a localized inline error and
   disable scanning. Confirming saves scan roots, then persists the complete custom path list through the
   revision-checked environment binding before starting either scan phase; a save error keeps the dialog
   and draft open. One confirmed action then runs the Settings import first, refreshes the document
   revision, then runs Skill/MCP discovery; each phase retains its own result/error and a Settings failure
   does not suppress the native resource phase. After confirmation, the dialog remains open and transitions to an
   indeterminate progress view with Settings, Skills and MCP statuses, current path and processed/warning counts; completion
   replaces progress with a non-confirming preview of added/existing/ignored/invalid Settings, imported or
   existing Skills/MCP, pending Application Scopes, and warnings. The Skill list includes its metadata description as a
   dedicated ellipsized column with the full value available as a tooltip. Skill rows also show a local
   Token estimate; their detail drawer shows entry, body, optional additional text and total inline beside the Skill title.
   Token quantities use explicit K/M suffixes (one decimal at most), independent of locale; hover and
   accessible labels retain the full localized integer. Unknown/loading states stay distinct from zero. Repository
   details show native Skill estimates inline at Current configuration → Skills, using the shared compact
   breakdown beside the Available Skills heading and per-path entry counts. There is no separate
   Repository Token tab or row action. Loading/error/incomplete estimates are distinct from measured
   zero; revision or observation changes invalidate old responses. Hover text explains the local method
   and optional additional-file scope without a separate explanatory panel. MCP follows the same full-width
   toolbar/table pattern with name, description, transport, command/URL and distinct Preset reference counts.
   Add and row selection open a right-side editor drawer with bounded scrolling, focus trapping and
   focus restoration; pending mutations disable dismissal. It has no permanent split editor or separate
   native-import action. On compact screens, secondary table columns hide and the drawer fills available width.
5. Preset Git/Codex `set` editors select exact adapter/field pool references and can create a matching
   item inline; Global Defaults and Directory Rules keep concrete value editors. Presets use top-level
   Fields / Skills / MCP / Usage tabs. Fields contains Git, Codex, Claude Code, Antigravity and ENV;
   client field tabs keep settings and API connections but do not render MCP choices. The MCP tab uses
   a fixed-width, horizontally contained matrix with Server rows and Codex / Claude Code / Antigravity
   columns. Large lists scroll inside the matrix with a sticky header; compact screens do not create
   page-level horizontal overflow. Search changes visible rows only. Viewing and searching do not emit
   model updates; changing a cell preserves other clients and all non-MCP client configuration. Missing
   selected IDs remain visible as per-client warnings. The empty state links directly to Resource Pool →
   MCP. Replacement and add-to-preset saves show that repository files were not applied.
6. Saving Resources, Defaults, Presets, rules or ManagedTarget bindings never implies apply. Directory
   Rules presents User rule, System rule and saved directory rules in one flat list
   with identical row and active-state treatment. All entries share the rule-name form, Preset selector,
   save feedback, preview and contextual history workflow. Built-in names and native locations are read-only,
   and built-ins cannot be deleted. Global entries preserve their supported configuration scopes:
   User/System native rules manage Git, Codex and Skills, with the same Preset and inline-field editors as
   ordinary rules. A Skills tab previews the selected Preset's Skills and descriptions. Native location
   details are collapsed by default. Their application section identifies the fixed Current user / All users
   scope and Git / Codex / Skills coverage, without a destination checkbox or Skills-only path identity.
   Native paths appear once in the editor header's collapsed native-locations section, including clearly
   identified discovery sources. The application footer shows scope/Preset identity without repeating
   paths or another path disclosure. Native previews always submit the corresponding target ID. Ordinary directory selection
   remains unchanged. Opening User/System rules reads current native configuration through
   InspectEnvironmentTargets and supports explicit refresh, without changing draft intents or importing
   pool resources. Unmanaged Git/Codex fields display current values in the value input as read-only,
   without repeated local-source rows. Inherited system values have a compact source marker with the
   full origin path available on hover/focus. Explicit Set initializes from a
   Preset value when present, otherwise the observed current value; it never replaces an existing draft
   value. Set/Clear keep the current value below for comparison with desired edits. User observations may fall back to the system main file;
   these are main-file observations, not a complete simulation of native includes or precedence.
   Unreadable or incomplete observations remain unknown, with errors and retry available. Skills
   distinguish currently installed members in this scope from the selected Preset's desired members.
   Switching scopes invalidates in-flight observations; refresh preserves unsaved drafts, and completed
   application/rollback state refreshes reread current values. Empty legacy directory defaults are hidden; populated legacy defaults
   retain their compatibility editor and history. Saved rules discover/register matching directories
   during preview, so users do not register destinations a second time. Users select directories, preview,
   confirm and apply exact plans on the rule page. Unsaved edits and destination changes invalidate the
   preview. Contextual history groups each application batch by snapshotted rule/Preset names and paths,
   with per-directory results and individually confirmed rollback; older target history stays accessible.
   Repository Status lists directories only, including discovered repositories and custom non-Git folders.
   It keeps last application, status-derived totals/filters and a navigation badge, while the primary
   row metrics are observed Skill count and the available-context Skill-entry Token estimate. A single
   metrics-only batch reuses common Skill roots and reads bounded `SKILL.md` metadata for every listed
   repository; it publishes count and entry Tokens before the background Git/Codex inspection completes,
   without traversing Skill bodies or additional files for full estimates. The Token value and its sort
   order use Skill names and descriptions rather than the all-text total. Skill count and Token headers are
   keyboard-operable ascending/descending sort controls; unavailable values stay last, and sorting never
   starts full Token requests. Hover or keyboard focus starts a full estimate through the bounded
   three-request queue and opens a viewport-bounded five-metric Token breakdown with compact K/M values and
   exact-count titles/accessibility labels, without clipping inside the scrolling table. A failed full
   estimate keeps the entry Token visible in the row. Compact layouts retain repository identity,
   Skill count and Token, hide last application, and move the details action below the metrics.
   Its read-only inspection API never resolves pending rules or Presets. Git values include native inheritance
   with per-value origins; Codex values are explicitly directory-local. Missing local fields are not rule drift.
   Repository Status supports List / Directory tree views from a compact toolbar switch using the shared
   Container-style active underline. List is the default; the browser remembers this presentation
   preference independently of environment configuration. The tree derives parents only from registered
   directory paths, compresses single-child ancestor chains, retains registered parent repositories,
   and preserves each repository's Skill count, Token estimate, latest application and details action.
   Metric sorting applies only among sibling repository nodes and never flattens directory hierarchy. Directory
   disclosures are keyboard buttons with expanded states, counts and full-path tooltips. Tree repository
   rows show one name line with the full path on hover; only List view repeats the path below the name. Branches start
   expanded and retain folding while switching views. Search/status filters preserve matching ancestors
   and automatically reveal matching branches without erasing prior folding. No additional filesystem
   scans or configuration mutations occur when switching views. Windows drives and UNC roots remain separate.
   Repository rows expose one View details action with the same right inset as the toolbar. Repository
   details use a wider read-only drawer (up to 860px; full width on compact screens), with the repository
   identity above keyboard-accessible Current configuration / Application history tabs. Current
   configuration opens by default; switching tabs preserves loaded observations and recovery history.
   Current configuration has a vertical Git/Codex/Skills selector showing one type at a time, with native
   counts, accessible selected states and arrow-key navigation. Git/Codex use observed snapshots only;
   Skills retain scope groups. Reveal-values is a compact action on the selected provider heading and
   appears only for actual displayed sensitive fields; switching provider or observation resets reveal.
   It occupies no standalone row and is absent from Skills and Git identity-only snapshots. Native
   Codex configuration Token counts stay separate at its provider heading. Verified Skill Packages are collapsed disclosure groups with package name,
   known version and the actual available member count, followed by standalone Skills. A member appears
   once per actual path and scope; missing catalog entries are never shown as installed. Package membership
   comes from the native observation API, not frontend name-prefix guesses. Skills show two-line description summaries
   with explicit expand/collapse controls for long text and ellipsized paths with full-path tooltips. Available
   Skills aggregate the current project directory and ancestors up to the nearest repository root, both
   configured user sources, the existing system source, and marked Codex built-ins. They are grouped by
   project/user/system/built-in scope with name, description and actual Skill path. Missing or empty Skill
   roots have no placeholder path. Distinct same-name sources remain visible; no precedence is inferred.
   Skill observation reads bounded SKILL.md metadata only, never imports pool artifacts, and caches shared
   roots within each inspection batch. Ordinary files/folders are omitted; invalid metadata is reported.
   Repository details have no
   unapplied rule binding, desired resources or application controls; newly completed results merge
   while it is open. User-global discovery includes both `~/.agents/skills` and `~/.codex/skills`, but only
   the former is presented as the primary publication location. Persisted launcher Projects appear through
   additive directory-scope synchronization without overwriting or removing existing scope configuration.
   Resource/Preset summary counts appear once in the shell header, with no duplicate summary below.
   There are no standalone Overview or application
   history menus. Rule application previews open in a large independent modal with a scrollable body,
   fixed confirmation/actions, focus trapping, focus restoration and Escape-to-close when not applying.
   A left directory navigator defaults to changed directories and always retains warnings/blockers.
   The right pane shows one selected directory's changes with current/action/after columns. Empty providers
   are hidden; file diffs and Skill artifact details are expandable. Navigation/filtering never alters the
   exact plans applied or implicitly selects a subset of application destinations.
7. Preset, Global Defaults, and Directory Rule field areas use compact `Git`, `Codex`, `Claude Code`, and `Antigravity (agy)` sub-tabs; Presets also expose `ENV`. Tabs wrap within compact layouts.
   Model/reasoning controls accept non-empty free-form values; fixed Codex enums use selects.
   Selected segmented options use semantic selection colors and a bottom indicator in both themes.
   Defaults/Rule editors expand Preset pool references for display and show inherited values with their
   Preset/default source. Choosing a Preset never copies values into inline overrides; explicit `set`
   and `clear` intents retain their existing precedence. Changing to `set` can initialize from the
   displayed inherited value.
8. Preview groups by Application Scope and then Settings/Skills, showing provider, native path, exact per-key source,
   current value, operation, desired value, warnings, blockers, and Codex native diff lines. Apply
   receives those displayed TargetPlans unchanged, including Skill add/replace/archive/unchanged rows.
   System plans explicitly show the authorization requirement. Every apply requires the exact-change checkbox; plans
   containing `dangerous_codex_permissions` require a second high-risk checkbox.
9. Repository status is the worst per-adapter state. Stale results require re-preview; blocked scopes
   remain disabled.
10. At 1440x900 the repository list and diff may use side-by-side tracks. At 1024x768 the preview stacks
   into bounded list/diff rows without overlap, clipped controls, or horizontal layout growth. Below the
   compact breakpoint, the environment sidebar collapses to icons while preserving tooltips/labels for
   accessibility. Pool lists and relationship dialogs must likewise avoid overlap and horizontal growth;
   compact pool rows may hide secondary names and paths but retain preset and directory reference counts,
   while the detail drawer expands to the available content width. Above 680px, pool data columns use
   draggable, keyboard-accessible separators; resizing transfers space between adjacent columns, persists
   locally, and resets to the default proportions on double-click. At 680px and below, the fixed compact
   grid replaces saved proportions and hides the resize controls.

11. Skills show name/description, hash, inventory and live Preset/Application Scope usage. The detail drawer keeps
    a read-only file browser built from the authoritative artifact inventory as its default tab. Files /
    Details use the shared Container-panel tab style and keyboard navigation. Long
    descriptions, full hashes, package metadata and Preset/Application Scope usage belong in Details;
    four compact Token values stay beside the title on either tab, wrapping below the title on narrow
    screens. There is no separate Skill Token tab. Estimation scope, complete values and skipped-file
    counts live in keyboard-accessible hover hints, with incomplete/error status and retry kept visible.
    Metadata does not reduce the file panel height. Tab switches retain
    selected files, expanded directories, read content and preview/source mode without rereading.
    Selecting another Skill resets to Files and SKILL.md. Its collapsible
    directory list and source pane scroll independently, with SKILL.md selected by default; compact screens
    stack the list above the preview. Markdown opens in rendered preview mode with an explicit source
    toggle using the same shared active indicator; frontmatter remains in source while metadata stays in Details. Raw HTML stays escaped,
    remote images are not loaded, and relative links select only listed files inside the same Skill.
    External HTTP(S)/mailto links use the native browser action. File reads use the bounded Skill read binding, show loading/error/retry
    states and ignore stale responses after selection, Skill changes or unmount. Text is rendered as source
    (never executable HTML); known media/binary paths and detected binary content show an unsupported-preview
    message and an explicit artifact-open action. Details wraps long hashes and scrolls independently of the file browser.
    Preset Skill selection uses one compact checkbox/name/description/file-count row per Skill. Hashes
    are hidden from normal rows; same-name content variants show a focusable warning with a tooltip and
    exact-version radios identified by version number (full hashes remain in tooltips/accessible labels).
    Presets select an exact Skill set; adding/removing choices is a config-only save. Scan dialogs automatically
    include native and registered sources, offer extra folders, bounded depth and project Skill discovery
    path editing under advanced options, then
    show results with candidate registration/Skill selection. Dialog, Skill, and Application Scope drawers trap keyboard focus, close with Escape,
    and restore focus to the activating control. Controls have translated accessible names.
    The Application Scope drawer overlays the full viewport independently of the target-list/diff grid;
    its body scrolls while its header and action footer retain their heights.
12. Git/Codex segmented controls, inherit/set/clear selectors, and Skill version radios expose their
    selected state and support keyboard selection. Codex model suggestions include nested TargetPlan.settingPlans. Both locales
    (`zh-CN`, `en`) and light/dark themes must be checked at 1440x900, 1024x768 and 640x800 with no
    overlap or horizontal document growth. `<html lang>` follows the effective locale.

Reference implementation: `frontend/src/components/environments`,
`frontend/src/projectEnvironmentUi.js`, `frontend/src/dialogFocus.js`.

#### Environment field editor consistency contract

This contract applies to Git, Codex, Claude Code, Antigravity and API connection editors in Presets,
Defaults and Directory Rules. New clients extend the existing editor language; they do not establish
a separate form design. Reference implementations are
`frontend/src/components/environments/EnvironmentFieldEditor.vue`,
`CodexEnvironmentFieldEditor.vue` and `EnvironmentFieldObservation.vue` in the same directory.
Compare the same scope and editor state when assessing consistency.

**Layout and controls**

- Desktop configuration fields use one field per horizontal row with aligned columns: field identity,
  management mode when supported, and value. Show the localized label and native key together when
  a localized label exists. Separate rows with the existing thin dividers; do not introduce a two-column
  label-above-input grid for a sibling client tab.
- Match the reference density: 30px inputs/selects, small-radius controls, 128px management column,
  and 52px minimum rows for two-line field identities. Use shared theme tokens for spacing, colors,
  typography, borders and focus states. Reuse the reference input background and read-only treatment;
  do not add independently styled rounded inputs or section buttons.
- At the existing 800px breakpoint, retain label/mode on the first line and place the value below.
  Long keys, paths and translations must not cause horizontal overflow. Responsiveness changes
  placement, not field order or interaction semantics.
- API connection fields follow the same row alignment and density across all clients. Credential
  reveal and ENV actions use existing button primitives. Fields without a management-mode contract
  use the row's value area without an invented mode selector. Keep credentials masked by default.
- Use the same section heading, spacing and divider treatment across tabs. Advanced JSON is a
  secondary collapsed disclosure below common fields. It must not become a second independent
  draft or silently overwrite unrelated settings when common fields change.

**State and interaction semantics**

| State | Display and behavior |
| --- | --- |
| Not managed / inherit | No local intent. Show inherited desired value and its source when available; otherwise show a successfully observed native value read-only. Viewing does not create an override. |
| Set | Explicit desired value, editable. Initialize a newly set field from inherited desired value, otherwise observed native value; preserve an existing draft. |
| Clear | Explicit native removal intent only where supported by preview/apply. Show the current value for comparison; an empty input is not a removal operation. |
| Native value absent | Indicate that the native field is unset; do not substitute a tool default. |
| Native observation unavailable | Indicate unknown/read failure with retry. Do not render it as an empty, successfully read value. |
| Unsupported operation/scope | Explain the limitation and omit or disable the operation. Never offer a control that cannot round-trip through saved data, preview and apply. |

- Management mode and value are separate controls. Do not use a value dropdown's ambiguous "Default"
  option to mean both inheritance and deletion. A native client's default value, a Preset value and an
  observed native value are distinct concepts and need distinct source treatment.
- Observed native values are read-only evidence, not saved desired values. Refresh must preserve
  drafts; late reads from a previous scope must not populate the current editor. Show comparison
  values in Set/Clear states without duplicating source rows in the unmanaged state.
- Switching tabs preserves all client drafts, including invalid advanced JSON. Opening tabs or choosing
  a Preset must not materialize inherited configuration as local overrides. Invalid hidden drafts still
  block save. Saving updates managed data; native changes require exact preview and explicit apply.
- API Key/Token/Base URL represent managed launch connection data. They must not be presented as
  observed native credentials or as process ENV already activated by native Apply. Use the client
  restrictions in `ENVIRONMENT_TOOLS.md`.
- Settings pool filters always include Git, Codex, Claude and Antigravity. Reuse the full-width resource
  table and shared scan flow for every client. Mask connection and structured values in rows, tooltips,
  drawers, scan results and confirmations until explicitly revealed. Pool references resolve current
  resource values in field editors; editing one field detaches only that field's reference.
- Setting rows and selectors display the real persisted field and source label. API Key, Token and Base
  URL remain editor role labels only; never display or persist `connection.*` or `capability` aliases.
  Equal adapter, real field and canonical value combinations display as one row regardless of discovery
  source; the row retains the first discovered source label. Different real fields remain separate rows.
- Settings exposes Managed fields as a toolbar drawer, with the same four client tabs and row density.
  Built-ins use selection checkboxes; Git identity and AI connection fields are selected by default,
  with other built-ins initially unchecked. Saved selections take precedence. Custom keys specify type and sensitivity. The pool defaults to
  managed fields and retains an All fields scope. Disabled fields already configured in an editor stay
  editable; opening an unconfigured client does not create them. Custom keys reuse the existing row
  controls and exact-reference behavior. Sensitive fields remain masked across alternate editors,
  including advanced JSON; source switches reset explicit reveal.

**Reuse and review**

- Read the sibling editors before implementation. Reuse their row shell, observation renderer, UI
  primitives and pure state helpers. If a new value type requires extending the common row structure,
  extract or extend a shared component/style rather than copying a divergent form and CSS.
- Share presentation only where behavior is equivalent. Provider-specific field definitions,
  validation and supported scopes remain explicit; do not apply Git/Codex intent semantics to a
  whole-object tool configuration without implementing and testing the corresponding data contract.
- Review adjacent tabs side by side in the same scope, locale, theme and window size. Check field
  alignment, control sizes, heading weight, source markers, disabled/read-only states and action
  placement. Passing an overflow check alone does not establish consistency.
- UI implementation changes must verify unset/set/inherited/unknown values, unsaved drafts, save
  failure, unsupported operations and preview invalidation. Check both locales and themes at
  1440x900, 1024x768 and 640x800. State changes require meaningful regression coverage; documentation
  changes alone do not require rebuilding the application.

**Implementation status (2026-12-03):** Git, Codex and `EnvironmentToolPresetEditor.vue` share
`frontend/src/components/environments/environmentFieldRows.css` for row geometry, field identity and
control styling. Claude/Antigravity expose Not managed / Set separately from values. Not managed omits
that JSON key from the saved client configuration and leaves the native value unchanged; it does not
request native deletion or per-field Preset inheritance. Switching modes retains a draft value within
the same source, and source changes discard that cache. Empty text remains an explicit Set draft.
API connection fields use the same rows with a derived management selector: Not managed when the role
has no value or reference, Set for a direct value, and Use configuration for an exact Settings pool
reference. The value column renders exactly one matching input or pool selector. An empty Set draft or
an unselected pool reference remains invalid without creating a new persisted mode; Clear stays
unavailable until native removal is supported. Connection actions use shared button primitives.
Native observations and per-field Preset inheritance remain unsupported for Claude/Antigravity;
unmanaged fields explicitly say their native value has not been read. Inline tool edits continue to
replace a whole client's saved configuration. Never add a Clear option until native removal is supported.

### 3.8 Localization Pattern

1. Use `vue-i18n` with semantic message keys in `frontend/src/i18n/messages/en.js` and
   `zh-CN.js`. The catalogs must have exact key parity.
2. Translate at render time with `t(...)`; do not store translated UI text in state or return it from
   presentation helpers. Helpers return stable semantic keys/codes and raw parameters.
3. Keep third-party diagnostics and user-owned data raw, including process output, paths, commands,
   repository names, Git/Codex values, and file contents. Translate known application-owned status
   and error codes at the UI boundary; do not translate arbitrary diagnostic strings.
4. Localize accessible names and other user-facing attributes (`aria-label`, `title`, `alt`, and
   placeholders) alongside visible labels. Keep `<html lang>` synchronized with the effective
   locale (`zh-CN` or `en`).
5. The language preference is `system | zh-CN | en`; the Settings dialog is the only language
   switch surface. The backend-normalized `AppSettings.Language` is authoritative. The
   `rootyard.settings.language` browser-storage value is a startup cache only.

Reference implementation: `frontend/src/i18n`, `frontend/src/components/SettingsDialog.vue`.

## 4. Allowed And Forbidden

The Add Project dialog keeps the entered path and displays the original backend error when adding
fails. While adding and refreshing the project list, it shows a translated pending label and disables
resubmission, path changes and dismissal. A successful add and refresh close the dialog; reopening
clears the previous error.

### Allowed Changes

- Add small UI primitives under `components/ui/` when repeated patterns justify them.
- Add scoped CSS in component files when it references existing tokens.
- Add pure frontend helper modules with `node:test` coverage.
- Use browser-native controls when they fit the workflow better than custom controls.

### Forbidden Changes

- Do not hardcode one-off colors, radii, shadows, or font sizes when a token exists.
- Do not use viewport-width font scaling.
- Do not use visible instructional copy to explain basic controls inside the app surface.
- Do not let long paths, commands, project names, or button text overflow their containers.
- Do not move command editing away from the command row without updating this spec and tests.
- Do not add decorative gradient/orb backgrounds or marketing hero sections.
- Do not make environment preset/rule save trigger native writes, enable blocked repository rows, or
  replace a displayed plan with a hidden re-plan during apply.

## 5. New Implementation Checklist

### Required

- [ ] Use Composition API and existing component patterns.
- [ ] Identify the existing sibling component before adding UI; reuse its layout and interaction states.
      Environment fields must satisfy the consistency contract above, including supported management
      semantics and source display, rather than only matching theme tokens.
- [ ] Use CSS variables for colors, spacing, radii, typography, shadows, transitions.
- [ ] Keep text truncation/tooltip behavior for long paths and commands.
- [ ] Keep icon-only run controls titled for hover/accessibility.
- [ ] Add pure helper tests when state transformation logic changes.
- [ ] Keep environment operations behind generated Wails bindings and apply behind explicit
      confirmation of the displayed diff.
- [ ] Declare `box-sizing: border-box` on any element that combines `width: 100%` with padding or a
      border. There is no global reset in `style.css`, so the default `content-box` silently widens
      the element past its container.

### Conditional

- [ ] If adding a Wails method, regenerate bindings and update imports.
- [ ] If adding a new route/view, ensure Projects/Containers shell behavior stays predictable.
- [ ] If adding file preview/edit UI, follow `FILE_BROWSER.md`.
- [ ] If the change affects the public home demo, follow `SITE.md`.

### Verification

- [ ] Run relevant `node --test frontend/src/*.test.mjs frontend/src/composables/*.test.mjs`.
- [ ] Run `cd frontend && npm run build` for UI or generated binding changes.
- [ ] Check layout against the app's own stylesheet, not only the VitePress home demo. VitePress
      applies a global `border-box` reset that the app does not, so box-model bugs can look fine in
      the demo and break in the app.
- [ ] Check environment list and preview layouts at 1024x768 and 1440x900 in light and dark themes.
- [ ] Compare changed environment field tabs against Git/Codex in the same scope and state, including
      compact 640x800 layout; record remaining gaps explicitly instead of treating no overflow as parity.
- [ ] Verify both `zh-CN` and `en` at 1024x768 and 1440x900 in light and dark themes; check layout,
      translated accessible names, and `<html lang>` in both locales.

AI client editors share common settings and advanced JSON drafts. API Key and Token inputs are masked
by default, with explicit reveal. Connection information can be copied or merged into launch ENV;
this never creates project `.env` files. Native preview credentials remain masked until explicit
reveal, and reveal resets when the source changes. Dirty or invalid rule drafts block native preview.
Antigravity common settings are labeled CLI settings and user-only scope restrictions remain visible.
