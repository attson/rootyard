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
	sources      map[string]projectSkillSource
}

type ResourceScanResult struct {
	MCPImported   []MCPServer              `json:"mcpImported"`
	MCPExisting   []MCPServer              `json:"mcpExisting"`
	MCPWarnings   []Issue                  `json:"mcpWarnings"`
	Imported      []SkillResource          `json:"imported"`
	Existing      []SkillResource          `json:"existing"`
	Candidates    []PendingTargetCandidate `json:"candidates"`
	SkillPackages []SkillPackage           `json:"skillPackages"`
	Warnings      []Issue                  `json:"warnings"`
	Canceled      bool                     `json:"canceled"`
}

type AcceptTargetCandidateRequest struct {
	Revision    string   `json:"revision"`
	CandidateID string   `json:"candidateId"`
	Name        string   `json:"name,omitempty"`
	SkillPaths  []string `json:"skillPaths"`
}

// ScanResources reads native Skills and MCP without changing directory-rule scan state.
// Discovered repositories and native configuration directories are registered
// with resource publication; Skills from unknown locations remain pending imports.
func (s *Service) ScanResources(ctx context.Context, request ResourceScanRequest, emit func(ScanProgress)) (ResourceScanResult, error) {
	result := ResourceScanResult{Imported: []SkillResource{}, Existing: []SkillResource{}, Candidates: []PendingTargetCandidate{}, SkillPackages: []SkillPackage{}, Warnings: []Issue{}}
	result.MCPImported, result.MCPExisting, result.MCPWarnings = []MCPServer{}, []MCPServer{}, []Issue{}
	mcpScan := mcpResourceScan{service: s, result: &result, visited: map[string]bool{}}
	fail := func(err error) (ResourceScanResult, error) {
		result.Canceled = errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
		result.Imported = []SkillResource{}
		result.Existing = []SkillResource{}
		result.Candidates = []PendingTargetCandidate{}
		result.SkillPackages = []SkillPackage{}
		result.MCPImported, result.MCPExisting = []MCPServer{}, []MCPServer{}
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
	directoryTargets := make(map[string]ManagedTarget, len(doc.Config.Targets))
	projectPaths := projectSkillDiscoveryPaths(doc.Config)
	selected := make(map[string]bool, len(request.TargetIDs))
	for _, id := range request.TargetIDs {
		selected[id] = true
	}
	for _, target := range doc.Config.Targets {
		if target.Kind == TargetDirectory {
			directoryTargets[target.Path] = target
			continue
		}
		for _, location := range s.nativeSkillDirectories(target) {
			known[location] = target
		}
	}
	visited := map[string]bool{}
	imports := []DiscoveredSkill{}
	pending := []PendingTargetCandidate{}
	pendingByRoot := map[string]int{}
	scopePaths := []string{}
	recognizedPackages := []recognizedSkillPackage{}
	userSkillPaths := map[string][]string{}
	resourcesByPath := map[string]SkillResource{}
	discoveredByLocation := map[string][]DiscoveredSkill{}
	projectSources := map[string]projectSkillSource{}
	codexSkillSource := s.configuredCodexSkillSource()
	progress := func(path string, done bool) {
		emitScanProgress(emit, "", path, len(visited)+len(mcpScan.visited), len(result.Warnings)+len(result.MCPWarnings), done)
	}
	warn := func(path string, err error) { result.Warnings = append(result.Warnings, skillScanIssue(path, err)) }
	scan := func(location, root string, userScope bool, source *projectSkillSource) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		requestedLocation := location
		if source != nil {
			requestedLocation = filepath.Join(source.Root, filepath.FromSlash(source.Relative))
			resolved, err := resolveProjectSkillLocation(source.Root, source.Relative)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					warn(requestedLocation, err)
				}
				progress(requestedLocation, false)
				return ctx.Err()
			}
			source.Location = resolved
			location = resolved
		}
		if visited[location] {
			return nil
		}
		visited[location] = true
		knownTarget, isKnown := known[location]
		if target, ok := directoryTargets[root]; root != "" && ok {
			knownTarget, isKnown = target, true
		}
		if source == nil {
			if err := safeSkillLocation(location, root); err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					warn(location, err)
				}
				progress(location, false)
				return ctx.Err()
			}
		}
		entries, err := os.ReadDir(location)
		if err != nil {
			warn(location, err)
			progress(location, false)
			return ctx.Err()
		}
		if root != "" && (!isKnown || knownTarget.Kind == TargetDirectory) {
			scopePaths = append(scopePaths, root)
		}
		skills := []DiscoveredSkill{}
		names := map[string]bool{}
		type candidate struct {
			path          string
			systemPackage bool
		}
		candidates := make([]candidate, 0, len(entries))
		systemContainer := false
		for _, entry := range entries {
			path := filepath.Join(location, entry.Name())
			if userScope && location == codexSkillSource && entry.Name() == ".system" && markedCodexSystemSkillContainer(path, entry) {
				children, err := os.ReadDir(path)
				if err != nil {
					warn(path, err)
					progress(path, false)
					continue
				}
				systemContainer = true
				for _, child := range children {
					if child.Name() == ".codex-system-skills.marker" {
						continue
					}
					candidates = append(candidates, candidate{path: filepath.Join(path, child.Name()), systemPackage: true})
				}
				continue
			}
			candidates = append(candidates, candidate{path: path})
		}
		systemMembers := []recognizedSkillPackageMember{}
		for _, candidate := range candidates {
			if err := ctx.Err(); err != nil {
				return err
			}
			inspection, err := artifacts.Inspect(ctx, candidate.path)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				warn(candidate.path, err)
				progress(candidate.path, false)
				continue
			}
			if names[inspection.Name] {
				warn(candidate.path, newError(ErrSkillNameConflict, "duplicate Skill name in native directory", inspection.Name))
				progress(candidate.path, false)
				continue
			}
			names[inspection.Name] = true
			discovered := DiscoveredSkill{Path: candidate.path, Name: inspection.Name, Description: inspection.Description, ContentHash: inspection.ContentHash, Files: inspection.Files}
			skills = append(skills, discovered)
			if source != nil {
				projectSources[candidate.path] = *source
			}
			if userScope {
				userSkillPaths[inspection.Name] = append(userSkillPaths[inspection.Name], candidate.path)
			}
			if candidate.systemPackage {
				systemMembers = append(systemMembers, recognizedSkillPackageMember{Name: inspection.Name, Path: candidate.path})
			}
			progress(candidate.path, false)
		}
		discoveredByLocation[location] = append([]DiscoveredSkill(nil), skills...)
		if systemContainer {
			recognizedPackages = append(recognizedPackages, recognizedSkillPackage{
				ID:      stableSkillPackageID("codex:system"),
				Name:    "Codex Built-in Skills",
				Source:  "codex:system",
				Members: systemMembers,
			})
		}
		if len(skills) > 0 {
			if isKnown && !knownTarget.PendingSkillImport {
				imports = append(imports, skills...)
			} else {
				index, exists := pendingByRoot[root]
				if !exists {
					id, err := s.idGenerator("candidate_")
					if err != nil {
						return err
					}
					index = len(pending)
					pendingByRoot[root] = index
					pending = append(pending, PendingTargetCandidate{ID: id, Path: root, Capabilities: targetCapabilities(ManagedTarget{Kind: TargetDirectory, Path: root}), Skills: []DiscoveredSkill{}, sources: map[string]projectSkillSource{}})
				}
				pending[index].Skills = append(pending[index].Skills, skills...)
				for _, skill := range skills {
					if source, ok := projectSources[skill.Path]; ok {
						pending[index].sources[skill.Path] = source
					}
				}
			}
		}
		progress(location, false)
		return ctx.Err()
	}
	scanProject := func(root string) error {
		for _, relative := range projectPaths {
			source := &projectSkillSource{Root: root, Relative: relative}
			if err := scan("", root, false, source); err != nil {
				return err
			}
		}
		return ctx.Err()
	}
	for _, target := range doc.Config.Targets {
		systemDirectoryExists := false
		if target.Kind == TargetSystem {
			if info, err := os.Stat(target.Path); err == nil {
				systemDirectoryExists = info.IsDir()
			}
		}
		include := target.Kind == TargetUser && request.IncludeUser || target.Kind == TargetSystem && systemDirectoryExists || target.Kind == TargetDirectory && selected[target.ID]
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
		if err := mcpScan.inspect(ctx, target, progress); err != nil {
			return fail(err)
		}
		if target.Kind == TargetDirectory {
			if err := scanProject(root); err != nil {
				return fail(err)
			}
			continue
		}
		for _, location := range s.nativeSkillDirectories(target) {
			if err := scan(location, root, target.Kind == TargetUser, nil); err != nil {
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
	if request.IncludeUser {
		plugins, issues := discoverCodexPluginSources(ctx, s.store.targetPaths.UserCodex)
		result.Warnings = append(result.Warnings, issues...)
		for _, plugin := range plugins {
			known[plugin.skillRoot] = ManagedTarget{ID: UserTargetID, Kind: TargetUser, Path: s.store.targetPaths.UserSkills}
			if err := scan(plugin.skillRoot, "", false, nil); err != nil {
				return fail(err)
			}
			for _, skill := range discoveredByLocation[plugin.skillRoot] {
				plugin.packageInfo.Members = append(plugin.packageInfo.Members, recognizedSkillPackageMember{Name: skill.Name, Path: skill.Path})
			}
			if len(plugin.packageInfo.Members) > 0 {
				recognizedPackages = append(recognizedPackages, plugin.packageInfo)
			}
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
		// Match configured discovery suffixes before resolving links. Only the
		// containing project root may be resolved, as with target registration.
		if containingRoot, direct := selectedProjectRootForDiscoveryPath(selected, projectPaths); direct {
			root, err := CanonicalRulePath(containingRoot)
			if err != nil {
				warn(raw, err)
				progress(raw, false)
				continue
			}
			if err := scanProject(root); err != nil {
				return fail(err)
			}
			if err := mcpScan.inspect(ctx, ManagedTarget{ID: "scan", Kind: TargetDirectory, Path: root}, progress); err != nil {
				return fail(err)
			}
			if hasGitMarker(root) {
				scopePaths = append(scopePaths, root)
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
			if hasGitMarker(path) {
				scopePaths = append(scopePaths, path)
			}
			if err := mcpScan.inspect(ctx, ManagedTarget{ID: "scan", Kind: TargetDirectory, Path: path}, progress); err != nil {
				return err
			}
			if err := scanProject(path); err != nil {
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
	if request.IncludeUser && s.skillPackageCatalog != nil {
		packages, issues := s.skillPackageCatalog(ctx)
		result.Warnings = append(result.Warnings, issues...)
		recognizedPackages = append(recognizedPackages, packages...)
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
	}
	scopePaths = append(scopePaths, mcpScan.paths...)
	if len(imports) > 0 || len(recognizedPackages) > 0 || len(mcpScan.servers) > 0 || len(scopePaths) > 0 {
		created := []SkillResource{}
		rejected := []SkillResource{}
		_, err = s.store.Update(ctx, request.Revision, func(cfg *Config) error {
			if err := s.registerScanPaths(ctx, cfg, scopePaths); err != nil {
				return err
			}
			if err := mcpScan.publish(ctx, cfg); err != nil {
				return err
			}
			for _, skill := range imports {
				if source, ok := projectSources[skill.Path]; ok {
					location, resolveErr := resolveProjectSkillLocation(source.Root, source.Relative)
					if resolveErr != nil || location != source.Location {
						if resolveErr == nil {
							resolveErr = newError(ErrInvalidSkill, "Skill discovery location changed during scan", source.Location)
						}
						warn(skill.Path, resolveErr)
						continue
					}
				} else if err := safeSkillLocation(filepath.Dir(skill.Path), ""); err != nil {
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
				resourcesByPath[skill.Path] = resource
				if added {
					cfg.Resources.Skills = append(cfg.Resources.Skills, resource)
					result.Imported = append(result.Imported, resource)
				} else if !containsSkillResource(result.Existing, resource.ID) && !containsSkillResource(result.Imported, resource.ID) {
					result.Existing = append(result.Existing, resource)
				}
			}

			replacedIDs := make(map[string]bool, len(recognizedPackages))
			replacedSources := make(map[string]bool, len(recognizedPackages))
			for _, recognized := range recognizedPackages {
				replacedIDs[recognized.ID] = true
				replacedSources[recognized.Source] = true
			}
			claimed := map[string]string{}
			for _, existing := range cfg.Resources.SkillPackages {
				if replacedIDs[existing.ID] || replacedSources[existing.Source] {
					continue
				}
				for _, member := range existing.Members {
					if member.SkillID != "" {
						claimed[member.SkillID] = existing.ID
					}
				}
			}
			for _, recognized := range recognizedPackages {
				mapped := SkillPackage{
					ID:      recognized.ID,
					Name:    recognized.Name,
					Source:  recognized.Source,
					Version: recognized.Version,
					Members: make([]SkillPackageMember, 0, len(recognized.Members)),
				}
				for _, expected := range recognized.Members {
					member := SkillPackageMember{Name: expected.Name}
					resource, found := resourcesByPath[expected.Path]
					if expected.Path == "" {
						for _, path := range userSkillPaths[expected.Name] {
							if resource, found = resourcesByPath[path]; found {
								break
							}
						}
					}
					if found {
						if owner, exists := claimed[resource.ID]; exists {
							result.Warnings = append(result.Warnings, Issue{
								Code:    ErrScanWarning,
								Message: "Skill Package member conflicts with another package",
								Detail:  owner + " and " + recognized.ID + ": " + resource.Name,
							})
						} else {
							member.SkillID = resource.ID
							claimed[resource.ID] = recognized.ID
						}
					}
					mapped.Members = append(mapped.Members, member)
				}
				cfg.Resources.SkillPackages = upsertSkillPackage(cfg.Resources.SkillPackages, mapped)
				result.SkillPackages = append(result.SkillPackages, mapped)
			}
			return ctx.Err()
		})
		if err != nil {
			s.cleanupScanArtifacts(created)
			return fail(err)
		}
		s.cleanupScanArtifacts(rejected)
	}
	if err := ctx.Err(); err != nil {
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

func (s *Service) configuredCodexSkillSource() string {
	for _, source := range s.store.targetPaths.normalizedUserSkillSources() {
		if filepath.Base(source) == "skills" && filepath.Base(filepath.Dir(source)) == ".codex" {
			return source
		}
	}
	return ""
}

func markedCodexSystemSkillContainer(path string, entry fs.DirEntry) bool {
	if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
		return false
	}
	marker, err := os.Lstat(filepath.Join(path, ".codex-system-skills.marker"))
	return err == nil && marker.Mode().IsRegular() && marker.Mode()&os.ModeSymlink == 0
}

func upsertSkillPackage(packages []SkillPackage, replacement SkillPackage) []SkillPackage {
	for index := range packages {
		if packages[index].ID == replacement.ID || packages[index].Source == replacement.Source {
			packages[index] = replacement
			return packages
		}
	}
	return append(packages, replacement)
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
	sources := candidate.sources
	candidate.sources = make(map[string]projectSkillSource, len(sources))
	for path, source := range sources {
		candidate.sources[path] = source
	}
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
		registered := false
		for index, target := range cfg.Targets {
			if target.Path == path {
				if target.Kind != TargetDirectory {
					return newError(ErrDuplicateTarget, "managed target path already registered", target.ID)
				}
				registered = true
				cfg.Targets[index].PendingSkillImport = false
				break
			}
		}
		for _, skill := range selected {
			source, ok := candidate.sources[skill.Path]
			if !ok {
				return newError(ErrInvalidSkill, "pending Skill source is unavailable", skill.Path)
			}
			location, err := resolveProjectSkillLocation(source.Root, source.Relative)
			if err != nil || location != source.Location {
				if err == nil {
					err = newError(ErrInvalidSkill, "pending Skill location changed; scan again", skill.Path)
				}
				return err
			}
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
		if !registered {
			id, err := s.idGenerator("target_")
			if err != nil {
				return err
			}
			cfg.Targets = append(cfg.Targets, ManagedTarget{ID: id, Kind: TargetDirectory, Path: path, Name: request.Name, CreatedAt: s.now().UTC().Format(time.RFC3339Nano)})
		}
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
