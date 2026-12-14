package projectenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type globalCodexSettingsAdapter struct{}

func (*globalCodexSettingsAdapter) Name() string { return "codex" }
func (*globalCodexSettingsAdapter) Identify(context.Context, string) (Target, error) {
	return Target{}, fmt.Errorf("directory Codex fixture is unsupported")
}
func (*globalCodexSettingsAdapter) Inspect(context.Context, Target) (Snapshot, error) {
	return Snapshot{}, fmt.Errorf("native wrapper must inspect this fixture")
}
func (*globalCodexSettingsAdapter) InspectNativeSettings(_ context.Context, target Target, data []byte, exists bool) (Snapshot, error) {
	values := map[string][]OriginValue{}
	if strings.Contains(string(data), "old-model") {
		values["model"] = []OriginValue{{Value: "old-model", Origin: target.ConfigPath, MainConfig: true}}
	}
	return Snapshot{Target: target, Values: values, Exists: exists, NativeContent: data}, nil
}
func (*globalCodexSettingsAdapter) Plan(resolved ResolvedEnvironment, snapshot Snapshot) ChangePlan {
	plan := ChangePlan{Adapter: "codex", Target: snapshot.Target, Snapshot: snapshot, Fingerprint: snapshot.Fingerprint, Desired: map[string]FieldIntent{}}
	for key, field := range resolved.Codex {
		plan.Desired[key] = field.Intent
		plan.Changes = append(plan.Changes, Change{Key: key, Operation: OperationClear, Current: snapshot.Values[key], Desired: field.Intent, Source: field.Source})
	}
	return plan
}
func (*globalCodexSettingsAdapter) BuildNativeSettings(_ context.Context, plan ChangePlan, snapshot Snapshot) ([]byte, error) {
	keys := []string{}
	for _, change := range plan.Changes {
		if change.Operation == OperationClear {
			keys = append(keys, change.Key)
		}
	}
	return clearToolTOMLSettings(snapshot.NativeContent, keys)
}
func (*globalCodexSettingsAdapter) Apply(context.Context, ChangePlan) ApplyResult {
	return ApplyResult{Status: ApplyBlocked}
}
func (*globalCodexSettingsAdapter) Doctor(context.Context, Target, ResolvedEnvironment) []Issue {
	return nil
}

func TestGlobalRedistributionDeduplicatesTargetsEnforcesBarrierAndPublishes(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	doc, _ := s.GetDocument(ctx)
	root := doc.Config.Rules[0].Path
	doc, err := s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		outerID, err := s.upsertPoolValue(cfg, AdapterGit, "user.email", "outer@example.com")
		if err != nil {
			return err
		}
		for index := range cfg.Presets {
			if cfg.Presets[index].ID == "work" {
				cfg.Presets[index].Git = FieldMap{"user.email": {Mode: ModeSet, PoolItemID: outerID}}
			}
		}
		id, err := s.upsertPoolValue(cfg, AdapterGit, "user.email", "published@example.com")
		if err != nil {
			return err
		}
		cfg.Presets = append(cfg.Presets, Preset{ID: "inner", Name: "Inner", Git: FieldMap{"user.email": {Mode: ModeSet, PoolItemID: id}}, SkillIDs: []string{}})
		cfg.Rules = append(cfg.Rules, Rule{ID: "inner-rule", Name: "Inner", Path: filepath.Join(root, "one"), PresetID: "inner"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter := &transactionAdapter{name: "git", clearIntents: true}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	for _, target := range doc.Config.Targets {
		if target.Kind == TargetDirectory {
			if err := os.WriteFile(filepath.Join(target.Path, ".git", "config"), []byte("original "+target.ID+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	plan, err := s.PrepareGlobalRedistribution(ctx, GlobalRedistributionPrepareRequest{Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" || len(plan.Blockers) != 0 || len(plan.TargetIDs) != len(doc.Config.Targets) {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	seen := map[string]bool{}
	for _, id := range plan.TargetIDs {
		if seen[id] {
			t.Fatalf("duplicate target in global plan: %s", id)
		}
		seen[id] = true
	}
	result, err := s.ApplyGlobalRedistribution(ctx, GlobalRedistributionApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != GlobalRedistributionSuccess || result.Phase != GlobalRedistributionVerified || len(result.ReclaimTargetResults) != 2 || len(result.PublishTargetResults) != 2 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	for _, child := range result.ReclaimTargetResults {
		if child.Status != TargetApplySuccess {
			t.Fatalf("reclaim did not pass empty barrier: %+v", child)
		}
	}
	for _, target := range doc.Config.Targets {
		if target.Kind != TargetDirectory {
			continue
		}
		data, err := os.ReadFile(filepath.Join(target.Path, ".git", "config"))
		if err != nil || !containsBytes(data, []byte("published git")) {
			t.Fatalf("target %s not republished: %q, %v", target.ID, data, err)
		}
	}
	history, err := s.GlobalRedistributionHistory(ctx)
	if err != nil || len(history) != 1 || history[0].Status != GlobalRedistributionSuccess {
		t.Fatalf("history = %+v, %v", history, err)
	}
	restored, err := s.RecoverGlobalRedistribution(ctx, result.ID)
	if err != nil || restored.Status != GlobalRedistributionRestored {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
	for _, target := range doc.Config.Targets {
		if target.Kind != TargetDirectory {
			continue
		}
		data, err := os.ReadFile(filepath.Join(target.Path, ".git", "config"))
		if err != nil || string(data) != "original "+target.ID+"\n" {
			t.Fatalf("target %s not restored: %q, %v", target.ID, data, err)
		}
	}
}

func TestGlobalRedistributionRestoresReclaimAndEarlierPublishWhenLaterPublishFails(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	doc, _ := s.GetDocument(ctx)
	doc, err := s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		id, err := s.upsertPoolValue(cfg, AdapterGit, "user.email", "publish@example.com")
		if err != nil {
			return err
		}
		cfg.Presets[0].Git = FieldMap{"user.email": {Mode: ModeSet, PoolItemID: id}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	directories := []ManagedTarget{}
	for _, target := range doc.Config.Targets {
		if target.Kind == TargetDirectory {
			directories = append(directories, target)
		}
	}
	if len(directories) != 2 {
		t.Fatalf("directory targets = %+v", directories)
	}
	adapter := &transactionAdapter{name: "git", clearIntents: true, failOnReplaceRoot: directories[1].Path}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	originals := map[string]string{}
	for _, target := range directories {
		originals[target.ID] = "original " + target.ID + "\n"
		if err := os.WriteFile(filepath.Join(target.Path, ".git", "config"), []byte(originals[target.ID]), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := s.PrepareGlobalRedistribution(ctx, GlobalRedistributionPrepareRequest{Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyGlobalRedistribution(ctx, GlobalRedistributionApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != GlobalRedistributionFailed || len(result.ReclaimTargetResults) != 2 || len(result.PublishTargetResults) != 2 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	for _, target := range directories {
		data, err := os.ReadFile(filepath.Join(target.Path, ".git", "config"))
		if err != nil || string(data) != originals[target.ID] {
			t.Fatalf("target %s not restored: %q, %v", target.ID, data, err)
		}
	}
}

func TestGlobalRedistributionWritesSharedNativeTargetOnce(t *testing.T) {
	s, root := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	doc, _ := s.GetDocument(ctx)
	doc, err := s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		id, err := s.upsertPoolValue(cfg, AdapterGit, "user.email", "shared@example.com")
		if err != nil {
			return err
		}
		cfg.Presets[0].Git = FieldMap{"user.email": {Mode: ModeSet, PoolItemID: id}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sharedCommonDir := filepath.Join(root, "shared-git")
	if err := os.MkdirAll(sharedCommonDir, 0700); err != nil {
		t.Fatal(err)
	}
	sharedConfig := filepath.Join(sharedCommonDir, "config")
	if err := os.WriteFile(sharedConfig, []byte("original shared\n"), 0600); err != nil {
		t.Fatal(err)
	}
	adapter := &transactionAdapter{name: "git", clearIntents: true, sharedCommonDir: sharedCommonDir}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	plan, err := s.PrepareGlobalRedistribution(ctx, GlobalRedistributionPrepareRequest{Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" || len(plan.Blockers) != 0 {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyGlobalRedistribution(ctx, GlobalRedistributionApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != GlobalRedistributionSuccess || len(result.ReclaimTargetResults) != 1 || len(result.PublishTargetResults) != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	if data, err := os.ReadFile(sharedConfig); err != nil || string(data) != "published git" {
		t.Fatalf("shared native config = %q, %v", data, err)
	}
}

func TestGlobalRedistributionReclaimsUserToolAndAllSkillSourcesThenPublishesEffectiveTool(t *testing.T) {
	s, doc := targetTestService(t)
	ctx := context.Background()
	settingsAdapter := &globalCodexSettingsAdapter{}
	s.adapters = []Adapter{settingsAdapter}
	s.adapterByName = map[string]Adapter{"codex": settingsAdapter}
	fields := EffectiveSettingFields(doc.Config)
	for index := range fields {
		if fields[index].Adapter == AdapterCodex && fields[index].Key == "model" {
			fields[index].Enabled = true
		}
	}
	doc, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, MCPServer{ID: "mcp_user", Name: "user-server", Transport: "stdio", Command: "never-run"})
		for index := range cfg.Targets {
			if cfg.Targets[index].ID != UserTargetID {
				continue
			}
			cfg.Targets[index].MCPSources = map[string]ResourceSelection{
				"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_user"}},
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(s.store.targetPaths.UserCodex), 0700); err != nil {
		t.Fatal(err)
	}
	original := "model = 'old-model'\n[mcp_servers.user-server]\ncommand = 'never-run'\n"
	if err := os.WriteFile(s.store.targetPaths.UserCodex, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	for index, source := range s.store.targetPaths.normalizedUserSkillSources() {
		path := filepath.Join(source, "native")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: native-" + string(rune('a'+index)) + "\ndescription: reclaim all user sources\n---\n"
		if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := s.PrepareGlobalRedistribution(ctx, GlobalRedistributionPrepareRequest{Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" || len(plan.Blockers) != 0 {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyGlobalRedistribution(ctx, GlobalRedistributionApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != GlobalRedistributionSuccess || len(result.Imported.SettingIDs) != 1 || len(result.Imported.SkillIDs) != 2 || len(result.ReclaimToolResults) != 1 || len(result.PublishToolResults) != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	after, err := os.ReadFile(s.store.targetPaths.UserCodex)
	if err != nil || !strings.Contains(string(after), "mcp_servers.user-server") || strings.Contains(string(after), "old-model") {
		t.Fatalf("effective user tool not published: %q, %v", after, err)
	}
	for _, source := range s.store.targetPaths.normalizedUserSkillSources() {
		entries, err := os.ReadDir(source)
		if err != nil || len(entries) != 0 {
			t.Fatalf("user Skill source %s not reclaimed: %+v, %v", source, entries, err)
		}
	}
	restored, err := s.RecoverGlobalRedistribution(ctx, result.ID)
	if err != nil || restored.Status != GlobalRedistributionRestored {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
	if err := s.state.Update(ctx, func(state *StateDocument) error {
		for index := range state.GlobalRedistributions {
			if state.GlobalRedistributions[index].ID == result.ID {
				state.GlobalRedistributions[index].Status = GlobalRedistributionRecoveryRequired
				return nil
			}
		}
		return fmt.Errorf("global redistribution history not found")
	}); err != nil {
		t.Fatal(err)
	}
	retried, err := s.RecoverGlobalRedistribution(ctx, result.ID)
	if err != nil || retried.Status != GlobalRedistributionRestored {
		t.Fatalf("restore retry after target and tool children already rolled back = %+v, %v", retried, err)
	}
}

func TestEffectiveTargetToolPublicationIsIdempotent(t *testing.T) {
	s, doc := targetTestService(t)
	ctx := context.Background()
	doc, err := s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, MCPServer{ID: "mcp_user", Name: "user-server", Transport: "stdio", Command: "never-run"})
		for index := range cfg.Targets {
			if cfg.Targets[index].ID == UserTargetID {
				cfg.Targets[index].MCPSources = map[string]ResourceSelection{"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_user"}}}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(s.store.targetPaths.UserCodex), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.store.targetPaths.UserCodex, []byte("model = 'old-model'\n[mcp_servers.user-server]\ncommand = 'never-run'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for index, source := range s.store.targetPaths.normalizedUserSkillSources() {
		path := filepath.Join(source, "native")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: idempotent-" + string(rune('a'+index)) + "\ndescription: fixture\n---\n"
		if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	targetPlans, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{UserTargetID}})
	if err != nil {
		t.Fatal(err)
	}
	imports, err := s.collectReclaimImports(ctx, targetPlans)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.importReclaimResources(ctx, doc.Revision, imports, &RuleReclaimImported{}); err != nil {
		t.Fatal(err)
	}
	targetPlans, err = s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{UserTargetID}})
	if err != nil {
		t.Fatal(err)
	}
	if result := s.ApplyTargetPlans(ctx, targetPlans)[0]; result.Status != TargetApplySuccess {
		t.Fatalf("target reclaim = %+v", result)
	}
	reclaim, err := s.PlanToolReclaim(ctx, UserTargetID, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := s.ApplyToolPlan(ctx, reclaim); err != nil || result.Status != "success" {
		t.Fatalf("reclaim = %+v, %v", result, err)
	}
	plan, found, err := s.planEffectiveTargetTool(ctx, UserTargetID, "codex", true)
	if err != nil || !found || !toolPlanHasWrites(plan) {
		t.Fatalf("plan = %+v, %v, %v", plan, found, err)
	}
	if result, err := s.ApplyToolPlan(ctx, plan); err != nil || result.Status != "success" {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	again, found, err := s.planEffectiveTargetTool(ctx, UserTargetID, "codex", false)
	if err != nil || !found || len(again.Blockers) > 0 || toolPlanHasWrites(again) {
		t.Fatalf("replan before=%q after=%q found=%v err=%v", again.Files[0].BeforeContent, again.Files[0].AfterContent, found, err)
	}
}
