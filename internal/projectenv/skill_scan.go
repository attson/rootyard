package projectenv

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ResourceScanRequest struct {
	Revision      string   `json:"revision"`
	IncludeUser   bool     `json:"includeUser"`
	IncludeSystem bool     `json:"includeSystem"`
	TargetIDs     []string `json:"targetIds"`
	Roots         []string `json:"roots"`
	MaxDepth      int      `json:"maxDepth"`
}

type DiscoveredSkill struct {
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	ContentHash string   `json:"contentHash"`
	Files       []string `json:"files"`
}

type PendingTargetCandidate struct {
	ID           string             `json:"id"`
	Path         string             `json:"path"`
	Capabilities TargetCapabilities `json:"capabilities"`
	Skills       []DiscoveredSkill  `json:"skills"`
}

type ResourceScanResult struct {
	Imported   []SkillResource          `json:"imported"`
	Existing   []SkillResource          `json:"existing"`
	Candidates []PendingTargetCandidate `json:"candidates"`
	Warnings   []Issue                  `json:"warnings"`
	Canceled   bool                     `json:"canceled"`
}

type AcceptTargetCandidateRequest struct {
	Revision    string   `json:"revision"`
	CandidateID string   `json:"candidateId"`
	Name        string   `json:"name,omitempty"`
	SkillPaths  []string `json:"skillPaths"`
}

// ScanResources reads native Skills without changing directory-rule scan state.
// Known locations publish one metadata update; unknown locations remain ephemeral.
func (s *Service) ScanResources(ctx context.Context, request ResourceScanRequest, emit func(ScanProgress)) (ResourceScanResult, error) {
	result := ResourceScanResult{Imported: []SkillResource{}, Existing: []SkillResource{}, Candidates: []PendingTargetCandidate{}, Warnings: []Issue{}}
	fail := func(err error) (ResourceScanResult, error) {
		result.Canceled = errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
		result.Imported = []SkillResource{}
		result.Existing = []SkillResource{}
		result.Candidates = []PendingTargetCandidate{}
		return result, err
	}
	doc, err := s.store.Load(ctx)
	if err != nil {
		return fail(err)
	}
	if request.Revision != doc.Revision {
		return fail(newError(ErrEnvironmentStale, "project environment configuration changed", "reload and retry"))
	}
	artifacts := NewSkillArtifactStore(s.store.paths)
	known := make(map[string]ManagedTarget, len(doc.Config.Targets))
	selected := make(map[string]bool, len(request.TargetIDs))
	for _, id := range request.TargetIDs {
		selected[id] = true
	}
	for _, target := range doc.Config.Targets {
		for _, location := range s.nativeSkillDirectories(target) {
			known[location] = target
		}
	}
	visited := map[string]bool{}
	imports := []DiscoveredSkill{}
	pending := []PendingTargetCandidate{}
	progress := func(path string, done bool) {
		emitScanProgress(emit, "", path, len(visited), len(result.Warnings), done)
	}
	warn := func(path string, err error) { result.Warnings = append(result.Warnings, skillScanIssue(path, err)) }
	scan := func(location, root string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if visited[location] {
			return nil
		}
		visited[location] = true
		_, isKnown := known[location]
		if err := safeSkillLocation(location, root); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				warn(location, err)
			}
			progress(location, false)
			return ctx.Err()
		}
		entries, err := os.ReadDir(location)
		if err != nil {
			warn(location, err)
			progress(location, false)
			return ctx.Err()
		}
		skills := []DiscoveredSkill{}
		names := map[string]bool{}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			path := filepath.Join(location, entry.Name())
			inspection, err := artifacts.Inspect(ctx, path)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				warn(path, err)
				progress(path, false)
				continue
			}
			if names[inspection.Name] {
				warn(path, newError(ErrSkillNameConflict, "duplicate Skill name in native directory", inspection.Name))
				progress(path, false)
				continue
			}
			names[inspection.Name] = true
			skills = append(skills, DiscoveredSkill{Path: path, Name: inspection.Name, Description: inspection.Description, ContentHash: inspection.ContentHash, Files: inspection.Files})
			progress(path, false)
		}
		if len(skills) > 0 {
			if isKnown {
				imports = append(imports, skills...)
			} else {
				id, err := s.idGenerator("candidate_")
				if err != nil {
					return err
				}
				pending = append(pending, PendingTargetCandidate{ID: id, Path: root, Capabilities: targetCapabilities(ManagedTarget{Kind: TargetDirectory, Path: root}), Skills: skills})
			}
		}
		progress(location, false)
		return ctx.Err()
	}
	for _, target := range doc.Config.Targets {
		include := target.Kind == TargetUser && request.IncludeUser || target.Kind == TargetSystem && request.IncludeSystem || target.Kind == TargetDirectory && selected[target.ID]
		if !include {
			continue
		}
		root := ""
		if target.Kind == TargetDirectory {
			root = target.Path
			if !targetCapabilities(target).Available {
				warn(root, newError(ErrTargetUnavailable, "managed target directory is unavailable", root))
				progress(root, false)
				continue
			}
		}
		for _, location := range s.nativeSkillDirectories(target) {
			if err := scan(location, root); err != nil {
				return fail(err)
			}
		}
	}
	for id := range selected {
		found := false
		for _, target := range doc.Config.Targets {
			if target.ID == id {
				found = true
				break
			}
		}
		if !found {
			warn(id, newError(ErrTargetNotFound, "managed target not found", id))
		}
	}
	depth := request.MaxDepth
	if depth == 0 {
		depth = 3
	}
	if depth < 1 {
		depth = 1
	}
	if depth > 6 {
		depth = 6
	}
	for _, raw := range request.Roots {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		selected, err := canonicalPathWithoutIO(raw)
		if err != nil {
			warn(raw, err)
			progress(raw, false)
			continue
		}
		// Detect fixed native components before resolving links. Only the selected
		// containing target root may be resolved, as with target registration.
		if filepath.Base(selected) == "skills" && filepath.Base(filepath.Dir(selected)) == ".agents" {
			root, err := CanonicalRulePath(filepath.Dir(filepath.Dir(selected)))
			if err != nil {
				warn(raw, err)
				progress(raw, false)
				continue
			}
			if err := scan(filepath.Join(root, ".agents", "skills"), root); err != nil {
				return fail(err)
			}
			continue
		}
		root, err := CanonicalRulePath(raw)
		if err != nil {
			warn(raw, err)
			progress(raw, false)
			continue
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				warn(path, walkErr)
				progress(path, false)
				if entry != nil && entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.IsDir() {
				return nil
			} // WalkDir never traverses descendant symlinks.
			if path != root && ignoredSkillScanDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			level := 0
			if relative != "." {
				level = len(strings.Split(relative, string(filepath.Separator)))
			}
			if level > depth {
				return filepath.SkipDir
			}
			if err := scan(filepath.Join(path, ".agents", "skills"), path); err != nil {
				return err
			}
			if level == depth {
				return filepath.SkipDir
			}
			return nil
		})
		if err != nil {
			return fail(err)
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if len(imports) > 0 {
		created := []SkillResource{}
		rejected := []SkillResource{}
		_, err = s.store.Update(ctx, request.Revision, func(cfg *Config) error {
			for _, skill := range imports {
				if err := safeSkillLocation(filepath.Dir(skill.Path), ""); err != nil {
					warn(skill.Path, err)
					continue
				}
				resource, added, err := artifacts.Import(ctx, skill.Path, cfg.Resources.Skills)
				if added {
					created = append(created, resource)
				}
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					warn(skill.Path, err)
					continue
				}
				if !sameDiscoveredSkill(skill, resource) {
					warn(skill.Path, newError(ErrInvalidSkill, "Skill changed during scan", skill.Path))
					if added {
						rejected = append(rejected, resource)
					}
					continue
				}
				if added {
					cfg.Resources.Skills = append(cfg.Resources.Skills, resource)
					result.Imported = append(result.Imported, resource)
				} else if !containsSkillResource(result.Existing, resource.ID) && !containsSkillResource(result.Imported, resource.ID) {
					result.Existing = append(result.Existing, resource)
				}
			}
			return ctx.Err()
		})
		if err != nil {
			s.cleanupScanArtifacts(created)
			return fail(err)
		}
		s.cleanupScanArtifacts(rejected)
	}
	if err := ctx.Err(); err != nil && len(imports) == 0 {
		return fail(err)
	}
	s.pendingCandidatesMu.Lock()
	if s.pendingCandidates == nil {
		s.pendingCandidates = map[string]PendingTargetCandidate{}
	}
	for _, candidate := range pending {
		s.pendingCandidates[candidate.ID] = clonePendingCandidate(candidate)
	}
	s.pendingCandidatesMu.Unlock()
	result.Candidates = pending
	progress("", true)
	return result, nil
}

func nativeSkillDirectory(target ManagedTarget) string {
	if target.Kind == TargetDirectory {
		return filepath.Join(target.Path, ".agents", "skills")
	}
	return target.Path
}

func (s *Service) nativeSkillDirectories(target ManagedTarget) []string {
	if target.Kind == TargetUser {
		return s.store.targetPaths.normalizedUserSkillSources()
	}
	return []string{nativeSkillDirectory(target)}
}

// The selected root may have been normalized once, but discovery never follows
// .agents or skills directory links. Only a direct Skill child may be linked.
func safeSkillLocation(location, root string) error {
	paths := []string{location}
	if root == "" && filepath.Base(filepath.Dir(location)) == ".agents" {
		root = filepath.Dir(filepath.Dir(location))
	}
	if root != "" {
		paths = []string{root, filepath.Join(root, ".agents"), location}
	}
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return newError(ErrSkillLinkUnsafe, "Skill location requires an unlinked directory", path)
		}
	}
	return nil
}

func ignoredSkillScanDirectory(name string) bool {
	if ignoredDiscoveryDirectory(name) {
		return true
	}
	switch name {
	case ".agents", "build", "dist", "target", ".next", ".nuxt", ".venv", "venv", "__pycache__":
		return true
	}
	return false
}

func skillScanIssue(path string, err error) Issue {
	issue := Issue{Code: ErrScanWarning, Message: "unable to inspect Skill location", Path: path, Detail: err.Error()}
	var typed *Error
	if errors.As(err, &typed) {
		issue.Code = typed.Code
		issue.Message = typed.Message
	}
	return issue
}

func sameDiscoveredSkill(skill DiscoveredSkill, resource SkillResource) bool {
	return skill.Name == resource.Name && skill.ContentHash == resource.ContentHash
}
func containsSkillResource(resources []SkillResource, id string) bool {
	for _, resource := range resources {
		if resource.ID == id {
			return true
		}
	}
	return false
}
func clonePendingCandidate(candidate PendingTargetCandidate) PendingTargetCandidate {
	candidate.Skills = append([]DiscoveredSkill{}, candidate.Skills...)
	for i := range candidate.Skills {
		candidate.Skills[i].Files = append([]string{}, candidate.Skills[i].Files...)
	}
	return candidate
}

func (s *Service) AcceptTargetCandidate(ctx context.Context, request AcceptTargetCandidateRequest) (Document, error) {
	if err := ctx.Err(); err != nil {
		return Document{}, err
	}
	s.pendingCandidatesMu.Lock()
	candidate, ok := s.pendingCandidates[request.CandidateID]
	s.pendingCandidatesMu.Unlock()
	if !ok {
		return Document{}, newError(ErrTargetNotFound, "pending target candidate not found", request.CandidateID)
	}
	selected := make([]DiscoveredSkill, 0, len(request.SkillPaths))
	seen := map[string]bool{}
	for _, path := range request.SkillPaths {
		if seen[path] {
			return Document{}, newError(ErrDuplicateSkill, "duplicate selected Skill path", path)
		}
		seen[path] = true
		found := false
		for _, skill := range candidate.Skills {
			if skill.Path == path {
				selected = append(selected, skill)
				found = true
				break
			}
		}
		if !found {
			return Document{}, newError(ErrInvalidSkill, "Skill path is not in pending candidate", path)
		}
	}
	artifacts := NewSkillArtifactStore(s.store.paths)
	created := []SkillResource{}
	doc, err := s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		path, err := CanonicalRulePath(candidate.Path)
		if err != nil || path != candidate.Path {
			return newError(ErrTargetUnavailable, "pending target directory changed", candidate.Path)
		}
		if err := safeSkillLocation(filepath.Join(path, ".agents", "skills"), path); err != nil {
			return err
		}
		for _, target := range cfg.Targets {
			if target.Path == path {
				return newError(ErrDuplicateTarget, "managed target path already registered", target.ID)
			}
		}
		for _, skill := range selected {
			inspection, err := artifacts.Inspect(ctx, skill.Path)
			if err != nil {
				return err
			}
			if inspection.Name != skill.Name || inspection.ContentHash != skill.ContentHash {
				return newError(ErrInvalidSkill, "pending Skill changed; scan again", skill.Path)
			}
			resource, added, err := artifacts.Import(ctx, skill.Path, cfg.Resources.Skills)
			if added {
				created = append(created, resource)
			}
			if err != nil {
				return err
			}
			if !sameDiscoveredSkill(skill, resource) {
				return newError(ErrInvalidSkill, "pending Skill changed during import", skill.Path)
			}
			if added {
				cfg.Resources.Skills = append(cfg.Resources.Skills, resource)
			}
		}
		id, err := s.idGenerator("target_")
		if err != nil {
			return err
		}
		cfg.Targets = append(cfg.Targets, ManagedTarget{ID: id, Kind: TargetDirectory, Path: path, Name: request.Name, CreatedAt: s.now().UTC().Format(time.RFC3339Nano)})
		return ctx.Err()
	})
	if err != nil {
		s.cleanupScanArtifacts(created)
		return Document{}, err
	}
	s.pendingCandidatesMu.Lock()
	delete(s.pendingCandidates, request.CandidateID)
	s.pendingCandidatesMu.Unlock()
	return doc, nil
}

// A write can report a directory-sync failure after metadata was renamed. In
// that case preserve published artifacts; cleanup must never break references.
func (s *Service) cleanupScanArtifacts(created []SkillResource) {
	if len(created) == 0 {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = withFileLock(cleanupCtx, s.store.paths.ConfigLock, func() error {
		doc, err := s.store.loadUnlocked()
		if err != nil {
			return err
		}
		for _, resource := range created {
			if !containsSkillResource(doc.Config.Resources.Skills, resource.ID) {
				_ = os.RemoveAll(filepath.Join(s.store.paths.Skills, resource.ID))
			}
		}
		return syncDirectory(s.store.paths.Skills)
	})
}
