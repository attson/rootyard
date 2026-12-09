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

func TestInspectTargetsMetricsOnlySkipsSettingsAndReturnsListMetrics(t *testing.T) {
	s, _, target, _ := targetPlanFixture(t, true)
	skills := filepath.Join(target.Path, ".agents", "skills", "installed")
	artifactWrite(t, skills, "SKILL.md", "---\nname: installed\ndescription: Installed skill\n---\nbody excluded from the entry Token estimate\n", 0644)

	inspectCalls := 0
	for _, adapter := range s.adapters {
		adapter.(*targetPlanningAdapter).inspectFunc = func(context.Context, Target) (Snapshot, error) {
			inspectCalls++
			return Snapshot{Values: map[string][]OriginValue{}}, nil
		}
	}

	metrics, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{target.ID}, MetricsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics) != 1 || metrics[0].SkillCount != 1 || metrics[0].EntryTokens != 7 || len(metrics[0].Skills) != 1 || len(metrics[0].Settings) != 0 {
		t.Fatalf("metrics inspection = %+v", metrics)
	}
	if inspectCalls != 0 {
		t.Fatalf("metrics-only inspection called native adapters %d times", inspectCalls)
	}

	full, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{target.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(full) != 1 || full[0].SkillCount != 1 || full[0].EntryTokens != 7 || len(full[0].Settings) != 2 {
		t.Fatalf("full inspection = %+v", full)
	}
	if inspectCalls != 2 {
		t.Fatalf("full inspection called native adapters %d times", inspectCalls)
	}
}

func TestInspectTargetsReportsNativeStateIndependentlyOfRules(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, true)
	ctx := context.Background()
	for _, adapter := range s.adapters {
		a := adapter.(*targetPlanningAdapter)
		a.snapshots = map[string]Snapshot{a.name + "-target": {Values: map[string][]OriginValue{"actual": {{Value: "native"}}}}}
	}
	skills := filepath.Join(target.Path, ".agents", "skills", "installed")
	if err := os.MkdirAll(skills, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skills, "SKILL.md"), []byte("---\nname: installed\ndescription: Installed skill\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	request := TargetInspectionRequest{TargetIDs: []string{target.ID}}
	first, err := s.InspectTargets(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(first[0].Settings) != 2 || first[0].Settings[0].Values["actual"][0].Value != "native" || len(first[0].Skills) != 1 || first[0].Skills[0].Name != "installed" {
		t.Fatalf("inspection = %+v", first)
	}
	_, err = s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Presets[0].Git["user.name"] = FieldIntent{Mode: ModeClear}
		cfg.Presets[0].SkillIDs = nil
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.InspectTargets(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatal("rules changed native inspection or inspection changed files")
	}
	if _, err := s.InspectTargets(ctx, TargetInspectionRequest{TargetIDs: []string{"missing"}}); err == nil {
		t.Fatal("unknown target accepted")
	}
}

func TestInspectTargetsIncludesAvailableSkillScopesWithoutLocalInstallation(t *testing.T) {
	s, _, target, _ := targetPlanFixture(t, true)
	paths := s.store.targetPaths
	write := func(root, folder, name string) {
		t.Helper()
		artifactWrite(t, root, filepath.Join(folder, "SKILL.md"), "---\nname: "+name+"\ndescription: Available skill description\n---\n", 0644)
	}
	write(paths.UserSkills, "shared", "shared")
	write(paths.UserSkillSources[1], "codex-only", "codex-only")
	write(paths.SystemSkills, "shared", "shared")
	builtin := filepath.Join(paths.UserSkillSources[1], ".system")
	artifactWrite(t, builtin, ".codex-system-skills.marker", "", 0644)
	write(builtin, "builtin", "builtin")
	before := filesystemSnapshot(t, filepath.Dir(s.store.paths.Config))
	result, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{target.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result[0].Skills) != 4 {
		t.Fatalf("available skills = %+v", result[0].Skills)
	}
	encoded, _ := json.Marshal(result[0])
	var payload struct {
		Skills    []struct{ Name, Scope, Description, Path string }
		SkillPath string
	}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	scopes := map[string]int{}
	for _, skill := range payload.Skills {
		scopes[skill.Scope]++
		if skill.Description != "Available skill description" {
			t.Fatalf("missing metadata: %+v", skill)
		}
		if _, err := os.Stat(filepath.Join(skill.Path, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(scopes, map[string]int{"user": 2, "system": 1, "builtin": 1}) {
		t.Fatalf("scopes = %+v", scopes)
	}
	if payload.SkillPath != "" || len(result[0].Issues) != 0 {
		t.Fatalf("phantom location or warnings: %s", encoded)
	}
	if _, err := os.Stat(filepath.Join(target.Path, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("inspection created local directory: %v", err)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, filepath.Dir(s.store.paths.Config))) {
		t.Fatal("inspection modified storage")
	}
}

func TestInspectTargetsRecognizesOnlySkillMetadataAndProjectAncestors(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	child := filepath.Join(root, "repo", "nested")
	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "repo", ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(base, folder, markdown string) {
		t.Helper()
		artifactWrite(t, base, filepath.Join(".agents", "skills", folder, "SKILL.md"), markdown, 0644)
	}
	valid := "---\nname: shared\ndescription: Project skill\n---\n"
	write(root, "outside", valid)
	write(filepath.Dir(child), "repo-root", valid)
	write(child, "nested", valid)
	write(child, "broken", "# No frontmatter")
	artifactWrite(t, child, ".agents/skills/not-a-skill/README.md", "Ordinary folder", 0644)
	artifactWrite(t, child, ".agents/skills/README.md", "Ordinary file", 0644)
	linked := artifactFixture(t)
	if err := os.Symlink(linked, filepath.Join(child, ".agents", "skills", "linked")); err != nil {
		t.Fatal(err)
	}
	doc, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: child})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{doc.Config.Targets[2].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result[0].Skills) != 3 {
		t.Fatalf("skills = %+v", result[0].Skills)
	}
	if len(result[0].Issues) != 1 || !strings.Contains(result[0].Issues[0].Path, "broken") {
		t.Fatalf("issues = %+v", result[0].Issues)
	}
	for _, skill := range result[0].Skills {
		if strings.Contains(skill.Path, "outside") {
			t.Fatal("escaped repository boundary")
		}
	}
}

func TestInspectTargetsUsesConfiguredProjectSkillDiscoveryPaths(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	artifactWrite(t, root, ".claude/skills/claude/SKILL.md", "---\nname: claude\ndescription: Claude project Skill\n---\n", 0o644)
	artifactWrite(t, root, "tools/agent-skills/custom/SKILL.md", "---\nname: custom\ndescription: Custom project Skill\n---\n", 0o644)
	if err := os.Mkdir(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.FromSlash("../.claude/skills"), filepath.Join(root, ".agents", "skills")); err != nil {
		t.Fatal(err)
	}
	var err error
	doc, err = s.SaveSkillDiscoveryPaths(context.Background(), SaveSkillDiscoveryPathsRequest{Revision: doc.Revision, Paths: []string{"tools/agent-skills"}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{doc.Config.Targets[2].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 || len(result[0].Issues) != 0 || len(result[0].Skills) != 2 {
		t.Fatalf("inspection = %+v", result)
	}
	names := []string{result[0].Skills[0].Name, result[0].Skills[1].Name}
	if !reflect.DeepEqual(names, []string{"claude", "custom"}) {
		t.Fatalf("names = %#v", names)
	}
}

func TestInspectTargetsIgnoresAbsentRootsAndReadsOnlyBoundedSkillMetadata(t *testing.T) {
	s, _, target, _ := targetPlanFixture(t, false)
	root := filepath.Join(s.store.targetPaths.UserSkills, "metadata-only")
	artifactWrite(t, root, "SKILL.md", "---\nname: metadata-only\ndescription: No script inspection\n---\n", 0644)
	file, err := os.Create(filepath.Join(root, "large-script.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxSkillArtifactBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	// A SKILL.md link escaping the Skill is not accepted as native metadata.
	bad := filepath.Join(s.store.targetPaths.UserSkills, "unsafe")
	if err := os.MkdirAll(bad, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "SKILL.md"), filepath.Join(bad, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	oversized := filepath.Join(s.store.targetPaths.UserSkills, "oversized")
	artifactWrite(t, oversized, "SKILL.md", strings.Repeat("x", (1<<20)+1), 0644)
	result, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{target.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result[0].Skills) != 1 || result[0].Skills[0].Name != "metadata-only" {
		t.Fatalf("skills = %+v", result[0].Skills)
	}
	if len(result[0].Issues) != 2 {
		t.Fatalf("issues = %+v", result[0].Issues)
	}
}

func TestInspectTargetsReportsVerifiedNativeSkillPackages(t *testing.T) {
	s, doc, target, resource := targetPlanFixture(t, true)
	pkg := SkillPackage{ID: stableSkillPackageID(larkSkillPackageSource), Name: "Lark CLI", Source: larkSkillPackageSource, Version: "1.0", Members: []SkillPackageMember{{Name: resource.Name, SkillID: resource.ID}, {Name: "missing"}}}
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error { cfg.Resources.SkillPackages = []SkillPackage{pkg}; return nil })
	if err != nil {
		t.Fatal(err)
	}
	// Trusted catalog names identify installed user members. Similar prefixes do not.
	artifactWrite(t, s.store.targetPaths.UserSkills, "known/SKILL.md", "---\nname: "+resource.Name+"\n---\n", 0644)
	artifactWrite(t, s.store.targetPaths.UserSkills, "similar/SKILL.md", "---\nname: "+resource.Name+"-extra\n---\n", 0644)
	// A project copy with only a matching name is not an exact resource reference.
	native := filepath.Join(target.Path, ".agents", "skills")
	artifactWrite(t, native, "copy/SKILL.md", "---\nname: "+resource.Name+"\n---\n", 0644)
	if err := os.Symlink(filepath.Join(s.store.paths.Skills, resource.ID), filepath.Join(native, "published")); err != nil {
		t.Fatal(err)
	}
	builtin := filepath.Join(s.store.targetPaths.UserSkillSources[1], ".system")
	artifactWrite(t, builtin, ".codex-system-skills.marker", "", 0644)
	artifactWrite(t, builtin, "bundled/SKILL.md", "---\nname: bundled\n---\n", 0644)
	s.skillPackageCatalog = func(context.Context) ([]recognizedSkillPackage, []Issue) {
		t.Fatal("inspection executed external package catalog")
		return nil, nil
	}
	result, err := s.InspectTargets(context.Background(), TargetInspectionRequest{TargetIDs: []string{target.ID}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(result[0])
	var inspection struct {
		Skills        []struct{ Path, PackageID string }
		SkillPackages []SkillPackage
	}
	if err := json.Unmarshal(data, &inspection); err != nil {
		t.Fatal(err)
	}
	if len(inspection.SkillPackages) != 2 {
		t.Fatalf("packages = %s", data)
	}
	for _, skill := range inspection.Skills {
		folder := filepath.Base(skill.Path)
		if folder == "known" || folder == "published" {
			if skill.PackageID != pkg.ID {
				t.Fatalf("missing package: %+v", skill)
			}
		}
		if folder == "copy" || folder == "similar" {
			if skill.PackageID != "" {
				t.Fatalf("guessed package: %+v", skill)
			}
		}
		if folder == "bundled" && skill.PackageID != stableSkillPackageID("codex:system") {
			t.Fatalf("missing built-in package: %+v", skill)
		}
	}
}
