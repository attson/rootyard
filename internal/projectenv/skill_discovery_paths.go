package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var builtInProjectSkillDiscoveryPaths = []string{".agents/skills", ".claude/skills"}

type SkillDiscoveryPathsView struct {
	Revision     string   `json:"revision"`
	BuiltInPaths []string `json:"builtInPaths"`
	CustomPaths  []string `json:"customPaths"`
}

type SaveSkillDiscoveryPathsRequest struct {
	Revision string   `json:"revision"`
	Paths    []string `json:"paths"`
}

func (s *Service) GetSkillDiscoveryPaths(ctx context.Context) (SkillDiscoveryPathsView, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return SkillDiscoveryPathsView{}, err
	}
	return skillDiscoveryPathsView(doc), nil
}

func (s *Service) SaveSkillDiscoveryPaths(ctx context.Context, request SaveSkillDiscoveryPathsRequest) (Document, error) {
	paths, err := normalizeSkillDiscoveryPaths(request.Paths)
	if err != nil {
		return Document{}, err
	}
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		cfg.SkillDiscoveryPaths = paths
		return nil
	})
}

func skillDiscoveryPathsView(doc Document) SkillDiscoveryPathsView {
	return SkillDiscoveryPathsView{
		Revision:     doc.Revision,
		BuiltInPaths: append([]string{}, builtInProjectSkillDiscoveryPaths...),
		CustomPaths:  append([]string{}, doc.Config.SkillDiscoveryPaths...),
	}
}

func projectSkillDiscoveryPaths(cfg Config) []string {
	paths := make([]string, 0, len(builtInProjectSkillDiscoveryPaths)+len(cfg.SkillDiscoveryPaths))
	paths = append(paths, builtInProjectSkillDiscoveryPaths...)
	paths = append(paths, cfg.SkillDiscoveryPaths...)
	return paths
}

func normalizeSkillDiscoveryPaths(paths []string) ([]string, error) {
	normalized := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths)+len(builtInProjectSkillDiscoveryPaths))
	for _, path := range builtInProjectSkillDiscoveryPaths {
		seen[path] = true
	}
	for _, raw := range paths {
		path, err := normalizeSkillDiscoveryPath(raw)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			return nil, newError(ErrInvalidEnvironment, "duplicate Skill discovery path", path)
		}
		seen[path] = true
		normalized = append(normalized, path)
	}
	return normalized, nil
}

func validateSkillDiscoveryPaths(paths []string) error {
	normalized, err := normalizeSkillDiscoveryPaths(paths)
	if err != nil {
		return err
	}
	for index := range normalized {
		if normalized[index] != paths[index] {
			return newError(ErrInvalidEnvironment, "Skill discovery path is not normalized", paths[index])
		}
	}
	return nil
}

func normalizeSkillDiscoveryPath(raw string) (string, error) {
	value := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	if value == "" || value == "." || strings.HasPrefix(value, "/") || hasWindowsVolumePrefix(value) || strings.ContainsRune(value, 0) {
		return "", newError(ErrInvalidEnvironment, "Skill discovery path must be project-relative", raw)
	}
	if strings.ContainsAny(value, "*?[]{}") {
		return "", newError(ErrInvalidEnvironment, "Skill discovery path cannot contain glob patterns", raw)
	}
	parts := strings.Split(value, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", newError(ErrInvalidEnvironment, "Skill discovery path contains an unsafe segment", raw)
		}
	}
	return strings.Join(parts, "/"), nil
}

func hasWindowsVolumePrefix(value string) bool {
	if len(value) < 2 || value[1] != ':' {
		return false
	}
	first := value[0]
	return first >= 'A' && first <= 'Z' || first >= 'a' && first <= 'z'
}

type projectSkillSource struct {
	Root     string
	Relative string
	Location string
}

func resolveProjectSkillLocation(root, relative string) (string, error) {
	return resolveProjectSkillLocationWithAlias(root, relative, true)
}

func resolveProjectSkillLocationWithAlias(root, relative string, allowAgentsAlias bool) (string, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", unsafeProjectSkillLocation(root)
	}
	current := root
	parts := strings.Split(relative, "/")
	for index, part := range parts {
		current = filepath.Join(current, filepath.FromSlash(part))
		info, err = os.Lstat(current)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if allowAgentsAlias && relative == ".agents/skills" && index == len(parts)-1 {
				target, readErr := os.Readlink(current)
				if readErr != nil {
					return "", readErr
				}
				if strings.ReplaceAll(target, `\`, "/") != "../.claude/skills" {
					return "", unsafeProjectSkillLocation(current)
				}
				return resolveProjectSkillLocationWithAlias(root, ".claude/skills", false)
			}
			return "", unsafeProjectSkillLocation(current)
		}
		if !info.IsDir() {
			return "", unsafeProjectSkillLocation(current)
		}
	}
	return filepath.Clean(current), nil
}

func unsafeProjectSkillLocation(path string) error {
	return newError(ErrSkillLinkUnsafe, "Skill location requires an unlinked project directory", path)
}

func selectedProjectRootForDiscoveryPath(selected string, paths []string) (string, bool) {
	best := ""
	bestParts := -1
	for _, relative := range paths {
		parts := strings.Split(relative, "/")
		root := selected
		for range parts {
			root = filepath.Dir(root)
		}
		if !sameProjectDiscoveryPath(filepath.Join(root, filepath.FromSlash(relative)), selected, runtime.GOOS == "windows") || len(parts) <= bestParts {
			continue
		}
		best = root
		bestParts = len(parts)
	}
	return best, bestParts >= 0
}

func sameProjectDiscoveryPath(left, right string, foldCase bool) bool {
	left, right = filepath.Clean(left), filepath.Clean(right)
	if foldCase {
		return strings.EqualFold(left, right)
	}
	return left == right
}
