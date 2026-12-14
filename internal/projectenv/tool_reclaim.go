package projectenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// PlanToolReclaim creates an exact MCP-emptying plan while retaining every
// non-MCP field in the same native file.
func (s *Service) PlanToolReclaim(ctx context.Context, targetID, tool string) (ToolPlan, error) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()
	doc, err := s.store.Load(ctx)
	if err != nil {
		return ToolPlan{}, err
	}
	plan, err := s.buildToolReclaimPlan(ctx, doc, targetID, tool)
	if err != nil {
		return ToolPlan{}, err
	}
	if s.toolPlans == nil {
		s.toolPlans = map[string]string{}
	}
	s.toolPlans[plan.ID] = toolPlanDigest(plan)
	return plan, nil
}

func (s *Service) buildToolReclaimPlan(ctx context.Context, doc Document, targetID, tool string) (ToolPlan, error) {
	plan := ToolPlan{Purpose: RuleOperationReclaim, Revision: doc.Revision, TargetID: targetID, Tool: tool, Files: []ToolFilePlan{}, Blockers: []Issue{}}
	var err error
	plan.ID, err = s.idGenerator("toolplan_")
	if err != nil {
		return plan, err
	}
	paths, err := s.toolPaths(doc.Config, targetID, tool)
	if err != nil {
		plan.Blockers = append(plan.Blockers, Issue{Code: ErrInvalidEnvironment, Message: err.Error(), Blocking: true})
		return plan, nil
	}
	if len(paths) == 0 {
		return plan, nil
	}
	var target ManagedTarget
	for _, candidate := range doc.Config.Targets {
		if candidate.ID == targetID {
			target = candidate
			break
		}
	}
	settingsScan := nativeToolPoolScan{service: s, config: doc.Config, visited: map[string]bool{}, globals: map[string]bool{}, legacyCodexScopes: map[string]bool{}}
	settingsScan.inspect(ctx, target)
	keysByPath := map[string][]string{}
	for _, candidate := range settingsScan.candidates {
		if string(candidate.Adapter) == tool {
			keysByPath[filepath.Clean(candidate.Source.Label)] = append(keysByPath[filepath.Clean(candidate.Source.Label)], candidate.Field)
		}
	}
	for _, warning := range settingsScan.warnings {
		if warning.Detail == string(AdapterName(tool)) || strings.HasPrefix(warning.Detail, tool+":") {
			warning.Blocking = true
			plan.Blockers = append(plan.Blockers, warning)
		}
	}
	for index, path := range paths {
		snapshot, mode, readErr := readNativeSettings(ctx, toolNativeTarget(path, tool))
		if readErr != nil {
			plan.Blockers = append(plan.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "unable to read native tool configuration", Path: path, Blocking: true})
			continue
		}
		if !snapshot.Exists {
			continue
		}
		after := append([]byte{}, snapshot.NativeContent...)
		if index == 0 {
			if _, decodeErr := decodeNativeMCP(snapshot.NativeContent, tool); decodeErr != nil {
				plan.Blockers = append(plan.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "invalid native MCP configuration", Path: path, Blocking: true})
				continue
			}
			if tool == "codex" {
				after, err = mergeToolTOMLPolicy(after, []MCPServer{}, MCPPolicyExact)
			} else {
				after, err = mergeToolJSONPolicy(after, nil, []MCPServer{}, tool, MCPPolicyExact)
			}
		}
		keys := dedupeStrings(keysByPath[filepath.Clean(path)])
		if err == nil && len(keys) > 0 {
			if tool == "codex" {
				after, err = clearToolTOMLSettings(after, keys)
			} else {
				after, err = clearToolJSONSettings(after, keys)
			}
		}
		if err != nil {
			plan.Blockers = append(plan.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "unable to clear native tool configuration", Path: path, Blocking: true})
			continue
		}
		createdParents := []string{}
		for parent := filepath.Dir(path); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if _, statErr := os.Lstat(parent); statErr == nil {
				break
			} else if !os.IsNotExist(statErr) {
				plan.Blockers = append(plan.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "unable to inspect tool configuration parent", Path: parent, Blocking: true})
				break
			}
			createdParents = append(createdParents, parent)
		}
		plan.Files = append(plan.Files, ToolFilePlan{CreatedParents: createdParents, Path: path, BeforeFingerprint: snapshot.Fingerprint, BeforeExists: snapshot.Exists, BeforeMode: uint32(mode), BeforeContent: string(snapshot.NativeContent), AfterContent: string(after)})
	}
	return plan, nil
}

func clearToolJSONSettings(data []byte, keys []string) ([]byte, error) {
	root, err := parseToolJSON(data)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if err := deleteToolJSONPath(root, strings.Split(key, ".")); err != nil {
			return nil, err
		}
	}
	result, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(result, '\n'), nil
}

func deleteToolJSONPath(root map[string]json.RawMessage, path []string) error {
	if len(path) == 0 {
		return nil
	}
	if len(path) == 1 {
		delete(root, path[0])
		return nil
	}
	raw, ok := root[path[0]]
	if !ok {
		return nil
	}
	child := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &child); err != nil || child == nil {
		return fmt.Errorf("native setting parent must be an object: %s", path[0])
	}
	if err := deleteToolJSONPath(child, path[1:]); err != nil {
		return err
	}
	if len(child) == 0 {
		delete(root, path[0])
		return nil
	}
	updated, err := json.Marshal(child)
	if err == nil {
		root[path[0]] = updated
	}
	return err
}

// Remove exact TOML assignments while retaining every unrelated byte and
// comment. Inline tables and array-table ambiguity fail closed.
func clearToolTOMLSettings(data []byte, keys []string) ([]byte, error) {
	selected := map[string]bool{}
	for _, key := range keys {
		selected[key] = true
	}
	parser := unstable.Parser{}
	parser.Reset(data)
	table := ""
	type edit struct{ start, end int }
	edits := []edit{}
	found := map[string]bool{}
	for parser.NextExpression() {
		expression := parser.Expression()
		iterator := expression.Key()
		segments := []string{}
		offset := 0
		for iterator.Next() {
			node := iterator.Node()
			if len(segments) == 0 {
				offset = int(node.Raw.Offset)
			}
			segments = append(segments, string(node.Data))
		}
		if expression.Kind == unstable.Table || expression.Kind == unstable.ArrayTable {
			table = nativeTOMLPath(segments)
			continue
		}
		if expression.Kind != unstable.KeyValue {
			continue
		}
		full := nativeTOMLPath(segments)
		if table != "" {
			full = table + "." + full
		}
		if !selected[full] {
			continue
		}
		found[full] = true
		start := bytes.LastIndexByte(data[:offset], '\n') + 1
		end := bytes.IndexByte(data[offset:], '\n')
		if end < 0 {
			end = len(data)
		} else {
			end += offset + 1
		}
		edits = append(edits, edit{start: start, end: end})
	}
	if err := parser.Error(); err != nil {
		return nil, err
	}
	for key := range selected {
		if !found[key] {
			return nil, fmt.Errorf("native TOML setting cannot be located: %s", key)
		}
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := append([]byte{}, data...)
	for _, edit := range edits {
		out = append(out[:edit.start], out[edit.end:]...)
	}
	return out, nil
}
