package gitadapter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"rootyard/internal/projectenv"
)

func (a *Adapter) Inspect(ctx context.Context, target projectenv.Target) (projectenv.Snapshot, error) {
	data, err := os.ReadFile(target.ConfigPath)
	if err != nil {
		return projectenv.Snapshot{}, &projectenv.Error{Code: projectenv.ErrInvalidGitConfig, Message: "read Git configuration", Detail: err.Error(), Cause: err}
	}
	sum := sha256.Sum256(data)
	snapshot := projectenv.Snapshot{
		Target:      target,
		Values:      make(map[string][]projectenv.OriginValue, len(projectenv.SupportedGitKeys)),
		Fingerprint: hex.EncodeToString(sum[:]),
		Issues:      []projectenv.Issue{},
	}
	stdout, stderr, runErr := a.runner.Run(ctx, target.WorktreePath, "config", "--local", "--includes", "--show-origin", "--null", "--list")
	if runErr != nil {
		return projectenv.Snapshot{}, &projectenv.Error{Code: projectenv.ErrInvalidGitConfig, Message: "inspect Git configuration", Detail: strings.TrimSpace(stderr), Cause: runErr}
	}
	snapshot.Values = parseGitList(stdout, target, true)
	for _, key := range projectenv.SupportedGitKeys {
		for _, value := range snapshot.Values[key] {
			if !value.MainConfig {
				snapshot.Issues = append(snapshot.Issues, externalOriginIssue(target, key, value.Origin))
				break
			}
		}
	}
	return snapshot, nil
}

// InspectCurrent reads the effective Git configuration, including global and
// included values, solely for the repository's current configuration view.
func (a *Adapter) InspectCurrent(ctx context.Context, target projectenv.Target) (projectenv.Snapshot, error) {
	snapshot := projectenv.Snapshot{Target: target, Values: map[string][]projectenv.OriginValue{}, Issues: []projectenv.Issue{}}
	stdout, stderr, err := a.runner.Run(ctx, target.WorktreePath, "config", "--includes", "--show-origin", "--null", "--list")
	if err != nil {
		return projectenv.Snapshot{}, &projectenv.Error{Code: projectenv.ErrInvalidGitConfig, Message: "inspect current Git configuration", Detail: strings.TrimSpace(stderr), Cause: err}
	}
	snapshot.Values = parseGitList(stdout, target, true)
	return snapshot, nil
}

func canonicalOriginPath(base, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(abs)
}

func samePath(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	if leftErr == nil && rightErr == nil {
		return os.SameFile(leftInfo, rightInfo)
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

// --null --list uses key\nvalue\0; --show-origin prefixes origin\0.
func parseGitList(output string, target projectenv.Target, origins bool) map[string][]projectenv.OriginValue {
	values := map[string][]projectenv.OriginValue{}
	records := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	for i := 0; i < len(records); i++ {
		origin := target.ConfigPath
		if origins {
			origin = canonicalOriginPath(target.WorktreePath, strings.TrimPrefix(records[i], "file:"))
			i++
			if i >= len(records) {
				break
			}
		}
		key, value, _ := strings.Cut(records[i], "\n")
		if key == "" {
			continue
		}
		key = canonicalGitKey(key)
		values[key] = append(values[key], projectenv.OriginValue{Value: value, Origin: origin, MainConfig: samePath(origin, target.ConfigPath)})
	}
	return values
}

func canonicalGitKey(key string) string {
	// Git folds section and variable case while preserving subsection case.
	first, last := strings.IndexByte(key, '.'), strings.LastIndexByte(key, '.')
	if first < 0 {
		return key
	}
	key = strings.ToLower(key[:first]) + key[first:last+1] + strings.ToLower(key[last+1:])
	for _, builtin := range projectenv.SupportedGitKeys {
		if strings.EqualFold(key, builtin) {
			return builtin
		}
	}
	return key
}

func externalOriginIssue(target projectenv.Target, key, origin string) projectenv.Issue {
	return projectenv.Issue{Code: projectenv.ErrExternalLocalOrigin, Message: "managed Git value originates from an included local file", Detail: origin, Path: target.WorktreePath, Key: key, Blocking: true}
}
