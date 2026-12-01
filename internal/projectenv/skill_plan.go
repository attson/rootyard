package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type SkillOperation string

const (
	SkillUnchanged       SkillOperation = "unchanged"
	SkillAddLink         SkillOperation = "add_link"
	SkillReplaceLink     SkillOperation = "replace_link"
	SkillAddSnapshot     SkillOperation = "add_snapshot"
	SkillReplaceSnapshot SkillOperation = "replace_snapshot"
	SkillArchiveEntry    SkillOperation = "archive_entry"
)

type SkillChange struct {
	Name       string         `json:"name"`
	Path       string         `json:"path"`
	ResourceID string         `json:"resourceId"`
	LinkTarget string         `json:"linkTarget"`
	Operation  SkillOperation `json:"operation"`
}

type SkillPlan struct {
	NativePath  string        `json:"nativePath"`
	Fingerprint string        `json:"fingerprint"`
	DesiredIDs  []string      `json:"desiredIds"`
	Changes     []SkillChange `json:"changes"`
	Warnings    []Issue       `json:"warnings"`
	Blockers    []Issue       `json:"blockers"`
}

type nativeSkillEntry struct {
	name, linkTarget, contentHash string
}

func planSkills(ctx context.Context, paths Paths, target ManagedTarget, resources []SkillResource, ids []string, managed bool, authorities ...installedSystemAuthority) (SkillPlan, error) {
	plan := SkillPlan{NativePath: target.Path, DesiredIDs: []string{}, Changes: []SkillChange{}, Warnings: []Issue{}, Blockers: []Issue{}}
	if target.Kind == TargetDirectory {
		plan.NativePath = filepath.Join(target.Path, ".agents", "skills")
	}
	if managed {
		plan.DesiredIDs = append(plan.DesiredIDs, ids...)
	}
	h := sha256.New()
	fingerprintPart(h, plan.NativePath)
	authority := installedSystemAuthority{}
	if len(authorities) > 0 {
		authority = authorities[0]
	}
	entries, err := inspectNativeSkills(ctx, paths, target, &plan, h, authority)
	if err != nil {
		return SkillPlan{}, err
	}
	plan.Fingerprint = hex.EncodeToString(h.Sum(nil))
	if !managed {
		return plan, nil
	}
	byID := make(map[string]SkillResource, len(resources))
	for _, resource := range resources {
		byID[resource.ID] = resource
	}
	desired := make(map[string]SkillResource, len(ids))
	for _, id := range ids {
		resource, ok := byID[id]
		if !ok {
			plan.Blockers = append(plan.Blockers, Issue{Code: ErrSkillNotFound, Message: "Skill resource not found", Detail: id, Blocking: true})
			continue
		}
		name := skillLinkName(resource.Name)
		if _, exists := desired[name]; exists {
			plan.Blockers = append(plan.Blockers, Issue{Code: ErrSkillNameConflict, Message: "selected Skill names collide on the filesystem", Detail: name, Blocking: true})
			continue
		}
		desired[name] = resource
	}
	names := make([]string, 0, len(desired))
	for name := range desired {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		resource := desired[name]
		linkTarget, err := skillPlanArtifact(ctx, paths, resource)
		fingerprintPart(h, []string{resource.ID, resource.ContentHash})
		if err != nil {
			fingerprintPart(h, []string{"artifact-unavailable", err.Error()})
			plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrSkillArtifactUnavailable, filepath.Join(paths.Skills, resource.ID), err))
			continue
		}
		operation := SkillAddLink
		if target.Kind == TargetSystem {
			operation = SkillAddSnapshot
		}
		for _, entry := range entries {
			if entry.name != name && skillLinkName(entry.name) == name {
				plan.Blockers = append(plan.Blockers, Issue{Code: ErrSkillNameConflict, Message: "native entry conflicts with selected Skill name", Path: filepath.Join(plan.NativePath, entry.name), Detail: name, Blocking: true})
			}
			if entry.name == name {
				operation = SkillReplaceLink
				if target.Kind == TargetSystem {
					operation = SkillReplaceSnapshot
					if entry.contentHash == resource.ContentHash {
						operation = SkillUnchanged
					}
				} else if sameSkillPlanPath(entry.linkTarget, linkTarget, runtime.GOOS == "windows") {
					operation = SkillUnchanged
				}
			}
		}
		plan.Changes = append(plan.Changes, SkillChange{Name: name, Path: filepath.Join(plan.NativePath, name), ResourceID: resource.ID, LinkTarget: linkTarget, Operation: operation})
	}
	for _, entry := range entries {
		if _, selected := desired[entry.name]; !selected {
			plan.Changes = append(plan.Changes, SkillChange{Name: entry.name, Path: filepath.Join(plan.NativePath, entry.name), LinkTarget: entry.linkTarget, Operation: SkillArchiveEntry})
		}
	}
	plan.Fingerprint = hex.EncodeToString(h.Sum(nil))
	return plan, nil
}

// Names are portable ASCII leaf names. Collisions are rejected rather than
// silently disambiguated, so a name always identifies the same native path.
func skillLinkName(name string) string {
	var result strings.Builder
	separator := false
	for _, ch := range strings.ToLower(name) {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '.' {
			if separator && result.Len() > 0 {
				result.WriteByte('-')
			}
			separator = false
			result.WriteRune(ch)
		} else {
			separator = true
		}
	}
	clean := strings.Trim(result.String(), ".-_")
	if clean == "" {
		clean = "skill"
	}
	if len(clean) > 100 {
		clean = strings.TrimRight(clean[:100], ".-_")
	}
	base := strings.Split(clean, ".")[0]
	if base == "con" || base == "prn" || base == "aux" || base == "nul" || (len(base) == 4 && (strings.HasPrefix(base, "com") || strings.HasPrefix(base, "lpt")) && base[3] >= '1' && base[3] <= '9') {
		clean = "skill-" + clean
	}
	return clean
}

func skillPlanArtifact(ctx context.Context, paths Paths, resource SkillResource) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !safeResourceRelativePath(resource.ID) || strings.Contains(resource.ID, "/") || resource.Artifact != "skills/"+resource.ID {
		return "", newError(ErrInvalidSkill, "unsafe Skill artifact path", resource.Artifact)
	}
	root, err := openSkillReadRoot(paths)
	if err != nil {
		return "", err
	}
	defer root.Close()
	artifact, err := openSkillChild(root, resource.ID, true)
	if err != nil {
		return "", err
	}
	defer artifact.Close()
	if _, err := verifyCanonicalSkillTree(ctx, artifact, resource); err != nil {
		return "", err
	}
	return filepath.Clean(artifact.Name()), nil
}

func inspectNativeSkills(ctx context.Context, paths Paths, target ManagedTarget, plan *SkillPlan, h hash.Hash, authority installedSystemAuthority) ([]nativeSkillEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inspectionPath := target.Path
	// macOS owns /etc -> /private/etc. Trust only that platform prefix for
	// the built-in system scope; native suffixes still use no-follow opens.
	// Durable directory roots and user .agents/skills are never canonicalized.
	if runtime.GOOS == "darwin" && target.Kind == TargetSystem && PathContains("/etc", inspectionPath) {
		prefix, err := filepath.EvalSymlinks("/etc")
		if err != nil {
			return nil, err
		}
		suffix, err := filepath.Rel("/etc", inspectionPath)
		if err != nil {
			return nil, err
		}
		inspectionPath = filepath.Join(prefix, suffix)
	}
	root, err := openSkillAbsoluteDir(inspectionPath)
	if target.Kind == TargetDirectory && err != nil {
		plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrTargetUnavailable, target.Path, err))
		fingerprintPart(h, []string{"target-unavailable", err.Error()})
		return nil, nil
	}
	if err == nil && target.Kind == TargetDirectory {
		for _, component := range []string{".agents", "skills"} {
			next, openErr := openSkillChild(root, component, true)
			_ = root.Close()
			root, err = next, openErr
			if err != nil {
				break
			}
		}
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fingerprintPart(h, "missing")
			return nil, nil
		}
		plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrSkillLinkUnsafe, plan.NativePath, err))
		fingerprintPart(h, []string{"unavailable", err.Error()})
		return nil, nil
	}
	defer root.Close()
	info, err := root.Stat()
	if err != nil {
		return nil, err
	}
	fingerprintPart(h, info.Mode().String())
	var security systemSecurityInspection
	if target.Kind == TargetSystem {
		security, err = inspectSystemSecurityPath(ctx, inspectionPath, inspectionPath, authority)
		if err == nil && (security.identity == nil || !os.SameFile(info, security.identity)) {
			err = newError(ErrStalePlan, "system root identity changed during planning", inspectionPath)
		}
		if err != nil {
			plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrSkillArchiveFailed, plan.NativePath, err))
			fingerprintPart(h, []string{"system-security-unavailable", err.Error()})
		} else {
			fingerprintPart(h, []string{"system-security", security.Fingerprint})
		}
	}
	entries, err := root.ReadDir(-1)
	if err != nil {
		plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrSkillArchiveFailed, plan.NativePath, err))
		fingerprintPart(h, err.Error())
		return nil, nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	result := make([]nativeSkillEntry, 0, len(entries))
	seen := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if previous, exists := seen[skillLinkName(name)]; exists {
			plan.Blockers = append(plan.Blockers, Issue{Code: ErrSkillNameConflict, Message: "native Skill names collide on the filesystem", Path: filepath.Join(plan.NativePath, name), Detail: previous, Blocking: true})
		}
		seen[skillLinkName(name)] = name
		link, err := fingerprintSkillEntry(ctx, paths, root, entry, name, filepath.Join(root.Name(), name), true, plan, h)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrSkillArchiveFailed, filepath.Join(plan.NativePath, name), err))
			fingerprintPart(h, err.Error())
		}
		native := nativeSkillEntry{name: name, linkTarget: link}
		if target.Kind == TargetSystem && entry.IsDir() && security.RootSafe && security.Safe[name] {
			if dir, err := openSkillChild(root, name, true); err == nil {
				if tree, err := readCanonicalSkillTree(ctx, dir); err == nil {
					native.contentHash = tree.inspection.ContentHash
				}
				dir.Close()
			}
		}
		result = append(result, native)
	}
	return result, nil
}

// Only held directory handles are used to read file bytes. No nested directory
// link is traversed, even if a directory is renamed during inspection.
func fingerprintSkillEntry(ctx context.Context, paths Paths, parent *os.File, entry os.DirEntry, relative, entryRoot string, top bool, plan *SkillPlan, h hash.Hash) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	info, err := entry.Info()
	if err != nil {
		return "", err
	}
	fingerprintPart(h, []any{relative, uint32(info.Mode())})
	if info.Mode()&os.ModeSymlink != 0 {
		raw, err := os.Readlink(filepath.Join(parent.Name(), entry.Name()))
		if err != nil {
			return "", err
		}
		fingerprintPart(h, raw)
		resolved := raw
		if !filepath.IsAbs(resolved) {
			resolved = parent.Name() + string(filepath.Separator) + resolved
		}
		resolved = filepath.Clean(resolved)
		// External links are allowed only to a direct immutable artifact. Links
		// inside a native directory may refer to files within that directory.
		allowed := PathContains(entryRoot, resolved)
		if top {
			artifactRoot, err := filepath.Abs(paths.Skills)
			if err != nil {
				return "", err
			}
			artifactRoot, err = canonicalResolutionPath(artifactRoot)
			if err != nil {
				return "", err
			}
			allowed = skillPlanArtifactLinkAllowed(artifactRoot, resolved, runtime.GOOS == "windows") || PathContains(parent.Name(), resolved)
		}
		if !allowed {
			return "", newError(ErrSkillLinkUnsafe, "native Skill link escapes allowed roots", raw)
		}
		linkedInfo, err := inspectNativeSkillLink(parent.Name(), raw)
		if err != nil {
			return "", skillError(ErrSkillLinkUnsafe, "resolve native Skill link", err)
		}
		if !top && !linkedInfo.Mode().IsRegular() {
			return "", newError(ErrSkillLinkUnsafe, "nested Skill link requires a regular file", raw)
		}
		return resolved, nil
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return "", newError(ErrSkillArchiveFailed, "native Skill entry is not archivable", relative)
	}
	file, err := openSkillChild(parent, entry.Name(), info.IsDir())
	if err != nil {
		return "", err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, current) || current.Mode() != info.Mode() {
		return "", newError(ErrSkillArchiveFailed, "native Skill entry changed during inspection", relative)
	}
	if info.IsDir() {
		children, err := file.ReadDir(-1)
		if err != nil {
			return "", err
		}
		sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
		for _, child := range children {
			if _, err := fingerprintSkillEntry(ctx, paths, file, child, filepath.Join(relative, child.Name()), entryRoot, false, plan, h); err != nil {
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				plan.Blockers = append(plan.Blockers, skillPlanIssue(ErrSkillArchiveFailed, filepath.Join(file.Name(), child.Name()), err))
				fingerprintPart(h, err.Error())
			}
		}
	} else {
		content := sha256.New()
		if _, err := io.Copy(content, file); err != nil {
			return "", err
		}
		fingerprintPart(h, hex.EncodeToString(content.Sum(nil)))
	}
	return "", nil
}

// Check raw components before reducing dots: missing/../artifact is broken,
// and alias/../artifact must not hide a traversed directory link. Held handles
// keep every open relative to an already checked directory on both platforms.
func inspectNativeSkillLink(parent, raw string) (os.FileInfo, error) {
	abs := raw
	if !filepath.IsAbs(abs) {
		abs = parent + string(filepath.Separator) + raw
	}
	volume := filepath.VolumeName(abs)
	root, err := openSkillAbsoluteDir(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	stack := []*os.File{root}
	defer func() {
		for _, file := range stack {
			_ = file.Close()
		}
	}()
	parts := strings.Split(filepath.ToSlash(strings.TrimPrefix(abs, volume)), "/")
	for i, component := range parts {
		switch component {
		case "", ".":
			continue
		case "..":
			if len(stack) > 1 {
				_ = stack[len(stack)-1].Close()
				stack = stack[:len(stack)-1]
			}
			continue
		}
		directory := i < len(parts)-1
		if !directory {
			info, err := os.Lstat(filepath.Join(stack[len(stack)-1].Name(), component))
			if err != nil {
				return nil, err
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				return nil, newError(ErrSkillLinkUnsafe, "native Skill link target is not a regular file or directory", raw)
			}
			directory = info.IsDir()
		}
		next, err := openSkillChild(stack[len(stack)-1], component, directory)
		if err != nil {
			return nil, err
		}
		stack = append(stack, next)
	}
	return stack[len(stack)-1].Stat()
}

func fingerprintPart(h hash.Hash, value any) { _ = json.NewEncoder(h).Encode(value) }

func sameSkillPlanPath(left, right string, foldCase bool) bool {
	if foldCase {
		left, right = strings.ToLower(left), strings.ToLower(right)
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

func skillPlanArtifactLinkAllowed(root, target string, foldCase bool) bool {
	return sameSkillPlanPath(filepath.Dir(target), root, foldCase)
}

func skillPlanIssue(code ErrorCode, path string, err error) Issue {
	issue := Issue{Code: code, Message: "unable to inspect native Skill state", Path: path, Detail: err.Error(), Blocking: true}
	var typed *Error
	if errors.As(err, &typed) {
		issue.Code = typed.Code
		issue.Message = typed.Message
		issue.Detail = typed.Detail
	}
	return issue
}
