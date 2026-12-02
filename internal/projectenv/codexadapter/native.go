package codexadapter

import (
	"context"
	"fmt"
	"rootyard/internal/projectenv"
)

func (a *Adapter) InspectNativeSettings(ctx context.Context, target projectenv.Target, data []byte, exists bool) (projectenv.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return projectenv.Snapshot{}, err
	}
	parsed, err := parseDocument(data)
	if err != nil {
		return projectenv.Snapshot{}, err
	}
	snapshot := emptySnapshot(target)
	snapshot.Exists = exists
	snapshot.NativeContent = append([]byte(nil), data...)
	snapshot.Fingerprint = configFingerprint(exists, data)
	for _, key := range projectenv.SupportedCodexKeys {
		if value, ok := parsed.Assignments[key]; ok {
			snapshot.Values[key] = []projectenv.OriginValue{{Value: value.Value, Origin: target.ConfigPath, MainConfig: true}}
		}
	}
	return snapshot, nil
}
func (a *Adapter) BuildNativeSettings(ctx context.Context, plan projectenv.ChangePlan, current projectenv.Snapshot) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := projectenv.ValidateEnvironmentFields(projectenv.EnvironmentFields{Codex: plan.Desired}); err != nil {
		return nil, err
	}
	parsed, err := a.InspectNativeSettings(ctx, current.Target, current.NativeContent, current.Exists)
	if err != nil {
		return nil, err
	}
	if !a.storedPlanMatches(plan, parsed) {
		return nil, fmt.Errorf("native Codex edits differ from displayed plan")
	}
	proposed, err := applyTextEdits(current.NativeContent, plan.NativeEdits)
	if err != nil {
		return nil, err
	}
	document, err := parseDocument(proposed)
	if err != nil {
		return nil, err
	}
	if err := verifyDesired(document, plan.Desired); err != nil {
		return nil, err
	}
	return proposed, nil
}
