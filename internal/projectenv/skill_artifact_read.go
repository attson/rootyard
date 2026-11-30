package projectenv

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The configured location's parent is the trusted configuration directory. Resolve
// native aliases there (for example macOS /var), then open both owned artifact
// parents without following links. Every later component is relative to a held
// directory handle, so a rename cannot redirect an in-flight read.
func openSkillReadRoot(paths Paths) (*os.File, error) {
	skills, err := filepath.Abs(paths.Skills)
	if err != nil {
		return nil, skillReadError("resolve Skill store", err)
	}
	resources := filepath.Dir(skills)
	anchor, err := filepath.EvalSymlinks(filepath.Dir(resources))
	if err != nil {
		return nil, skillReadError("resolve Skill configuration directory", err)
	}
	held, err := openSkillAbsoluteDir(anchor)
	if err != nil {
		return nil, skillReadError("open Skill configuration directory", err)
	}
	for _, component := range []string{filepath.Base(resources), filepath.Base(skills)} {
		next, err := openSkillChild(held, component, true)
		_ = held.Close()
		if err != nil {
			return nil, skillReadError("open Skill artifact parent", err)
		}
		held = next
	}
	return held, nil
}

func readSkillArtifact(root *os.File, name string, limit int64) ([]byte, error) {
	if !safeResourceRelativePath(name) {
		return nil, newError(ErrInvalidSkill, "unsafe Skill file path", name)
	}
	parts := strings.Split(name, "/")
	parent := root
	for _, component := range parts[:len(parts)-1] {
		next, err := openSkillChild(parent, component, true)
		if parent != root {
			_ = parent.Close()
		}
		if err != nil {
			return nil, skillReadError("open Skill file parent", err)
		}
		parent = next
	}
	if parent != root {
		defer parent.Close()
	}
	file, err := openSkillChild(parent, parts[len(parts)-1], false)
	if err != nil {
		return nil, skillReadError("open Skill file", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, skillReadError("inspect Skill file", err)
	}
	if !info.Mode().IsRegular() {
		return nil, newError(ErrInvalidSkill, "Skill entry is not a regular file", name)
	}
	if info.Size() > limit {
		return nil, newError(ErrInvalidSkill, "Skill exceeds maximum total size", name)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, skillReadError("read Skill file", err)
	}
	if int64(len(data)) > limit {
		return nil, newError(ErrInvalidSkill, "Skill exceeds maximum total size", name)
	}
	return data, nil
}

func skillReadError(message string, cause error) error {
	code := ErrSkillLinkUnsafe
	if errors.Is(cause, os.ErrNotExist) || errors.Is(cause, os.ErrPermission) {
		code = ErrSkillArtifactUnavailable
	}
	return skillError(code, message, cause)
}
