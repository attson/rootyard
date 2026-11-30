package projectenv_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rootyard/internal/projectenv"
	"rootyard/internal/projectenv/codexadapter"
	"rootyard/internal/projectenv/gitadapter"
)

type pausedGitApply struct {
	projectenv.Adapter
	published, release chan struct{}
}

func (a *pausedGitApply) Apply(ctx context.Context, p projectenv.ChangePlan) projectenv.ApplyResult {
	r := a.Adapter.Apply(ctx, p)
	close(a.published)
	<-a.release
	return r
}

func interleavingTarget(t *testing.T, git projectenv.Adapter) (*projectenv.Service, projectenv.TargetPlan, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "absent-global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CONFIG", "GIT_CONFIG_COUNT"} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "--quiet")
	cmd.Dir = repo
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, b)
	}
	s := projectenv.NewService(filepath.Join(root, "data", "config.json"), git, codexadapter.New())
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.AddTarget(ctx, projectenv.AddTargetRequest{Revision: doc.Revision, Path: repo})
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Config.Targets[2].ID
	name := "Interleaving"
	doc, err = s.SavePreset(ctx, projectenv.SavePresetRequest{Revision: doc.Revision, Name: &name, Git: projectenv.FieldMap{"user.email": {Mode: projectenv.ModeSet, Value: "target@example.test"}}, Codex: projectenv.FieldMap{"model": {Mode: projectenv.ModeSet, Value: "target-model"}}})
	if err != nil {
		t.Fatal(err)
	}
	preset := doc.Config.Presets[0].ID
	_, err = s.UpdateTarget(ctx, projectenv.UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: &preset})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.PlanTargets(ctx, projectenv.TargetPlanRequest{TargetIDs: []string{id}})
	if err != nil {
		t.Fatal(err)
	}
	return s, plans[0], repo
}

func TestTargetTransactionSerializesExistingApplyAndDirectGit(t *testing.T) {
	git := gitadapter.New()
	pause := &pausedGitApply{Adapter: git, published: make(chan struct{}), release: make(chan struct{})}
	s, plan, repo := interleavingTarget(t, pause)
	done := make(chan projectenv.TargetApplyResult, 1)
	go func() { done <- s.ApplyTargetPlans(context.Background(), []projectenv.TargetPlan{plan})[0] }()
	select {
	case <-pause.published:
	case <-time.After(5 * time.Second):
		t.Fatal("target Git publication did not complete")
	}
	released := false
	defer func() {
		if !released {
			close(pause.release)
		}
	}()
	native, err := git.Identify(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := git.Inspect(context.Background(), native)
	if err != nil {
		t.Fatal(err)
	}
	legacyPlan := git.Plan(projectenv.ResolvedEnvironment{RepoPath: repo, Git: map[string]projectenv.ResolvedField{"user.email": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "legacy@example.test"}, Source: projectenv.Source{Kind: projectenv.SourceSession}}}}, snapshot)
	legacy := projectenv.NewService(filepath.Join(filepath.Dir(repo), "data", "config.json"), git)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	r := legacy.Apply(ctx, []projectenv.ChangePlan{legacyPlan})[0]
	if r.Status != projectenv.ApplyFailed || len(r.Issues) == 0 || r.Issues[0].Code != projectenv.ErrLockTimeout {
		t.Errorf("ordinary Service.Apply interleaved: %+v", r)
	}
	// Codex has not been published yet, but its ordinary writer must already
	// share the transaction lock held from archive capture through completion.
	codex := codexadapter.New()
	codexTarget, err := codex.Identify(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	codexSnapshot, err := codex.Inspect(context.Background(), codexTarget)
	if err != nil {
		t.Fatal(err)
	}
	codexPlan := codex.Plan(projectenv.ResolvedEnvironment{RepoPath: repo, Codex: map[string]projectenv.ResolvedField{"model": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "ordinary-model"}, Source: projectenv.Source{Kind: projectenv.SourceSession}}}}, codexSnapshot)
	codexCtx, cancelCodex := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancelCodex()
	codexResult := codex.Apply(codexCtx, codexPlan)
	if codexResult.Status != projectenv.ApplyFailed || len(codexResult.Issues) == 0 || codexResult.Issues[0].Code != projectenv.ErrLockTimeout {
		t.Errorf("ordinary Codex Adapter.Apply interleaved: %+v", codexResult)
	}
	cmd := exec.Command("git", "config", "--local", "user.email", "direct@example.test")
	cmd.Dir = repo
	if b, err := cmd.CombinedOutput(); err == nil {
		t.Errorf("direct Git writer interleaved: %s", b)
	}
	close(pause.release)
	released = true
	select {
	case result := <-done:
		if result.Status != projectenv.TargetApplySuccess {
			t.Fatalf("target = %+v", result)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("recursive adapter transaction lock deadlock")
	}
	if _, err := os.Lstat(native.ConfigPath + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("sentinel leaked: %v", err)
	}
}

func TestTargetTransactionLockFailurePreservesCompetingGitCommit(t *testing.T) {
	git := gitadapter.New()
	s, plan, repo := interleavingTarget(t, git)
	native, err := git.Identify(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := projectenv.AcquireFileLock(context.Background(), projectenv.AdapterFileLockPath("git", native.ID))
	if err != nil {
		t.Fatal(err)
	}
	held := true
	defer func() {
		if held {
			_ = unlock()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	done := make(chan projectenv.TargetApplyResult, 1)
	go func() { done <- s.ApplyTargetPlans(ctx, []projectenv.TargetPlan{plan})[0] }()
	<-ctx.Done()
	cmd := exec.Command("git", "config", "--local", "user.email", "competing@example.test")
	cmd.Dir = repo
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("competing writer: %v: %s", err, b)
	}
	_ = unlock()
	held = false
	select {
	case r := <-done:
		if (r.Status != projectenv.TargetApplyFailed && r.Status != projectenv.TargetApplyStale) || len(r.ProviderResults) != 0 {
			t.Fatalf("target = %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("target did not finish")
	}
	cmd = exec.Command("git", "config", "--local", "--get", "user.email")
	cmd.Dir = repo
	b, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(b)) != "competing@example.test" {
		t.Fatalf("competing commit overwritten: %q, %v", b, err)
	}
}
