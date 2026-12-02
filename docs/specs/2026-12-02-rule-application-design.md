# Rule application workspace

Approved user flow: Resource Pool, Presets, Directory Rules, Repository Status. Resource Pool is the default view; no separate Overview or Application Scopes menu.

Directory Rules owns application: fixed User and System native rules select Presets, allow concrete Git/Codex overrides, and publish settings together with Skills. Directory rules select Presets, discover affected repositories, preview exact TargetPlans, explicitly confirm application, and expose application history/rollback in place. The native rules share ordinary rule interaction and only prohibit deletion/renaming. Existing nonempty directory defaults retain a compatibility entry, preserving saved fields and history. Native configuration is never modified by saving, scanning, registering a discovered path, or previewing.

Repository Status automatically includes discovered and previously registered directories. It shows capabilities, current native configuration readability, last application and unavailable directories. Read-only details show current Git values with inheritance and origins, directory-local Codex values, installed Skills and application history. It does not display unapplied rule/Preset bindings or compare native state with pending rules. Existing bindings remain authoritative for rule application, independently of this results view. No duplicate registration is required.

Application history is grouped by one explicit apply operation. Each batch retains source rule/name, time, target paths, selected Preset/name, and per-target apply IDs. The existing authoritative per-target transaction history remains responsible for results, archives and rollback. Rule edits do not rewrite recorded provenance. Older per-target history remains readable. Batch history is subordinate to the corresponding rule/global entry, with target details and individually confirmed rollback.

Resource counts appear once in the shell header; Resource Pool does not repeat them below. Repository Status has native readability/error summaries and a navigation badge. Past application success is shown as history, independently of current configuration. Rule application previews open in a large modal, with scrolling changes and fixed confirmation/apply actions.

All existing exact-preview, revision/fingerprint, archive, compensation, privileged writer and rollback guarantees remain unchanged. Persisted schema v3 and target IDs remain compatible. New batch metadata is additive in environment-state.json. User runtime data is never committed.
