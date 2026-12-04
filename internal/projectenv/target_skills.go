package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Repository status observes native skill metadata without importing artifacts,
// resolving presets, or inspecting script bodies. Common roots are read once per batch.
type availableSkillReader struct {
	paths        TargetPaths
	codexSource  string
	projectPaths []string
	cache        map[string]availableSkillResult
}
type availableSkillResult struct {
	skills []InstalledSkill
	issues []Issue
}

func newAvailableSkillReader(paths TargetPaths, codexSource string, projectPaths []string) *availableSkillReader {
	return &availableSkillReader{paths: paths, codexSource: codexSource, projectPaths: append([]string{}, projectPaths...), cache: map[string]availableSkillResult{}}
}

func (r *availableSkillReader) inspect(ctx context.Context, target ManagedTarget) ([]InstalledSkill, []Issue) {
	skills, issues := []InstalledSkill{}, []Issue{}
	seen := map[string]bool{}
	appendRoot := func(path, scope string) {
		found := r.read(ctx, path, scope)
		for _, skill := range found.skills {
			if !seen[skill.Path] {
				skills = append(skills, skill)
				seen[skill.Path] = true
			}
		}
		issues = append(issues, found.issues...)
	}
	if target.Kind == TargetDirectory {
		if !targetCapabilities(target).Available {
			issues = append(issues, Issue{Code: ErrTargetUnavailable, Message: "managed directory is unavailable", Path: target.Path})
		} else {
			for _, source := range projectSkillSources(target.Path, r.projectPaths) {
				found := r.readProject(ctx, source)
				for _, skill := range found.skills {
					if !seen[skill.Path] {
						skills = append(skills, skill)
						seen[skill.Path] = true
					}
				}
				issues = append(issues, found.issues...)
			}
		}
	}
	if target.Kind != TargetSystem {
		for _, root := range r.paths.normalizedUserSkillSources() {
			appendRoot(root, "user")
		}
	}
	if target.Kind != TargetUser {
		appendRoot(r.paths.SystemSkills, "system")
	}
	return skills, issues
}

// Nested working directories inherit project Skills up to their nearest repository
// root. Plain registered directories do not inherit from unrelated parent folders.
func projectSkillSources(path string, relativePaths []string) []projectSkillSource {
	boundary := path
	for current := path; ; current = filepath.Dir(current) {
		if info, err := os.Lstat(filepath.Join(current, ".git")); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			boundary = current
			break
		}
		if filepath.Dir(current) == current {
			break
		}
	}
	sources := []projectSkillSource{}
	for current := path; ; current = filepath.Dir(current) {
		for _, relative := range relativePaths {
			sources = append(sources, projectSkillSource{Root: current, Relative: relative})
		}
		if current == boundary {
			return sources
		}
	}
}

func (r *availableSkillReader) readProject(ctx context.Context, source projectSkillSource) availableSkillResult {
	location, err := resolveProjectSkillLocation(source.Root, source.Relative)
	if errors.Is(err, os.ErrNotExist) {
		return availableSkillResult{}
	}
	if err != nil {
		path := filepath.Join(source.Root, filepath.FromSlash(source.Relative))
		return availableSkillResult{issues: []Issue{skillScanIssue(path, err)}}
	}
	return r.read(ctx, location, "project")
}

func (r *availableSkillReader) read(ctx context.Context, location, scope string) availableSkillResult {
	if location == "" {
		return availableSkillResult{}
	}
	key := scope + ":" + filepath.Clean(location)
	if cached, ok := r.cache[key]; ok {
		return cached
	}
	result := availableSkillResult{}
	warn := func(path string, err error) { result.issues = append(result.issues, skillScanIssue(path, err)) }
	defer func() { r.cache[key] = result }()
	if err := safeSkillLocation(location, ""); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			warn(location, err)
		}
		return result
	}
	entries, err := os.ReadDir(location)
	if err != nil {
		warn(location, err)
		return result
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return result
		}
		path := filepath.Join(location, entry.Name())
		if location == r.codexSource && entry.Name() == ".system" && markedCodexSystemSkillContainer(path, entry) {
			builtin := r.read(ctx, path, "builtin")
			result.skills = append(result.skills, builtin.skills...)
			result.issues = append(result.issues, builtin.issues...)
			continue
		}
		if strings.HasPrefix(entry.Name(), ".") || (!entry.IsDir() && entry.Type()&os.ModeSymlink == 0) {
			continue
		}
		root, err := skillRoot(ctx, path)
		if err != nil {
			warn(path, err)
			continue
		}
		// Ordinary directories without SKILL.md are not skills. Malformed or
		// unreadable metadata is reported instead of being presented as available.
		if _, err := os.Lstat(filepath.Join(root, "SKILL.md")); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			warn(path, err)
			continue
		}
		markdown, err := readSkillFile(ctx, root, "SKILL.md", 1<<20, true)
		if err != nil {
			warn(path, err)
			continue
		}
		name, description, err := parseSkillMarkdown(markdown.data)
		if err != nil {
			warn(path, err)
			continue
		}
		skill := InstalledSkill{Name: name, Description: description, Scope: scope, Path: path}
		if entry.Type()&os.ModeSymlink != 0 {
			skill.LinkTarget = root
		}
		result.skills = append(result.skills, skill)
	}
	return result
}

// Package identity comes from the previously verified catalog, an exact published
// artifact link, or the marked Codex container. Matching prefixes never establish
// membership. Repository inspection does not run catalog commands or import files.
func associateObservedSkillPackages(skills []InstalledSkill, packages []SkillPackage, artifactRoot string) []SkillPackage {
	root, err := filepath.Abs(artifactRoot)
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
	}
	byID := map[string]SkillPackage{}
	byArtifact := map[string]string{}
	userMembers := map[string]string{}
	builtinID := stableSkillPackageID("codex:system")
	builtin := SkillPackage{ID: builtinID, Name: "Codex Built-in Skills", Source: "codex:system", Members: []SkillPackageMember{}}
	for _, pkg := range packages {
		byID[pkg.ID] = pkg
		if pkg.Source == "codex:system" {
			builtin = pkg
			builtinID = pkg.ID
		}
		for _, member := range pkg.Members {
			if member.SkillID != "" {
				byArtifact[filepath.Join(root, member.SkillID)] = pkg.ID
			}
			if pkg.Source == larkSkillPackageSource {
				userMembers[member.Name] = pkg.ID
			}
		}
	}
	used := map[string]bool{}
	for index := range skills {
		skill := &skills[index]
		id := ""
		if skill.LinkTarget != "" {
			id = byArtifact[skill.LinkTarget]
		}
		if id == "" && skill.Scope == "user" {
			id = userMembers[skill.Name]
		}
		if skill.Scope == "builtin" {
			id = builtinID
			found := false
			for _, member := range builtin.Members {
				if member.Name == skill.Name {
					found = true
					break
				}
			}
			if !found {
				builtin.Members = append(append([]SkillPackageMember{}, builtin.Members...), SkillPackageMember{Name: skill.Name})
			}
		}
		skill.PackageID = id
		if id != "" {
			used[id] = true
		}
	}
	byID[builtinID] = builtin
	result := []SkillPackage{}
	for id := range used {
		result = append(result, byID[id])
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
