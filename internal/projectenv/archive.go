package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type ArchiveEntry struct {
	Provider   string `json:"provider"`
	NativePath string `json:"nativePath"`
	StoredPath string `json:"storedPath"`
	LinkTarget string `json:"linkTarget"`
	Mode       uint32 `json:"mode"`
	Existed    bool   `json:"existed"`
	Symlink    bool   `json:"symlink"`
}

type ArchiveManifest struct {
	// Optional semantic metadata from earlier archives. Recovery derives guards
	// from the stored native bytes so every archive version remains recoverable.
	ProviderFingerprints map[string]string `json:"providerFingerprints"`
	ApplyID              string            `json:"applyId"`
	TargetID             string            `json:"targetId"`
	CreatedAt            string            `json:"createdAt"`
	SelectedSkillIDs     []string          `json:"selectedSkillIds"`
	Entries              []ArchiveEntry    `json:"entries"`
	Target               ManagedTarget     `json:"target"`
}

func archiveLeaf(id string) bool { return safeResourceRelativePath(id) && !strings.Contains(id, "/") }

// Only the configuration directory is a trusted native alias. All owned archive
// components below it and every native directory are opened without following links.
func archiveRoot(paths Paths, create bool) (*os.File, error) {
	anchor, err := filepath.EvalSymlinks(filepath.Dir(paths.Resources))
	if err != nil {
		return nil, err
	}
	return openTransactionDir(filepath.Join(anchor, filepath.Base(paths.Resources), "archives"), create)
}

func openTransactionDir(path string, create bool) (*os.File, error) {
	volume := filepath.VolumeName(path)
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("transaction path is not absolute: %s", path)
	}
	root, err := openSkillAbsoluteDir(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(filepath.ToSlash(strings.TrimPrefix(filepath.Clean(path), volume)), "/") {
		if part == "" {
			continue
		}
		next, e := openSkillChild(root, part, true)
		if errors.Is(e, os.ErrNotExist) && create {
			if e = transactionMkdir(root, part, 0700); e == nil {
				e = syncTransactionDir(root)
			}
			if e == nil {
				next, e = openSkillChild(root, part, true)
			}
		}
		_ = root.Close()
		if e != nil {
			return nil, e
		}
		root = next
	}
	return root, nil
}

func syncTransactionDir(dir *os.File) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return dir.Sync()
}

func transactionInfo(parent *os.File, name string) (os.FileInfo, error) {
	// Lstat never follows the final link. Content reads and every Unix mutation
	// use the held parent; identity checks below reject substituted regular entries.
	return os.Lstat(filepath.Join(parent.Name(), name))
}

func copyTransactionEntry(ctx context.Context, source *os.File, name string, destination *os.File, next string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := transactionInfo(source, name)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		raw, err := transactionReadlink(source, name)
		if err != nil {
			return err
		}
		return transactionArchiveLink(destination, next, raw, info)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("entry is not archivable: %s", name)
	}
	held, err := openSkillChild(source, name, info.IsDir())
	if err != nil {
		return err
	}
	defer held.Close()
	current, err := held.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) || info.Mode() != current.Mode() {
		return fmt.Errorf("entry changed during archive: %s", name)
	}
	if info.IsDir() {
		if err := transactionMkdir(destination, next, 0700); err != nil {
			return err
		}
		dir, err := openSkillChild(destination, next, true)
		if err != nil {
			return err
		}
		defer dir.Close()
		children, err := held.ReadDir(-1)
		if err != nil {
			return err
		}
		sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
		for _, child := range children {
			if err := copyTransactionEntry(ctx, held, child.Name(), dir, child.Name()); err != nil {
				return err
			}
		}
		if err := transactionChmodDirectory(dir, info.Mode()); err != nil {
			return err
		}
		return syncTransactionDir(dir)
	}
	file, err := transactionCreate(destination, next, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := io.Copy(file, held); err != nil {
		return err
	}
	if err := file.Chmod(info.Mode()); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	return file.Close()
}

// Missing parent markers are removed with rmdir only. Existing parents never
// enter the archive, so unrelated siblings are outside transaction ownership.
func archiveEntriesForPlan(plan TargetPlan) []ArchiveEntry {
	entries := []ArchiveEntry{}
	for _, setting := range plan.SettingPlans {
		if settingHasWrites(setting) {
			entries = append(entries, ArchiveEntry{Provider: setting.Adapter, NativePath: setting.Target.ConfigPath})
		}
	}
	if skillsHaveWrites(plan.Skills) {
		entries = append(entries, ArchiveEntry{Provider: "skills", NativePath: plan.Skills.NativePath})
	}
	for index, skills := range plan.AdditionalSkills {
		if skillsHaveWrites(skills) {
			entries = append(entries, ArchiveEntry{Provider: fmt.Sprintf("skills:%d", index+1), NativePath: skills.NativePath})
		}
	}
	for _, entry := range append([]ArchiveEntry{}, entries...) {
		for parent := filepath.Dir(entry.NativePath); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			_, err := os.Lstat(parent)
			if !errors.Is(err, os.ErrNotExist) {
				break
			}
			entries = append(entries, ArchiveEntry{Provider: entry.Provider, NativePath: parent, Mode: uint32(os.ModeDir)})
		}
	}
	return entries
}

func captureArchive(ctx context.Context, paths Paths, manifest ArchiveManifest) (ArchiveManifest, error) {
	if !archiveLeaf(manifest.ApplyID) || !strings.HasPrefix(manifest.ApplyID, "apply_") || !archiveLeaf(manifest.TargetID) {
		return manifest, fmt.Errorf("unsafe archive identity")
	}
	root, err := archiveRoot(paths, true)
	if err != nil {
		return manifest, err
	}
	defer root.Close()
	if err := transactionMkdir(root, manifest.ApplyID, 0700); err != nil {
		return manifest, err
	}
	apply, err := openSkillChild(root, manifest.ApplyID, true)
	if err != nil {
		return manifest, err
	}
	defer apply.Close()
	if err := transactionMkdir(apply, manifest.TargetID, 0700); err != nil {
		return manifest, err
	}
	target, err := openSkillChild(apply, manifest.TargetID, true)
	if err != nil {
		return manifest, err
	}
	defer target.Close()
	if err := transactionMkdir(target, "entries", 0700); err != nil {
		return manifest, err
	}
	entries, err := openSkillChild(target, "entries", true)
	if err != nil {
		return manifest, err
	}
	defer entries.Close()
	if manifest.SelectedSkillIDs == nil {
		manifest.SelectedSkillIDs = []string{}
	}
	if manifest.Entries == nil {
		manifest.Entries = []ArchiveEntry{}
	}
	for i := range manifest.Entries {
		entry := &manifest.Entries[i]
		parentMarker := os.FileMode(entry.Mode).IsDir() && entry.StoredPath == ""
		entry.Existed = false
		entry.StoredPath = ""
		entry.LinkTarget = ""
		entry.Symlink = false
		parent, err := openTransactionDir(filepath.Dir(entry.NativePath), false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return manifest, err
		}
		info, err := transactionInfo(parent, filepath.Base(entry.NativePath))
		if errors.Is(err, os.ErrNotExist) {
			_ = parent.Close()
			continue
		}
		if err != nil {
			_ = parent.Close()
			return manifest, err
		}
		entry.Mode = uint32(info.Mode())
		entry.Existed = true
		entry.Symlink = info.Mode()&os.ModeSymlink != 0
		if parentMarker {
			_ = parent.Close()
			if !info.IsDir() || entry.Symlink {
				return manifest, fmt.Errorf("unsafe transaction parent")
			}
			continue
		}
		if entry.Symlink {
			entry.LinkTarget, err = transactionReadlink(parent, filepath.Base(entry.NativePath))
		}
		name := fmt.Sprintf("%04d", i)
		if err == nil {
			err = copyTransactionEntry(ctx, parent, filepath.Base(entry.NativePath), entries, name)
		}
		_ = parent.Close()
		if err != nil {
			return manifest, err
		}
		entry.StoredPath = filepath.ToSlash(filepath.Join("archives", manifest.ApplyID, manifest.TargetID, "entries", name))
	}
	if err := syncTransactionDir(entries); err != nil {
		return manifest, err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return manifest, err
	}
	file, err := transactionCreate(target, "manifest.json", 0600)
	if err != nil {
		return manifest, err
	}
	_, err = file.Write(append(data, '\n'))
	if err == nil {
		err = file.Chmod(0600)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return manifest, err
	}
	for _, dir := range []*os.File{target, apply, root} {
		if err := syncTransactionDir(dir); err != nil {
			return manifest, err
		}
	}
	return manifest, nil
}

func readArchive(paths Paths, applyID, targetID string) (ArchiveManifest, error) {
	var manifest ArchiveManifest
	if !archiveLeaf(applyID) || !strings.HasPrefix(applyID, "apply_") || !archiveLeaf(targetID) {
		return manifest, fmt.Errorf("unsafe archive identity")
	}
	root, err := archiveRoot(paths, false)
	if err != nil {
		return manifest, err
	}
	defer root.Close()
	apply, err := openSkillChild(root, applyID, true)
	if err != nil {
		return manifest, err
	}
	defer apply.Close()
	target, err := openSkillChild(apply, targetID, true)
	if err != nil {
		return manifest, err
	}
	defer target.Close()
	data, err := readSkillArtifact(target, "manifest.json", 16<<20)
	if err != nil {
		return manifest, err
	}
	if err := decodeStrictJSON(data, &manifest); err != nil {
		return manifest, err
	}
	if manifest.ApplyID != applyID || manifest.TargetID != targetID {
		return manifest, fmt.Errorf("archive identity mismatch")
	}
	prefix := filepath.ToSlash(filepath.Join("archives", applyID, targetID, "entries")) + "/"
	seen := map[string]bool{}
	for _, entry := range manifest.Entries {
		if seen[entry.NativePath] {
			return manifest, fmt.Errorf("duplicate native restore destination")
		}
		seen[entry.NativePath] = true
		if entry.Existed && !(os.FileMode(entry.Mode).IsDir() && entry.StoredPath == "" && !entry.Symlink && entry.LinkTarget == "") {
			if !safeResourceRelativePath(entry.StoredPath) || !strings.HasPrefix(entry.StoredPath, prefix) || !archiveLeaf(strings.TrimPrefix(entry.StoredPath, prefix)) {
				return manifest, fmt.Errorf("unsafe stored archive path")
			}
		} else if entry.StoredPath != "" || entry.Symlink || entry.LinkTarget != "" {
			return manifest, fmt.Errorf("invalid absent archive entry")
		}
	}
	if manifest.Entries == nil {
		manifest.Entries = []ArchiveEntry{}
	}
	if manifest.SelectedSkillIDs == nil {
		manifest.SelectedSkillIDs = []string{}
	}
	return manifest, nil
}

func removeTransactionEntry(parent *os.File, name string) error {
	info, err := transactionInfo(parent, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return transactionRemove(parent, name, false)
	}
	dir, err := openSkillChild(parent, name, true)
	if err != nil {
		return err
	}
	// This entry is already archived and scheduled for deletion. Give its
	// transient copy owner access so read-only nested directories can be removed.
	if err := transactionChmodDirectory(dir, info.Mode()|0700); err != nil {
		_ = dir.Close()
		return err
	}
	children, err := dir.ReadDir(-1)
	if err == nil {
		for _, child := range children {
			if err = removeTransactionEntry(dir, child.Name()); err != nil {
				break
			}
		}
	}
	_ = dir.Close()
	if err != nil {
		return err
	}
	return transactionRemove(parent, name, true)
}

func transactionName() (string, error) { return generateOpaqueID(".rootyard-stage-") }

// Publish a complete sibling entry. The old entry is renamed out first and put
// back on any failed second rename. Durable archives outlive this transient copy.
func swapTransactionEntry(parent *os.File, stage, name string, beforePublish func()) error {
	backup, err := generateOpaqueID(".rootyard-backup-")
	if err != nil {
		return err
	}
	_, err = transactionInfo(parent, name)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if beforePublish != nil {
		beforePublish()
	}
	if exists {
		if err := transactionRename(parent, name, backup); err != nil {
			return err
		}
	}
	if err := transactionRename(parent, stage, name); err != nil {
		if exists {
			err = errors.Join(err, transactionRename(parent, backup, name))
		}
		return err
	}
	err = syncTransactionDir(parent)
	if exists {
		err = errors.Join(err, removeTransactionEntry(parent, backup))
	}
	return errors.Join(err, syncTransactionDir(parent))
}

func restoreArchiveProvider(ctx context.Context, paths Paths, manifest ArchiveManifest, provider string, beforePublish func(), guards ...map[string]string) error {
	var errs []error
	for _, entry := range manifest.Entries {
		if entry.Provider != provider {
			continue
		}
		parent, err := openTransactionDir(filepath.Dir(entry.NativePath), entry.Existed)
		if errors.Is(err, os.ErrNotExist) && !entry.Existed {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		name := filepath.Base(entry.NativePath)
		var entryGuards []string
		if !(os.FileMode(entry.Mode).IsDir() && entry.StoredPath == "") {
			for _, guard := range guards {
				fingerprint, ok := guard[entry.NativePath]
				if !ok {
					parent.Close()
					return fmt.Errorf("rollback safety fingerprint missing: %s", entry.NativePath)
				}
				entryGuards = append(entryGuards, fingerprint)
			}
		}
		if os.FileMode(entry.Mode).IsDir() && entry.StoredPath == "" && entry.Existed {
			var held *os.File
			held, err = openTransactionDir(entry.NativePath, true)
			if held != nil {
				_ = held.Close()
			}
		} else if !entry.Existed {
			if len(entryGuards) > 0 {
				err = swapTransactionEntryGuarded(ctx, parent, "", name, entryGuards[0], beforePublish)
			} else if os.FileMode(entry.Mode).IsDir() {
				err = transactionRemove(parent, name, true)
				if errors.Is(err, os.ErrNotExist) {
					err = nil
				}
			} else {
				_, err = transactionInfo(parent, name)
				if errors.Is(err, os.ErrNotExist) {
					err = nil
				} else if err == nil {
					if beforePublish != nil {
						beforePublish()
					}
					err = removeTransactionEntry(parent, name)
				}
			}
		} else {
			err = restoreArchiveEntry(ctx, paths, entry, parent, name, beforePublish, entryGuards...)
		}
		if err == nil {
			err = syncTransactionDir(parent)
		}
		_ = parent.Close()
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func cleanupArchiveParents(_ Paths, manifest ArchiveManifest, provider string) error {
	var errs []error
	for _, entry := range manifest.Entries {
		if entry.Provider != provider || entry.Existed || !os.FileMode(entry.Mode).IsDir() || entry.StoredPath != "" {
			continue
		}
		parent, err := openTransactionDir(filepath.Dir(entry.NativePath), false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		// Preserve parents now used by an outside edit. Remove only empty dirs.
		held, err := openSkillChild(parent, filepath.Base(entry.NativePath), true)
		if err == nil {
			children, readErr := held.ReadDir(1)
			_ = held.Close()
			if len(children) == 0 && (readErr == nil || errors.Is(readErr, io.EOF)) {
				err = transactionRemove(parent, filepath.Base(entry.NativePath), true)
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err == nil {
			err = syncTransactionDir(parent)
		}
		_ = parent.Close()
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func restoreArchiveEntry(ctx context.Context, paths Paths, entry ArchiveEntry, parent *os.File, name string, beforePublish func(), guards ...string) error {
	root, err := archiveRoot(paths, false)
	if err != nil {
		return err
	}
	defer root.Close()
	parts := strings.Split(strings.TrimPrefix(entry.StoredPath, "archives/"), "/")
	source := root
	for _, part := range parts[:len(parts)-1] {
		next, e := openSkillChild(source, part, true)
		if source != root {
			_ = source.Close()
		}
		if e != nil {
			return e
		}
		source = next
	}
	defer source.Close()
	leaf := parts[len(parts)-1]
	info, err := transactionInfo(source, leaf)
	if err != nil {
		return err
	}
	if uint32(info.Mode()) != entry.Mode || (info.Mode()&os.ModeSymlink != 0) != entry.Symlink {
		return fmt.Errorf("archive entry type/mode changed")
	}
	if entry.Symlink {
		raw, err := transactionReadlink(source, leaf)
		if err != nil {
			return err
		}
		if raw != entry.LinkTarget {
			return fmt.Errorf("archive link changed")
		}
	}
	stage, err := transactionName()
	if err != nil {
		return err
	}
	defer removeTransactionEntry(parent, stage)
	if err := copyTransactionEntry(ctx, source, leaf, parent, stage); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(guards) > 1 {
		fp, err := transactionEntryFingerprint(ctx, parent, stage)
		if err != nil || fp != guards[1] {
			return errors.Join(err, newError(ErrStalePlan, "rollback archive changed while staging", entry.StoredPath))
		}
	}
	if len(guards) > 0 {
		return swapTransactionEntryGuarded(ctx, parent, stage, name, guards[0], beforePublish)
	}
	return swapTransactionEntry(parent, stage, name, beforePublish)
}
