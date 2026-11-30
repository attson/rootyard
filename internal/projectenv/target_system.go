package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// System targets manage only Skills. Building links and reading archives happen
// as the ordinary user; the privileged writer receives final explicit renames.
func (x *targetExecutor) prepareSystemRequest(ctx context.Context, r TargetApplyResult, target ManagedTarget, plan *TargetPlan, restore *ArchiveManifest) (PrivilegedRequest, ArchiveManifest, func(), error) {
	roots := privilegedRootsFor(x.s.store.paths, x.s.store.targetPaths.SystemSkills)
	request := PrivilegedRequest{TargetID: target.ID, ApplyID: r.ApplyID, Operations: []PrivilegedOperation{}}
	manifest := ArchiveManifest{ApplyID: r.ApplyID, TargetID: target.ID, CreatedAt: r.CreatedAt, Target: target, SelectedSkillIDs: []string{}, Entries: []ArchiveEntry{}}
	if target.ID != SystemTargetID || target.Kind != TargetSystem || target.Path != x.s.store.targetPaths.SystemSkills {
		return request, manifest, func() {}, fmt.Errorf("system target does not match configured native root")
	}
	if !archiveLeaf(r.ApplyID) {
		return request, manifest, func() {}, fmt.Errorf("invalid system apply identity")
	}
	staging := filepath.Join(roots.Staging, r.ApplyID, target.ID)
	parent, err := openTransactionDir(filepath.Dir(staging), true)
	if err != nil {
		return request, manifest, func() {}, err
	}
	if err := transactionMkdir(parent, target.ID, 0700); err != nil {
		parent.Close()
		return request, manifest, func() {}, err
	}
	defer parent.Close()
	cleanup := func() {
		if held, err := openTransactionDir(filepath.Dir(staging), false); err == nil {
			_ = removeTransactionEntry(held, target.ID)
			held.Close()
		}
		_ = os.Remove(filepath.Dir(staging))
	}
	stage, err := openSkillChild(parent, target.ID, true)
	if err != nil {
		cleanup()
		return request, manifest, func() {}, err
	}
	defer stage.Close()
	fail := func(err error) (PrivilegedRequest, ArchiveManifest, func(), error) {
		cleanup()
		return request, manifest, func() {}, err
	}
	source := filepath.Join(staging, "native")
	if restore != nil {
		var entry *ArchiveEntry
		for i := range restore.Entries {
			if restore.Entries[i].Provider == "skills" && restore.Entries[i].NativePath == target.Path {
				entry = &restore.Entries[i]
				break
			}
		}
		if entry == nil {
			return fail(fmt.Errorf("archive has no native Skill root"))
		}
		if entry.Existed {
			expected := filepath.ToSlash(filepath.Join("archives", restore.ApplyID, target.ID, "entries", "0000"))
			if entry.StoredPath != expected || !os.FileMode(entry.Mode).IsDir() || entry.Symlink {
				return fail(fmt.Errorf("invalid system Skill archive entry"))
			}
			archivePath := filepath.Join(x.s.store.paths.Resources, filepath.FromSlash(entry.StoredPath))
			archived, err := openTransactionDir(filepath.Dir(archivePath), false)
			if err != nil {
				return fail(err)
			}
			err = copyTransactionEntry(ctx, archived, filepath.Base(archivePath), stage, "native")
			archived.Close()
			if err != nil {
				return fail(err)
			}
		} else {
			source = ""
		}
	} else {
		manifest.SelectedSkillIDs = append([]string{}, plan.Skills.DesiredIDs...)
		if err := transactionMkdir(stage, "native", 0700); err != nil {
			return fail(err)
		}
		native, err := openSkillChild(stage, "native", true)
		if err != nil {
			return fail(err)
		}
		for _, change := range plan.Skills.Changes {
			if change.Operation == SkillArchiveEntry {
				continue
			}
			if change.ResourceID == "" || change.LinkTarget == "" {
				native.Close()
				return fail(fmt.Errorf("missing desired Skill artifact"))
			}
			if err := transactionSymlink(native, change.Name, change.LinkTarget); err != nil {
				native.Close()
				return fail(err)
			}
		}
		if info, err := os.Lstat(roots.Native); err == nil {
			if err := transactionChmodDirectory(native, info.Mode()); err != nil {
				native.Close()
				return fail(err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			native.Close()
			return fail(err)
		}
		err = syncTransactionDir(native)
		native.Close()
		if err != nil {
			return fail(err)
		}
	}
	expected, err := privilegedFingerprint(ctx, roots.Native)
	if err != nil {
		return fail(err)
	}
	entry := ArchiveEntry{Provider: "skills", NativePath: target.Path, Existed: expected != "missing"}
	if entry.Existed {
		info, err := os.Lstat(roots.Native)
		if err != nil {
			return fail(err)
		}
		entry.Mode = uint32(info.Mode())
		entry.StoredPath = filepath.ToSlash(filepath.Join("archives", r.ApplyID, target.ID, "entries", "0000"))
	}
	manifest.Entries = append(manifest.Entries, entry)
	// Missing parents are recorded for exact recovery and can only be removed
	// with an empty-directory operation; existing ancestors never belong to us.
	for dir := filepath.Dir(target.Path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
			break
		}
		manifest.Entries = append(manifest.Entries, ArchiveEntry{Provider: "skills", NativePath: dir, Mode: uint32(os.ModeDir)})
	}

	var parentOperation *PrivilegedOperation
	if restore != nil && source == "" {
		for _, previous := range restore.Entries {
			if previous.NativePath != filepath.Dir(target.Path) || previous.Existed || !os.FileMode(previous.Mode).IsDir() || previous.StoredPath != "" {
				continue
			}
			parent := filepath.Dir(roots.Native)
			parentFP, err := privilegedFingerprint(ctx, parent)
			if err != nil {
				return fail(err)
			}
			if parentFP == "missing" {
				continue
			}
			info, err := os.Lstat(parent)
			if err != nil {
				return fail(err)
			}
			stored := filepath.ToSlash(filepath.Join("archives", r.ApplyID, target.ID, "entries", "0001"))
			manifest.Entries = append(manifest.Entries, ArchiveEntry{Provider: "skills", NativePath: filepath.Dir(target.Path), Existed: true, Mode: uint32(info.Mode()), StoredPath: stored})
			parentOperation = &PrivilegedOperation{Destination: parent, Archive: filepath.Join(roots.Archives, r.ApplyID, target.ID, "entries", "0001"), ExpectedFingerprint: parentFP, SourceFingerprint: "missing"}
		}
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err := writePrivateFile(stage, "manifest.json", append(data, '\n')); err != nil {
		return fail(err)
	}
	sourceFP := "missing"
	if source != "" {
		sourceFP, err = privilegedFingerprint(ctx, source)
		if err != nil {
			return fail(err)
		}
	}
	manifestPath := filepath.Join(staging, "manifest.json")
	manifestFP, err := privilegedFingerprint(ctx, manifestPath)
	if err != nil {
		return fail(err)
	}
	archive := filepath.Join(roots.Archives, r.ApplyID, target.ID)
	request.Operations = []PrivilegedOperation{{Source: source, Destination: roots.Native, Archive: filepath.Join(archive, "entries", "0000"), ExpectedFingerprint: expected, SourceFingerprint: sourceFP}, {Source: manifestPath, Destination: filepath.Join(archive, "manifest.json"), ExpectedFingerprint: "missing", SourceFingerprint: manifestFP}}
	if parentOperation != nil {
		request.Operations = []PrivilegedOperation{request.Operations[0], *parentOperation, request.Operations[1]}
	}
	if err := syncTransactionDir(stage); err != nil {
		return fail(err)
	}
	if err := validatePrivilegedRequest(ctx, roots, request); err != nil {
		return fail(err)
	}
	// Caller-owned archive parents let the non-elevated app read history later.
	// Empty directories are removed on denial or any pre-publication failure.
	created := []string{}
	if err := privilegedParents(request.Operations[0].Archive, &created); err != nil {
		return fail(err)
	}
	oldCleanup := cleanup
	cleanup = func() {
		oldCleanup()
		for i := len(created) - 1; i >= 0; i-- {
			_ = os.Remove(created[i])
		}
	}
	return request, manifest, cleanup, nil
}

func (x *targetExecutor) systemResult(ctx context.Context, r TargetApplyResult, target ManagedTarget, plan *TargetPlan, restore *ArchiveManifest) TargetApplyResult {
	request, manifest, cleanup, err := x.prepareSystemRequest(ctx, r, target, plan, restore)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("stage system transaction", err))
		return x.finish(r)
	}
	// Validation and staging never grant permission to publish a stale plan.
	if plan != nil {
		if err = x.stage(ctx, "skills_staged"); err == nil {
			err = x.checkSkills(ctx, *plan)
		}
		if err != nil {
			cleanup()
			r.Status = TargetApplyStale
			r.Issues = append(r.Issues, transactionIssue("recheck system Skills", err))
			return x.finish(r)
		}
	}
	err = x.s.privilegedWriter.Apply(ctx, request)
	if err != nil {
		if IsCode(err, ErrAuthorizationDenied) {
			cleanup()
			r.Status = TargetApplyBlocked
			r.Issues = append(r.Issues, transactionIssue("authorize system transaction", err))
			return r
		}
		// Keep staging for recovery if the helper reports an incomplete operation.
		r.Issues = append(r.Issues, transactionIssue("publish system transaction", err))
		if IsCode(err, ErrStalePlan) {
			r.Status = TargetApplyStale
			cleanup()
		}
		return x.finish(r)
	}
	cleanup()
	r.Archive = filepath.ToSlash(filepath.Join("archives", r.ApplyID, r.TargetID, "manifest.json"))
	r.ProviderResults = append(r.ProviderResults, ApplyResult{PublicationStarted: true, Target: Target{Adapter: "skills", ID: target.ID, ConfigPath: target.Path}, Status: ApplySuccess, Changes: []Change{}, Issues: []Issue{}})
	r.Status = TargetApplySuccess
	if restore != nil {
		r.Status = TargetApplyRolledBack
		r.RolledBack = true
	}
	if err := x.record(&r); err == nil {
		return r
	} else {
		r.Status = TargetApplyFailed
		r.RolledBack = false
		r.Issues = append(r.Issues, transactionIssue("persist system transaction history", err))
	}
	// History persistence is part of the target transaction. Restore through the
	// same privileged writer and retain a safety archive of the failed publication.
	recovery := x.result(target.ID, "")
	compensation, _, finish, err := x.prepareSystemRequest(context.WithoutCancel(ctx), recovery, target, nil, &manifest)
	if err == nil {
		err = x.s.privilegedWriter.Apply(context.WithoutCancel(ctx), compensation)
		if err == nil {
			finish()
			r.RolledBack = true
		} else {
			r.Issues = append(r.Issues, transactionIssue("restore system transaction", err))
		}
	} else {
		r.Issues = append(r.Issues, transactionIssue("stage system recovery", err))
	}
	return x.finish(r)
}
