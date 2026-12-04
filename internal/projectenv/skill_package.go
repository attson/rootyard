package projectenv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	larkSkillPackageSource         = "cli:lark-cli"
	larkSkillPackageLockLimit      = 1 << 20
	skillPackageCommandOutputLimit = 1 << 20
	skillPackageCommandTimeout     = 3 * time.Second
)

type recognizedSkillPackageMember struct {
	Name string
	Path string
}

type recognizedSkillPackage struct {
	ID      string
	Name    string
	Source  string
	Version string
	Members []recognizedSkillPackageMember
}

type skillPackageCommand func(context.Context, string, ...string) ([]byte, error)
type skillPackageLockReader func(context.Context) ([]byte, error)

type larkSkillLockEntry struct {
	Source          string `json:"source"`
	SourceType      string `json:"sourceType"`
	SourceURL       string `json:"sourceUrl"`
	SkillFolderHash string `json:"skillFolderHash,omitempty"`
	SourceBaseURL   string `json:"sourceBaseUrl"`
	WellKnownDigest string `json:"wellKnownDigest,omitempty"`
	InstalledAt     string `json:"installedAt,omitempty"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
}

func stableSkillPackageID(source string) string {
	sum := sha256.Sum256([]byte(source))
	return "skill_package_" + hex.EncodeToString(sum[:])
}

func parseLarkSkillPackage(versionOutput, catalogOutput []byte) (recognizedSkillPackage, error) {
	const prefix = "lark-cli version "
	versionLine := strings.TrimSpace(string(versionOutput))
	if !strings.HasPrefix(versionLine, prefix) {
		return recognizedSkillPackage{}, fmt.Errorf("unexpected lark-cli version output")
	}
	version := strings.TrimSpace(strings.TrimPrefix(versionLine, prefix))
	if version == "" || strings.ContainsAny(version, " \t\r\n") {
		return recognizedSkillPackage{}, fmt.Errorf("invalid lark-cli version")
	}

	var catalog struct {
		OK     bool `json:"ok"`
		Skills []struct {
			Name        string          `json:"name"`
			Description string          `json:"description,omitempty"`
			Version     string          `json:"version,omitempty"`
			Metadata    json.RawMessage `json:"metadata,omitempty"`
		} `json:"skills"`
		Count int `json:"count"`
	}
	if err := decodeStrictJSON(catalogOutput, &catalog); err != nil {
		return recognizedSkillPackage{}, fmt.Errorf("parse lark-cli Skill catalog: %w", err)
	}
	if !catalog.OK {
		return recognizedSkillPackage{}, fmt.Errorf("lark-cli Skill catalog reported failure")
	}
	if catalog.Count != len(catalog.Skills) {
		return recognizedSkillPackage{}, fmt.Errorf("lark-cli Skill catalog count mismatch")
	}
	members := make([]recognizedSkillPackageMember, 0, len(catalog.Skills))
	seen := make(map[string]struct{}, len(catalog.Skills))
	for _, skill := range catalog.Skills {
		name := strings.TrimSpace(skill.Name)
		if name == "" || name != skill.Name {
			return recognizedSkillPackage{}, fmt.Errorf("lark-cli Skill catalog contains an invalid name")
		}
		if _, exists := seen[name]; exists {
			return recognizedSkillPackage{}, fmt.Errorf("lark-cli Skill catalog contains duplicate name %q", name)
		}
		seen[name] = struct{}{}
		members = append(members, recognizedSkillPackageMember{Name: name})
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	return recognizedSkillPackage{
		ID:      stableSkillPackageID(larkSkillPackageSource),
		Name:    "Lark CLI",
		Source:  larkSkillPackageSource,
		Version: version,
		Members: members,
	}, nil
}

func parseLarkSkillLock(data []byte) (recognizedSkillPackage, bool, error) {
	const sourceBaseURL = "https://open.feishu.cn/lark-cli/skills/regular"
	var lock struct {
		Version   int                           `json:"version"`
		Skills    map[string]larkSkillLockEntry `json:"skills"`
		Dismissed map[string]json.RawMessage    `json:"dismissed"`
	}
	if err := decodeStrictJSON(data, &lock); err != nil {
		return recognizedSkillPackage{}, false, fmt.Errorf("parse lark-cli Skill lock: %w", err)
	}
	if lock.Version != 3 {
		return recognizedSkillPackage{}, false, fmt.Errorf("unsupported lark-cli Skill lock version %d", lock.Version)
	}
	if lock.Skills == nil {
		return recognizedSkillPackage{}, false, fmt.Errorf("lark-cli Skill lock requires a skills object")
	}
	members := []recognizedSkillPackageMember{}
	for name, entry := range lock.Skills {
		officialURLPrefix := sourceBaseURL + "/.well-known/agent-skills/"
		candidate := entry.Source == "open.feishu.cn" || entry.SourceBaseURL == sourceBaseURL || strings.HasPrefix(entry.SourceURL, officialURLPrefix)
		if !candidate {
			continue
		}
		if skillLinkName(name) != name {
			return recognizedSkillPackage{}, false, fmt.Errorf("lark-cli Skill lock contains an unsafe member name %q", name)
		}
		wantURL := sourceBaseURL + "/.well-known/agent-skills/" + name + ".tar.gz"
		if entry.Source != "open.feishu.cn" || entry.SourceType != "well-known" || entry.SourceBaseURL != sourceBaseURL || entry.SourceURL != wantURL {
			return recognizedSkillPackage{}, false, fmt.Errorf("lark-cli Skill lock contains an unverified official member %q", name)
		}
		members = append(members, recognizedSkillPackageMember{Name: name})
	}
	if len(members) == 0 {
		return recognizedSkillPackage{}, false, nil
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	return recognizedSkillPackage{
		ID:      stableSkillPackageID(larkSkillPackageSource),
		Name:    "Lark CLI",
		Source:  larkSkillPackageSource,
		Members: members,
	}, true, nil
}

func recognizeLarkSkillPackage(ctx context.Context, lookPath func(string) (string, error), run skillPackageCommand) (recognizedSkillPackage, bool, error) {
	executable, err := lookPath("lark-cli")
	if errors.Is(err, exec.ErrNotFound) {
		return recognizedSkillPackage{}, false, nil
	}
	if err != nil {
		return recognizedSkillPackage{}, false, fmt.Errorf("locate lark-cli: %w", err)
	}
	runFixed := func(args ...string) ([]byte, error) {
		commandCtx, cancel := context.WithTimeout(ctx, skillPackageCommandTimeout)
		defer cancel()
		return run(commandCtx, executable, args...)
	}
	version, err := runFixed("--version")
	if err != nil {
		return recognizedSkillPackage{}, false, fmt.Errorf("read lark-cli version: %w", err)
	}
	catalog, err := runFixed("skills", "list")
	if err != nil {
		return recognizedSkillPackage{}, false, fmt.Errorf("read lark-cli Skill catalog: %w", err)
	}
	result, err := parseLarkSkillPackage(version, catalog)
	if err != nil {
		return recognizedSkillPackage{}, false, err
	}
	return result, true, nil
}

func recognizeLarkSkillPackageWithFallback(ctx context.Context, lookPath func(string) (string, error), run skillPackageCommand, readLock skillPackageLockReader) (recognizedSkillPackage, bool, error) {
	result, found, err := recognizeLarkSkillPackage(ctx, lookPath, run)
	if err != nil || found {
		return result, found, err
	}
	data, err := readLock(ctx)
	if errors.Is(err, os.ErrNotExist) {
		return recognizedSkillPackage{}, false, nil
	}
	if err != nil {
		return recognizedSkillPackage{}, false, fmt.Errorf("read lark-cli Skill lock: %w", err)
	}
	return parseLarkSkillLock(data)
}

func readLarkSkillLock(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) || filepath.Base(path) != ".skill-lock.json" {
		return nil, fmt.Errorf("invalid lark-cli Skill lock path")
	}
	parent, err := openSkillAbsoluteDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	data, err := readSkillArtifact(parent, filepath.Base(path), larkSkillPackageLockLimit)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

func larkSkillPackageCatalog(ctx context.Context, lockPath string) ([]recognizedSkillPackage, []Issue) {
	return larkSkillPackageCatalogWith(ctx, lockPath, exec.LookPath, runSkillPackageCommand)
}

func larkSkillPackageCatalogWith(ctx context.Context, lockPath string, lookPath func(string) (string, error), run skillPackageCommand) ([]recognizedSkillPackage, []Issue) {
	result, found, err := recognizeLarkSkillPackageWithFallback(ctx, lookPath, run, func(ctx context.Context) ([]byte, error) {
		return readLarkSkillLock(ctx, lockPath)
	})
	if err != nil {
		return nil, []Issue{{
			Code:    ErrScanWarning,
			Message: "unable to recognize Skill Package",
			Detail:  err.Error(),
			Key:     larkSkillPackageSource,
		}}
	}
	if !found {
		return nil, nil
	}
	return []recognizedSkillPackage{result}, nil
}

type boundedCommandOutput struct {
	mu       sync.Mutex
	buffer   bytes.Buffer
	limit    int
	exceeded bool
}

func (w *boundedCommandOutput) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	remaining := w.limit - w.buffer.Len()
	if remaining <= 0 {
		w.exceeded = true
		return 0, fmt.Errorf("Skill Package command output limit exceeded")
	}
	if len(data) > remaining {
		_, _ = w.buffer.Write(data[:remaining])
		w.exceeded = true
		return remaining, fmt.Errorf("Skill Package command output limit exceeded")
	}
	return w.buffer.Write(data)
}

func (w *boundedCommandOutput) bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buffer.Bytes()...)
}

func (w *boundedCommandOutput) hitLimit() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.exceeded
}

func runSkillPackageCommand(ctx context.Context, executable string, args ...string) ([]byte, error) {
	output := &boundedCommandOutput{limit: skillPackageCommandOutputLimit}
	command := exec.CommandContext(ctx, executable, args...)
	command.Stdout = output
	command.Stderr = output
	err := command.Run()
	if output.hitLimit() {
		return nil, fmt.Errorf("Skill Package command output limit exceeded")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		detail := strings.TrimSpace(string(output.bytes()))
		if detail == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, detail)
	}
	return output.bytes(), nil
}
