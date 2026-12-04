package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEstimateAvailableTokensWithoutPresetUsesObservedPaths(t *testing.T) {
	s, doc := targetTestService(t)
	repo := targetTestDirectory(t)
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Targets = append(cfg.Targets, ManagedTarget{ID: "target_native", Kind: TargetDirectory, Path: repo, CreatedAt: "2026-12-04T00:00:00Z"})
	})
	roots := []string{filepath.Join(repo, ".agents", "skills"), s.store.targetPaths.UserSkills, s.store.targetPaths.SystemSkills}
	builtin := filepath.Join(s.store.targetPaths.UserSkillSources[1], ".system")
	artifactWrite(t, builtin, ".codex-system-skills.marker", "", 0644)
	roots = append(roots, builtin)
	for _, root := range roots {
		artifactWrite(t, root, "same/SKILL.md", "---\nname: same\ndescription: text\n---\nbody", 0644)
		artifactWrite(t, root, "same/reference.txt", "abcd", 0644)
		artifactWrite(t, root, "same/image.bin", string([]byte{0, 0xff}), 0644)
	}
	before := filesystemSnapshot(t, filepath.Dir(s.store.paths.Config))
	var req TokenEstimateRequest
	if err := json.Unmarshal([]byte(`{"scope":"available","targetId":"target_native"}`), &req); err != nil {
		t.Fatal(err)
	}
	result, err := s.EstimateTokens(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	var observed struct {
		AvailableSkills []struct {
			Path, Scope                                                        string
			EntryTokens, BodyTokens, AdditionalTokens, TextFiles, SkippedFiles int
			Complete                                                           bool
		}
		Target struct {
			Source                                                string
			Managed, Complete                                     bool
			SkillCount, EntryTokens, BodyTokens, AdditionalTokens int
		}
	}
	if err := json.Unmarshal(encoded, &observed); err != nil {
		t.Fatal(err)
	}
	if len(observed.AvailableSkills) != 4 || observed.Target.Source != "available" || observed.Target.Managed || !observed.Target.Complete || observed.Target.SkillCount != 4 || observed.Target.EntryTokens != 12 || observed.Target.BodyTokens != 4 || observed.Target.AdditionalTokens != 4 {
		t.Fatalf("native context omitted: %s", encoded)
	}
	for _, skill := range observed.AvailableSkills {
		if !skill.Complete || skill.EntryTokens != 3 || skill.BodyTokens != 1 || skill.AdditionalTokens != 1 || skill.TextFiles != 2 || skill.SkippedFiles != 1 {
			t.Fatalf("native split: %+v", skill)
		}
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, filepath.Dir(s.store.paths.Config))) {
		t.Fatal("estimate changed native/configuration files")
	}
	if len(s.toolPlans) != 0 {
		t.Fatal("estimate authorized native publication")
	}
	_ = doc
}

func TestEstimateAvailableTokensUsesConfiguredProjectSkillDiscoveryPaths(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, false)
	var err error
	doc, err = s.SaveSkillDiscoveryPaths(context.Background(), SaveSkillDiscoveryPathsRequest{Revision: doc.Revision, Paths: []string{"tools/agent-skills"}})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(target.Path, "tools", "agent-skills", "custom")
	artifactWrite(t, root, "SKILL.md", "---\nname: custom\ndescription: Custom project Skill\n---\nbody", 0o644)
	got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: target.ID, Revision: doc.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.AvailableSkills) != 1 || got.AvailableSkills[0].Name != "custom" || got.AvailableSkills[0].Path != root || !got.AvailableSkills[0].Complete {
		t.Fatalf("estimate = %+v", got)
	}
}

func TestEstimateAvailableSkillRejectsUnsafeChangedAndOverLimitTrees(t *testing.T) {
	for _, kind := range []string{"root-link", "inner-link", "metadata-changed", "request-limit", "skill-limit", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			root := targetTestDirectory(t)
			artifactWrite(t, root, "SKILL.md", "---\nname: native\ndescription: description\n---\nbody", 0644)
			observed := InstalledSkill{Name: "native", Description: "description", Scope: "user", Path: root}
			remaining := maxTokenEstimateBytes
			var ctx context.Context = context.Background()
			switch kind {
			case "root-link":
				observed.Path = filepath.Join(targetTestDirectory(t), "alias")
				observed.LinkTarget = root
				if err := os.Symlink(root, observed.Path); err != nil {
					t.Fatal(err)
				}
			case "inner-link":
				secret := filepath.Join(targetTestDirectory(t), "never-read")
				artifactWrite(t, filepath.Dir(secret), filepath.Base(secret), "PRIVATE_SECRET", 0644)
				if err := os.Symlink(secret, filepath.Join(root, "linked")); err != nil {
					t.Fatal(err)
				}
			case "metadata-changed":
				observed.Description = "stale"
			case "request-limit":
				remaining = 4
			case "skill-limit":
				f, err := os.Create(filepath.Join(root, "oversize"))
				if err != nil {
					t.Fatal(err)
				}
				if err := f.Truncate(maxSkillArtifactBytes + 1); err != nil {
					t.Fatal(err)
				}
				f.Close()
			case "cancel":
				ctx = &tokenCancelContext{Context: context.Background(), after: 5}
			}
			got, _ := estimateObservedAvailableSkillTokens(ctx, observed, &remaining)
			if kind == "root-link" {
				if !got.Complete || got.BodyTokens != 1 || got.ContentHash == "" {
					t.Fatalf("safe native root link unavailable: %+v", got)
				}
			} else if got.Complete || got.Error == "" || strings.Contains(got.Error, "PRIVATE_SECRET") {
				t.Fatalf("unsafe/stale tree accepted: %+v", got)
			}
			if remaining < 0 {
				t.Fatal("request byte budget exceeded")
			}
		})
	}
}

func TestEstimateAvailableTokensValidationDiscoveryAndReadOnlyMigration(t *testing.T) {
	s, doc := targetTestService(t)
	for _, req := range []TokenEstimateRequest{{Scope: "unknown"}, {Scope: "available"}, {Scope: "available", TargetID: UserTargetID, SkillIDs: []string{"ignored"}}} {
		if _, err := s.EstimateTokens(context.Background(), req); !IsCode(err, ErrInvalidEnvironment) {
			t.Fatalf("invalid scope accepted: %+v %v", req, err)
		}
	}
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: "target_missing"}); !IsCode(err, ErrTargetNotFound) {
		t.Fatalf("unknown target: %v", err)
	}
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: UserTargetID, Revision: "old"}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale document: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.EstimateTokens(ctx, TokenEstimateRequest{Scope: "available", TargetID: UserTargetID}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	artifactWrite(t, s.store.targetPaths.UserSkills, "malformed/SKILL.md", "PRIVATE malformed metadata", 0644)
	got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: UserTargetID})
	if err != nil || got.Target.Complete || len(got.Target.Warnings) == 0 {
		t.Fatalf("discovery failure became measured zero: %+v %v", got, err)
	}
	encoded, _ := json.Marshal(got)
	if strings.Contains(string(encoded), "PRIVATE") {
		t.Fatal("native source/diagnostic exposed")
	}
	data := []byte(`{"version":2,"defaults":{},"presets":[],"rules":[]}`)
	if err := os.WriteFile(s.store.paths.Config, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, _ = s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: UserTargetID})
	after, err := os.ReadFile(s.store.paths.Config)
	if err != nil || string(after) != string(data) {
		t.Fatal("native estimate migrated saved policy")
	}
	_ = doc
}

func TestEstimateAvailableTokensBoundsDistinctDisplayedPaths(t *testing.T) {
	s, _ := targetTestService(t)
	for i := 0; i < 257; i++ {
		artifactWrite(t, s.store.targetPaths.UserSkills, fmt.Sprintf("native-%03d/SKILL.md", i), "---\nname: same\ndescription: text\n---\nbody", 0644)
	}
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: UserTargetID}); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("unbounded native paths: %v", err)
	}
}

func TestEstimateAvailableTokensCountsOnlySafeObservedCodexValues(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, false)
	tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Targets[2].PresetID = ""
		cfg.SettingFields = []SettingField{{Adapter: AdapterCodex, Key: "privateSetting", Type: "string", Custom: true, Sensitive: true}}
	})
	adapter := s.adapters[0].(*targetPlanningAdapter)
	values := map[string][]OriginValue{"model": {{Value: "native"}}, "privateSetting": {{Value: "short"}}, "connection.apiKey": {{Value: "short"}}, "env": {{Value: "short"}}, "mcp_servers.private.env": {{Value: "short"}}, "user.name": {{Value: "short"}}}
	adapter.snapshots = map[string]Snapshot{"codex-target": {Values: values}}
	req := TokenEstimateRequest{Scope: "available", TargetID: target.ID}
	first, err := s.EstimateTokens(context.Background(), req)
	if err != nil || first.Target.ConfigTokens != 8 || !first.Target.Complete {
		t.Fatalf("native model omitted: %+v %v", first, err)
	}
	for key := range values {
		if key != "model" {
			values[key] = []OriginValue{{Value: strings.Repeat("PRIVATE_MARKER", 1000)}}
		}
	}
	second, err := s.EstimateTokens(context.Background(), req)
	if err != nil || second.Target.ConfigTokens != first.Target.ConfigTokens {
		t.Fatalf("secrets changed native estimate: %+v %v", second, err)
	}
	encoded, _ := json.Marshal(second)
	if strings.Contains(string(encoded), "PRIVATE_MARKER") || strings.Contains(string(encoded), "native\"") {
		t.Fatal("native setting value returned")
	}
	adapter.inspectErr = errors.New("PRIVATE_MARKER unreadable native config")
	failed, err := s.EstimateTokens(context.Background(), req)
	if err != nil || failed.Target.Complete || len(failed.Target.Warnings) == 0 {
		t.Fatalf("failed inspection became successful zero: %+v %v", failed, err)
	}
}

func TestEstimateAvailableTokensInvalidatesChangedMetadata(t *testing.T) {
	s, _, target, _ := targetPlanFixture(t, false)
	root := filepath.Join(target.Path, ".agents", "skills", "native")
	artifactWrite(t, root, "SKILL.md", "---\nname: native\ndescription: before\n---\nbody", 0644)
	adapter := s.adapters[0].(*targetPlanningAdapter)
	adapter.inspectFunc = func(ctx context.Context, native Target) (Snapshot, error) {
		artifactWrite(t, root, "SKILL.md", "---\nname: native\ndescription: after\n---\nbody", 0644)
		return Snapshot{Target: native, Values: map[string][]OriginValue{}}, nil
	}
	got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: target.ID})
	if err != nil || got.Target.Complete || got.AvailableSkills[0].Complete || got.AvailableSkills[0].Error == "" {
		t.Fatalf("changed native metadata accepted: %+v %v", got, err)
	}
}

func TestEstimateAvailableTokensInvalidatesChangedSourceTree(t *testing.T) {
	for _, kind := range []string{"body", "reference", "nested-added", "nested-removed", "nested-link", "nested-inventory"} {
		t.Run(kind, func(t *testing.T) {
			s, _, target, _ := targetPlanFixture(t, false)
			root := filepath.Join(target.Path, ".agents", "skills", "native")
			artifactWrite(t, root, "SKILL.md", "---\nname: native\ndescription: unchanged\n---\nbody", 0644)
			artifactWrite(t, root, "nested/reference.txt", "reference", 0644)
			adapter := s.adapters[0].(*targetPlanningAdapter)
			adapter.inspectFunc = func(ctx context.Context, native Target) (Snapshot, error) {
				switch kind {
				case "body":
					artifactWrite(t, root, "SKILL.md", "---\nname: native\ndescription: unchanged\n---\nchanged body", 0644)
				case "reference":
					artifactWrite(t, root, "nested/reference.txt", "changed reference", 0644)
				case "nested-added":
					artifactWrite(t, root, "nested/added.txt", "new reference", 0644)
				case "nested-removed":
					if err := os.Remove(filepath.Join(root, "nested/reference.txt")); err != nil {
						t.Fatal(err)
					}
				case "nested-link":
					if err := os.Symlink(target.Path, filepath.Join(root, "nested/linked")); err != nil {
						t.Fatal(err)
					}
				case "nested-inventory":
					dir := filepath.Join(root, "nested")
					before, err := os.Stat(dir)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(filepath.Join(dir, "reference.txt"), filepath.Join(dir, "newsource.txt")); err != nil {
						t.Fatal(err)
					}
					if err := os.Chtimes(dir, before.ModTime(), before.ModTime()); err != nil {
						t.Fatal(err)
					}
				}
				return Snapshot{Target: native, Values: map[string][]OriginValue{}}, nil
			}
			got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Scope: "available", TargetID: target.ID})
			if err != nil || got.Target.Complete || got.AvailableSkills[0].Complete || got.AvailableSkills[0].Error == "" {
				t.Fatalf("changed native source accepted: %+v %v", got, err)
			}
		})
	}
}

func TestEstimateAvailableSkillSharesRequestBudgetAcrossNativePaths(t *testing.T) {
	remaining := maxTokenEstimateBytes
	complete := 0
	for i := 0; i < 3; i++ {
		root := targetTestDirectory(t)
		artifactWrite(t, root, "SKILL.md", "---\nname: native\ndescription: text\n---\nbody", 0644)
		f, err := os.Create(filepath.Join(root, "reference.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(24 << 20); err != nil {
			t.Fatal(err)
		}
		f.Close()
		got, _ := estimateObservedAvailableSkillTokens(context.Background(), InstalledSkill{Name: "native", Description: "text", Path: root}, &remaining)
		if got.Complete {
			complete++
		}
	}
	if complete != 2 || remaining < 0 {
		t.Fatalf("native trees did not share 64 MiB request budget: completed=%d remaining=%d", complete, remaining)
	}
}

func TestEstimateTokenTreeRejectsNestedMutationDuringRead(t *testing.T) {
	rootPath := targetTestDirectory(t)
	artifactWrite(t, rootPath, "SKILL.md", "---\nname: native\ndescription: text\n---\nbody", 0644)
	artifactWrite(t, rootPath, "nested/reference.txt", "reference", 0644)
	root, err := openSkillAbsoluteDir(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	// The eighth cancellation check occurs when reading the nested file,
	// after that directory's entry inventory has already been enumerated.
	ctx := &tokenTreeMutationContext{Context: context.Background(), mutate: func() {
		artifactWrite(t, rootPath, "nested/added.txt", "added during read", 0644)
	}}
	remaining := maxTokenEstimateBytes
	_, err = readTokenEstimateTree(ctx, root, &remaining)
	if ctx.calls < 8 || !IsCode(err, ErrStalePlan) {
		t.Fatalf("nested mutation accepted: calls=%d err=%v", ctx.calls, err)
	}
}

type tokenTreeMutationContext struct {
	context.Context
	calls  int
	mutate func()
}

func (ctx *tokenTreeMutationContext) Err() error {
	ctx.calls++
	if ctx.calls == 8 {
		ctx.mutate()
	}
	return nil
}
