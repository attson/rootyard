package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
)

func (s *Service) estimateAvailableTokens(ctx context.Context, doc Document, target ManagedTarget) (TokenEstimateResult, error) {
	result := TokenEstimateResult{Revision: doc.Revision, Method: tokenEstimateMethod, Skills: []SkillTokenEstimate{}, AvailableSkills: []AvailableSkillTokenEstimate{}}
	estimate := TargetTokenEstimate{TargetID: target.ID, Source: "available", Complete: true, Clients: []ClientTokenEstimate{}, Warnings: []string{}}
	result.Target = &estimate
	projectPaths := projectSkillDiscoveryPaths(doc.Config)
	reader := newAvailableSkillReader(s.store.targetPaths, s.configuredCodexSkillSource(), projectPaths)
	skills, issues := reader.inspect(ctx, target)
	if err := ctx.Err(); err != nil {
		return TokenEstimateResult{}, err
	}
	if len(skills) > maxTokenEstimateSkills {
		return TokenEstimateResult{}, newError(ErrInvalidEnvironment, "too many available Skills", "")
	}
	estimate.SkillCount = len(skills)
	if len(issues) != 0 {
		estimate.Complete = false
	}
	remaining := maxTokenEstimateBytes
	observations := map[string]tokenEstimateTreeObservation{}
	for _, observed := range skills {
		skill, observation := estimateObservedAvailableSkillTokens(ctx, observed, &remaining)
		if err := ctx.Err(); err != nil {
			return TokenEstimateResult{}, err
		}
		result.AvailableSkills = append(result.AvailableSkills, skill)
		estimate.EntryTokens += skill.EntryTokens
		estimate.BodyTokens += skill.BodyTokens
		estimate.AdditionalTokens += skill.AdditionalTokens
		if !skill.Complete {
			estimate.Complete = false
		} else {
			observations[skill.Path] = observation
		}
	}
	// Only the existing native settings reader selects files and parses provider
	// values. Native bytes, origins, credentials and Git identity never leave it.
	capabilities := s.managedTargetCapabilities(target)
	if capabilities.Available && capabilities.Codex {
		if adapter := s.targetAdapter(target, "codex"); adapter != nil {
			setting, err := inspectCurrentTargetSetting(ctx, adapter, target)
			if ctx.Err() != nil {
				return TokenEstimateResult{}, ctx.Err()
			}
			if err != nil || len(setting.Blockers) != 0 || len(setting.Warnings) != 0 || len(setting.Snapshot.Issues) != 0 {
				estimate.Complete = false
				estimate.Warnings = append(estimate.Warnings, "Native Codex settings could not be fully estimated.")
			} else {
				settings := map[string]string{}
				for key, values := range setting.Snapshot.Values {
					definition, known := SettingFieldFor(doc.Config, AdapterCodex, key)
					if known && !definition.Sensitive && tokenSettingAllowed(doc.Config, "codex", key) && len(values) != 0 {
						settings[key] = values[len(values)-1].Value
					}
				}
				if len(settings) != 0 {
					text, err := json.Marshal(map[string]any{"settings": settings})
					if err != nil {
						return TokenEstimateResult{}, err
					}
					estimate.ConfigTokens = EstimateTextTokens(string(text))
				}
				estimate.Clients = append(estimate.Clients, ClientTokenEstimate{Tool: "codex", ConfigTokens: estimate.ConfigTokens})
			}
		}
	}
	// Re-observe native metadata without the per-request discovery cache. A changed
	// catalog is incomplete, never an authoritative estimate of the displayed list.
	latestSkills, latestIssues := newAvailableSkillReader(s.store.targetPaths, s.configuredCodexSkillSource(), projectPaths).inspect(ctx, target)
	if err := ctx.Err(); err != nil {
		return TokenEstimateResult{}, err
	}
	if !reflect.DeepEqual(skills, latestSkills) || len(latestIssues) != 0 {
		estimate.Complete = false
		byPath := map[string]InstalledSkill{}
		for _, skill := range latestSkills {
			byPath[skill.Path] = skill
		}
		for index, skill := range skills {
			if current, ok := byPath[skill.Path]; !ok || current != skill {
				result.AvailableSkills[index].Complete = false
				result.AvailableSkills[index].Error = "Native Skill metadata changed during estimation."
			}
		}
	}
	latest, err := s.loadTokenEstimateDocument(ctx)
	if err != nil {
		return TokenEstimateResult{}, err
	}
	if latest.Revision != doc.Revision {
		return TokenEstimateResult{}, newError(ErrEnvironmentStale, "environment changed", "")
	}
	for index := range result.AvailableSkills {
		skill := &result.AvailableSkills[index]
		if !skill.Complete {
			continue
		}
		observation := observations[skill.Path]
		currentPath, err := skillRoot(ctx, skill.Path)
		if err == nil && currentPath == observation.rootPath {
			err = observation.validate(ctx)
		} else if err == nil {
			err = newError(ErrStalePlan, "native Skill root changed", "")
		}
		if ctx.Err() != nil {
			return TokenEstimateResult{}, ctx.Err()
		}
		if err != nil {
			skill.Complete = false
			skill.Error = "Native Skill source changed during estimation."
			estimate.Complete = false
		}
	}
	if !estimate.Complete {
		estimate.Warnings = append(estimate.Warnings, "One or more native sources are unavailable, unsafe, changed, or exceed the estimate limit.")
	}
	return result, nil
}

func estimateObservedAvailableSkillTokens(ctx context.Context, observed InstalledSkill, remaining *int64) (AvailableSkillTokenEstimate, tokenEstimateTreeObservation) {
	estimate := AvailableSkillTokenEstimate{Path: observed.Path, Scope: observed.Scope, Description: observed.Description, SkillTokenEstimate: SkillTokenEstimate{Name: observed.Name, EntryTokens: EstimateTextTokens(observed.Name + "\n" + observed.Description)}}
	unavailable := func() (AvailableSkillTokenEstimate, tokenEstimateTreeObservation) {
		estimate.Error = "Native Skill unavailable, changed, unsafe, or exceeds the estimate limit."
		return estimate, tokenEstimateTreeObservation{}
	}
	rootPath, err := skillRoot(ctx, observed.Path)
	if err != nil || observed.LinkTarget != "" && rootPath != observed.LinkTarget {
		return unavailable()
	}
	root, err := openSkillAbsoluteDir(rootPath)
	if err != nil {
		return unavailable()
	}
	defer root.Close()
	before, err := root.Stat()
	if err != nil {
		return unavailable()
	}
	tree, observation, err := readObservedTokenEstimateTree(ctx, root, remaining)
	if err != nil {
		return unavailable()
	}
	after, err := root.Stat()
	if err != nil || !sameNativeFileState(before, after) {
		return unavailable()
	}
	currentPath, err := skillRoot(ctx, observed.Path)
	if err != nil || currentPath != rootPath {
		return unavailable()
	}
	current, err := os.Stat(currentPath)
	if err != nil || !sameNativeFileState(after, current) {
		return unavailable()
	}
	if tree.inspection.Name != observed.Name || tree.inspection.Description != observed.Description {
		return unavailable()
	}
	estimate.ContentHash = tree.inspection.ContentHash
	for _, file := range tree.files {
		if !tokenEstimateText(file.data) {
			estimate.SkippedFiles++
			continue
		}
		estimate.TextFiles++
		if file.name == "SKILL.md" {
			estimate.BodyTokens = EstimateTextTokens(string(tokenSkillBody(file.data)))
		} else {
			estimate.AdditionalTokens += EstimateTextTokens(string(file.data))
		}
	}
	estimate.Complete = true
	return estimate, observation
}
