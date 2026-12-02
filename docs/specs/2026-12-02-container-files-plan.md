# Container Files Implementation Plan

> **For agentic workers:** Use superpowers:executing-plans to implement this plan task-by-task in the current session.

**Goal:** Deliver container directory browsing, native upload/download and configuration editing.

**Architecture:** Add a bounded Docker filesystem facade and Wails bindings. Use a dedicated container
file panel with the shared CodeMirror editor, whose bridge accepts optional content versions.

**Tech Stack:** Go, Docker CLI, archive/tar, Wails v2, Vue 3, CodeMirror, node:test.

**Spec:** `docs/specs/CONTAINER_FILES.md`

## Global Constraints

- No Bash or package installation is required.
- Bound editor reads/writes to 2 MiB and directory listings to 10,000 entries.
- Paths are separate command arguments, never interpolated into shell source.
- Preserve project browser behavior, existing UI tokens and Chinese/English i18n.

### Task 1: Docker filesystem and transfers

**Files:** `internal/docker/files.go`, `internal/docker/file_stream.go`, `internal/docker/files_test.go`,
`internal/docker/files_integration_test.go`, `internal/docker/exec.go`.

**Interfaces:** `ListFiles(ctx,id,path) ([]FileEntry,error)`,
`ReadFile(ctx,id,path,maxBytes) (FileData,error)`,
`WriteFile(ctx,id,path,data,expectedVersion) (FileData,error)`,
`UploadFile(ctx,id,dir,localPath) (string,error)`, `DownloadFile(ctx,id,path,localPath) error`.

- [x] Write failing Go tests with literal directory/tar fixtures and a fake Docker stream boundary.
  Assert invalid paths never execute, conflicting saves never transfer, and failed downloads retain
  original destination contents. Run `go test ./internal/docker` and observe missing API failures.
- [x] Implement identifier/path validation, NUL-delimited POSIX listings and capped parsing.
- [x] Implement a cancellable CLI stream executor and tar regular-file reader/writer. Test size and
  type rejection, Unicode filenames, bytes and metadata preservation, and process error propagation.
- [x] Implement SHA-256 conflict detection, non-overwriting uploads, and atomic local downloads.
- [x] Run focused Go tests and real Alpine lifecycle/transfer integration tests.

### Task 2: Wails file bindings

**Files:** `app_container_files.go`, `app_container_files_test.go`, `app.go`, generated `frontend/wailsjs/go/*`.

**Interfaces:** `ListContainerFiles`, `ReadContainerFile`, `WriteContainerFile`,
`UploadContainerFile`, `DownloadContainerFile`. Native picker callbacks stay private and injectable.

- [x] Test picker cancellation, failed selection, directory validation and app-context timeouts.
- [x] Add bindings with 30-second browse/editor timeouts and two-minute transfer timeouts.
- [x] Regenerate with `wails generate module` and run binding tests.

### Task 3: Container file panel and editor

**Files:** `frontend/src/containerFiles.js`, `frontend/src/containerFiles.test.mjs`,
`frontend/src/components/ContainerFiles.vue`, `frontend/src/components/ContainerPanel.vue`,
`frontend/src/components/fileExplorer/CodeEditor.vue`, `frontend/src/components/fileExplorer/fsBridge.ts`,
`frontend/src/i18n/messages/{en,zh-CN}.js`.

**Interfaces:** content-version-aware editor bridge; container panel `beforeLeave()` unsaved guard.

- [x] Write failing behavior tests for navigation races/failed navigation and content-version saves.
- [x] Add pure state helpers, container editor bridge, directory navigation and native transfers.
- [x] Extend editor byte save/load to carry optional versions and support version conflicts.
- [x] Add Logs/Files navigation with persistent live editor and unsaved save/discard/cancel guards.
- [x] Add localized labels and compact token-based layout; verify helper tests and build.

### Task 4: Review and complete verification

**Files:** `docs/specs/{ARCHITECTURE,RUNTIME_CONTRACTS,FRONTEND_STYLE}.md`, `CLAUDE.md`.

- [x] Update subsystem index and runtime/UI contracts.
- [x] Run `go test ./...`, relevant race tests, all frontend helper tests and `npm run build`.
- [x] Verify temporary Alpine integration: listing, configuration edit/save, external-change conflict,
  upload name conflict, byte-exact download, read-only errors, missing tool/stopped-container errors.
- [x] Use AIPageGo to inspect the rendered component and edit/save/unsaved guard behavior.
- [x] Review final diff for scope, data loss, temporary file cleanup and accurate limitations.


## Verification record

- Go full suite and Docker race tests passed with Go 1.24.13.
- Runner and project-environment race suites passed.
- Frontend helper/component/i18n suites: 460 tests passed.
- Frontend production build and native macOS Wails build passed.
- Real Alpine integration verified metadata-preserving save, changed/deleted-file conflicts,
  binary upload/download, upload name conflict, permissions, read-only filesystem, missing shell/stat,
  and stopped-container behavior.
- AIPageGo browser verification used the production components and a disposable real container:
  directory path navigation, save, conflict/reload, upload/download, visible unsaved guard from Logs,
  locale/theme switching, no horizontal overflow, and no recorded console errors.
- Independent review findings about hidden guards and editor loss during Docker outages were fixed
  and covered by parent-component regression tests; scoped re-review found no blocking issues.
- Temporary browser fixture files, sessions, server and containers were cleaned up.
