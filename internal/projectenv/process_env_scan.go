package projectenv

import (
	"context"
	"fmt"
	"strings"
)

const PoolScanSourceProcessEnv = "process-env"
const PoolScanSourceCCSwitch = "cc-switch"

type processEnvPoolField struct {
	variable string
	adapter  AdapterName
	field    string
}

var processEnvPoolFields = []processEnvPoolField{
	{variable: "OPENAI_API_KEY", adapter: AdapterCodex, field: "OPENAI_API_KEY"},
	{variable: "OPENAI_BASE_URL", adapter: AdapterCodex, field: "OPENAI_BASE_URL"},
	{variable: "ANTHROPIC_API_KEY", adapter: AdapterClaude, field: "ANTHROPIC_API_KEY"},
	{variable: "ANTHROPIC_AUTH_TOKEN", adapter: AdapterClaude, field: "ANTHROPIC_AUTH_TOKEN"},
	{variable: "ANTHROPIC_BASE_URL", adapter: AdapterClaude, field: "ANTHROPIC_BASE_URL"},
	{variable: "GEMINI_API_KEY", adapter: AdapterAntigravity, field: "GEMINI_API_KEY"},
	{variable: "GOOGLE_GEMINI_BASE_URL", adapter: AdapterAntigravity, field: "GOOGLE_GEMINI_BASE_URL"},
}

func validatePoolScanSources(sources []string) error {
	for _, source := range sources {
		if source != PoolScanSourceProcessEnv && source != PoolScanSourceCCSwitch {
			return newError(ErrInvalidEnvironment, "unsupported environment pool scan source", source)
		}
	}
	return nil
}

func (s *Service) collectSelectedPoolSources(ctx context.Context, cfg Config, sources []string) ([]poolCandidate, []Issue) {
	candidates := []poolCandidate{}
	warnings := []Issue{}
	selected := make(map[string]bool, len(sources))
	for _, source := range sources {
		selected[source] = true
	}
	for _, source := range []string{PoolScanSourceCCSwitch, PoolScanSourceProcessEnv} {
		if !selected[source] {
			continue
		}
		var collected []poolCandidate
		var issues []Issue
		switch source {
		case PoolScanSourceProcessEnv:
			collected, issues = s.collectProcessEnvPoolCandidates(ctx, cfg)
		case PoolScanSourceCCSwitch:
			collected, issues = s.collectCCSwitchPoolCandidates(ctx, cfg)
		}
		candidates = append(candidates, collected...)
		warnings = append(warnings, issues...)
	}
	return candidates, warnings
}

func (s *Service) collectProcessEnvPoolCandidates(ctx context.Context, cfg Config) ([]poolCandidate, []Issue) {
	variables := make([]string, 0, len(processEnvPoolFields))
	for _, mapping := range processEnvPoolFields {
		variables = append(variables, mapping.variable)
	}
	candidates := make([]poolCandidate, 0, len(processEnvPoolFields)*3)
	warnings := []Issue{}
	processValues := map[string]string{}
	for _, variable := range variables {
		if value, ok := s.lookupEnv(variable); ok {
			processValues[variable] = value
		}
	}
	candidates, warnings = appendProcessEnvPoolCandidates(ctx, cfg, candidates, warnings, "Process ENV", "process", "", processValues)
	if ctx.Err() != nil {
		return candidates, warnings
	}
	shells, shellWarnings := s.collectShellEnv(ctx, variables)
	warnings = append(warnings, shellWarnings...)
	for _, shell := range shells {
		candidates, warnings = appendProcessEnvPoolCandidates(ctx, cfg, candidates, warnings, shell.Name+" ENV", "shell", shell.Path, shell.Values)
	}
	return candidates, warnings
}

func appendProcessEnvPoolCandidates(ctx context.Context, cfg Config, candidates []poolCandidate, warnings []Issue, label, sourceType, sourcePath string, values map[string]string) ([]poolCandidate, []Issue) {
	for _, mapping := range processEnvPoolFields {
		if ctx.Err() != nil {
			return candidates, warnings
		}
		field, ok := scanSettingFieldFor(cfg, mapping.adapter, mapping.field)
		if !ok || !field.Enabled {
			continue
		}
		value, ok := values[mapping.variable]
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		if err := validatePoolValue(mapping.adapter, mapping.field, value, cfg); err != nil {
			warnings = append(warnings, poolScanIssue("", mapping.adapter, poolCandidateValidationMessage, mapping.variable, fmt.Errorf("invalid environment value")))
			continue
		}
		sourceParts := []string{mapping.variable}
		if sourceType != "process" {
			sourceParts = []string{sourceType, sourcePath, mapping.variable}
		}
		candidates = append(candidates, poolCandidate{
			Adapter: mapping.adapter,
			Field:   mapping.field,
			Value:   value,
			Source: ResourceSource{
				Kind:  ResourceSourceProcessEnv,
				ID:    stableResourceSourceID(ResourceSourceProcessEnv, sourceParts...),
				Label: label + " / " + mapping.variable,
			},
			Name: label + " / " + mapping.variable,
		})
	}
	return candidates, warnings
}
