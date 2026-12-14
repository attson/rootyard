package projectenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRuleReclaimImportsThenClearsAndRestoresDirectoryConfiguration(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	adapter := &reclaimFileAdapter{}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	scopes, err := s.ListRuleScopes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := selectRuleScope(scopes, "company")
	if err != nil || len(scope.Targets) == 0 {
		t.Fatalf("scope = %+v, %v", scope, err)
	}
	target := scope.Targets[0]
	gitPath := filepath.Join(target.Path, ".git", "config")
	gitOriginal := "[user]\n\temail = reclaim@example.com\n[core]\n\trepositoryformatversion = 0\n"
	if err := os.WriteFile(gitPath, []byte(gitOriginal), 0600); err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(target.Path, ".agents", "skills", "sample")
	if err := os.MkdirAll(skillPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillPath, "SKILL.md"), []byte("---\nname: sample\ndescription: imported before clear\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mcpPath := filepath.Join(target.Path, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0700); err != nil {
		t.Fatal(err)
	}
	mcpOriginal := "model = 'keep'\n[mcp_servers.sample]\ncommand = 'never-run'\n"
	if err := os.WriteFile(mcpPath, []byte(mcpOriginal), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PrepareRuleReclaim(ctx, RuleOperationPreviewRequest{RuleID: "company", TargetIDs: []string{target.ID}, Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" || plan.Fingerprint == "" || len(plan.Preview.Blockers) != 0 {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyRuleReclaim(ctx, RuleReclaimApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != RuleReclaimSuccess || len(result.Imported.SettingIDs) != 1 || len(result.Imported.SkillIDs) != 1 || len(result.Imported.MCPIDs) != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	if data, err := os.ReadFile(gitPath); err != nil || strings.Contains(string(data), "reclaim@example.com") {
		t.Fatalf("Git after reclaim = %q, %v", data, err)
	}
	if _, err := os.Lstat(skillPath); !os.IsNotExist(err) {
		t.Fatalf("Skill after reclaim = %v", err)
	}
	if data, err := os.ReadFile(mcpPath); err != nil || strings.Contains(string(data), "mcp_servers") || !strings.Contains(string(data), "model = 'keep'") {
		t.Fatalf("MCP after reclaim = %q, %v", data, err)
	}
	after, err := s.GetDocument(ctx)
	if err != nil || len(after.Config.Resources.Settings) != 1 || len(after.Config.Resources.Skills) != 1 || len(after.Config.Resources.MCPServers) != 1 {
		t.Fatalf("resources after reclaim = %+v, %v", after.Config.Resources, err)
	}
	history, err := s.RuleOperationHistory(ctx, "company")
	if err != nil || len(history) != 1 || history[0].Status != RuleReclaimSuccess {
		t.Fatalf("history = %+v, %v", history, err)
	}
	restored, err := s.RestoreRuleReclaim(ctx, result.ID)
	if err != nil || restored.Status != RuleReclaimRestored {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
	if err := s.state.Update(ctx, func(state *StateDocument) error {
		for index := range state.RuleOperations {
			if state.RuleOperations[index].ID == result.ID {
				state.RuleOperations[index].Status = RuleReclaimRecoveryRequired
				return nil
			}
		}
		return fmt.Errorf("rule operation history not found")
	}); err != nil {
		t.Fatal(err)
	}
	retried, err := s.RestoreRuleReclaim(ctx, result.ID)
	if err != nil || retried.Status != RuleReclaimRestored {
		t.Fatalf("restore retry after children already rolled back = %+v, %v", retried, err)
	}
	if data, err := os.ReadFile(gitPath); err != nil || string(data) != gitOriginal {
		t.Fatalf("Git restored = %q, %v", data, err)
	}
	if data, err := os.ReadFile(mcpPath); err != nil || string(data) != mcpOriginal {
		t.Fatalf("MCP restored = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(skillPath, "SKILL.md")); err != nil {
		t.Fatalf("Skill restored = %v", err)
	}
	final, _ := s.GetDocument(ctx)
	if len(final.Config.Resources.Settings) != 1 || len(final.Config.Resources.Skills) != 1 || len(final.Config.Resources.MCPServers) != 1 {
		t.Fatalf("restore removed pool copies: %+v", final.Config.Resources)
	}
}

func TestRuleReclaimRejectsStaleInputAndRestoresPartialFailure(t *testing.T) {
	for _, mode := range []string{"stale", "failed"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := ruleApplicationFixture(t)
			adapter := &reclaimFileAdapter{fail: mode == "failed"}
			s.adapters = []Adapter{adapter}
			s.adapterByName = map[string]Adapter{"git": adapter}
			ctx := context.Background()
			if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
				t.Fatal(err)
			}
			scopes, _ := s.ListRuleScopes(ctx)
			scope, _ := selectRuleScope(scopes, "company")
			target := scope.Targets[0]
			path := filepath.Join(target.Path, ".git", "config")
			original := "[user]\n\temail = reclaim@example.com\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			doc, _ := s.GetDocument(ctx)
			plan, err := s.PrepareRuleReclaim(ctx, RuleOperationPreviewRequest{RuleID: "company", TargetIDs: []string{target.ID}, Revision: doc.Revision})
			if err != nil || plan.AuthorizationID == "" {
				t.Fatalf("prepare = %+v, %v", plan, err)
			}
			if mode == "stale" {
				if err := os.WriteFile(path, []byte("[user]\n\temail = changed@example.com\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result, applyErr := s.ApplyRuleReclaim(ctx, RuleReclaimApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
			if mode == "stale" {
				if !IsCode(applyErr, ErrStalePlan) {
					t.Fatalf("stale apply = %+v, %v", result, applyErr)
				}
				after, _ := s.GetDocument(ctx)
				if len(after.Config.Resources.Settings) != 0 {
					t.Fatalf("stale reclaim imported resources: %+v", after.Config.Resources.Settings)
				}
			} else {
				if applyErr != nil || result.Status != RuleReclaimFailed {
					t.Fatalf("failed apply = %+v, %v", result, applyErr)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != original {
					t.Fatalf("partial failure was not restored: %q, %v", data, err)
				}
				after, _ := s.GetDocument(ctx)
				if len(after.Config.Resources.Settings) != 1 {
					t.Fatalf("safe pool copy was lost: %+v", after.Config.Resources.Settings)
				}
			}
			if _, err := s.ApplyRuleReclaim(ctx, RuleReclaimApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint}); !IsCode(err, ErrStalePlan) {
				t.Fatalf("one-shot authorization reused: %v", err)
			}
		})
	}
}

func TestRuleReclaimAuthorizationIsOneShotUnderConcurrency(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PrepareRuleReclaim(ctx, RuleOperationPreviewRequest{
		RuleID: UserTargetID, TargetIDs: []string{}, Revision: doc.Revision,
	})
	if err != nil || plan.AuthorizationID == "" {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}

	const callers = 16
	start := make(chan struct{})
	results := make(chan error, callers)
	var ready sync.WaitGroup
	ready.Add(callers)
	for index := 0; index < callers; index++ {
		go func() {
			ready.Done()
			<-start
			result, applyErr := s.ApplyRuleReclaim(ctx, RuleReclaimApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
			if applyErr == nil && result.Status != RuleReclaimSuccess {
				applyErr = fmt.Errorf("authorized caller returned %s", result.Status)
			}
			results <- applyErr
		}()
	}
	ready.Wait()
	close(start)

	succeeded, rejected := 0, 0
	for index := 0; index < callers; index++ {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case IsCode(err, ErrStalePlan):
			rejected++
		default:
			t.Fatalf("unexpected concurrent apply error: %v", err)
		}
	}
	if succeeded != 1 || rejected != callers-1 {
		t.Fatalf("one-shot results: succeeded=%d rejected=%d", succeeded, rejected)
	}
}

func TestRuleRecoveryRetainsRecoverableFailedTargetChild(t *testing.T) {
	s, target, _ := applyFixture(t)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "codex" {
			artifactWrite(t, target.Path, ".codex/config.toml", "external post-publication edit", 0644)
			return errors.New("injected later failure")
		}
		return nil
	}}
	child := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if child.Status != TargetApplyFailed || child.RolledBack || !targetApplyNeedsRollback(child) {
		t.Fatalf("recoverable child = %+v", child)
	}
	result := RuleReclaimResult{TargetResults: []TargetApplyResult{child}, Issues: []Issue{}}
	s.restoreReclaimChildren(context.Background(), &result)
	if len(result.Issues) == 0 {
		t.Fatalf("parent recovery skipped recoverable failed child: %+v", result)
	}
	data, err := os.ReadFile(filepath.Join(target.Path, ".codex/config.toml"))
	if err != nil || string(data) != "external post-publication edit" {
		t.Fatalf("parent recovery overwrote external edit: %q, %v", data, err)
	}
}

func TestRuleReclaimWritesSharedNativeTargetOnce(t *testing.T) {
	s, root := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	sharedCommonDir := filepath.Join(root, "shared-reclaim-git")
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
	doc, _ := s.GetDocument(ctx)
	plan, err := s.PrepareRuleReclaim(ctx, RuleOperationPreviewRequest{RuleID: "company", Revision: doc.Revision})
	if err != nil || plan.AuthorizationID == "" {
		t.Fatalf("prepare = %+v, %v", plan, err)
	}
	result, err := s.ApplyRuleReclaim(ctx, RuleReclaimApplyRequest{AuthorizationID: plan.AuthorizationID, Fingerprint: plan.Fingerprint})
	if err != nil || result.Status != RuleReclaimSuccess || len(result.TargetResults) != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	if data, err := os.ReadFile(sharedConfig); err != nil || len(data) != 0 {
		t.Fatalf("shared native config = %q, %v", data, err)
	}
}
