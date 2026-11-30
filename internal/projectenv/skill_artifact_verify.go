package projectenv

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Stored artifacts are materialized files, never links. Inspect every entry
// through held no-follow handles, including files not listed in the metadata.
func readCanonicalSkillTree(ctx context.Context, root *os.File) (skillTree, error) {
	tree := skillTree{inspection: SkillInspection{Files: []string{}}}
	remaining := maxSkillArtifactBytes
	var walk func(*os.File, string) error
	walk = func(dir *os.File, relative string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := dir.ReadDir(-1)
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, entry := range entries {
			name := filepath.ToSlash(filepath.Join(relative, entry.Name()))
			if !safeResourceRelativePath(name) {
				return newError(ErrInvalidSkill, "unsafe artifact entry", name)
			}
			info, err := transactionInfo(dir, entry.Name())
			if err != nil {
				return err
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				return newError(ErrSkillLinkUnsafe, "stored artifact contains a link or special file", name)
			}
			file, err := openSkillChild(dir, entry.Name(), info.IsDir())
			if err != nil {
				return err
			}
			err = func() error {
				defer file.Close()
				opened, err := file.Stat()
				if err != nil {
					return err
				}
				if !sameNativeFileState(info, opened) {
					return newError(ErrStalePlan, "artifact changed while opening", name)
				}
				if info.IsDir() {
					tree.dirs = append(tree.dirs, name)
					return walk(file, name)
				}
				data, err := io.ReadAll(io.LimitReader(file, remaining+1))
				if err != nil {
					return err
				}
				if int64(len(data)) > remaining {
					return newError(ErrInvalidSkill, "Skill exceeds maximum total size", name)
				}
				remaining -= int64(len(data))
				current, err := file.Stat()
				if err != nil {
					return err
				}
				if !sameNativeFileState(opened, current) {
					return newError(ErrStalePlan, "artifact changed while reading", name)
				}
				mode := os.FileMode(0644)
				if info.Mode().Perm()&0111 != 0 {
					mode = 0755
				}
				tree.files = append(tree.files, skillFile{name: name, mode: mode, data: data})
				return nil
			}()
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return skillTree{}, err
	}
	return finishSkillTree(tree)
}

func verifyCanonicalSkillTree(ctx context.Context, root *os.File, resource SkillResource) (skillTree, error) {
	tree, err := readCanonicalSkillTree(ctx, root)
	if err != nil {
		return skillTree{}, err
	}
	if tree.inspection.ContentHash != resource.ContentHash || len(tree.inspection.Files) != len(resource.Files) {
		return skillTree{}, newError(ErrSkillArtifactUnavailable, "Skill artifact changed; import edited content as a new version", resource.ID)
	}
	for i, name := range tree.inspection.Files {
		if name != resource.Files[i] {
			return skillTree{}, fmt.Errorf("Skill artifact file list changed: %s", resource.ID)
		}
	}
	return tree, nil
}
