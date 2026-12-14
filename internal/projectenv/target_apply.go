package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

type TargetApplyStatus string

const (
	TargetApplySuccess    TargetApplyStatus = "success"
	TargetApplyUnchanged  TargetApplyStatus = "unchanged"
	TargetApplyStale      TargetApplyStatus = "stale"
	TargetApplyBlocked    TargetApplyStatus = "blocked"
	TargetApplyFailed     TargetApplyStatus = "failed"
	TargetApplyRolledBack TargetApplyStatus = "rolled_back"
)

type TargetApplyResult struct {
	ApplyID         string            `json:"applyId"`
	TargetID        string            `json:"targetId"`
	Status          TargetApplyStatus `json:"status"`
	ProviderResults []ApplyResult     `json:"providerResults"`
	Issues          []Issue           `json:"issues"`
	RolledBack      bool              `json:"rolledBack"`
	CreatedAt       string            `json:"createdAt"`
	PlanID          string            `json:"planId"`
	RollbackOf      string            `json:"rollbackOf"`
	Archive         string            `json:"archive"`
}

type RollbackTargetRequest struct {
	TargetID string `json:"targetId"`
	ApplyID  string `json:"applyId"`
}

// The fingerprint is computed from the same JSON-visible content transported to
// clients. encoding/json orders map keys. Opaque preview IDs are intentionally
// excluded: a trusted comparison preview gets a fresh ID on every invocation.
func targetPlanFingerprint(plan TargetPlan) string {
	plan.ID = ""
	plan.Fingerprint = ""
	b, _ := json.Marshal(plan)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func normalizeTargetApplyResult(result *TargetApplyResult) {
	if result.ProviderResults == nil {
		result.ProviderResults = []ApplyResult{}
	}
	if result.Issues == nil {
		result.Issues = []Issue{}
	}
	for i := range result.ProviderResults {
		if result.ProviderResults[i].Issues == nil {
			result.ProviderResults[i].Issues = []Issue{}
		}
		if result.ProviderResults[i].Changes == nil {
			result.ProviderResults[i].Changes = []Change{}
		}
	}
}

func (s *Service) ApplyTargetPlans(ctx context.Context, plans []TargetPlan) []TargetApplyResult {
	results := make([]TargetApplyResult, 0, len(plans))
	x := targetExecutor{s: s}
	for _, plan := range plans {
		results = append(results, x.apply(ctx, plan))
	}
	return results
}

func (s *Service) TargetHistory(ctx context.Context, targetID string) ([]TargetApplyResult, error) {
	state, err := s.state.Load(ctx)
	if err != nil {
		return nil, err
	}
	results := state.TargetHistory[targetID]
	if results == nil {
		return []TargetApplyResult{}, nil
	}
	return results, nil
}

// Hooks belong to an executor instance, so failure injection needs no global or
// mutable Service state and independent targets cannot interfere with each other.
type targetExecutor struct {
	s          *Service
	afterStage func(string) error
}

func (x *targetExecutor) stage(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if x.afterStage != nil {
		if err := x.afterStage(name); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (x *targetExecutor) result(targetID, planID string) TargetApplyResult {
	id, err := x.s.idGenerator("apply_")
	r := TargetApplyResult{ApplyID: id, TargetID: targetID, PlanID: planID, CreatedAt: x.s.now().UTC().Format(time.RFC3339Nano), Status: TargetApplyFailed, ProviderResults: []ApplyResult{}, Issues: []Issue{}}
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("generate apply identity", err))
	}
	return r
}

func transactionIssue(message string, err error) Issue {
	code := ErrApplyFailed
	var typed *Error
	if errors.As(err, &typed) {
		code = typed.Code
	}
	return Issue{Code: code, Message: message, Detail: err.Error(), Blocking: true}
}

func (x *targetExecutor) record(result *TargetApplyResult) error {
	normalizeTargetApplyResult(result)
	// Cancellation must not discard a completed failure/compensation record.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return x.s.state.Update(ctx, func(state *StateDocument) error {
		for i, prior := range state.TargetHistory[result.TargetID] {
			if prior.ApplyID == result.ApplyID {
				state.TargetHistory[result.TargetID][i] = *result
				return nil
			}
		}
		state.TargetHistory[result.TargetID] = append(state.TargetHistory[result.TargetID], *result)
		return nil
	})
}

func (x *targetExecutor) finish(result TargetApplyResult) TargetApplyResult {
	if err := x.record(&result); err != nil {
		result.Issues = append(result.Issues, transactionIssue("persist target apply history", err))
	}
	return result
}

func targetTransactionLock(ctx context.Context, id string) (func() error, error) {
	lockCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return AcquireFileLock(lockCtx, AdapterFileLockPath("managed-target", id))
}

func (x *targetExecutor) apply(ctx context.Context, plan TargetPlan) TargetApplyResult {
	r := x.result(plan.Target.ID, plan.ID)
	unlock, err := targetTransactionLock(ctx, plan.Target.ID)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("lock target transaction", err))
		return x.finish(r)
	}
	defer unlock()
	if len(r.Issues) > 0 {
		return x.finish(r)
	}
	if (plan.Purpose != "" && plan.Purpose != TargetPlanReclaim) || !strings.HasPrefix(plan.ID, "plan_") || len(plan.ID) <= len("plan_") || !archiveLeaf(plan.ID) || plan.Fingerprint == "" || targetPlanFingerprint(plan) != plan.Fingerprint {
		r.Status = TargetApplyStale
		r.Issues = append(r.Issues, Issue{Code: ErrStalePlan, Message: "displayed target plan content changed", Blocking: true})
		return x.finish(r)
	}
	var fresh []TargetPlan
	if plan.Purpose == TargetPlanReclaim {
		fresh, err = x.s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{plan.Target.ID}})
	} else {
		fresh, err = x.s.PlanTargets(ctx, TargetPlanRequest{TargetIDs: []string{plan.Target.ID}})
	}
	if err != nil {
		r.Status = TargetApplyStale
		r.Issues = append(r.Issues, transactionIssue("recheck displayed target plan", err))
		return x.finish(r)
	}
	if len(fresh) != 1 || fresh[0].Revision != plan.Revision || !reflect.DeepEqual(fresh[0].Target, plan.Target) || fresh[0].Fingerprint != plan.Fingerprint || targetPlanFingerprint(fresh[0]) != plan.Fingerprint {
		r.Status = TargetApplyStale
		r.Issues = append(r.Issues, Issue{Code: ErrStalePlan, Message: "target resources changed after preview", Blocking: true})
		return x.finish(r)
	}
	if plan.Target.Kind == TargetSystem && x.s.privilegedWriter == nil {
		return x.authorizationBlocked(r)
	}
	if len(plan.Blockers) > 0 {
		r.Status = TargetApplyBlocked
		r.Issues = append(r.Issues, plan.Blockers...)
		return x.finish(r)
	}
	if err := validateTransactionPlan(plan); err != nil {
		r.Status = TargetApplyBlocked
		r.Issues = append(r.Issues, transactionIssue("validate native target boundaries", err))
		return x.finish(r)
	}
	ctx, unlockNative, err := AcquireAdapterTransaction(ctx, transactionPlanTargets(plan))
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("lock native target transaction", err))
		return x.finish(r)
	}
	defer unlockNative()
	entries := archiveEntriesForPlan(plan)
	if len(entries) == 0 {
		r.Status = TargetApplyUnchanged
		return x.finish(r)
	}
	if plan.Target.Kind == TargetSystem {
		return x.systemResult(ctx, r, plan.Target, &plan, nil)
	}
	before := map[string]string{}
	for _, setting := range plan.SettingPlans {
		before[setting.Adapter] = setting.Snapshot.Fingerprint
	}
	manifest, err := captureArchive(ctx, x.s.store.paths, ArchiveManifest{ApplyID: r.ApplyID, TargetID: r.TargetID, CreatedAt: r.CreatedAt, Target: plan.Target, SelectedSkillIDs: append([]string{}, plan.Skills.DesiredIDs...), Entries: entries, ProviderFingerprints: before})
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("archive target resources", err))
		return x.finish(r)
	}
	r.Archive = filepath.ToSlash(filepath.Join("archives", r.ApplyID, r.TargetID, "manifest.json"))
	if err := x.stage(ctx, "archive"); err != nil {
		r.Issues = append(r.Issues, transactionIssue("prepare target publication", err))
		return x.finish(r)
	}
	// An archive is a snapshot, not a lock against external tools. Recheck native
	// inputs after capture and before the first publication.
	var again []TargetPlan
	if plan.Purpose == TargetPlanReclaim {
		again, err = x.s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{plan.Target.ID}})
	} else {
		again, err = x.s.PlanTargets(ctx, TargetPlanRequest{TargetIDs: []string{plan.Target.ID}})
	}
	if err != nil || len(again) != 1 || again[0].Fingerprint != plan.Fingerprint {
		r.Status = TargetApplyStale
		r.Issues = append(r.Issues, Issue{Code: ErrStalePlan, Message: "target resources changed during archival", Blocking: true})
		return x.finish(r)
	}
	touched := []string{}
	fail := func(message string, err error) TargetApplyResult {
		r.Status = TargetApplyFailed
		var typed *Error
		if errors.As(err, &typed) && typed.Code == ErrStalePlan {
			r.Status = TargetApplyStale
		}
		r.Issues = append(r.Issues, transactionIssue(message, err))
		x.compensate(&r, manifest, touched, transactionPlanTargets(plan))
		return x.finish(r)
	}
	for _, setting := range plan.SettingPlans {
		if !settingHasWrites(setting) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return fail("publish target provider", err)
		}
		provider := x.s.targetAdapter(plan.Target, setting.Adapter).Apply(ctx, setting)
		r.ProviderResults = append(r.ProviderResults, provider)
		if provider.PublicationStarted {
			touched = append(touched, setting.Adapter)
		} else {
			if err := cleanupArchiveParents(x.s.store.paths, manifest, setting.Adapter); err != nil {
				r.Issues = append(r.Issues, transactionIssue("clean unpublished "+setting.Adapter+" parents", err))
			}
		}
		if provider.Status != ApplySuccess && provider.Status != ApplyUnchanged {
			if provider.Status == ApplyStale {
				return fail("publish "+setting.Adapter, newError(ErrStalePlan, "provider changed after preview", setting.Adapter))
			}
			return fail("publish "+setting.Adapter, fmt.Errorf("provider returned %s", provider.Status))
		}
		if err := x.stage(ctx, setting.Adapter); err != nil {
			return fail("publish "+setting.Adapter, err)
		}
	}
	if skillsHaveWrites(plan.Skills) {
		if err := x.checkSkills(ctx, plan); err != nil {
			r = fail("recheck Skills before publication", err)
			return r
		}
		started, err := publishSkills(ctx, plan, func() error {
			if err := x.stage(ctx, "skills_staged"); err != nil {
				return err
			}
			return x.checkSkills(ctx, plan)
		})
		if started {
			touched = append(touched, "skills")
		}
		if err != nil {
			if !started {
				if cleanupErr := cleanupArchiveParents(x.s.store.paths, manifest, "skills"); cleanupErr != nil {
					r.Issues = append(r.Issues, transactionIssue("remove newly created Skill parents", cleanupErr))
				}
			}
			return fail("publish Skills", err)
		}
		fingerprint, err := privilegedFingerprint(ctx, plan.Skills.NativePath)
		if err != nil {
			return fail("fingerprint published Skills", err)
		}
		r.ProviderResults = append(r.ProviderResults, ApplyResult{PublicationStarted: started, NativeFingerprint: fingerprint, Target: Target{Adapter: "skills", ID: plan.Target.ID, ConfigPath: plan.Skills.NativePath}, Status: ApplySuccess, Changes: []Change{}, Issues: []Issue{}})
		if err := x.stage(ctx, "skills"); err != nil {
			return fail("publish Skills", err)
		}
	}
	for index, skills := range plan.AdditionalSkills {
		if !skillsHaveWrites(skills) {
			continue
		}
		providerName := fmt.Sprintf("skills:%d", index+1)
		if err := x.checkSkillPlan(ctx, plan, skills); err != nil {
			return fail("recheck additional Skills before publication", err)
		}
		started, err := publishSkillPlan(ctx, skills, func() error {
			if err := x.stage(ctx, providerName+"_staged"); err != nil {
				return err
			}
			return x.checkSkillPlan(ctx, plan, skills)
		})
		if started {
			touched = append(touched, providerName)
		}
		if err != nil {
			if !started {
				if cleanupErr := cleanupArchiveParents(x.s.store.paths, manifest, providerName); cleanupErr != nil {
					r.Issues = append(r.Issues, transactionIssue("remove newly created additional Skill parents", cleanupErr))
				}
			}
			return fail("publish additional Skills", err)
		}
		fingerprint, err := privilegedFingerprint(ctx, skills.NativePath)
		if err != nil {
			return fail("fingerprint published additional Skills", err)
		}
		r.ProviderResults = append(r.ProviderResults, ApplyResult{PublicationStarted: started, NativeFingerprint: fingerprint, Target: Target{Adapter: providerName, ID: plan.Target.ID, ConfigPath: skills.NativePath}, Status: ApplySuccess, Changes: []Change{}, Issues: []Issue{}})
		if err := x.stage(ctx, providerName); err != nil {
			return fail("publish additional Skills", err)
		}
	}
	r.Status = TargetApplySuccess
	if err := x.record(&r); err != nil {
		return fail("persist target apply history", err)
	}
	return r
}

func (x *targetExecutor) checkSkills(ctx context.Context, plan TargetPlan) error {
	if plan.Purpose == TargetPlanReclaim {
		fresh, err := x.s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{plan.Target.ID}})
		if err != nil {
			return err
		}
		if len(fresh) != 1 || !reflect.DeepEqual(fresh[0].Skills, plan.Skills) || !reflect.DeepEqual(fresh[0].AdditionalSkills, plan.AdditionalSkills) {
			return newError(ErrStalePlan, "Skills changed during target reclaim", "")
		}
		return nil
	}
	doc, err := x.s.store.Load(ctx)
	if err != nil {
		return err
	}
	if doc.Revision != plan.Revision {
		return newError(ErrStalePlan, "configuration changed during target publication", "")
	}
	skillSource, err := resolveTargetSkillSource(doc.Config, plan.Target)
	if err != nil {
		return err
	}
	current, err := planSkills(ctx, x.s.store.paths, plan.Target, doc.Config.Resources.Skills, skillSource.ResourceIDs, skillSource.Managed, x.s.store.systemAuthority)
	if err != nil {
		return err
	}
	left, _ := json.Marshal(current)
	right, _ := json.Marshal(plan.Skills)
	if string(left) != string(right) {
		return newError(ErrStalePlan, "Skills changed during target publication", "")
	}
	return nil
}

func (x *targetExecutor) checkSkillPlan(ctx context.Context, plan TargetPlan, expected SkillPlan) error {
	if plan.Purpose != TargetPlanReclaim {
		return x.checkSkills(ctx, plan)
	}
	doc, err := x.s.store.Load(ctx)
	if err != nil {
		return err
	}
	if doc.Revision != plan.Revision {
		return newError(ErrStalePlan, "configuration changed during target reclaim", "")
	}
	target := plan.Target
	if normalizePath(expected.NativePath) != normalizePath(plan.Skills.NativePath) {
		target.Path = expected.NativePath
	}
	current, err := planSkills(ctx, x.s.store.paths, target, doc.Config.Resources.Skills, []string{}, true, x.s.store.systemAuthority)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, expected) {
		return newError(ErrStalePlan, "Skill source changed during target reclaim", expected.NativePath)
	}
	return nil
}

func (x *targetExecutor) authorizationBlocked(result TargetApplyResult) TargetApplyResult {
	result.Status = TargetApplyBlocked
	result.Issues = append(result.Issues, Issue{Code: "authorization_required", Message: "system target requires the native privileged writer", Blocking: true})
	return x.finish(result)
}

func (x *targetExecutor) compensate(result *TargetApplyResult, manifest ArchiveManifest, providers []string, targets []Target, guards ...map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	complete := true
	for i := len(providers) - 1; i >= 0; i-- {
		err := func() error {
			if providers[i] == "codex" {
				var native Target
				for _, target := range targets {
					if target.Adapter == "codex" {
						native = target
						break
					}
				}
				current, err := nativeFileStateFingerprint(ctx, native.ConfigPath)
				if err != nil {
					return err
				}
				original, err := archivedNativeFileStateFingerprint(ctx, x.s.store.paths, manifest, native)
				if err != nil {
					return err
				}
				if current == original {
					return cleanupArchiveParents(x.s.store.paths, manifest, "codex")
				}
				expected := ""
				for _, provider := range result.ProviderResults {
					if provider.Target.Adapter == "codex" && provider.PublicationStarted {
						expected = provider.NativeFingerprint
					}
				}
				if expected == "" || current != expected {
					return newError(ErrStalePlan, "Codex changed after transaction publication; restore codex refused", native.ConfigPath)
				}
			}
			return restoreArchiveProvider(ctx, x.s.store.paths, manifest, providers[i], nil, guards...)
		}()
		if err != nil {
			complete = false
			result.Issues = append(result.Issues, transactionIssue("restore "+providers[i], err))
		}
	}
	result.RolledBack = len(providers) > 0 && complete
}

func settingHasWrites(plan ChangePlan) bool {
	for _, change := range plan.Changes {
		switch change.Operation {
		case OperationSet, OperationReplace, OperationClear:
			return true
		}
	}
	return len(plan.NativeEdits) > 0
}
func skillsHaveWrites(plan SkillPlan) bool {
	for _, change := range plan.Changes {
		if change.Operation != SkillUnchanged {
			return true
		}
	}
	return false
}

func validateSettingBoundary(target ManagedTarget, setting Target, provider string) error {
	if target.Kind != TargetDirectory {
		if (target.Kind != TargetUser && target.Kind != TargetSystem) || setting.Adapter != provider || setting.ID != "native:"+string(target.Kind)+":"+provider || !filepath.IsAbs(setting.ConfigPath) || setting.WorktreePath != filepath.Dir(setting.ConfigPath) {
			return fmt.Errorf("invalid native settings identity")
		}
		return nil
	}

	if target.Kind != TargetDirectory || normalizePath(setting.WorktreePath) != normalizePath(target.Path) || setting.Adapter != provider {
		return fmt.Errorf("provider target identity does not match managed target")
	}
	var expected string
	switch provider {
	case "git":
		if !filepath.IsAbs(setting.CommonDir) || normalizePath(setting.ID) != normalizePath(setting.CommonDir) {
			return fmt.Errorf("invalid Git common directory")
		}
		expected = filepath.Join(setting.CommonDir, "config")
	case "codex":
		expected = filepath.Join(target.Path, ".codex", "config.toml")
	default:
		return fmt.Errorf("unsupported provider %s", provider)
	}
	if !filepath.IsAbs(setting.ConfigPath) || normalizePath(setting.ConfigPath) != normalizePath(expected) {
		return fmt.Errorf("configuration path escapes expected %s target boundary", provider)
	}
	return nil
}

func validateTransactionPlan(plan TargetPlan) error {
	seen := map[string]bool{}
	last := -1
	for _, setting := range plan.SettingPlans {
		order := 0
		if setting.Adapter == "codex" {
			order = 1
		}
		if seen[setting.Adapter] || order <= last {
			return fmt.Errorf("invalid provider publication order")
		}
		seen[setting.Adapter] = true
		last = order
		if err := validateSettingBoundary(plan.Target, setting.Target, setting.Adapter); err != nil {
			return err
		}
	}
	expected := plan.Target.Path
	if plan.Target.Kind == TargetDirectory {
		expected = filepath.Join(expected, ".agents", "skills")
	}
	if normalizePath(expected) != normalizePath(plan.Skills.NativePath) {
		return fmt.Errorf("Skill root escapes target boundary")
	}
	for _, change := range plan.Skills.Changes {
		if !archiveLeaf(change.Name) || normalizePath(change.Path) != normalizePath(filepath.Join(expected, change.Name)) {
			return fmt.Errorf("Skill change escapes native root")
		}
	}
	if len(plan.AdditionalSkills) > 0 {
		if plan.Purpose != TargetPlanReclaim || plan.Target.Kind != TargetUser {
			return fmt.Errorf("additional Skill sources are allowed only for user reclaim")
		}
		seenRoots := map[string]bool{normalizePath(plan.Skills.NativePath): true}
		for _, skills := range plan.AdditionalSkills {
			root := normalizePath(skills.NativePath)
			if !filepath.IsAbs(skills.NativePath) || seenRoots[root] {
				return fmt.Errorf("additional Skill root escapes user sources")
			}
			seenRoots[root] = true
			for _, change := range skills.Changes {
				if !archiveLeaf(change.Name) || normalizePath(change.Path) != normalizePath(filepath.Join(skills.NativePath, change.Name)) {
					return fmt.Errorf("additional Skill change escapes native root")
				}
			}
		}
	}
	return nil
}

func publishSkills(ctx context.Context, plan TargetPlan, verify func() error) (bool, error) {
	return publishSkillPlan(ctx, plan.Skills, verify)
}

func publishSkillPlan(ctx context.Context, skills SkillPlan, verify func() error) (bool, error) {
	parent, err := openTransactionDir(filepath.Dir(skills.NativePath), true)
	if err != nil {
		return false, err
	}
	defer parent.Close()
	stage, err := transactionName()
	if err != nil {
		return false, err
	}
	if err := transactionMkdir(parent, stage, 0700); err != nil {
		return false, err
	}
	defer removeTransactionEntry(parent, stage)
	dir, err := openSkillChild(parent, stage, true)
	if err != nil {
		return false, err
	}
	defer dir.Close()
	for _, change := range skills.Changes {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if change.Operation == SkillArchiveEntry {
			continue
		}
		if change.ResourceID == "" || change.LinkTarget == "" {
			return false, fmt.Errorf("missing desired Skill artifact")
		}
		if err := transactionSymlink(dir, change.Name, change.LinkTarget); err != nil {
			return false, err
		}
	}
	if info, err := transactionInfo(parent, filepath.Base(skills.NativePath)); err == nil {
		if err := transactionChmodDirectory(dir, info.Mode()); err != nil {
			return false, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := syncTransactionDir(dir); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := verify(); err != nil {
		return false, err
	}
	started := false
	err = swapTransactionEntry(parent, stage, filepath.Base(skills.NativePath), func() { started = true })
	return started, err
}

func (s *Service) RollbackTarget(ctx context.Context, request RollbackTargetRequest) TargetApplyResult {
	return (&targetExecutor{s: s}).rollback(ctx, request)
}

func (s *Service) rollbackTargetChild(ctx context.Context, child TargetApplyResult) TargetApplyResult {
	request := RollbackTargetRequest{TargetID: child.TargetID, ApplyID: child.ApplyID}
	return (&targetExecutor{s: s}).rollbackExpected(ctx, request, &child)
}

func (x *targetExecutor) rollback(ctx context.Context, request RollbackTargetRequest) TargetApplyResult {
	return x.rollbackExpected(ctx, request, nil)
}

func (x *targetExecutor) rollbackExpected(ctx context.Context, request RollbackTargetRequest, expected *TargetApplyResult) TargetApplyResult {
	r := x.result(request.TargetID, "")
	r.RollbackOf = request.ApplyID
	unlock, err := targetTransactionLock(ctx, request.TargetID)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("lock target rollback", err))
		return x.finish(r)
	}
	defer unlock()
	if len(r.Issues) > 0 {
		return x.finish(r)
	}
	doc, err := x.s.store.Load(ctx)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("load rollback target", err))
		return x.finish(r)
	}
	var target ManagedTarget
	for _, t := range doc.Config.Targets {
		if t.ID == request.TargetID {
			target = t
			break
		}
	}
	if target.ID == "" {
		r.Status = TargetApplyBlocked
		r.Issues = append(r.Issues, Issue{Code: ErrTargetNotFound, Message: "managed target not found", Blocking: true})
		return x.finish(r)
	}
	if target.Kind == TargetSystem && x.s.privilegedWriter == nil {
		return x.authorizationBlocked(r)
	}
	history, err := x.s.TargetHistory(ctx, request.TargetID)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("load rollback history", err))
		return x.finish(r)
	}
	found := false
	for _, prior := range history {
		recoverableFailure := false
		if prior.Status == TargetApplyFailed && !prior.RolledBack {
			for _, provider := range prior.ProviderResults {
				recoverableFailure = recoverableFailure || provider.PublicationStarted
			}
		}
		if prior.ApplyID == request.ApplyID && (prior.Status == TargetApplySuccess || recoverableFailure) && prior.Archive != "" {
			found = true
			break
		}
	}
	if !found {
		r.Status = TargetApplyBlocked
		r.Issues = append(r.Issues, Issue{Code: ErrApplyFailed, Message: "successful apply archive not found", Blocking: true})
		return x.finish(r)
	}
	manifest, err := readArchive(x.s.store.paths, request.ApplyID, request.TargetID)
	if err == nil {
		err = x.validateManifest(ctx, target, manifest)
	}
	if err != nil {
		r.Status = TargetApplyBlocked
		r.Issues = append(r.Issues, transactionIssue("validate rollback archive", err))
		return x.finish(r)
	}
	targets, err := x.manifestTargets(ctx, manifest)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("identify rollback providers", err))
		return x.finish(r)
	}
	ctx, unlockNative, err := AcquireAdapterTransaction(ctx, targets)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("lock native rollback transaction", err))
		return x.finish(r)
	}
	defer unlockNative()
	if expected != nil {
		if err := x.validateAutomaticRollbackState(ctx, manifest, targets, *expected); err != nil {
			r.Status = TargetApplyBlocked
			r.Issues = append(r.Issues, transactionIssue("validate automatic rollback state", err))
			return x.finish(r)
		}
	}
	if target.Kind == TargetSystem {
		return x.systemResult(ctx, r, target, nil, &manifest)
	}
	expectedNative := map[string]string{}
	for _, native := range targets {
		if native.Adapter == "codex" {
			fingerprint, err := archivedNativeFileStateFingerprint(ctx, x.s.store.paths, manifest, native)
			if err != nil {
				r.Issues = append(r.Issues, transactionIssue("read rollback archive native state", err))
				return x.finish(r)
			}
			expectedNative["codex"] = fingerprint
		}
	}
	safety, err := captureArchive(ctx, x.s.store.paths, ArchiveManifest{ApplyID: r.ApplyID, TargetID: r.TargetID, CreatedAt: r.CreatedAt, Target: target, SelectedSkillIDs: []string{}, Entries: append([]ArchiveEntry{}, manifest.Entries...)})
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("archive current target before rollback", err))
		return x.finish(r)
	}
	r.Archive = filepath.ToSlash(filepath.Join("archives", r.ApplyID, r.TargetID, "manifest.json"))
	safetyGuards, err := archiveEntryFingerprints(ctx, x.s.store.paths, safety)
	if err != nil {
		r.Issues = append(r.Issues, transactionIssue("verify rollback safety archive", err))
		return x.finish(r)
	}
	restoredGuards := map[string]string{}
	touched := []string{}
	fail := func(message string, err error) TargetApplyResult {
		r.Status = TargetApplyFailed
		r.Issues = append(r.Issues, transactionIssue(message, err))
		x.compensate(&r, safety, touched, targets, restoredGuards, safetyGuards)
		return x.finish(r)
	}
	if err := x.stage(ctx, "archive"); err != nil {
		return fail("prepare rollback", err)
	}
	for _, provider := range manifestProviders(manifest) {
		providerGuards, err := archiveEntryFingerprints(ctx, x.s.store.paths, manifest, provider)
		if err != nil {
			return fail("verify rollback source archive", err)
		}
		for path, fingerprint := range providerGuards {
			restoredGuards[path] = fingerprint
		}
		r.ProviderResults = append(r.ProviderResults, ApplyResult{NativeFingerprint: expectedNative[provider], Fingerprint: manifest.ProviderFingerprints[provider], Target: Target{Adapter: provider, ID: target.ID}, Status: ApplyFailed, Changes: []Change{}, Issues: []Issue{}})
		index := len(r.ProviderResults) - 1
		beforePublish := func() {
			if !r.ProviderResults[index].PublicationStarted {
				r.ProviderResults[index].PublicationStarted = true
				touched = append(touched, provider)
			}
		}
		if err := restoreArchiveProvider(ctx, x.s.store.paths, manifest, provider, beforePublish, safetyGuards, restoredGuards); err != nil {
			if !r.ProviderResults[index].PublicationStarted {
				err = errors.Join(err, cleanupArchiveParents(x.s.store.paths, safety, provider))
			}
			return fail("rollback "+provider, err)
		}
		r.ProviderResults[index].Status = ApplySuccess
		if err := x.stage(ctx, provider); err != nil {
			return fail("rollback "+provider, err)
		}
	}
	r.Status = TargetApplyRolledBack
	r.RolledBack = true
	if err := x.record(&r); err != nil {
		return fail("persist target rollback history", err)
	}
	return r
}

// Parent transactions may retry recovery after a child has already compensated
// some providers. Accept either the child's published bytes or the archived
// original bytes, but never replace a third state written by an outside process.
func (x *targetExecutor) validateAutomaticRollbackState(ctx context.Context, manifest ArchiveManifest, targets []Target, expected TargetApplyResult) error {
	byProvider := map[string]Target{}
	for _, target := range targets {
		byProvider[target.Adapter] = target
	}
	for _, provider := range expected.ProviderResults {
		if !provider.PublicationStarted || provider.NativeFingerprint == "" {
			continue
		}
		native, ok := byProvider[provider.Target.Adapter]
		if !ok {
			return newError(ErrStalePlan, "automatic rollback provider changed", provider.Target.Adapter)
		}
		var current, original string
		var err error
		if strings.HasPrefix(native.Adapter, "skills") {
			current, err = privilegedFingerprint(ctx, native.ConfigPath)
			if err == nil {
				var archived map[string]string
				archived, err = archiveEntryFingerprints(ctx, x.s.store.paths, manifest, native.Adapter)
				original = archived[native.ConfigPath]
				if original == "" {
					err = fmt.Errorf("archived provider fingerprint missing: %s", native.ConfigPath)
				}
			}
		} else {
			current, err = nativeFileStateFingerprint(ctx, native.ConfigPath)
			if err == nil {
				original, err = archivedNativeFileStateFingerprint(ctx, x.s.store.paths, manifest, native)
			}
		}
		if err != nil {
			return err
		}
		if current != provider.NativeFingerprint && current != original {
			return newError(ErrStalePlan, "native configuration changed after child publication; automatic rollback refused", native.ConfigPath)
		}
	}
	return nil
}

func (x *targetExecutor) validateManifest(ctx context.Context, target ManagedTarget, manifest ArchiveManifest) error {
	if manifest.Target.ID != target.ID || manifest.Target.Kind != target.Kind || normalizePath(manifest.Target.Path) != normalizePath(target.Path) {
		return fmt.Errorf("archive target identity changed")
	}
	allowed := map[string]map[string]bool{}
	for _, provider := range manifestProviders(manifest) {
		var root string
		if strings.HasPrefix(provider, "skills") {
			var err error
			root, err = x.manifestSkillPath(manifest, provider)
			if err != nil {
				return err
			}
		} else {
			has := false
			for _, e := range manifest.Entries {
				if e.Provider == provider {
					has = true
					break
				}
			}
			if !has {
				continue
			}
			a := x.s.targetAdapter(target, provider)
			if a == nil {
				return fmt.Errorf("rollback provider unavailable: %s", provider)
			}
			native, err := identifyManagedTarget(ctx, a, target)
			if err != nil {
				return err
			}
			if err := validateSettingBoundary(target, native, provider); err != nil {
				return err
			}
			root = native.ConfigPath
		}
		allowed[provider] = map[string]bool{normalizePath(root): true}
		// Native settings and Skills can have missing ancestors (for example CODEX_HOME).
		// Ancestors are existence markers only, never archived directory contents.
		for parent := filepath.Dir(root); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if target.Kind == TargetDirectory && normalizePath(parent) == normalizePath(target.Path) {
				break
			}
			if provider == "git" && target.Kind == TargetDirectory {
				break
			}
			allowed[provider][normalizePath(parent)] = true
			if provider == "codex" && target.Kind == TargetDirectory {
				break
			}
		}
	}
	for _, entry := range manifest.Entries {
		if !filepath.IsAbs(entry.NativePath) || !allowed[entry.Provider][normalizePath(entry.NativePath)] {
			return fmt.Errorf("native restore path escapes planned %s target", entry.Provider)
		}
		root := target.Path
		if strings.HasPrefix(entry.Provider, "skills") {
			var err error
			root, err = x.manifestSkillPath(manifest, entry.Provider)
			if err != nil {
				return err
			}
		} else {
			native, err := identifyManagedTarget(ctx, x.s.targetAdapter(target, entry.Provider), target)
			if err != nil {
				return err
			}
			root = native.ConfigPath
		}
		if normalizePath(entry.NativePath) != normalizePath(root) && (!os.FileMode(entry.Mode).IsDir() || entry.StoredPath != "" || entry.Symlink || entry.LinkTarget != "") {
			return fmt.Errorf("ancestor restore requires a directory-existence marker")
		}
	}
	return nil
}
