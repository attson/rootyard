package projectenv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	larkSkillPackageSource         = "cli:lark-cli"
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

func larkSkillPackageCatalog(ctx context.Context) ([]recognizedSkillPackage, []Issue) {
	result, found, err := recognizeLarkSkillPackage(ctx, exec.LookPath, runSkillPackageCommand)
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
