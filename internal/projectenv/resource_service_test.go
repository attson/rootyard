package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func resourceTestService(t *testing.T) (*Service, Document) {
	t.Helper()
	s, doc := targetTestService(t)
	doc, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.Skills = []SkillResource{
			{ID: "skill_review_a", Name: "review", ContentHash: strings.Repeat("a", 64), Artifact: "skills/skill_review_a", Files: []string{"SKILL.md"}, CreatedAt: "2026-11-30T00:00:00Z"},
			{ID: "skill_review_b", Name: "review", ContentHash: strings.Repeat("b", 64), Artifact: "skills/skill_review_b", Files: []string{"SKILL.md"}, CreatedAt: "2026-11-30T00:00:00Z"},
			{ID: "skill_build", Name: "build", ContentHash: strings.Repeat("c", 64), Artifact: "skills/skill_build", Files: []string{"SKILL.md", "scripts/build.sh"}, CreatedAt: "2026-11-30T00:00:00Z"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, doc
}

func TestServiceSavePresetPersistsExactSkillVersions(t *testing.T) {
	s, doc := resourceTestService(t)
	ctx := context.Background()
	ids := []string{"skill_review_b", "skill_build"}
	name := "Work"
	saved, err := s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &name, SkillIDs: &ids})
	if err != nil {
		t.Fatal(err)
	}
	preset := saved.Config.Presets[0]
	if !reflect.DeepEqual(preset.SkillIDs, []string{"skill_review_b", "skill_build"}) {
		t.Fatalf("exact selected versions = %v", preset.SkillIDs)
	}
	ids[0] = "skill_review_a"
	loaded, err := s.GetDocument(ctx)
	if err != nil || !reflect.DeepEqual(loaded.Config.Presets[0].SkillIDs, []string{"skill_review_b", "skill_build"}) {
		t.Fatalf("persisted selection = %+v, %v", loaded, err)
	}
	description := "Updated metadata"
	updated, err := s.SavePreset(ctx, SavePresetRequest{Revision: saved.Revision, ID: preset.ID, Description: &description})
	if err != nil || !reflect.DeepEqual(updated.Config.Presets[0].SkillIDs, preset.SkillIDs) {
		t.Fatalf("omitted selection must preserve versions: %+v, %v", updated, err)
	}
	cloned, err := s.ClonePreset(ctx, ClonePresetRequest{Revision: updated.Revision, ID: preset.ID, Name: "Copy"})
	if err != nil || !reflect.DeepEqual(cloned.Config.Presets[1].SkillIDs, preset.SkillIDs) {
		t.Fatalf("clone selection = %+v, %v", cloned, err)
	}
	empty := []string{}
	cleared, err := s.SavePreset(ctx, SavePresetRequest{Revision: cloned.Revision, ID: preset.ID, SkillIDs: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared.Config.Presets[0].SkillIDs) != 0 || !reflect.DeepEqual(cleared.Config.Presets[1].SkillIDs, preset.SkillIDs) {
		t.Fatalf("clear must affect only selected preset: %+v", cleared.Config.Presets)
	}
	created, err := s.SavePreset(ctx, SavePresetRequest{Revision: cleared.Revision, Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(created.Config.Presets[2])
	if err != nil || !strings.Contains(string(data), `"skillIds":[]`) {
		t.Fatalf("new preset must serialize empty selection: %s, %v", data, err)
	}
	// Applying a request must not retain the caller's mutable selection buffer.
	selection := []string{"skill_build"}
	var applied Preset
	applyPresetRequest(&applied, SavePresetRequest{SkillIDs: &selection})
	selection[0] = "skill_review_a"
	if !reflect.DeepEqual(applied.SkillIDs, []string{"skill_build"}) {
		t.Fatalf("request selection aliases caller: %v", applied.SkillIDs)
	}
}

func TestServiceSavePresetRejectsSameNameSkillVersions(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []string
		code ErrorCode
	}{
		{"same-name versions", []string{"skill_review_a", "skill_review_b"}, ErrSkillNameConflict},
		{"duplicate IDs", []string{"skill_build", "skill_build"}, ErrDuplicateSkill},
		{"missing resource", []string{"skill_missing"}, ErrSkillNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, doc := resourceTestService(t)
			name := "Invalid"
			if _, err := s.SavePreset(context.Background(), SavePresetRequest{Revision: doc.Revision, Name: &name, SkillIDs: &tc.ids}); !IsCode(err, tc.code) {
				t.Fatalf("invalid Skill selection error = %v, want %s", err, tc.code)
			}
			loaded, err := s.GetDocument(context.Background())
			if err != nil || loaded.Revision != doc.Revision || len(loaded.Config.Presets) != 0 {
				t.Fatalf("rejected save changed document: %+v, %v", loaded, err)
			}
		})
	}
}

func TestServiceDeleteSkillRejectsReferencedResource(t *testing.T) {
	s, doc := resourceTestService(t)
	ctx := context.Background()
	ids := []string{"skill_review_a"}
	name := "Work"
	doc, err := s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &name, SkillIDs: &ids})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteSkillResource(ctx, doc.Revision, "skill_review_a"); !IsCode(err, ErrSkillInUse) {
		t.Fatalf("referenced delete error = %v", err)
	}
	if _, err := s.DeleteSkillResource(ctx, doc.Revision, "missing"); !IsCode(err, ErrSkillNotFound) {
		t.Fatalf("missing delete error = %v", err)
	}
	artifact := filepath.Join(s.store.paths.Resources, "skills", "skill_review_b", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(artifact), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifact, []byte("recoverable artifact"), 0o644); err != nil {
		t.Fatal(err)
	}
	deleted, err := s.DeleteSkillResource(ctx, doc.Revision, "skill_review_b")
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted.Config.Resources.Skills) != 2 || deleted.Config.Resources.Skills[0].ID != "skill_review_a" || deleted.Config.Resources.Skills[1].ID != "skill_build" {
		t.Fatalf("deleted wrong metadata: %+v", deleted.Config.Resources.Skills)
	}
	if data, err := os.ReadFile(artifact); err != nil || string(data) != "recoverable artifact" {
		t.Fatalf("immutable artifact was removed: %s, %v", data, err)
	}
	if _, err := s.DeleteSkillResource(ctx, doc.Revision, "skill_build"); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale delete error = %v", err)
	}
}

func TestUserTargetCustomSkillSourceProtectsResource(t *testing.T) {
	s, doc := resourceTestService(t)
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision, ID: UserTargetID,
		SkillSource: &ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{"skill_build"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	usage, err := ResourceRelationships(doc.Config, "skill_build")
	if err != nil {
		t.Fatal(err)
	}
	if len(usage.Presets) != 0 || len(usage.Targets) != 1 || usage.Targets[0].ID != UserTargetID {
		t.Fatalf("direct user target relationship = %+v", usage)
	}
	if _, err := s.DeleteSkillResource(context.Background(), doc.Revision, "skill_build"); !IsCode(err, ErrSkillInUse) {
		t.Fatalf("directly referenced delete error = %v", err)
	}
}

func TestUserTargetMCPSourcesDriveRelationshipsAndDeletionProtection(t *testing.T) {
	s, doc := resourceTestService(t)
	doc, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.MCPServers = []MCPServer{
			{ID: "mcp_custom", Name: "custom", Transport: "stdio", Command: "custom"},
			{ID: "mcp_inherited", Name: "inherited", Transport: "stdio", Command: "inherited"},
		}
		cfg.Presets = []Preset{{
			ID: "work", Name: "Work",
			Tools: map[string]ToolConfiguration{"claude": {MCPServerIDs: []string{"mcp_inherited"}}},
		}}
		cfg.Targets[0].PresetID = "work"
		cfg.Targets[0].MCPSources = map[string]ResourceSelection{
			"codex":       {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_custom"}},
			"claude":      {Mode: ResourceSelectionInherit},
			"antigravity": {Mode: ResourceSelectionUnmanaged},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"mcp_custom", "mcp_inherited"} {
		usage, err := ResourceRelationships(doc.Config, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(usage.Targets) != 1 || usage.Targets[0].ID != UserTargetID {
			t.Fatalf("%s target relationship = %+v", id, usage)
		}
	}
	if usage, err := ResourceRelationships(doc.Config, "mcp_custom"); err != nil || len(usage.Presets) != 0 {
		t.Fatalf("custom source must not invent a Preset relationship: %+v, %v", usage, err)
	}
	if _, err := s.DeleteMCPServer(context.Background(), doc.Revision, "mcp_custom"); !IsCode(err, ErrMCPInUse) {
		t.Fatalf("custom source deletion error = %v", err)
	}
}

// Break: deleting an independently managed Skill can leave a dangling package
// reference, while clearing package metadata before usage checks can hide a
// failed deletion.
func TestServiceDeleteSkillResourceMaintainsSkillPackageRelationships(t *testing.T) {
	s, doc := resourceTestService(t)
	ctx := context.Background()
	doc, err := s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Resources.SkillPackages = []SkillPackage{{
			ID:     "skill_package_lark",
			Name:   "Lark CLI",
			Source: "cli:lark-cli",
			Members: []SkillPackageMember{
				{Name: "review", SkillID: "skill_review_a"},
				{Name: "build", SkillID: "skill_build"},
				{Name: "missing"},
			},
		}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"skill_review_a"}
	name := "Work"
	doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &name, SkillIDs: &ids})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.DeleteSkillResource(ctx, doc.Revision, "skill_review_a"); !IsCode(err, ErrSkillInUse) {
		t.Fatalf("referenced packaged Skill deletion error = %v", err)
	}
	afterRejected, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := afterRejected.Config.Resources.SkillPackages[0].Members[0].SkillID; got != "skill_review_a" {
		t.Fatalf("failed deletion changed package reference to %q", got)
	}

	deleted, err := s.DeleteSkillResource(ctx, afterRejected.Revision, "skill_build")
	if err != nil {
		t.Fatal(err)
	}
	members := deleted.Config.Resources.SkillPackages[0].Members
	want := []SkillPackageMember{
		{Name: "review", SkillID: "skill_review_a"},
		{Name: "build"},
		{Name: "missing"},
	}
	if !reflect.DeepEqual(members, want) {
		t.Fatalf("package members after deletion = %+v, want %+v", members, want)
	}
}

func TestResourceUsageCountsPresetsAndEffectiveTargets(t *testing.T) {
	_, doc := resourceTestService(t)
	root := targetTestDirectory(t)
	cfg := doc.Config
	cfg.Resources.Settings = []PoolItem{{ID: "pool_model", Adapter: AdapterCodex, Field: "model", Value: "gpt-6", CreatedAt: "2026-11-30T00:00:00Z", UpdatedAt: "2026-11-30T00:00:00Z"}}
	cfg.Presets = []Preset{
		{ID: "work", Name: "Work", Codex: FieldMap{"model": {Mode: ModeSet, PoolItemID: "pool_model"}}, SkillIDs: []string{"skill_review_a"}},
		{ID: "unused", Name: "Unused", SkillIDs: []string{"skill_review_a"}},
		{ID: "other", Name: "Other", SkillIDs: []string{"skill_review_b"}},
	}
	cfg.Defaults.PresetID = "work"
	cfg.Rules = []Rule{
		{ID: "root", Name: "Root", Path: root, Recursive: true, PresetID: "work"},
		{ID: "inner", Name: "Inner", Path: filepath.Join(root, "nested"), Recursive: true, PresetID: "work"},
	}
	cfg.Targets[0].PresetID = "work" // Built-in setting applicability must not hide a relationship.
	cfg.Targets = append(cfg.Targets,
		ManagedTarget{ID: "target_manual", Kind: TargetDirectory, Path: filepath.Join(root, "manual"), Name: "Manual", PresetID: "work", CreatedAt: "2026-11-30T00:00:00Z"},
		ManagedTarget{ID: "target_rules", Kind: TargetDirectory, Path: filepath.Join(root, "nested", "missing"), Name: "Rule target", CreatedAt: "2026-11-30T00:00:00Z"},
		ManagedTarget{ID: "target_override", Kind: TargetDirectory, Path: filepath.Join(root, "override"), PresetID: "other", CreatedAt: "2026-11-30T00:00:00Z"},
	)
	for _, tc := range []struct {
		id      string
		presets []PresetReference
	}{
		{"skill_review_a", []PresetReference{{ID: "work", Name: "Work"}, {ID: "unused", Name: "Unused"}}},
		{"pool_model", []PresetReference{{ID: "work", Name: "Work"}}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			usage, err := ResourceRelationships(cfg, tc.id)
			if err != nil {
				t.Fatal(err)
			}
			wantTargets := []TargetReference{
				{ID: UserTargetID, Kind: TargetUser, Path: cfg.Targets[0].Path},
				{ID: "target_manual", Kind: TargetDirectory, Path: filepath.Join(root, "manual"), Name: "Manual"},
				{ID: "target_rules", Kind: TargetDirectory, Path: filepath.Join(root, "nested", "missing"), Name: "Rule target"},
			}
			if !reflect.DeepEqual(usage.Presets, tc.presets) || !reflect.DeepEqual(usage.Targets, wantTargets) {
				t.Fatalf("relationships = %+v; want presets %+v and targets %+v", usage, tc.presets, wantTargets)
			}
		})
	}
	usage, err := ResourceRelationships(cfg, "skill_review_b")
	if err != nil || len(usage.Targets) != 1 || usage.Targets[0].ID != "target_override" {
		t.Fatalf("exact alternate version usage = %+v, %v", usage, err)
	}
	usage, err = ResourceRelationships(cfg, "skill_build")
	if err != nil || usage.Presets == nil || usage.Targets == nil || len(usage.Presets) != 0 || len(usage.Targets) != 0 {
		t.Fatalf("unused resource collections = %+v, %v", usage, err)
	}
	if _, err := ResourceRelationships(cfg, "missing"); !IsCode(err, ErrResourceNotFound) {
		t.Fatalf("missing resource error = %v", err)
	}
}

func TestServiceSkillResourceLookup(t *testing.T) {
	s, _ := resourceTestService(t)
	skill, err := s.SkillResource(context.Background(), "skill_build")
	if err != nil || skill.ID != "skill_build" || !reflect.DeepEqual(skill.Files, []string{"SKILL.md", "scripts/build.sh"}) {
		t.Fatalf("Skill lookup = %+v, %v", skill, err)
	}
	skill.Files[0] = "changed"
	again, err := s.SkillResource(context.Background(), "skill_build")
	if err != nil || again.Files[0] != "SKILL.md" {
		t.Fatalf("lookup mutated stored files: %+v, %v", again, err)
	}
	if _, err := s.SkillResource(context.Background(), "missing"); !IsCode(err, ErrSkillNotFound) {
		t.Fatalf("missing lookup error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.SkillResource(ctx, "skill_build"); err != context.Canceled {
		t.Fatalf("canceled lookup error = %v", err)
	}
}

func TestPoolCompatibilityMethodsUseResourcesSettings(t *testing.T) {
	s, doc := resourceTestService(t)
	ctx := context.Background()
	adapter, field, value := AdapterCodex, "model", "gpt-6"
	doc, err := s.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, Adapter: &adapter, Field: &field, Value: &value})
	if err != nil || len(doc.Config.Resources.Settings) != 1 {
		t.Fatalf("save setting = %+v, %v", doc, err)
	}
	id := doc.Config.Resources.Settings[0].ID
	doc, err = s.IgnorePoolItem(ctx, IgnorePoolItemRequest{Revision: doc.Revision, ID: id})
	if err != nil || len(doc.Config.Resources.Settings) != 0 || len(doc.Config.Resources.IgnoredSettings) != 1 {
		t.Fatalf("ignore setting = %+v, %v", doc, err)
	}
	source := doc.Config.Resources.IgnoredSettings[0].Source
	doc, err = s.RestoreIgnoredPoolItem(ctx, RestoreIgnoredPoolItemRequest{Revision: doc.Revision, Adapter: adapter, Field: field, Value: value, Source: source})
	if err != nil || len(doc.Config.Resources.Settings) != 1 || len(doc.Config.Resources.IgnoredSettings) != 0 {
		t.Fatalf("restore setting = %+v, %v", doc, err)
	}
	id = doc.Config.Resources.Settings[0].ID
	name := "Work"
	doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &name, Codex: FieldMap{"model": {Mode: ModeSet, PoolItemID: id}}})
	if err != nil {
		t.Fatal(err)
	}
	usage, err := PoolItemUsage(doc.Config, id)
	if err != nil || len(usage.Presets) != 1 || usage.Presets[0].ID != doc.Config.Presets[0].ID {
		t.Fatalf("legacy usage = %+v, %v", usage, err)
	}
	doc, err = s.ReplacePoolItem(ctx, ReplacePoolItemRequest{Revision: doc.Revision, ID: id, Adapter: adapter, Field: field, Value: "gpt-5", PresetIDs: []string{doc.Config.Presets[0].ID}, DeleteSource: true})
	if err != nil || len(doc.Config.Resources.Settings) != 1 || doc.Config.Resources.Settings[0].Value != "gpt-5" || doc.Config.Presets[0].Codex["model"].PoolItemID != doc.Config.Resources.Settings[0].ID {
		t.Fatalf("replace setting = %+v, %v", doc, err)
	}
	if len(doc.Config.Resources.Skills) != 3 {
		t.Fatal("setting compatibility mutation changed Skills")
	}
}
