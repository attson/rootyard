package projectenv

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func stageSystemSkill(ctx context.Context, paths Paths, native *os.File, name string, resource SkillResource) error {
	if resource.Artifact != "skills/"+resource.ID || !archiveLeaf(resource.ID) {
		return fmt.Errorf("invalid system Skill artifact")
	}
	root, err := openSkillReadRoot(paths)
	if err != nil {
		return err
	}
	defer root.Close()
	artifact, err := openSkillChild(root, resource.ID, true)
	if err != nil {
		return err
	}
	defer artifact.Close()
	tree, err := verifyCanonicalSkillTree(ctx, artifact, resource)
	if err != nil {
		return err
	}
	var writeDir func(*os.File, string, string) error
	writeDir = func(parent *os.File, leaf, relative string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := transactionMkdir(parent, leaf, 0700); err != nil {
			return err
		}
		dir, err := openSkillChild(parent, leaf, true)
		if err != nil {
			return err
		}
		defer dir.Close()
		for _, child := range tree.dirs {
			if filepath.ToSlash(filepath.Dir(child)) == relative {
				if err := writeDir(dir, filepath.Base(child), child); err != nil {
					return err
				}
			}
		}
		for _, child := range tree.files {
			if filepath.ToSlash(filepath.Dir(child.name)) != relative {
				continue
			}
			file, err := transactionCreate(dir, filepath.Base(child.name), 0600)
			if err != nil {
				return err
			}
			err = func() error {
				defer file.Close()
				if _, err := file.Write(child.data); err != nil {
					return err
				}
				if err := file.Chmod(child.mode); err != nil {
					return err
				}
				return file.Sync()
			}()
			if err != nil {
				return err
			}
		}
		if err := transactionChmodDirectory(dir, 0755); err != nil {
			return err
		}
		return syncTransactionDir(dir)
	}
	return writeDir(native, name, ".")
}

func validatePrivilegedNativeSource(ctx context.Context, source string, skills []PrivilegedSkill, restore bool) error {
	if source == "" {
		if skills != nil || restore {
			return fmt.Errorf("absent restoration cannot install Skills")
		}
		return nil
	}
	root, err := openTransactionDir(source, false)
	if err != nil {
		return err
	}
	defer root.Close()
	if restore {
		if skills != nil {
			return fmt.Errorf("archive restoration cannot select Skills")
		}
		// Raw archives may contain preexisting external links. The helper
		// validates administrator ownership/read-only policy on the captured
		// original before restoring that object; no link target is followed.
		return nil
	}
	if skills == nil {
		return fmt.Errorf("system publication requires exact Skill descriptors")
	}
	byName := make(map[string]PrivilegedSkill, len(skills))
	byID := make(map[string]bool, len(skills))
	for _, skill := range skills {
		hash, err := hex.DecodeString(skill.ContentHash)
		if err != nil || len(hash) != 32 || strings.ToLower(skill.ContentHash) != skill.ContentHash || !archiveLeaf(skill.ResourceID) || !strings.HasPrefix(skill.ResourceID, "skill_") || skill.Name != skillLinkName(skill.Name) || byName[skill.Name].ResourceID != "" || byID[skill.ResourceID] {
			return fmt.Errorf("invalid system Skill descriptor")
		}
		byName[skill.Name] = skill
		byID[skill.ResourceID] = true
	}
	entries, err := root.ReadDir(-1)
	if err != nil {
		return err
	}
	if len(entries) != len(skills) {
		return fmt.Errorf("system snapshot does not match selected Skills")
	}
	for _, entry := range entries {
		skill, ok := byName[entry.Name()]
		if !ok {
			return fmt.Errorf("system snapshot contains an unlisted Skill")
		}
		dir, err := openSkillChild(root, entry.Name(), true)
		if err != nil {
			return err
		}
		err = func() error {
			defer dir.Close()
			tree, err := readCanonicalSkillTree(ctx, dir)
			if err != nil {
				return err
			}
			if tree.inspection.ContentHash != skill.ContentHash {
				return newError(ErrStalePlan, "system Skill content differs from selected resource hash", skill.ResourceID)
			}
			return nil
		}()
		if err != nil {
			return err
		}
		// Check public read/search modes separately from the canonical hash,
		// whose mode input deliberately distinguishes only executable files.
		dir, err = openSkillChild(root, entry.Name(), true)
		if err != nil {
			return err
		}
		err = validateSystemSnapshotModes(ctx, dir)
		dir.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func validateSystemSnapshotModes(ctx context.Context, dir *os.File) error {
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if runtime.GOOS != "windows" && info.Mode() != os.ModeDir|0755 {
		return fmt.Errorf("system Skill directory requires mode 0755")
	}
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := transactionInfo(dir, entry.Name())
		if err != nil {
			return err
		}
		if info.IsDir() {
			child, err := openSkillChild(dir, entry.Name(), true)
			if err != nil {
				return err
			}
			err = validateSystemSnapshotModes(ctx, child)
			child.Close()
			if err != nil {
				return err
			}
		} else if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode() != 0644 && info.Mode() != 0755) {
			return fmt.Errorf("system Skill file requires regular readable content")
		}
	}
	return nil
}
