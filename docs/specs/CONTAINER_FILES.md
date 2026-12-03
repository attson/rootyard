# Container Files

## Product behavior

The container detail has Logs and Files tabs. Files reuses the project `FileTree` / `FileTreeNode` for
lazy directory-tree browsing, filename search, absolute POSIX path navigation, manual refresh,
file/folder creation, rename, permanent deletion, duplicate, copy/cut/paste and drag moves within the
same container, native file upload/download, and text configuration editing with the existing CodeMirror editor. Logs/files tab switches retain editor state. Switching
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

File/folder creation refuses existing paths. Rename refuses an existing destination; copy and move
accept complete destination paths and return the actual collision-safe path. Root mutation and
copy/move into the source directory (including physical aliases) are rejected. Recursive operations
are capped at 50,000 entries, 128 levels and two minutes. Regular files and directory permission bits
are preserved; descendant symlinks are copied without following them. Special source entries and
special descendants fail explicitly. Failed copies clean their staging directories, including read-only
subtrees. Copy publishes staged data with no-clobber rename; BusyBox retains a narrow race against
concurrent external renames, so this is not a transactional filesystem lock.

Filename search matches names and paths beneath the visible tree root, case-insensitively, without
reading contents or following links. It visits at most 2,000 entries, 32 levels and 8 MiB of path output,
skips virtual system and heavy generated/dependency directories, and returns a `truncated` flag for
limits or unreadable descendants. The UI requests 100 results; the API caps requests at 500.

## Frontend contract

`ContainerFiles.vue` owns directory navigation, requests, transfer feedback and editor selection.
The shared tree accepts a remote bridge with absolute container paths. Its `browseOnly` discriminator
prevents local watcher/reveal/trash APIs; optional mutation methods enable the shared context-menu,
keyboard, drag/drop and exposed actions. Listing-only bridges retain disabled mutation entry points.
Container clipboard state is separate from the project clipboard; paste only accepts the same
container identity. Container deletion always confirms permanent removal and never uses OS trash.
The sidebar reuses `FileTreeHeader` and `FileSearchResults`; searching or collapsing keeps the tree
mounted so expansion, selection and the editor survive. Search generation guards ignore late results.
Rename/move/delete consult the editor's save/discard/cancel guard before changing its path or ancestors.
Accepted mutations lock editor input and prevent leaving until completion, with cleanup on errors.
Failed mutations preserve the current document and dirty state; successful mutations rewrite or close
its path. Scope changes cannot apply old operation completions to a new tree.
Symlink/special entries remain visible and disabled for pointer and keyboard opening.
The container file bridge implements the narrow editor I/O contract. Project file browsing keeps its
existing API. Extend the shared editor byte contract with optional content versions while preserving
local mod-time checks. A save uses the version from the actual byte read, not a preceding metadata
request. Switching logs/files uses `v-show` so the live editor survives.

Late directory results never replace a newer navigation. Failed navigation retains the previous
listing/path; loading and failure states are explicit. Expanding a directory loads only its direct
children without replacing the root or closing other branches. Reopening a container directory rereads
it because there are no watchers. Manual refresh merges the root and expanded branches, retaining
expansion, selection and the live editor. A successful absolute-path jump changes the tree root;
its validated listing seeds the tree once, without a duplicate request or persistent listing cache.
The toolbar path follows the last toggled directory or opened file's parent. Upload uses that directory
and refreshes the relevant branch; downloads retain the selection. Text save failures retain dirty
state. Both Chinese and English copy
use existing i18n and theme tokens. UI actions do not expose backend implementation details.

## Verification

- Go tests cover path/id rejection, NUL listing parsing, directory limits, tar file type/size checks,
  binary detection, conflict refusal, archive metadata, and transfer failure cleanup.
- Node tests cover navigation races, lazy expansion, refresh/reopen behavior, browse-only capability
  gates, project watcher/action regression, shared toolbar/search state, remote clipboard/action behavior,
  editor mutation locks and dirty guards, and bridge content versions.
- Regenerate Wails bindings; run all Go tests, focused race tests, frontend helper tests and build.
- Exercise real temporary Alpine containers for browse/read/save/conflict/upload/download, creation/search/mutations, limits and errors.
- Inspect the rendered Files tab, edit/save and unsaved guards in a browser using a development fixture.
