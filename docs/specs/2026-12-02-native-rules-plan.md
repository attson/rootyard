# Native User and System Rules

Goal: Both protected native rules contain Git, Codex, and Skills and share ordinary rule editing, preview, application history and rollback. Names and scope paths remain fixed. Existing directory defaults remain compatible.

Architecture: Add inline fields to protected targets. Wrap existing provider planners with a native settings codec and held-directory file publication; project adapters retain their existing boundaries. Extend the system helper to exact platform-owned Git/Codex files alongside its existing Skills root, keeping the legacy Skills protocol compatible.

Constraints: no subagents; no writes to actual native settings during verification; exact preview plus manual apply; no automatic release or commit. User Git follows GIT_CONFIG_GLOBAL / native home-XDG write selection; user Codex follows CODEX_HOME. System paths are platform-owned and never selected by document or user environment.

- [x] Test and implement native inline field persistence, preset resolution and fixed provider paths.
- [x] Test and implement codecs and native user publication, stale detection, preservation and rollback using temporary files.
- [x] Test and implement fixed system file publication through the narrow privileged transaction, including rollback and denied/failed publication.
- [x] Update the unified rule editor and translations, preserve legacy defaults when configured, generate bindings, and verify UI behavior.
- [x] Run focused and full Go/frontend checks and review the changes before reporting completion.
