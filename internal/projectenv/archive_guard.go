package projectenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func archiveEntryFingerprints(ctx context.Context, paths Paths, manifest ArchiveManifest, provider ...string) (map[string]string, error) {
	root, err := archiveRoot(paths, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	result := map[string]string{}
	for _, entry := range manifest.Entries {
		if len(provider) > 0 && entry.Provider != provider[0] {
			continue
		}
		if os.FileMode(entry.Mode).IsDir() && entry.StoredPath == "" {
			continue
		}
		fp := "missing"
		if entry.Existed {
			fp, err = privilegedFingerprint(ctx, filepath.Join(root.Name(), filepath.FromSlash(strings.TrimPrefix(entry.StoredPath, "archives/"))))
			if err != nil || fp == "missing" {
				return nil, errors.Join(err, fmt.Errorf("rollback archive entry unavailable: %s", entry.StoredPath))
			}
		}
		result[entry.NativePath] = fp
	}
	return result, nil
}

// Capture the actual displaced leaf before comparing it with the safety copy.
// Exclusive renames never replace an outside entry that appears during the swap.
func swapTransactionEntryGuarded(ctx context.Context, parent *os.File, stage, name, expected string, beforePublish func()) error {
	backup, err := generateOpaqueID(".rootyard-backup-")
	if err != nil {
		return err
	}
	_, err = transactionInfo(parent, name)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if exists {
		if err := transactionRenameBetween(parent, name, parent, backup); err != nil {
			return err
		}
	}
	restore := func(cause error) error {
		if !exists {
			return cause
		}
		if err := transactionRenameBetween(parent, backup, parent, name); err != nil {
			if beforePublish != nil {
				beforePublish()
			}
			return errors.Join(cause, fmt.Errorf("displaced native entry retained at %s: %w", filepath.Join(parent.Name(), backup), err))
		}
		return errors.Join(cause, syncTransactionDir(parent))
	}
	fp := "missing"
	if exists {
		fp, err = transactionEntryFingerprint(ctx, parent, backup)
		if err != nil {
			return restore(err)
		}
	}
	if fp != expected || (exists && expected == "missing") {
		return restore(newError(ErrStalePlan, "native state changed after rollback safety capture", filepath.Join(parent.Name(), name)))
	}
	if beforePublish != nil {
		beforePublish()
	}
	if stage != "" {
		if err := transactionRenameBetween(parent, stage, parent, name); err != nil {
			return restore(err)
		}
	}
	if err := syncTransactionDir(parent); err != nil {
		return err
	}
	if exists {
		if err := removeTransactionEntry(parent, backup); err != nil {
			return err
		}
	}
	return syncTransactionDir(parent)
}
