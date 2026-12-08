package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func stringPointer(value string) *string            { return &value }
func boolPointer(value bool) *bool                  { return &value }
func adapterPointer(value AdapterName) *AdapterName { return &value }

type serviceAdapter struct {
	name               string
	targets            map[string]Target
	applyStatus        map[string]ApplyStatus
	doctorIssues       []Issue
	inspectErr         error
	inspectErrByTarget map[string]error
	inspectFunc        func(context.Context, Target) (Snapshot, error)
	snapshots          map[string]Snapshot
}

type poolDefaultsServiceAdapter struct {
	*serviceAdapter
	snapshot            Snapshot
	err                 error
	repositorySnapshots map[string]Snapshot
}

func (a *poolDefaultsServiceAdapter) InspectPoolDefaults(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if a.err != nil {
		return Snapshot{}, a.err
	}
	return a.snapshot, nil
}

func (a *poolDefaultsServiceAdapter) InspectPoolRepository(ctx context.Context, path string) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if snapshot, ok := a.repositorySnapshots[path]; ok {
		return snapshot, nil
	}
	target, err := a.Identify(ctx, path)
	if err != nil {
		return Snapshot{}, err
	}
	return a.Inspect(ctx, target)
}

func (a *serviceAdapter) Name() string {
	if a.name != "" {
		return a.name
	}
	return "test"
}
func (a *serviceAdapter) Identify(ctx context.Context, path string) (Target, error) {
	if err := ctx.Err(); err != nil {
		return Target{}, err
	}
	if target, ok := a.targets[path]; ok {
		return target, nil
	}
	return Target{}, errors.New("unknown repository: " + path)
}
func (a *serviceAdapter) Inspect(ctx context.Context, target Target) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if a.inspectFunc != nil {
		return a.inspectFunc(ctx, target)
	}
	if a.inspectErr != nil {
		return Snapshot{}, a.inspectErr
	}
	if err := a.inspectErrByTarget[target.ID]; err != nil {
		return Snapshot{}, err
	}
	if snapshot, ok := a.snapshots[target.ID]; ok {
		snapshot.Target = target
		return snapshot, nil
	}
	return Snapshot{Target: target, Fingerprint: "fp-" + target.ID, Values: map[string][]OriginValue{}}, nil
}
func (a *serviceAdapter) Plan(resolved ResolvedEnvironment, snapshot Snapshot) ChangePlan {
	desired := map[string]FieldIntent{}
	for key, field := range resolved.Git {
		desired[key] = field.Intent
	}
	return ChangePlan{
		Adapter: a.Name(), Target: snapshot.Target, RepoPath: resolved.RepoPath,
		Fingerprint: snapshot.Fingerprint, Snapshot: snapshot, Desired: desired,
	}
}
func (a *serviceAdapter) Apply(_ context.Context, plan ChangePlan) ApplyResult {
	status := a.applyStatus[plan.Target.ID]
	if status == "" {
		status = ApplySuccess
	}
	return ApplyResult{Target: plan.Target, Status: status, Fingerprint: "after-" + plan.Target.ID}
}
func (a *serviceAdapter) Doctor(context.Context, Target, ResolvedEnvironment) []Issue {
	return append([]Issue(nil), a.doctorIssues...)
}

func newTestEnvironmentService(t *testing.T, adapters ...Adapter) (*Service, string) {
	t.Helper()
	isolatePoolScanHome(t)
	configPath := filepath.Join(t.TempDir(), "config.json")
	service := NewService(configPath, adapters...)
	next := 0
	service.idGenerator = func(prefix string) (string, error) {
		next++
		return prefix + "test" + string(rune('0'+next)), nil
	}
	service.now = func() time.Time {
		return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	}
	return service, configPath
}

func newPoolScanService(t *testing.T, snapshots map[string]Snapshot) (*Service, string, string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	canonicalRepo := canonicalTestPath(t, repo)
	gitTarget := Target{Adapter: "git", ID: "git-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".git", "config")}
	codexTarget := Target{Adapter: "codex", ID: "codex-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".codex", "config.toml")}
	service, _ := newTestEnvironmentService(t,
		&serviceAdapter{name: "git", targets: map[string]Target{canonicalRepo: gitTarget}, snapshots: snapshots},
		&serviceAdapter{name: "codex", targets: map[string]Target{canonicalRepo: codexTarget}, snapshots: snapshots},
	)
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	doc = enableAllTestSettingFields(t, service, doc)
	name := "Root"
	autoDiscover := true
	doc, err = service.SaveRule(context.Background(), SaveRuleRequest{
		Revision: doc.Revision, Name: &name, Path: stringPointer(root), Recursive: boolPointer(true), AutoDiscover: &autoDiscover,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service, canonicalRepo, doc.Revision
}

func TestServiceSavePresetUpsertsConcreteRequestValuesAsReferences(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name := "Company"
	saved, err := service.SavePreset(ctx, SavePresetRequest{
		Revision: doc.Revision,
		Name:     &name,
		Git:      FieldMap{"user.email": {Mode: ModeSet, Value: "dev@example.com"}},
		Codex:    FieldMap{"model": {Mode: ModeSet, Value: "gpt-6"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Config.Resources.Settings) != 2 {
		t.Fatalf("pool = %+v", saved.Config.Resources.Settings)
	}
	preset := saved.Config.Presets[0]
	for key, intent := range map[string]FieldIntent{
		"user.email": preset.Git["user.email"],
		"model":      preset.Codex["model"],
	} {
		if intent.Mode != ModeSet || intent.Value != "" || intent.PoolItemID == "" {
			t.Fatalf("%s intent = %+v", key, intent)
		}
	}
	updated, err := service.SavePreset(ctx, SavePresetRequest{
		Revision: saved.Revision,
		ID:       preset.ID,
		Git:      FieldMap{"user.email": {Mode: ModeSet, Value: "dev@example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Config.Resources.Settings) != 3 {
		t.Fatalf("manual source instance was not preserved: %+v", updated.Config.Resources.Settings)
	}
}

func TestServiceSavePresetConcreteValueRestoresIgnoredIdentity(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	created, err := service.SavePoolItem(ctx, SavePoolItemRequest{
		Revision: doc.Revision,
		Adapter:  adapterPointer(AdapterGit),
		Field:    stringPointer("user.email"),
		Value:    stringPointer("dev@example.com"),
	})
	if err != nil {
		t.Fatal(err)
	}
	ignored, err := service.IgnorePoolItem(ctx, IgnorePoolItemRequest{
		Revision: created.Revision,
		ID:       created.Config.Resources.Settings[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	name := "Restored"
	saved, err := service.SavePreset(ctx, SavePresetRequest{
		Revision: ignored.Revision,
		Name:     &name,
		Git:      FieldMap{"user.email": {Mode: ModeSet, Value: "dev@example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Config.Resources.Settings) != 1 || len(saved.Config.Resources.IgnoredSettings) != 1 || saved.Config.Presets[0].Git["user.email"].PoolItemID == "" {
		t.Fatalf("config = %+v", saved.Config)
	}
}

func TestServicePoolLifecycleAndIgnoreRestore(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.SavePoolItem(ctx, SavePoolItemRequest{
		Revision: doc.Revision,
		Adapter:  adapterPointer(AdapterGit),
		Field:    stringPointer("user.email"),
		Value:    stringPointer("dev@example.com"),
		Name:     stringPointer("Company email"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Config.Resources.Settings) != 1 || created.Config.Resources.Settings[0].Name != "Company email" {
		t.Fatalf("created pool = %+v", created.Config.Resources)
	}
	item := created.Config.Resources.Settings[0]
	ignored, err := service.IgnorePoolItem(ctx, IgnorePoolItemRequest{Revision: created.Revision, ID: item.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(ignored.Config.Resources.Settings) != 0 || len(ignored.Config.Resources.IgnoredSettings) != 1 {
		t.Fatalf("ignored pool = %+v", ignored.Config.Resources)
	}
	restored, err := service.RestoreIgnoredPoolItem(ctx, RestoreIgnoredPoolItemRequest{
		Revision: ignored.Revision,
		Adapter:  AdapterGit,
		Field:    "user.email",
		Value:    "dev@example.com",
		Source:   ignored.Config.Resources.IgnoredSettings[0].Source,
		Name:     "Restored email",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Config.Resources.Settings) != 1 || len(restored.Config.Resources.IgnoredSettings) != 0 {
		t.Fatalf("restored pool = %+v", restored.Config.Resources)
	}
	if restored.Config.Resources.Settings[0].ID == item.ID || restored.Config.Resources.Settings[0].Name != "Restored email" {
		t.Fatalf("restored item = %+v", restored.Config.Resources.Settings[0])
	}
}

func TestServicePoolEditDeleteAndDuplicateProtection(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	created, err := service.SavePoolItem(ctx, SavePoolItemRequest{
		Revision: doc.Revision,
		Adapter:  adapterPointer(AdapterCodex),
		Field:    stringPointer("model"),
		Value:    stringPointer("gpt-6"),
	})
	if err != nil {
		t.Fatal(err)
	}
	item := created.Config.Resources.Settings[0]
	duplicate, err := service.SavePoolItem(ctx, SavePoolItemRequest{
		Revision: created.Revision,
		Adapter:  adapterPointer(AdapterCodex),
		Field:    stringPointer("model"),
		Value:    stringPointer("gpt-6"),
	})
	if err != nil || len(duplicate.Config.Resources.Settings) != 2 {
		t.Fatalf("distinct manual source err=%v items=%+v", err, duplicate.Config.Resources.Settings)
	}
	service.now = func() time.Time {
		return time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	}
	edited, err := service.SavePoolItem(ctx, SavePoolItemRequest{
		Revision: duplicate.Revision,
		ID:       item.ID,
		Value:    stringPointer("gpt-6-mini"),
		Name:     stringPointer("Fast model"),
	})
	if err != nil {
		t.Fatal(err)
	}
	editedItem := edited.Config.Resources.Settings[0]
	if editedItem.Value != "gpt-6-mini" || editedItem.Name != "Fast model" || editedItem.CreatedAt != item.CreatedAt || editedItem.UpdatedAt == item.UpdatedAt {
		t.Fatalf("edited item = %+v", editedItem)
	}
	deleted, err := service.DeletePoolItem(ctx, DeletePoolItemRequest{Revision: edited.Revision, ID: item.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted.Config.Resources.Settings) != 1 {
		t.Fatalf("items = %+v", deleted.Config.Resources.Settings)
	}
}

func TestServicePoolInUseAllowsMetadataOnly(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	name := "Company"
	saved, err := service.SavePreset(ctx, SavePresetRequest{
		Revision: doc.Revision,
		Name:     &name,
		Git:      FieldMap{"user.email": {Mode: ModeSet, Value: "dev@example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	item := saved.Config.Resources.Settings[0]
	metadata, err := service.SavePoolItem(ctx, SavePoolItemRequest{
		Revision: saved.Revision,
		ID:       item.ID,
		Name:     stringPointer("Company email"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Config.Resources.Settings[0].Name != "Company email" {
		t.Fatalf("item = %+v", metadata.Config.Resources.Settings[0])
	}
	for name, mutate := range map[string]func() error{
		"identity edit": func() error {
			_, err := service.SavePoolItem(ctx, SavePoolItemRequest{Revision: metadata.Revision, ID: item.ID, Value: stringPointer("other@example.com")})
			return err
		},
		"delete": func() error {
			_, err := service.DeletePoolItem(ctx, DeletePoolItemRequest{Revision: metadata.Revision, ID: item.ID})
			return err
		},
		"ignore": func() error {
			_, err := service.IgnorePoolItem(ctx, IgnorePoolItemRequest{Revision: metadata.Revision, ID: item.ID})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := mutate(); !IsCode(err, ErrPoolItemInUse) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestServiceReplacePoolItemMigratesConfirmedReferencesAtomically(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	firstName := "First"
	doc, err := service.SavePreset(ctx, SavePresetRequest{
		Revision: doc.Revision, Name: &firstName,
		Git: FieldMap{"user.email": {Mode: ModeSet, Value: "old@example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	secondName := "Second"
	doc, err = service.ClonePreset(ctx, ClonePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Name: secondName})
	if err != nil {
		t.Fatal(err)
	}
	source := doc.Config.Resources.Settings[0]
	firstID := doc.Config.Presets[0].ID
	secondID := doc.Config.Presets[1].ID
	partial, err := service.ReplacePoolItem(ctx, ReplacePoolItemRequest{
		Revision: doc.Revision,
		ID:       source.ID, Adapter: AdapterGit, Field: "user.email", Value: "new@example.com",
		PresetIDs: []string{firstID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(partial.Config.Resources.Settings) != 2 {
		t.Fatalf("items = %+v", partial.Config.Resources.Settings)
	}
	targetID := partial.Config.Presets[0].Git["user.email"].PoolItemID
	if targetID == source.ID || partial.Config.Presets[1].Git["user.email"].PoolItemID != source.ID {
		t.Fatalf("presets = %+v", partial.Config.Presets)
	}
	if _, err := service.ReplacePoolItem(ctx, ReplacePoolItemRequest{
		Revision: partial.Revision,
		ID:       source.ID, Adapter: AdapterGit, Field: "user.email", Value: "new@example.com",
		PresetIDs: []string{"missing"}, DeleteSource: true,
	}); err == nil {
		t.Fatal("expected invalid migration to fail")
	}
	afterFailure, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if afterFailure.Revision != partial.Revision || afterFailure.Config.Presets[1].Git["user.email"].PoolItemID != source.ID {
		t.Fatalf("failed replacement changed document: %+v", afterFailure)
	}
	finished, err := service.ReplacePoolItem(ctx, ReplacePoolItemRequest{
		Revision: partial.Revision,
		ID:       source.ID, Adapter: AdapterGit, Field: "user.email", Value: "new@example.com",
		PresetIDs: []string{secondID}, DeleteSource: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(finished.Config.Resources.Settings) != 2 {
		t.Fatalf("items = %+v", finished.Config.Resources.Settings)
	}
	firstTarget := finished.Config.Presets[0].Git["user.email"].PoolItemID
	secondTarget := finished.Config.Presets[1].Git["user.email"].PoolItemID
	if firstTarget != targetID || secondTarget == source.ID || secondTarget == targetID {
		t.Fatalf("distinct replacement sources were merged: %+v", finished.Config.Presets)
	}
}

func TestServicePresetCRUDAndDeletionProtection(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name := "Company"
	doc, err = service.SavePreset(ctx, SavePresetRequest{
		Revision: doc.Revision, Name: &name,
		Git:   FieldMap{"user.email": {Mode: ModeSet, Value: "company@example.com"}},
		Codex: FieldMap{"model": {Mode: ModeSet, Value: "company-model"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Presets) != 1 || doc.Config.Presets[0].ID == "" {
		t.Fatalf("presets = %+v", doc.Config.Presets)
	}
	presetID := doc.Config.Presets[0].ID
	doc, err = service.ClonePreset(ctx, ClonePresetRequest{Revision: doc.Revision, ID: presetID, Name: "Clone"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Presets) != 2 ||
		doc.Config.Presets[1].Git["user.email"].PoolItemID != doc.Config.Presets[0].Git["user.email"].PoolItemID ||
		doc.Config.Presets[1].Codex["model"].PoolItemID != doc.Config.Presets[0].Codex["model"].PoolItemID {
		t.Fatalf("presets = %+v", doc.Config.Presets)
	}
	doc, err = service.SaveDefaults(ctx, SaveDefaultsRequest{Revision: doc.Revision, PresetID: stringPointer(presetID)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.DeletePreset(ctx, DeletePresetRequest{Revision: doc.Revision, ID: presetID}); !IsCode(err, ErrPresetInUse) {
		t.Fatalf("err = %v", err)
	}
	doc, err = service.SaveDefaults(ctx, SaveDefaultsRequest{Revision: doc.Revision, PresetID: stringPointer("")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.DeletePreset(ctx, DeletePresetRequest{Revision: doc.Revision, ID: presetID}); err != nil {
		t.Fatal(err)
	}
}

func TestServiceRuleNormalizesPathRejectsDuplicatesAndPersistsScan(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	service, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	name := "Root"
	doc, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &name, Path: stringPointer(root), Recursive: boolPointer(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	canonicalRoot, _ := CanonicalRulePath(root)
	if doc.Config.Rules[0].Path != canonicalRoot {
		t.Fatalf("path = %q", doc.Config.Rules[0].Path)
	}
	otherName := "Duplicate"
	if _, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &otherName, Path: stringPointer(filepath.Join(root, ".")),
	}); !IsCode(err, ErrDuplicateRulePath) {
		t.Fatalf("err = %v", err)
	}
	result, err := service.Scan(ctx, ScanRequest{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Repositories) != 1 {
		t.Fatalf("scan = %+v", result)
	}
	state, err := service.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Repositories) != 1 || len(state.RuleScans) != 1 {
		t.Fatalf("state = %+v", state)
	}
}

func TestServiceScanImportsOnlyWhitelistedMainConfigValues(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	canonicalRepo := canonicalTestPath(t, repo)
	gitTarget := Target{Adapter: "git", ID: "git-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".git", "config")}
	codexTarget := Target{Adapter: "codex", ID: "codex-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".codex", "config.toml")}
	gitAdapter := &serviceAdapter{
		name:    "git",
		targets: map[string]Target{canonicalRepo: gitTarget},
		snapshots: map[string]Snapshot{"git-target": {Values: map[string][]OriginValue{
			"user.email": {
				{Value: "main@example.com", MainConfig: true},
				{Value: "included@example.com", MainConfig: false},
			},
			"commit.gpgSign": {{Value: "yes", MainConfig: true}},
			"core.editor":    {{Value: "vim", MainConfig: true}},
		}}},
	}
	codexAdapter := &serviceAdapter{
		name:    "codex",
		targets: map[string]Target{canonicalRepo: codexTarget},
		snapshots: map[string]Snapshot{"codex-target": {Values: map[string][]OriginValue{
			"sandbox_mode": {{Value: "workspace-write", MainConfig: true}},
		}}},
	}
	service, _ := newTestEnvironmentService(t, gitAdapter, codexAdapter)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	doc = enableAllTestSettingFields(t, service, doc)
	name := "Root"
	doc, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision:  doc.Revision,
		Name:      &name,
		Path:      stringPointer(root),
		Recursive: boolPointer(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Scan(ctx, ScanRequest{RepositoryRoots: []string{root}, Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 2 || result.PoolImport.Invalid != 1 {
		t.Fatalf("result = %+v", result)
	}
	after, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	identities := map[string]bool{}
	for _, item := range after.Config.Resources.Settings {
		identities[poolIdentity(item.Adapter, item.Field, item.Value)] = true
	}
	if !identities[poolIdentity(AdapterGit, "user.email", "main@example.com")] ||
		!identities[poolIdentity(AdapterCodex, "sandbox_mode", "workspace-write")] ||
		len(identities) != 2 {
		t.Fatalf("pool items = %+v", after.Config.Resources.Settings)
	}
}

func TestServicePoolScanImportsGlobalGitDefaultsAndRepositoryOverrides(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	canonicalRepo := canonicalTestPath(t, repo)
	gitTarget := Target{Adapter: "git", ID: "git-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".git", "config")}
	gitAdapter := &poolDefaultsServiceAdapter{
		serviceAdapter: &serviceAdapter{
			name:    "git",
			targets: map[string]Target{canonicalRepo: gitTarget},
			snapshots: map[string]Snapshot{"git-target": {Values: map[string][]OriginValue{
				"user.email": {{Value: "local@example.com", MainConfig: true}},
			}}},
		},
		snapshot: Snapshot{Values: map[string][]OriginValue{
			"user.name":  {{Value: "Global User", MainConfig: true}},
			"user.email": {{Value: "global@example.com", MainConfig: true}},
		}},
	}
	service, _ := newTestEnvironmentService(t, gitAdapter)
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Scan(context.Background(), ScanRequest{
		RepositoryRoots: []string{root},
		Revision:        doc.Revision,
		CollectPool:     true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 3 {
		t.Fatalf("result = %+v", result)
	}
	after, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	identities := map[string]bool{}
	for _, item := range after.Config.Resources.Settings {
		identities[poolIdentity(item.Adapter, item.Field, item.Value)] = true
	}
	for _, identity := range []string{
		poolIdentity(AdapterGit, "user.name", "Global User"),
		poolIdentity(AdapterGit, "user.email", "global@example.com"),
		poolIdentity(AdapterGit, "user.email", "local@example.com"),
	} {
		if !identities[identity] {
			t.Fatalf("missing %q in pool items %+v", identity, after.Config.Resources.Settings)
		}
	}
}

func TestServicePoolScanWarnsOnGlobalDefaultsErrorAndKeepsRepositoryValues(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	canonicalRepo := canonicalTestPath(t, repo)
	gitTarget := Target{Adapter: "git", ID: "git-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".git", "config")}
	gitAdapter := &poolDefaultsServiceAdapter{
		serviceAdapter: &serviceAdapter{
			name: "git",
		},
		err: errors.New("broken global config"),
		repositorySnapshots: map[string]Snapshot{canonicalRepo: {
			Target: gitTarget,
			Values: map[string][]OriginValue{
				"user.email": {{Value: "local@example.com", MainConfig: true}},
			},
		}},
	}
	service, _ := newTestEnvironmentService(t, gitAdapter)
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Scan(context.Background(), ScanRequest{
		RepositoryRoots: []string{root},
		Revision:        doc.Revision,
		CollectPool:     true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Warnings) != 1 || result.Warnings[0].Code != ErrScanWarning ||
		result.Warnings[0].Path != "" || !strings.Contains(result.Warnings[0].Detail, "broken global config") {
		t.Fatalf("warnings = %+v", result.Warnings)
	}
}

func TestServicePoolScanUsesExplicitRootsWithoutMutatingRuleScanState(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	canonicalRepo := canonicalTestPath(t, repo)
	gitTarget := Target{Adapter: "git", ID: "git-target", WorktreePath: canonicalRepo, ConfigPath: filepath.Join(canonicalRepo, ".git", "config")}
	gitAdapter := &serviceAdapter{
		name:    "git",
		targets: map[string]Target{canonicalRepo: gitTarget},
		snapshots: map[string]Snapshot{"git-target": {Values: map[string][]OriginValue{
			"user.email": {{Value: "local@example.com", MainConfig: true}},
		}}},
	}
	service, _ := newTestEnvironmentService(t, gitAdapter)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Scan(ctx, ScanRequest{
		RepositoryRoots: []string{root},
		Revision:        doc.Revision,
		CollectPool:     true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("result = %+v", result)
	}
	after, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Config.Rules) != 0 || len(after.Config.Resources.Settings) != 1 || after.Config.Resources.Settings[0].Value != "local@example.com" {
		t.Fatalf("document = %+v", after)
	}
	state, err := service.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.RuleScans) != 0 || len(state.Repositories) != 0 {
		t.Fatalf("pool scan mutated rule scan state: %+v", state)
	}
}

func TestServiceScanDeduplicatesExactPoolIdentities(t *testing.T) {
	service, repo, revision := newPoolScanService(t, map[string]Snapshot{
		"git-target": {Values: map[string][]OriginValue{
			"user.email": {
				{Value: "same@example.com", MainConfig: true},
				{Value: "same@example.com", MainConfig: true},
			},
		}},
	})
	result, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("result = %+v", result)
	}
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 1 {
		t.Fatalf("pool items = %+v", doc.Config.Resources.Settings)
	}
}

func TestServiceScanCountsExistingPoolIdentities(t *testing.T) {
	service, repo, revision := newPoolScanService(t, map[string]Snapshot{
		"git-target": {Values: map[string][]OriginValue{
			"user.email": {{Value: "same@example.com", MainConfig: true}},
		}},
	})
	if _, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: revision, CollectPool: true}, nil); err != nil {
		t.Fatal(err)
	}
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || result.PoolImport.Existing != 1 || len(result.PoolImport.AddedItemIDs) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestServiceScanCountsIgnoredPoolIdentitiesWithoutReadding(t *testing.T) {
	service, repo, revision := newPoolScanService(t, map[string]Snapshot{
		"git-target": {Values: map[string][]OriginValue{
			"user.email": {{Value: "ignored@example.com", MainConfig: true}},
		}},
	})
	if _, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: revision, CollectPool: true}, nil); err != nil {
		t.Fatal(err)
	}
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	doc, err = service.IgnorePoolItem(context.Background(), IgnorePoolItemRequest{
		Revision: doc.Revision,
		ID:       doc.Config.Resources.Settings[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || result.PoolImport.Ignored != 1 || len(result.PoolImport.AddedItemIDs) != 0 {
		t.Fatalf("result = %+v", result)
	}
	after, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Config.Resources.Settings) != 0 || len(after.Config.Resources.IgnoredSettings) != 1 {
		t.Fatalf("pool = %+v", after.Config.Resources)
	}
}

func TestServiceScanReportsInspectErrorAndContinuesOtherAdapters(t *testing.T) {
	service, repo, revision := newPoolScanService(t, map[string]Snapshot{
		"codex-target": {Values: map[string][]OriginValue{
			"sandbox_mode": {{Value: "workspace-write", MainConfig: true}},
		}},
	})
	service.adapters[0].(*serviceAdapter).inspectErr = errors.New("broken Git config")
	result, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport == nil || len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Warnings) != 1 || result.Warnings[0].Code != ErrScanWarning ||
		result.Warnings[0].Path != repo || !strings.Contains(result.Warnings[0].Detail, "git") {
		t.Fatalf("warnings = %+v", result.Warnings)
	}
}

func TestServiceScanCancellationDoesNotMutatePool(t *testing.T) {
	service, repo, revision := newPoolScanService(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	service.adapters[0].(*serviceAdapter).inspectFunc = func(context.Context, Target) (Snapshot, error) {
		cancel()
		return Snapshot{}, ctx.Err()
	}
	result, err := service.Scan(ctx, ScanRequest{RepositoryRoots: []string{repo}, Revision: revision, CollectPool: true}, nil)
	if !errors.Is(err, context.Canceled) || !result.Canceled {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	doc, loadErr := service.GetDocument(context.Background())
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if len(doc.Config.Resources.Settings) != 0 {
		t.Fatalf("pool items = %+v", doc.Config.Resources.Settings)
	}
	if len(directoryScanPaths(doc.Config)) != 0 {
		t.Fatal("canceled Settings scan registered a repository")
	}
}

func TestServiceScanRejectsStaleRevisionWithoutPoolAdditions(t *testing.T) {
	service, repo, staleRevision := newPoolScanService(t, map[string]Snapshot{
		"git-target": {Values: map[string][]OriginValue{
			"user.email": {{Value: "candidate@example.com", MainConfig: true}},
		}},
	})
	adapter := AdapterGit
	field := "user.name"
	value := "Existing User"
	if _, err := service.SavePoolItem(context.Background(), SavePoolItemRequest{
		Revision: staleRevision,
		Adapter:  &adapter,
		Field:    &field,
		Value:    &value,
	}); err != nil {
		t.Fatal(err)
	}
	result, err := service.Scan(context.Background(), ScanRequest{RepositoryRoots: []string{repo}, Revision: staleRevision, CollectPool: true}, nil)
	if !IsCode(err, ErrEnvironmentStale) || result.PoolImport != nil {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	doc, loadErr := service.GetDocument(context.Background())
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if len(doc.Config.Resources.Settings) != 1 || doc.Config.Resources.Settings[0].Field != field {
		t.Fatalf("pool items = %+v", doc.Config.Resources.Settings)
	}
	if len(directoryScanPaths(doc.Config)) != 0 {
		t.Fatal("stale Settings scan registered a repository")
	}
}

func TestServiceScanDoesNotMutatePoolWithoutExplicitCollection(t *testing.T) {
	service, _, _ := newPoolScanService(t, map[string]Snapshot{
		"git-target": {Values: map[string][]OriginValue{
			"user.email": {{Value: "candidate@example.com", MainConfig: true}},
		}},
	})
	for _, request := range []ScanRequest{{}, {AutoOnly: true}} {
		result, err := service.Scan(context.Background(), request, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result.PoolImport != nil {
			t.Fatalf("request = %+v, result = %+v", request, result)
		}
	}
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 0 {
		t.Fatalf("document = %+v", doc)
	}
}

func TestServicePlanDeduplicatesSharedTargetAndBlocksConflict(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "one")
	two := filepath.Join(root, "two")
	if err := os.MkdirAll(one, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(two, 0o755); err != nil {
		t.Fatal(err)
	}
	adapter := &serviceAdapter{targets: map[string]Target{
		one: {Adapter: "test", ID: "shared", WorktreePath: one, ConfigPath: filepath.Join(root, "config")},
		two: {Adapter: "test", ID: "shared", WorktreePath: two, ConfigPath: filepath.Join(root, "config")},
	}}
	service, _ := newTestEnvironmentService(t, adapter)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	defaultsName := "Same"
	doc, err := service.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &defaultsName, Git: FieldMap{
		"user.email": {Mode: ModeSet, Value: "same@example.com"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = service.SaveDefaults(ctx, SaveDefaultsRequest{Revision: doc.Revision, PresetID: stringPointer(doc.Config.Presets[0].ID)})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := service.Plan(ctx, PlanRequest{RepositoryPaths: []string{one, two}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || len(plans[0].Aliases) != 2 || len(plans[0].Blockers) != 0 {
		t.Fatalf("deduped plans = %+v", plans)
	}

	ruleName := "Different"
	doc, err = service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &ruleName, Path: stringPointer(two), Git: FieldMap{
			"user.email": {Mode: ModeSet, Value: "different@example.com"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	plans, err = service.Plan(ctx, PlanRequest{RepositoryPaths: []string{one, two}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || len(plans[0].Blockers) == 0 || plans[0].Blockers[0].Code != ErrSharedTargetConflict {
		t.Fatalf("conflict plans = %+v", plans)
	}
}

func TestServicePlanDeduplicatesGitTargetButKeepsCodexWorktreesIndependent(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "one")
	two := filepath.Join(root, "two")
	if err := os.MkdirAll(one, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(two, 0o755); err != nil {
		t.Fatal(err)
	}
	gitAdapter := &serviceAdapter{name: "git", targets: map[string]Target{
		one: {Adapter: "git", ID: "shared-common", WorktreePath: one},
		two: {Adapter: "git", ID: "shared-common", WorktreePath: two},
	}}
	codexAdapter := &serviceAdapter{name: "codex", targets: map[string]Target{
		one: {Adapter: "codex", ID: one, WorktreePath: one},
		two: {Adapter: "codex", ID: two, WorktreePath: two},
	}}
	service, _ := newTestEnvironmentService(t, gitAdapter, codexAdapter)
	plans, err := service.Plan(context.Background(), PlanRequest{RepositoryPaths: []string{one, two}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 3 {
		t.Fatalf("plans = %+v", plans)
	}
	counts := map[string]int{}
	for _, plan := range plans {
		counts[plan.Adapter]++
	}
	if counts["git"] != 1 || counts["codex"] != 2 {
		t.Fatalf("adapter plan counts = %+v", counts)
	}
}

func TestServiceDoctorPreservesTypedAdapterInspectionError(t *testing.T) {
	repo := t.TempDir()
	adapter := &serviceAdapter{
		name:       "codex",
		targets:    map[string]Target{repo: {Adapter: "codex", ID: repo, WorktreePath: repo, ConfigPath: filepath.Join(repo, ".codex", "config.toml")}},
		inspectErr: &Error{Code: ErrUnsafeCodexConfigPath, Message: "unsafe Codex project configuration path", Detail: "symlink"},
	}
	service, _ := newTestEnvironmentService(t, adapter)
	issues, err := service.Doctor(context.Background(), DoctorRequest{RepositoryPaths: []string{repo}})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Code != ErrUnsafeCodexConfigPath {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestServicePlanContinuesAfterAdapterFailure(t *testing.T) {
	repo := t.TempDir()
	bad := &serviceAdapter{
		name: "codex",
		targets: map[string]Target{repo: {
			Adapter: "codex", ID: repo, WorktreePath: repo, ConfigPath: filepath.Join(repo, ".codex", "config.toml"),
		}},
		inspectErrByTarget: map[string]error{repo: &Error{
			Code: ErrInvalidCodexConfig, Message: "invalid Codex project configuration", Detail: "line 1, column 9",
		}},
	}
	good := &serviceAdapter{name: "git", targets: map[string]Target{repo: {
		Adapter: "git", ID: "common", WorktreePath: repo, ConfigPath: filepath.Join(repo, ".git", "config"),
	}}}
	service, _ := newTestEnvironmentService(t, bad, good)

	plans, err := service.Plan(context.Background(), PlanRequest{RepositoryPaths: []string{repo}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 {
		t.Fatalf("plans = %+v", plans)
	}
	if plans[0].Adapter != "codex" || len(plans[0].Blockers) != 1 || plans[0].Blockers[0].Code != ErrInvalidCodexConfig {
		t.Fatalf("blocked plan = %+v", plans[0])
	}
	if plans[1].Adapter != "git" || len(plans[1].Blockers) != 0 {
		t.Fatalf("independent plan = %+v", plans[1])
	}
}

func TestServiceScopedScanPreservesUnselectedState(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "shared")
	manualOnly := filepath.Join(t.TempDir(), "manual-only")
	explicit := t.TempDir()
	makeRepositoryMarker(t, shared, false)
	makeRepositoryMarker(t, manualOnly, false)
	shared = canonicalTestPath(t, shared)
	manualOnly = canonicalTestPath(t, manualOnly)
	explicit = canonicalTestPath(t, explicit)
	service, configPath := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	outerName := "Outer"
	doc, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &outerName, Path: stringPointer(root), Recursive: boolPointer(true), AutoDiscover: boolPointer(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	autoName := "Auto"
	doc, err = service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &autoName, Path: stringPointer(shared), AutoDiscover: boolPointer(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	manualName := "Manual"
	doc, err = service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &manualName, Path: stringPointer(manualOnly), AutoDiscover: boolPointer(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	outerID, autoID, manualID := doc.Config.Rules[0].ID, doc.Config.Rules[1].ID, doc.Config.Rules[2].ID
	seed := StateDocument{Version: 2, RuleScans: []RuleScanState{
		{RuleID: outerID, ScanID: "outer-before"}, {RuleID: autoID, ScanID: "auto-before"}, {RuleID: manualID, ScanID: "manual-before"},
	}, Repositories: []RepositoryRecord{
		{ID: shared, Aliases: []RepositoryAlias{{Path: shared, RuleIDs: []string{outerID, autoID}}}, MatchingRuleIDs: []string{outerID, autoID}, Status: "consistent", Adapters: map[string]AdapterState{"git": {TargetID: "shared-common", Fingerprint: "keep"}}},
		{ID: manualOnly, Aliases: []RepositoryAlias{{Path: manualOnly, RuleIDs: []string{manualID}}}, MatchingRuleIDs: []string{manualID}, Status: "consistent", Adapters: map[string]AdapterState{"git": {TargetID: "manual-common", Fingerprint: "keep"}}},
		{ID: explicit, Aliases: []RepositoryAlias{{Path: explicit}}, Status: "consistent", Adapters: map[string]AdapterState{"codex": {TargetID: explicit, Fingerprint: "keep"}}},
	}}
	if err := NewStateStore(configPath).Save(ctx, seed); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Scan(ctx, ScanRequest{AutoOnly: true}, nil); err != nil {
		t.Fatal(err)
	}
	state, err := service.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Repositories) != 3 || len(state.RuleScans) != 3 {
		t.Fatalf("state = %+v", state)
	}
	records := map[string]RepositoryRecord{}
	for _, record := range state.Repositories {
		records[record.ID] = record
	}
	sharedRecord := records[shared]
	if got := sharedRecord.Aliases[0].RuleIDs; !reflect.DeepEqual(got, []string{outerID, autoID}) || sharedRecord.Adapters["git"].Fingerprint != "keep" {
		t.Fatalf("shared record = %+v", sharedRecord)
	}
	if records[manualOnly].Adapters["git"].Fingerprint != "keep" {
		t.Fatalf("manual record = %+v", records[manualOnly])
	}
	if records[explicit].Adapters["codex"].Fingerprint != "keep" || len(records[explicit].Aliases) != 1 {
		t.Fatalf("explicit record = %+v", records[explicit])
	}
	for _, scan := range state.RuleScans {
		if scan.RuleID != autoID && scan.ScanID != map[string]string{outerID: "outer-before", manualID: "manual-before"}[scan.RuleID] {
			t.Fatalf("unselected scan was replaced: %+v", scan)
		}
	}
}

func TestServiceFullScanPrunesDeletedRuleState(t *testing.T) {
	root := t.TempDir()
	currentRepo := filepath.Join(root, "current")
	deletedRepo := filepath.Join(t.TempDir(), "deleted")
	makeRepositoryMarker(t, currentRepo, false)
	makeRepositoryMarker(t, deletedRepo, false)
	currentRepo = canonicalTestPath(t, currentRepo)
	deletedRepo = canonicalTestPath(t, deletedRepo)
	service, configPath := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, _ := service.GetDocument(ctx)
	name := "Current"
	doc, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &name, Path: stringPointer(root), Recursive: boolPointer(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	currentRuleID := doc.Config.Rules[0].ID
	const deletedRuleID = "rule_deleted"
	seed := StateDocument{Version: 2, RuleScans: []RuleScanState{
		{RuleID: currentRuleID, ScanID: "current-before"}, {RuleID: deletedRuleID, ScanID: "deleted-before"},
	}, Repositories: []RepositoryRecord{
		{ID: currentRepo, Aliases: []RepositoryAlias{{Path: currentRepo, RuleIDs: []string{currentRuleID}}}, Adapters: map[string]AdapterState{}},
		{ID: deletedRepo, Aliases: []RepositoryAlias{{Path: deletedRepo, RuleIDs: []string{deletedRuleID}}}, Adapters: map[string]AdapterState{"git": {Fingerprint: "stale"}}},
	}}
	if err := NewStateStore(configPath).Save(ctx, seed); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Scan(ctx, ScanRequest{}, nil); err != nil {
		t.Fatal(err)
	}
	state, err := service.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Repositories) != 1 || state.Repositories[0].ID != currentRepo {
		t.Fatalf("repositories = %+v", state.Repositories)
	}
	if len(state.RuleScans) != 1 || state.RuleScans[0].RuleID != currentRuleID || state.RuleScans[0].ScanID == "current-before" {
		t.Fatalf("rule scans = %+v", state.RuleScans)
	}
}

func TestServiceApplyContinuesInOrderAndUpdatesState(t *testing.T) {
	root := t.TempDir()
	paths := []string{filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")}
	adapter := &serviceAdapter{targets: map[string]Target{}, applyStatus: map[string]ApplyStatus{"b": ApplyFailed}}
	plans := make([]ChangePlan, 0, len(paths))
	for _, path := range paths {
		id := filepath.Base(path)
		target := Target{Adapter: "test", ID: id, WorktreePath: path}
		adapter.targets[path] = target
		plans = append(plans, ChangePlan{Adapter: "test", Target: target, RepoPath: path})
	}
	service, _ := newTestEnvironmentService(t, adapter)
	results := service.Apply(context.Background(), plans)
	got := make([]string, 0, len(results))
	for _, result := range results {
		got = append(got, result.Target.ID+":"+string(result.Status))
	}
	want := []string{"a:success", "b:failed", "c:success"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("results = %#v", got)
	}
	state, err := service.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(state.Repositories, func(i, j int) bool { return state.Repositories[i].ID < state.Repositories[j].ID })
	if len(state.Repositories) != 3 || state.Repositories[1].Adapters["test"].LastApplyResult != string(ApplyFailed) {
		t.Fatalf("state = %+v", state)
	}
}

func TestServiceApplyUpdatesScannedRepositoryRecord(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	adapter := &serviceAdapter{targets: map[string]Target{}}
	service, _ := newTestEnvironmentService(t, adapter)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ruleName := "Root"
	if _, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &ruleName, Path: stringPointer(root), Recursive: boolPointer(true),
	}); err != nil {
		t.Fatal(err)
	}
	scan, err := service.Scan(ctx, ScanRequest{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	scannedRepo := scan.Repositories[0].Path
	adapter.targets[scannedRepo] = Target{Adapter: "test", ID: "common-dir", WorktreePath: scannedRepo}
	plans, err := service.Plan(ctx, PlanRequest{RepositoryPaths: []string{scannedRepo}})
	if err != nil {
		t.Fatal(err)
	}
	service.Apply(ctx, plans)
	state, err := service.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Repositories) != 1 {
		t.Fatalf("repositories = %+v", state.Repositories)
	}
	record := state.Repositories[0]
	if record.ID != scannedRepo || record.Adapters["test"].TargetID != "common-dir" ||
		record.Adapters["test"].LastApplyResult != string(ApplySuccess) || record.Status != "consistent" {
		t.Fatalf("repository = %+v", record)
	}
}

func TestServiceApplyStoresIndependentAdapterResultsAndWorstStatus(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	makeRepositoryMarker(t, repo, false)
	gitAdapter := &serviceAdapter{
		name: "git",
		targets: map[string]Target{repo: {
			Adapter: "git", ID: "shared-common-dir", WorktreePath: repo,
		}},
		applyStatus: map[string]ApplyStatus{"shared-common-dir": ApplyFailed},
	}
	codexAdapter := &serviceAdapter{
		name: "codex",
		targets: map[string]Target{repo: {
			Adapter: "codex", ID: repo, WorktreePath: repo,
		}},
	}
	service, _ := newTestEnvironmentService(t, gitAdapter, codexAdapter)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ruleName := "Root"
	if _, err := service.SaveRule(ctx, SaveRuleRequest{
		Revision: doc.Revision, Name: &ruleName, Path: stringPointer(root), Recursive: boolPointer(true),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Scan(ctx, ScanRequest{}, nil); err != nil {
		t.Fatal(err)
	}
	plans, err := service.Plan(ctx, PlanRequest{RepositoryPaths: []string{repo}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 {
		t.Fatalf("plans = %+v", plans)
	}
	service.Apply(ctx, plans)
	state, err := service.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Repositories) != 1 {
		t.Fatalf("repositories = %+v", state.Repositories)
	}
	record := state.Repositories[0]
	if record.Adapters["git"].LastApplyResult != string(ApplyFailed) ||
		record.Adapters["codex"].LastApplyResult != string(ApplySuccess) ||
		record.Status != "failed" {
		t.Fatalf("repository = %+v", record)
	}
}

func TestServiceHonorsCanceledContext(t *testing.T) {
	service, _ := newTestEnvironmentService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.GetDocument(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

// Pool fixtures must not import the developer's native credentials or settings.
func isolatePoolScanHome(t *testing.T) {
	t.Helper()
	home := canonicalTestPath(t, t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
}
