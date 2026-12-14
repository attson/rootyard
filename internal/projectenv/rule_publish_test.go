package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRulePublishCombinesTargetAndToolTransactionsWithUnifiedRestore(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	scopes, _ := s.ListRuleScopes(ctx)
	scope, _ := selectRuleScope(scopes, "company")
	targetID := scope.Targets[0].ID
	var target ManagedTarget
	doc, _ := s.GetDocument(ctx)
	for _, candidate := range doc.Config.Targets {
		if candidate.ID == targetID {
			target = candidate
		}
	}
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(ctx, artifactFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		settingID, err := s.upsertPoolValue(cfg, AdapterGit, "user.email", "publish@example.com")
		if err != nil {
			return err
		}
		cfg.Resources.Skills = append(cfg.Resources.Skills, resource)
		cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, MCPServer{ID: "mcp_publish", Name: "publish", Transport: "stdio", Command: "never-run"})
		cfg.Presets[0].Git = FieldMap{"user.email": {Mode: ModeSet, PoolItemID: settingID}}
		cfg.Presets[0].SkillIDs = []string{resource.ID}
		cfg.Presets[0].Tools = map[string]ToolConfiguration{"codex": {MCPServerIDs: []string{"mcp_publish"}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter := &transactionAdapter{name: "git"}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	gitPath := filepath.Join(target.Path, ".git", "config")
	if err := os.WriteFile(gitPath, []byte("original git\n"), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PrepareRulePublish(ctx, RuleOperationPreviewRequest{RuleID: "company", Operation: RuleOperationPublish, TargetIDs: []string{targetID}, Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" || plan.Fingerprint == "" || len(plan.Preview.Blockers) != 0 {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyRulePublish(ctx, RulePublishApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != RuleReclaimSuccess || result.Operation != RuleOperationPublish || len(result.TargetResults) != 1 || len(result.ToolResults) != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(target.Path, ".agents", "skills", skillLinkName(resource.Name))); err != nil {
		t.Fatalf("Skill not published: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(target.Path, ".codex", "config.toml")); err != nil || !containsBytes(data, []byte("mcp_servers.publish")) {
		t.Fatalf("MCP not published: %q, %v", data, err)
	}
	history, _ := s.RuleOperationHistory(ctx, "company")
	if len(history) != 1 || history[0].Operation != RuleOperationPublish {
		t.Fatalf("history = %+v", history)
	}
	restored, err := s.RestoreRuleOperation(ctx, result.ID)
	if err != nil || restored.Status != RuleReclaimRestored {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
	if data, err := os.ReadFile(gitPath); err != nil || string(data) != "original git\n" {
		t.Fatalf("Git not restored: %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(target.Path, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatalf("Skills not restored: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(target.Path, ".codex", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("MCP not restored: %v", err)
	}
}

func TestRulePublishRestoresEarlierTargetsWhenLaterTargetFails(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	scopes, _ := s.ListRuleScopes(ctx)
	scope, _ := selectRuleScope(scopes, "company")
	if len(scope.Targets) != 2 {
		t.Fatalf("targets = %+v", scope.Targets)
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
	adapter := &transactionAdapter{name: "git", failRoot: scope.Targets[1].Path}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	for _, target := range scope.Targets {
		if err := os.WriteFile(filepath.Join(target.Path, ".git", "config"), []byte("original "+target.ID+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := s.PrepareRulePublish(ctx, RuleOperationPreviewRequest{RuleID: "company", Operation: RuleOperationPublish, Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyRulePublish(ctx, RulePublishApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != RuleReclaimFailed || len(result.TargetResults) != 2 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	for _, target := range scope.Targets {
		want := "original " + target.ID + "\n"
		if data, err := os.ReadFile(filepath.Join(target.Path, ".git", "config")); err != nil || string(data) != want {
			t.Fatalf("target %s not restored: %q, %v", target.ID, data, err)
		}
	}
}

func TestRulePublishWritesSharedNativeTargetOnce(t *testing.T) {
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
	sharedCommonDir := filepath.Join(root, "shared-publish-git")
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
	plan, err := s.PrepareRulePublish(ctx, RuleOperationPreviewRequest{RuleID: "company", Operation: RuleOperationPublish, Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyRulePublish(ctx, RulePublishApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != RuleReclaimSuccess || len(result.TargetResults) != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	if data, err := os.ReadFile(sharedConfig); err != nil || string(data) != "published git" {
		t.Fatalf("shared native config = %q, %v", data, err)
	}
}
