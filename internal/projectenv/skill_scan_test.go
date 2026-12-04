package projectenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func scanSkill(t *testing.T, location, folder, name string) string {
	t.Helper()
	path := filepath.Join(location, folder)
	artifactWrite(t, path, "SKILL.md", "---\nname: "+name+"\ndescription: scan fixture\n---\nbody\n", 0644)
	return path
}
func scanResources(t *testing.T, s *Service, request ResourceScanRequest) ResourceScanResult {
	t.Helper()
	result, err := s.ScanResources(context.Background(), request, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func noScanArtifacts(t *testing.T, s *Service) {
	t.Helper()
	entries, err := os.ReadDir(s.store.paths.Skills)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("unpublished artifacts: %v", entries)
	}
}

func scanCodexPlugin(t *testing.T, s *Service, marketplace, plugin, version string, skills map[string]string) string {
	t.Helper()
	root := filepath.Join(filepath.Dir(s.store.targetPaths.UserCodex), "plugins", "cache", marketplace, plugin, version)
	manifest := fmt.Sprintf("{\"name\":%q,\"version\":%q,\"skills\":\"./skills\"}\n", plugin, version)
	artifactWrite(t, root, ".codex-plugin/plugin.json", manifest, 0644)
	for folder, name := range skills {
		scanSkill(t, filepath.Join(root, "skills"), folder, name)
	}
	return root
}

func larkLockFixture(name string) string {
	return fmt.Sprintf(`{"version":3,"skills":{%q:{"source":"open.feishu.cn","sourceType":"well-known","sourceUrl":"https://open.feishu.cn/lark-cli/skills/regular/.well-known/agent-skills/%s.tar.gz","sourceBaseUrl":"https://open.feishu.cn/lark-cli/skills/regular"}},"dismissed":{}}`, name, name)
}

func TestResourceScanRecognizesLarkPackageFromLockWithoutCLI(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "lark-task", "lark-task")
	lockPath := filepath.Join(filepath.Dir(s.store.targetPaths.UserSkills), ".skill-lock.json")
	artifactWrite(t, filepath.Dir(lockPath), filepath.Base(lockPath), larkLockFixture("lark-task"), 0o600)
	s.skillPackageCatalog = func(ctx context.Context) ([]recognizedSkillPackage, []Issue) {
		return larkSkillPackageCatalogWith(ctx, lockPath,
			func(string) (string, error) { return "", exec.ErrNotFound },
			func(context.Context, string, ...string) ([]byte, error) { t.Fatal("ran missing CLI"); return nil, nil },
		)
	}

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 1 || len(result.SkillPackages) != 1 || len(result.Warnings) != 0 {
		t.Fatalf("scan = %+v", result)
	}
	pkg := result.SkillPackages[0]
	if pkg.Source != larkSkillPackageSource || pkg.Version != "" || len(pkg.Members) != 1 || pkg.Members[0].Name != "lark-task" || pkg.Members[0].SkillID != result.Imported[0].ID {
		t.Fatalf("Lark package = %+v", pkg)
	}
}

func TestResourceScanKeepsImportWhenLarkLockIsMalformed(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "local", "local")
	lockPath := filepath.Join(filepath.Dir(s.store.targetPaths.UserSkills), ".skill-lock.json")
	artifactWrite(t, filepath.Dir(lockPath), filepath.Base(lockPath), `{broken`, 0o600)
	s.skillPackageCatalog = func(ctx context.Context) ([]recognizedSkillPackage, []Issue) {
		return larkSkillPackageCatalogWith(ctx, lockPath,
			func(string) (string, error) { return "", exec.ErrNotFound },
			func(context.Context, string, ...string) ([]byte, error) { t.Fatal("ran missing CLI"); return nil, nil },
		)
	}

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 1 || result.Imported[0].Name != "local" || len(result.SkillPackages) != 0 || len(result.Warnings) != 1 || result.Warnings[0].Key != larkSkillPackageSource {
		t.Fatalf("scan = %+v", result)
	}
}

// Break: treating native built-in paths as directory roots or ignoring selected targets loses scopes.
func TestResourceScanIncludesBuiltInsAndRegisteredTargets(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "user", "user")
	scanSkill(t, s.store.targetPaths.SystemSkills, "system", "system")
	dir := targetTestDirectory(t)
	scanSkill(t, filepath.Join(dir, ".agents", "skills"), "local", "local")
	var err error
	doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true, TargetIDs: []string{doc.Config.Targets[2].ID}})
	if len(result.Imported) != 3 || len(result.Candidates) != 0 || len(result.Warnings) != 0 {
		t.Fatalf("scan: %+v", result)
	}
	after, _ := s.GetDocument(context.Background())
	result = scanResources(t, s, ResourceScanRequest{Revision: after.Revision, IncludeUser: true})
	if len(result.Existing) != 2 || len(result.Imported) != 0 {
		t.Fatalf("repeat scope: %+v", result)
	}
	state, err := s.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Repositories) != 0 || len(state.RuleScans) != 0 {
		t.Fatalf("scan state changed: %+v", state)
	}
}

// Break: user-global discovery that only inspects the publication directory misses Codex-native Skills.
func TestResourceScanIncludesAllUserSkillSources(t *testing.T) {
	s, doc := targetTestService(t)
	sources := s.store.targetPaths.normalizedUserSkillSources()
	if len(sources) != 2 {
		t.Fatalf("user sources = %v", sources)
	}
	scanSkill(t, sources[0], "agents-only", "agents-only")
	scanSkill(t, sources[0], "shared", "shared")
	scanSkill(t, sources[1], "codex-only", "codex-only")
	scanSkill(t, sources[1], "shared-copy", "shared")

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 3 || len(result.Existing) != 0 || len(result.Candidates) != 0 || len(result.Warnings) != 0 {
		t.Fatalf("multi-source scan = %+v", result)
	}
	names := []string{result.Imported[0].Name, result.Imported[1].Name, result.Imported[2].Name}
	if !reflect.DeepEqual(names, []string{"agents-only", "shared", "codex-only"}) {
		t.Fatalf("multi-source identities = imported %v, existing %+v", names, result.Existing)
	}

	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	repeated := scanResources(t, s, ResourceScanRequest{Revision: after.Revision, IncludeUser: true})
	if len(repeated.Imported) != 0 || len(repeated.Existing) != 3 || len(repeated.Candidates) != 0 {
		t.Fatalf("repeat multi-source scan = %+v", repeated)
	}
}

// Break: user scans that ignore enabled Codex plugins leave the resource pool
// inconsistent with the Skills Codex can actually invoke.
func TestResourceScanIncludesEnabledCodexPluginCurrentVersion(t *testing.T) {
	s, doc := targetTestService(t)
	artifactWrite(t, filepath.Dir(s.store.targetPaths.UserCodex), filepath.Base(s.store.targetPaths.UserCodex), `
[plugins."enabled@team"]
enabled = true
[plugins."disabled@team"]
enabled = false
`, 0600)
	scanSkill(t, s.store.targetPaths.UserSkills, "native", "native")
	scanCodexPlugin(t, s, "team", "enabled", "0.9.0", map[string]string{"old": "old"})
	scanCodexPlugin(t, s, "team", "enabled", "0.10.0", map[string]string{"current-folder": "current"})
	scanCodexPlugin(t, s, "team", "disabled", "1.0.0", map[string]string{"disabled": "disabled"})

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 2 || len(result.Existing) != 0 || len(result.Warnings) != 0 {
		t.Fatalf("plugin scan = %+v", result)
	}
	resources := map[string]SkillResource{}
	for _, resource := range result.Imported {
		resources[resource.Name] = resource
	}
	if resources["native"].ID == "" || resources["current"].ID == "" || resources["old"].ID != "" || resources["disabled"].ID != "" {
		t.Fatalf("plugin resources = %+v", resources)
	}
	if len(result.SkillPackages) != 1 {
		t.Fatalf("plugin packages = %+v", result.SkillPackages)
	}
	pkg := result.SkillPackages[0]
	if pkg.Source != "codex-plugin:enabled@team" || pkg.Name != "enabled" || pkg.Version != "0.10.0" || len(pkg.Members) != 1 || pkg.Members[0] != (SkillPackageMember{Name: "current", SkillID: resources["current"].ID}) {
		t.Fatalf("enabled plugin package = %+v", pkg)
	}

	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	repeated := scanResources(t, s, ResourceScanRequest{Revision: after.Revision, IncludeUser: true})
	if len(repeated.Imported) != 0 || len(repeated.Existing) != 2 || !reflect.DeepEqual(repeated.SkillPackages, result.SkillPackages) {
		t.Fatalf("repeat plugin scan = %+v", repeated)
	}
}

// Break: malformed version directories must not outrank a valid cached plugin
// version merely because their numeric core is larger.
func TestResourceScanIgnoresInvalidCodexPluginVersions(t *testing.T) {
	s, doc := targetTestService(t)
	artifactWrite(t, filepath.Dir(s.store.targetPaths.UserCodex), filepath.Base(s.store.targetPaths.UserCodex), "[plugins.\"enabled@team\"]\nenabled = true\n", 0600)
	scanCodexPlugin(t, s, "team", "enabled", "1.0.0", map[string]string{"valid": "valid"})
	scanCodexPlugin(t, s, "team", "enabled", "999.0.0+", map[string]string{"invalid": "invalid"})

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 1 || result.Imported[0].Name != "valid" || len(result.SkillPackages) != 1 || result.SkillPackages[0].Version != "1.0.0" {
		t.Fatalf("invalid plugin version selected: %+v", result)
	}
}

func TestCodexPluginSemanticVersions(t *testing.T) {
	for _, value := range []string{"0.0.0", "1.2.3-alpha.1+build.5", "999999999999999999999999.0.1"} {
		if _, ok := parseCodexPluginVersion(value); !ok {
			t.Fatalf("valid semantic version rejected: %q", value)
		}
	}
	for _, value := range []string{"", "v1.2.3", "01.2.3", "1.02.3", "1.2.03", "1.2", "1.2.3-", "1.2.3-01", "1.2.3+", "1.2.3+bad_value"} {
		if _, ok := parseCodexPluginVersion(value); ok {
			t.Fatalf("invalid semantic version accepted: %q", value)
		}
	}

	ordered := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-beta", "1.0.0"}
	for index := 1; index < len(ordered); index++ {
		left, _ := parseCodexPluginVersion(ordered[index-1])
		right, _ := parseCodexPluginVersion(ordered[index])
		if compareCodexPluginVersion(left, right) >= 0 {
			t.Fatalf("semantic version order: %q must precede %q", left.raw, right.raw)
		}
	}
	left, _ := parseCodexPluginVersion("1.0.0+one")
	right, _ := parseCodexPluginVersion("1.0.0+two")
	if compareCodexPluginVersion(left, right) != 0 {
		t.Fatal("build metadata changed semantic version precedence")
	}
}

// Break: a missing or malformed plugin cache must not block independent native
// sources or another enabled plugin from being imported.
func TestResourceScanIsolatesCodexPluginFailures(t *testing.T) {
	s, doc := targetTestService(t)
	artifactWrite(t, filepath.Dir(s.store.targetPaths.UserCodex), filepath.Base(s.store.targetPaths.UserCodex), `
[plugins."missing@team"]
enabled = true
[plugins."broken@team"]
enabled = true
[plugins."valid@team"]
enabled = true
[plugins."escape@../team"]
enabled = true
`, 0600)
	scanSkill(t, s.store.targetPaths.UserSkills, "native", "native")
	broken := scanCodexPlugin(t, s, "team", "broken", "1.0.0", nil)
	artifactWrite(t, broken, ".codex-plugin/plugin.json", `{"name":"other","version":"1.0.0"}`, 0644)
	valid := scanCodexPlugin(t, s, "team", "valid", "2.0.0", map[string]string{"good": "good"})
	artifactWrite(t, valid, ".codex-plugin/plugin.json", `{"name":"valid","version":"2.0.0"}`, 0644)
	artifactWrite(t, filepath.Join(valid, "skills", "bad"), "SKILL.md", "invalid", 0644)

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	resources := map[string]bool{}
	for _, resource := range result.Imported {
		resources[resource.Name] = true
	}
	if !reflect.DeepEqual(resources, map[string]bool{"native": true, "good": true}) {
		t.Fatalf("isolated plugin resources = %+v", result)
	}
	if len(result.Warnings) != 4 {
		t.Fatalf("plugin warnings = %+v", result.Warnings)
	}
	if len(result.SkillPackages) != 1 || result.SkillPackages[0].Source != "codex-plugin:valid@team" || len(result.SkillPackages[0].Members) != 1 || result.SkillPackages[0].Members[0].Name != "good" {
		t.Fatalf("valid plugin package = %+v", result.SkillPackages)
	}
}

func TestResourceScanSkipsCodexPluginsWithoutUserScope(t *testing.T) {
	s, doc := targetTestService(t)
	artifactWrite(t, filepath.Dir(s.store.targetPaths.UserCodex), filepath.Base(s.store.targetPaths.UserCodex), "[plugins.\"enabled@team\"]\nenabled = true\n", 0600)
	scanCodexPlugin(t, s, "team", "enabled", "1.0.0", map[string]string{"plugin": "plugin"})

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision})
	if len(result.Imported) != 0 || len(result.Existing) != 0 || len(result.SkillPackages) != 0 || len(result.Warnings) != 0 {
		t.Fatalf("non-user plugin scan = %+v", result)
	}
	noScanArtifacts(t, s)
}

// Break: treating Codex's marked .system container as one Skill emits a false
// frontmatter warning and hides every valid bundled child.
func TestResourceScanExpandsMarkedCodexSystemSkillContainer(t *testing.T) {
	s, doc := targetTestService(t)
	codexSource := s.store.targetPaths.normalizedUserSkillSources()[1]
	container := filepath.Join(codexSource, ".system")
	artifactWrite(t, container, ".codex-system-skills.marker", "", 0644)
	valid := scanSkill(t, container, "openai-docs", "openai-docs")
	artifactWrite(t, filepath.Join(container, "invalid"), "SKILL.md", "invalid", 0644)

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 1 || result.Imported[0].Name != "openai-docs" || len(result.Warnings) != 1 {
		t.Fatalf("system container scan = %+v", result)
	}
	if result.Warnings[0].Path == container || result.Warnings[0].Path == valid {
		t.Fatalf("container or valid child warned: %+v", result.Warnings)
	}
	if len(result.SkillPackages) != 1 {
		t.Fatalf("recognized packages = %+v", result.SkillPackages)
	}
	pkg := result.SkillPackages[0]
	if pkg.Source != "codex:system" || pkg.Name != "Codex Built-in Skills" || pkg.Version != "" || len(pkg.Members) != 1 || pkg.Members[0].Name != "openai-docs" || pkg.Members[0].SkillID != result.Imported[0].ID {
		t.Fatalf("Codex package = %+v", pkg)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil || !reflect.DeepEqual(after.Config.Resources.SkillPackages, result.SkillPackages) {
		t.Fatalf("persisted packages = %+v err=%v", after.Config.Resources.SkillPackages, err)
	}
}

func TestResourceScanDoesNotExpandSystemContainerOutsideConfiguredCodexSource(t *testing.T) {
	s, doc := targetTestService(t)
	container := filepath.Join(s.store.targetPaths.UserSkills, ".system")
	artifactWrite(t, container, ".codex-system-skills.marker", "", 0644)
	scanSkill(t, container, "openai-docs", "openai-docs")

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 0 || len(result.SkillPackages) != 0 || len(result.Warnings) != 1 || result.Warnings[0].Path != container {
		t.Fatalf("non-Codex container expanded: %+v", result)
	}
}

// Break: package catalogs that are not mapped in the same transaction can
// point at stale IDs or omit expected-but-missing members.
func TestResourceScanMapsInjectedSkillPackageCatalog(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "installed", "installed")
	s.skillPackageCatalog = func(context.Context) ([]recognizedSkillPackage, []Issue) {
		return []recognizedSkillPackage{{
			ID:      stableSkillPackageID("cli:lark-cli"),
			Name:    "Lark CLI",
			Source:  "cli:lark-cli",
			Version: "1.0.100",
			Members: []recognizedSkillPackageMember{{Name: "installed"}, {Name: "missing"}},
		}}, nil
	}

	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 1 || len(result.SkillPackages) != 1 {
		t.Fatalf("package scan = %+v", result)
	}
	members := result.SkillPackages[0].Members
	if len(members) != 2 || members[0].Name != "installed" || members[0].SkillID != result.Imported[0].ID || members[1] != (SkillPackageMember{Name: "missing"}) {
		t.Fatalf("mapped members = %+v", members)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil || !reflect.DeepEqual(after.Config.Resources.SkillPackages, result.SkillPackages) {
		t.Fatalf("persisted packages = %+v err=%v", after.Config.Resources.SkillPackages, err)
	}
}

// Break: transient recognizer failures must not erase the last authoritative
// package relationship.
func TestResourceScanRetainsSkillPackageAfterRecognizerFailure(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "installed", "installed")
	verified := recognizedSkillPackage{
		ID:      stableSkillPackageID("cli:lark-cli"),
		Name:    "Lark CLI",
		Source:  "cli:lark-cli",
		Version: "1.0.100",
		Members: []recognizedSkillPackageMember{{Name: "installed"}},
	}
	s.skillPackageCatalog = func(context.Context) ([]recognizedSkillPackage, []Issue) {
		return []recognizedSkillPackage{verified}, nil
	}
	first := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(first.SkillPackages) != 1 {
		t.Fatalf("initial package scan = %+v", first)
	}
	afterFirst, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	persisted := append([]SkillPackage(nil), afterFirst.Config.Resources.SkillPackages...)
	s.skillPackageCatalog = func(context.Context) ([]recognizedSkillPackage, []Issue) {
		return nil, []Issue{{Code: ErrScanWarning, Message: "unable to recognize Skill Package", Detail: "lark-cli timed out"}}
	}

	second := scanResources(t, s, ResourceScanRequest{Revision: afterFirst.Revision, IncludeUser: true})
	if len(second.SkillPackages) != 0 || len(second.Warnings) != 1 {
		t.Fatalf("failed recognition result = %+v", second)
	}
	afterFailure, err := s.GetDocument(context.Background())
	if err != nil || !reflect.DeepEqual(afterFailure.Config.Resources.SkillPackages, persisted) {
		t.Fatalf("recognizer failure changed packages: %+v err=%v", afterFailure.Config.Resources.SkillPackages, err)
	}
}

// Break: unbounded traversal, missing root checks, or failure to prune build trees exposes unwanted candidates.
func TestResourceScanRootFindsNestedAgentsSkillsWithinDepth(t *testing.T) {
	for _, mode := range []string{"depth-one", "default", "native-root"} {
		t.Run(mode, func(t *testing.T) {
			s, doc := targetTestService(t)
			root := targetTestDirectory(t)
			for _, rel := range []string{".", "one", "one/two", "one/two/three", "one/two/three/four", "node_modules/package", "build/generated", "vendor/package", ".git/private"} {
				scanSkill(t, filepath.Join(root, rel, ".agents", "skills"), "skill", strings.ReplaceAll(rel, "/", "-"))
			}
			request := ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}
			want := 4
			if mode == "depth-one" {
				request.MaxDepth, want = 1, 2
			} else if mode == "native-root" {
				request.Roots, want = []string{filepath.Join(root, "one", ".agents", "skills")}, 1
			}
			result := scanResources(t, s, request)
			if len(result.Candidates) != want {
				t.Fatalf("%s: %+v", mode, result)
			}
			if mode == "native-root" && result.Candidates[0].Path != filepath.Join(root, "one") {
				t.Fatalf("native root: %+v", result)
			}
			noScanArtifacts(t, s)
		})
	}
}

// Break: following descendant or .agents links discovers external directories; rejecting Skill leaf links loses valid Skills.
func TestResourceScanDoesNotFollowDirectorySymlinks(t *testing.T) {
	s, doc := targetTestService(t)
	root, outside := targetTestDirectory(t), targetTestDirectory(t)
	native := filepath.Join(outside, ".agents", "skills")
	skill := scanSkill(t, native, "outside", "outside")
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, ".agents"), filepath.Join(root, ".agents")); err != nil {
		t.Fatal(err)
	}
	if got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}); len(got.Candidates) != 0 {
		t.Fatalf("followed directory link: %+v", got)
	}
	if err := os.Remove(filepath.Join(root, ".agents")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".agents", "skills"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(skill, filepath.Join(root, ".agents", "skills", "linked-skill")); err != nil {
		t.Fatal(err)
	}
	got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}})
	if len(got.Candidates) != 1 || len(got.Candidates[0].Skills) != 1 {
		t.Fatalf("safe Skill link: %+v", got)
	}
}

// Break: custom roots must recognize registered locations and publish complete immutable versions.
func TestResourceScanImportsKnownTargetSkills(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	source := scanSkill(t, filepath.Join(root, ".agents", "skills"), "review", "review")
	artifactWrite(t, source, "references/a.txt", "reference", 0644)
	doc, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root, root}, TargetIDs: []string{doc.Config.Targets[2].ID}})
	if len(result.Imported) != 1 || len(result.Candidates) != 0 {
		t.Fatalf("known scan: %+v", result)
	}
	data, err := NewSkillArtifactStore(s.store.paths).ReadFile(result.Imported[0], "references/a.txt")
	if err != nil || string(data) != "reference" {
		t.Fatalf("artifact: %q %v", data, err)
	}
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSkillArtifactStore(s.store.paths).ReadFile(result.Imported[0], "SKILL.md"); err != nil {
		t.Fatal(err)
	}
}

// Break: discovering an unknown Skill directory must register its scope without importing artifacts.
func TestResourceScanReturnsUnknownDirectoryCandidate(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	skill := scanSkill(t, filepath.Join(root, ".agents", "skills"), "review", "review")
	got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root, root}})
	if len(got.Candidates) != 1 || len(got.Imported) != 0 {
		t.Fatalf("candidate: %+v", got)
	}
	candidate := got.Candidates[0]
	if !strings.HasPrefix(candidate.ID, "candidate_") || candidate.Path != root || !candidate.Capabilities.Skills || !candidate.Capabilities.Available || len(candidate.Skills) != 1 || candidate.Skills[0].Path != skill || len(candidate.Skills[0].ContentHash) != 64 {
		t.Fatalf("candidate: %+v", candidate)
	}
	after, _ := s.GetDocument(context.Background())
	if got := directoryScanPaths(after.Config); !reflect.DeepEqual(got, []string{root}) || len(after.Config.Resources.Skills) != 0 {
		t.Fatalf("scan did not register only the directory: %+v", after)
	}
	noScanArtifacts(t, s)
}

// Break: aborting on malformed, unsafe, or duplicate-name siblings discards valid Skills.
func TestResourceScanContinuesAfterMalformedSibling(t *testing.T) {
	s, doc := targetTestService(t)
	location := s.store.targetPaths.UserSkills
	artifactWrite(t, filepath.Join(location, "a-invalid"), "SKILL.md", "invalid", 0644)
	scanSkill(t, location, "b-valid", "valid")
	scanSkill(t, location, "c-duplicate", "valid")
	scanSkill(t, location, "d-other", "other")
	artifactWrite(t, filepath.Join(location, "e-unsafe"), "SKILL.md", artifactMarkdown, 0644)
	outside := filepath.Join(targetTestDirectory(t), "secret")
	artifactWrite(t, filepath.Dir(outside), "secret", "secret", 0644)
	if err := os.Symlink(outside, filepath.Join(location, "e-unsafe", "escape")); err != nil {
		t.Fatal(err)
	}
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.Imported) != 2 || len(result.Warnings) != 3 {
		t.Fatalf("siblings: %+v", result)
	}
	for _, w := range result.Warnings {
		if w.Path == "" || w.Detail == "" || w.Blocking {
			t.Fatalf("warning: %+v", w)
		}
	}
}

// Break: acceptance must import only selected cached Skills and retain the directory registered by scan.
func TestAcceptTargetCandidateImportsSelectedSkillsAtomically(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	location := filepath.Join(root, ".agents", "skills")
	selected := scanSkill(t, location, "selected", "selected")
	unselected := scanSkill(t, location, "other", "other")
	candidate := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}).Candidates[0]
	doc, _ = s.GetDocument(context.Background())
	artifactWrite(t, unselected, "SKILL.md", "now invalid", 0644)
	accepted, err := s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: candidate.ID, Name: "Notes", SkillPaths: []string{selected}})
	if err != nil {
		t.Fatal(err)
	}
	doc.Config.Targets[2].PendingSkillImport = false
	if len(accepted.Config.Targets) != 3 || !reflect.DeepEqual(accepted.Config.Targets, doc.Config.Targets) || len(accepted.Config.Resources.Skills) != 1 || accepted.Config.Resources.Skills[0].Name != "selected" {
		t.Fatalf("accepted: %+v", accepted)
	}
	if _, err := s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{Revision: accepted.Revision, CandidateID: candidate.ID, SkillPaths: []string{selected}}); !IsCode(err, ErrTargetNotFound) {
		t.Fatalf("reused candidate: %v", err)
	}
}

// Break: cancellation during progress must leave both authoritative metadata and artifacts absent.
func TestResourceScanCancellationPublishesNothing(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got, err := s.ScanResources(ctx, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, func(p ScanProgress) {
		if !p.Done {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || !got.Canceled || len(got.Imported) != 0 || len(got.Candidates) != 0 {
		t.Fatalf("cancellation: %+v %v", got, err)
	}
	after, _ := s.GetDocument(context.Background())
	if !reflect.DeepEqual(doc, after) {
		t.Fatal("canceled scan published metadata")
	}
	noScanArtifacts(t, s)
}

// Break: failures after artifact import must remove only this operation's new artifacts.
func TestResourceScanUpdateFailureCleansOnlyNewArtifacts(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	first := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}).Imported[0]
	doc, _ = s.GetDocument(context.Background())
	scanSkill(t, s.store.targetPaths.UserSkills, "two", "two")
	s.store.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	got, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, nil)
	if err == nil || len(got.Imported) != 0 {
		t.Fatalf("failure: %+v %v", got, err)
	}
	entries, err := os.ReadDir(s.store.paths.Skills)
	if err != nil || len(entries) != 1 || entries[0].Name() != first.ID {
		t.Fatalf("cleanup: %v %v", entries, err)
	}
}

// Break: selected paths and fingerprints must be bound to the server's candidate, never the client's input.
func TestAcceptTargetCandidateRejectsUnknownChangedAndStale(t *testing.T) {
	for _, mode := range []string{"unknown", "unselected", "changed", "stale", "write-failure", "cancel-after-import"} {
		t.Run(mode, func(t *testing.T) {
			s, doc := targetTestService(t)
			root := targetTestDirectory(t)
			skill := scanSkill(t, filepath.Join(root, ".agents", "skills"), "one", "one")
			candidate := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}).Candidates[0]
			doc, _ = s.GetDocument(context.Background())
			request := AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: candidate.ID, SkillPaths: []string{skill}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "unknown":
				request.CandidateID = "candidate_unknown"
			case "unselected":
				request.SkillPaths = []string{artifactFixture(t)}
			case "changed":
				artifactWrite(t, skill, "added.txt", "changed", 0644)
			case "stale":
				request.Revision = "stale"
			case "write-failure":
				s.store.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
			case "cancel-after-import":
				s.store.writeFile = func(string, []byte, os.FileMode) error {
					entries, err := os.ReadDir(s.store.paths.Skills)
					if err != nil || len(entries) != 1 {
						t.Fatalf("selected Skill was not staged: %v %v", entries, err)
					}
					cancel()
					return ctx.Err()
				}
			}
			if _, err := s.AcceptTargetCandidate(ctx, request); err == nil {
				t.Fatal("invalid acceptance succeeded")
			}
			after, _ := s.GetDocument(context.Background())
			if !reflect.DeepEqual(doc, after) {
				t.Fatalf("failed acceptance changed metadata: %+v", after)
			}
			noScanArtifacts(t, s)
		})
	}
}

// Break: pending candidates must be independently isolated from returned buffers and concurrent scans.
func TestResourceScanCandidateCacheConcurrentAndDefensive(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	skill := scanSkill(t, filepath.Join(root, ".agents", "skills"), "one", "one")
	const count = 6
	var wg sync.WaitGroup
	results := make(chan ResourceScanResult, count)
	errs := make(chan error, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, nil)
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	succeeded := 0
	for err := range errs {
		if err == nil {
			succeeded++
		} else if !IsCode(err, ErrEnvironmentStale) {
			t.Fatal(err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("concurrent scans published the same revision %d times", succeeded)
	}
	ids := map[string]bool{}
	for r := range results {
		if len(r.Candidates) == 0 {
			continue
		}
		c := r.Candidates[0]
		if ids[c.ID] {
			t.Fatal("duplicate candidate ID")
		}
		ids[c.ID] = true
		c.Skills[0].Path = "/untrusted"
		c.Skills[0].ContentHash = "tampered"
		c.Skills[0].Files[0] = "tampered"
	}
	if len(ids) != 1 {
		t.Fatalf("successful scan candidates = %d", len(ids))
	}
	doc, _ = s.GetDocument(context.Background())
	for id := range ids {
		if _, err := s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: id, SkillPaths: []string{skill}}); err != nil {
			t.Fatal(err)
		}
		break
	}
}

// Break: changing a valid source between discovery and import must warn and retain unchanged siblings.
func TestResourceScanChangedSourceKeepsValidSibling(t *testing.T) {
	s, doc := targetTestService(t)
	first := scanSkill(t, s.store.targetPaths.UserSkills, "a-changing", "changing")
	scanSkill(t, s.store.targetPaths.UserSkills, "b-stable", "stable")
	changed := false
	got, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, func(p ScanProgress) {
		if p.Path == first && !changed {
			changed = true
			artifactWrite(t, first, "added.txt", "changed after inspection", 0644)
		}
	})
	if err != nil || len(got.Imported) != 1 || got.Imported[0].Name != "stable" || len(got.Warnings) != 1 {
		t.Fatalf("changed source: %+v %v", got, err)
	}
	entries, err := os.ReadDir(s.store.paths.Skills)
	if err != nil || len(entries) != 1 || entries[0].Name() != got.Imported[0].ID {
		t.Fatalf("unpublished changed artifact: %v %v", entries, err)
	}
}

// Break: a linked .agents parent must never be traversed even for a built-in native location.
func TestResourceScanBuiltInDoesNotFollowAgentsLink(t *testing.T) {
	s, doc := targetTestService(t)
	outside := targetTestDirectory(t)
	scanSkill(t, filepath.Join(outside, "skills"), "outside", "outside")
	parent := filepath.Dir(s.store.targetPaths.UserSkills)
	if err := os.MkdirAll(filepath.Dir(parent), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, parent); err != nil {
		t.Fatal(err)
	}
	got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(got.Imported) != 0 || len(got.Warnings) != 1 {
		t.Fatalf("linked .agents traversed: %+v", got)
	}
	noScanArtifacts(t, s)
}

// Break: values outside the documented range must clamp, without widening normal scans.
func TestResourceScanDepthClamps(t *testing.T) {
	for _, tc := range []struct{ depth, want int }{{-4, 2}, {6, 7}, {99, 7}} {
		s, doc := targetTestService(t)
		root := targetTestDirectory(t)
		path := root
		for i := 0; i < 8; i++ {
			scanSkill(t, filepath.Join(path, ".agents", "skills"), "one", "one")
			path = filepath.Join(path, "child")
		}
		got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}, MaxDepth: tc.depth})
		if len(got.Candidates) != tc.want {
			t.Fatalf("depth %d: %d candidates, want %d", tc.depth, len(got.Candidates), tc.want)
		}
	}
}

// Break: a revision changing during inspection must prevent every artifact and metadata publication.
func TestResourceScanStaleAfterDiscoveryPublishesNothing(t *testing.T) {
	s, doc := targetTestService(t)
	skill := scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	changed := false
	got, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, func(p ScanProgress) {
		if p.Path == skill && !changed {
			changed = true
			_, e := s.SaveDefaults(context.Background(), SaveDefaultsRequest{Revision: doc.Revision, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "Other edit"}}})
			if e != nil {
				t.Fatal(e)
			}
		}
	})
	if !IsCode(err, ErrEnvironmentStale) || len(got.Imported) != 0 {
		t.Fatalf("stale: %+v %v", got, err)
	}
	noScanArtifacts(t, s)
}

// Break: failing a later selection must remove copies already made earlier in the same acceptance.
func TestAcceptTargetCandidateChangedLaterSelectionCleansEarlierImport(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	location := filepath.Join(root, ".agents", "skills")
	first := scanSkill(t, location, "a-first", "first")
	second := scanSkill(t, location, "b-second", "second")
	candidate := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}).Candidates[0]
	doc, _ = s.GetDocument(context.Background())
	artifactWrite(t, second, "change.txt", "changed", 0644)
	_, err := s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: candidate.ID, SkillPaths: []string{first, second}})
	if !IsCode(err, ErrInvalidSkill) {
		t.Fatalf("changed selection: %v", err)
	}
	after, _ := s.GetDocument(context.Background())
	if !reflect.DeepEqual(doc, after) {
		t.Fatal("partial metadata persisted")
	}
	noScanArtifacts(t, s)
}

// Break: cancellation after the immutable copy exists must clean the unpublished copy.
func TestResourceScanCancellationAfterImportCleansArtifacts(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	copied := false
	s.store.writeFile = func(string, []byte, os.FileMode) error {
		entries, err := os.ReadDir(s.store.paths.Skills)
		if err != nil || len(entries) != 1 {
			t.Fatalf("copy not staged before publication: %v %v", entries, err)
		}
		copied = true
		cancel()
		return ctx.Err()
	}
	got, err := s.ScanResources(ctx, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, nil)
	if !copied || !errors.Is(err, context.Canceled) || !got.Canceled || len(got.Imported) != 0 {
		t.Fatalf("cancellation after import: %+v %v", got, err)
	}
	after, _ := s.GetDocument(context.Background())
	if !reflect.DeepEqual(doc, after) {
		t.Fatal("canceled metadata published")
	}
	noScanArtifacts(t, s)
}

// Break: a sync error after metadata rename must not delete an already referenced immutable copy.
func TestResourceScanWriteErrorPreservesPublishedArtifacts(t *testing.T) {
	s, doc := targetTestService(t)
	scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	s.store.writeFile = func(path string, data []byte, mode os.FileMode) error {
		if err := atomicWriteFile(path, data, mode); err != nil {
			return err
		}
		return errors.New("directory sync failed after rename")
	}
	if _, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, nil); err == nil {
		t.Fatal("write error suppressed")
	}
	after, err := s.GetDocument(context.Background())
	if err != nil || len(after.Config.Resources.Skills) != 1 {
		t.Fatalf("published metadata: %+v %v", after, err)
	}
	if _, err := NewSkillArtifactStore(s.store.paths).ReadFile(after.Config.Resources.Skills[0], "SKILL.md"); err != nil {
		t.Fatalf("published artifact removed: %v", err)
	}
}

// Break: an unavailable registered target warns while other selected scopes still import.
func TestResourceScanWarnsUnavailableTargetAndContinues(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	doc, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true, TargetIDs: []string{doc.Config.Targets[2].ID}})
	if len(got.Imported) != 1 || len(got.Warnings) != 1 || got.Warnings[0].Path != root {
		t.Fatalf("unavailable target: %+v", got)
	}
}

// Break: swapping a native directory parent to a symlink after inspection must not bypass traversal safety at import.
func TestResourceScanRechecksNativeDirectoryBeforeImport(t *testing.T) {
	s, doc := targetTestService(t)
	first := scanSkill(t, s.store.targetPaths.UserSkills, "one", "one")
	outside := targetTestDirectory(t)
	scanSkill(t, filepath.Join(outside, "skills"), "one", "one")
	changed := false
	got, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, IncludeUser: true}, func(p ScanProgress) {
		if p.Path == first && !changed {
			changed = true
			parent := filepath.Dir(s.store.targetPaths.UserSkills)
			if err := os.Rename(parent, parent+"-original"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, parent); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err != nil || len(got.Imported) != 0 || len(got.Warnings) != 1 {
		t.Fatalf("changed parent: %+v %v", got, err)
	}
	noScanArtifacts(t, s)
}

// Break: resolving fixed native-root components before Lstat must not turn linked locations into outside scan roots.
func TestResourceScanDirectNativeRootRejectsDirectoryLinks(t *testing.T) {
	for _, component := range []string{".agents", "skills"} {
		for _, known := range []bool{false, true} {
			name := component + "-unknown"
			if known {
				name = component + "-known"
			}
			t.Run(name, func(t *testing.T) {
				s, doc := targetTestService(t)
				root, outside := targetTestDirectory(t), targetTestDirectory(t)
				scanSkill(t, filepath.Join(outside, ".agents", "skills"), "outside", "outside")
				source, destination := filepath.Join(outside, ".agents"), filepath.Join(root, ".agents")
				if component == "skills" {
					if err := os.Mkdir(destination, 0755); err != nil {
						t.Fatal(err)
					}
					source, destination = filepath.Join(source, "skills"), filepath.Join(destination, "skills")
				}
				if err := os.Symlink(source, destination); err != nil {
					t.Fatal(err)
				}
				if known {
					var err error
					doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: outside})
					if err != nil {
						t.Fatal(err)
					}
				}
				got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{filepath.Join(root, ".agents", "skills")}})
				if len(got.Candidates) != 0 || len(got.Imported) != 0 || len(got.Existing) != 0 || len(got.Warnings) != 1 || got.Warnings[0].Code != ErrSkillLinkUnsafe {
					t.Fatalf("direct linked native root: %+v", got)
				}
				after, err := s.GetDocument(context.Background())
				if err != nil || !reflect.DeepEqual(doc, after) {
					t.Fatalf("linked root changed metadata: %+v %v", after, err)
				}
				noScanArtifacts(t, s)
			})
		}
	}
}

// Break: rejecting native-root links must still normalize a legitimately selected containing target-root alias once.
func TestResourceScanDirectNativeRootNormalizesTargetRootAlias(t *testing.T) {
	for _, known := range []bool{false, true} {
		name := "unknown"
		if known {
			name = "known"
		}
		t.Run(name, func(t *testing.T) {
			s, doc := targetTestService(t)
			root := targetTestDirectory(t)
			skill := scanSkill(t, filepath.Join(root, ".agents", "skills"), "one", "one")
			alias := filepath.Join(targetTestDirectory(t), "target-alias")
			if err := os.Symlink(root, alias); err != nil {
				t.Fatal(err)
			}
			if known {
				var err error
				doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: alias})
				if err != nil {
					t.Fatal(err)
				}
			}
			got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{filepath.Join(alias, ".agents", "skills")}})
			if len(got.Warnings) != 0 {
				t.Fatalf("target alias warning: %+v", got)
			}
			if known {
				if len(got.Imported) != 1 || len(got.Candidates) != 0 {
					t.Fatalf("known target alias: %+v", got)
				}
			} else {
				if len(got.Imported) != 0 || len(got.Candidates) != 1 || got.Candidates[0].Path != root || got.Candidates[0].Skills[0].Path != skill {
					t.Fatalf("target alias candidate: %+v", got)
				}
				noScanArtifacts(t, s)
			}
		})
	}
}

func TestResourceScanDiscoversBuiltInClaudeAndCustomProjectPaths(t *testing.T) {
	for _, tc := range []struct {
		name       string
		relative   string
		custom     []string
		directRoot bool
	}{
		{name: "built-in Claude", relative: ".claude/skills"},
		{name: "custom nested", relative: "tools/agent-skills", custom: []string{"tools/agent-skills"}},
		{name: "direct Claude root", relative: ".claude/skills", directRoot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, doc := targetTestService(t)
			if len(tc.custom) != 0 {
				var err error
				doc, err = s.SaveSkillDiscoveryPaths(context.Background(), SaveSkillDiscoveryPathsRequest{Revision: doc.Revision, Paths: tc.custom})
				if err != nil {
					t.Fatal(err)
				}
			}
			root := targetTestDirectory(t)
			skill := scanSkill(t, filepath.Join(root, filepath.FromSlash(tc.relative)), "review", "review")
			scanRoot := root
			if tc.directRoot {
				scanRoot = filepath.Join(root, filepath.FromSlash(tc.relative))
			}
			got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{scanRoot}})
			if len(got.Warnings) != 0 || len(got.Candidates) != 1 || len(got.Candidates[0].Skills) != 1 || got.Candidates[0].Path != root || got.Candidates[0].Skills[0].Path != skill {
				t.Fatalf("result = %+v", got)
			}
		})
	}
}

func TestResourceScanTreatsAgentsToClaudeLinkAsDeduplicatedProjectAlias(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	skill := scanSkill(t, filepath.Join(root, ".claude", "skills"), "review", "review")
	if err := os.Mkdir(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.FromSlash("../.claude/skills"), filepath.Join(root, ".agents", "skills")); err != nil {
		t.Fatal(err)
	}

	got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}})
	if len(got.Warnings) != 0 || len(got.Candidates) != 1 || len(got.Candidates[0].Skills) != 1 || got.Candidates[0].Skills[0].Path != skill {
		t.Fatalf("result = %+v", got)
	}
}

func TestResourceScanRejectsLinkedCustomDiscoveryContainer(t *testing.T) {
	s, doc := targetTestService(t)
	var err error
	doc, err = s.SaveSkillDiscoveryPaths(context.Background(), SaveSkillDiscoveryPathsRequest{Revision: doc.Revision, Paths: []string{"tools/agent-skills"}})
	if err != nil {
		t.Fatal(err)
	}
	root, outside := targetTestDirectory(t), targetTestDirectory(t)
	scanSkill(t, filepath.Join(outside, "agent-skills"), "outside", "outside")
	if err := os.Symlink(outside, filepath.Join(root, "tools")); err != nil {
		t.Fatal(err)
	}

	got := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}})
	if len(got.Candidates) != 0 || len(got.Imported) != 0 || len(got.Warnings) != 1 || got.Warnings[0].Code != ErrSkillLinkUnsafe {
		t.Fatalf("result = %+v", got)
	}
}

func TestAcceptTargetCandidateImportsSkillFromCustomDiscoveryPath(t *testing.T) {
	s, doc := targetTestService(t)
	var err error
	doc, err = s.SaveSkillDiscoveryPaths(context.Background(), SaveSkillDiscoveryPathsRequest{Revision: doc.Revision, Paths: []string{"tools/agent-skills"}})
	if err != nil {
		t.Fatal(err)
	}
	root := targetTestDirectory(t)
	skill := scanSkill(t, filepath.Join(root, "tools", "agent-skills"), "review", "review")
	candidate := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}).Candidates[0]
	afterScan, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{
		Revision: afterScan.Revision, CandidateID: candidate.ID, SkillPaths: []string{skill},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(accepted.Config.Resources.Skills) != 1 || accepted.Config.Resources.Skills[0].Name != "review" {
		t.Fatalf("accepted = %+v", accepted.Config.Resources.Skills)
	}
}
