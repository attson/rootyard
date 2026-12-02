# Container Files

## Product behavior

The container detail has Logs and Files tabs. Files provides direct-child directory browsing,
absolute POSIX path navigation, manual refresh, native file upload/download, and text configuration
editing with the existing CodeMirror editor. Logs/files tab switches retain editor state. Switching
containers or leaving the container panel must offer save/discard/cancel for unsaved text.

Directory browsing requires a running Linux container with POSIX `sh` and `stat` (GNU or BusyBox).
Missing tools, stopped containers, permission failures, read-only filesystems, and transfer failures
must remain visible. No Bash or package installation is required. Symlinks and special files are
displayed but cannot be edited or transferred as regular files. Directory uploads/downloads and
filesystem watchers are outside this version.

## Backend contract

`internal/docker` owns container filesystem operations and continues using the resolved Docker CLI.
Container identifiers and absolute container paths are validated before executing commands. Reject
empty/option-like identifiers, NUL bytes, nonabsolute paths, and `..` path segments. Container paths
never resolve through the local project filetree APIs. Paths are separate command arguments, never
interpolated into shell source. Listings use NUL delimiters so spaces, quotes and newlines survive.
Listings are capped at 10,000 entries and directory-first sorting is stable.

File contents are transferred through `docker cp` tar streams. Validate regular-file archive entries,
stream downloads to disk, and bound editor reads/writes to 2 MiB. Read responses include a SHA-256
version, bytes, size, and binary state. Preserve file mode/ownership when saving existing files.
Before saving, reread the file and require its content version to equal the displayed editor version.
A changed or removed file yields a conflict without overwriting it. Explicit conflict overwrite uses
the newly reported version; it is not an unconditional write. This is optimistic conflict detection,
not a lock against concurrent processes between the final check and Docker extraction.

Uploads use a native file picker and refuse existing destination names, including symlinks.
Downloads use a native save dialog and a temporary sibling file, replacing the destination only after
Docker transfer completes successfully. Cancellation changes no files. Local paths come from native
dialogs, not arbitrary frontend arguments. Transfer methods return cancelled/path results.

All Docker subprocesses have bounded timeouts; streams close and child processes are reaped on
failure/cancellation. Temporary local files are cleaned on every failure path. Docker stderr is
surfaced, with a useful fallback for a failed process without stderr.

## Frontend contract

`ContainerFiles.vue` owns directory navigation, requests, transfer feedback and editor selection.
The container file bridge implements the narrow editor I/O contract. Project file browsing keeps its
existing API. Extend the shared editor byte contract with optional content versions while preserving
local mod-time checks. A save uses the version from the actual byte read, not a preceding metadata
request. Switching logs/files uses `v-show` so the live editor survives.

Late directory results never replace a newer navigation. Failed navigation retains the previous
listing/path; loading and failure states are explicit. Uploads refresh the relevant directory;
downloads retain the selection. Text save failures retain dirty state. Both Chinese and English copy
use existing i18n and theme tokens. UI actions do not expose backend implementation details.

## Verification

- Go tests cover path/id rejection, NUL listing parsing, directory limits, tar file type/size checks,
  binary detection, conflict refusal, archive metadata, and transfer failure cleanup.
- Node tests cover navigation races, editor selection/dirty guards, and bridge content versions.
- Regenerate Wails bindings; run all Go tests, focused race tests, frontend helper tests and build.
- Exercise real temporary Alpine containers for browse/read/save/conflict/upload/download and errors.
- Inspect the rendered Files tab, edit/save and unsaved guards in a browser using a development fixture.
