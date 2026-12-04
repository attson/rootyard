package projectenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func filterManagedPoolCandidates(cfg Config, candidates []poolCandidate) []poolCandidate {
	result := make([]poolCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		field, ok := SettingFieldFor(cfg, candidate.Adapter, candidate.Field)
		if ok && field.Enabled {
			result = append(result, candidate)
		}
	}
	return result
}

func (scan *nativeToolPoolScan) customFields(adapter AdapterName) []SettingField {
	fields := []SettingField{}
	for _, field := range EffectiveSettingFields(scan.config) {
		if field.Adapter == adapter && field.Enabled && field.Custom {
			fields = append(fields, field)
		}
	}
	return fields
}

// Paths name object keys only. Arrays and non-object intermediate values do not
// match; discovery never interprets a custom key as code or an environment lookup.
func customNativeSetting(root map[string]any, key string) (any, bool) {
	var current any = root
	for _, segment := range strings.Split(key, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok := object[segment]
		if !ok {
			return nil, false
		}
		current = value
	}
	return current, true
}

func customNativePoolValue(field SettingField, value any) (string, error) {
	var encoded string
	switch field.Type {
	case "string":
		var ok bool
		encoded, ok = value.(string)
		if !ok {
			return "", fmt.Errorf("expected a string")
		}
	case "boolean":
		boolean, ok := value.(bool)
		if !ok {
			return "", fmt.Errorf("expected a boolean")
		}
		if boolean {
			encoded = "true"
		} else {
			encoded = "false"
		}
	case "number":
		switch value.(type) {
		case json.Number, int, int32, int64, uint, uint32, uint64, float32, float64:
		default:
			return "", fmt.Errorf("expected a number")
		}
		data, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		encoded = string(data)
	case "json":
		data, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		encoded = string(data)
	default:
		return "", fmt.Errorf("unsupported setting type")
	}
	return ValidateSettingFieldValue(field, encoded)
}

func (scan *nativeToolPoolScan) customSettings(path string, adapter AdapterName, root map[string]any) {
	for _, field := range scan.customFields(adapter) {
		native, exists := customNativeSetting(root, field.Key)
		if !exists {
			continue
		}
		value, err := customNativePoolValue(field, native)
		if err != nil {
			scan.invalid(path, adapter, field.Key)
			continue
		}
		scan.add(path, adapter, field.Key, value)
	}
}

func (scan *nativeToolPoolScan) customJSONSettings(path string, adapter AdapterName, root map[string]json.RawMessage) {
	if len(scan.customFields(adapter)) == 0 {
		return
	}
	raw, err := json.Marshal(root)
	if err != nil {
		return
	}
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&object) != nil {
		return
	}
	scan.customSettings(path, adapter, object)
}

func (scan *nativeToolPoolScan) customGit(ctx context.Context, target ManagedTarget) {
	fields := scan.customFields(AdapterGit)
	if len(fields) == 0 || ctx.Err() != nil {
		return
	}
	adapter := scan.service.adapterByName["git"]
	inspector, ok := adapter.(NativeSettingsFieldsInspector)
	if !ok {
		return
	}
	var native Target
	if target.Kind == TargetUser {
		native = toolNativeTarget(scan.service.store.targetPaths.UserGit, "git")
	} else if target.Kind == TargetDirectory && hasGitMarker(target.Path) {
		var err error
		native, err = adapter.Identify(ctx, target.Path)
		if err != nil {
			scan.warn(target.Path, AdapterGit, "unable to locate native Git settings")
			return
		}
	} else {
		return
	}
	if native.ConfigPath == "" {
		return
	}
	data, exists := scan.read(ctx, target, native.ConfigPath, AdapterGit)
	if !exists {
		return
	}
	keys := make([]string, 0, len(fields))
	for _, field := range fields {
		keys = append(keys, field.Key)
	}
	snapshot, err := inspector.InspectNativeSettingsFields(ctx, native, data, true, keys)
	if err != nil {
		if ctx.Err() == nil {
			scan.warn(native.ConfigPath, AdapterGit, "unable to inspect native Git settings")
		}
		return
	}
	for _, field := range fields {
		for _, origin := range snapshot.Values[field.Key] {
			if !origin.MainConfig {
				continue
			}
			scan.add(native.ConfigPath, AdapterGit, field.Key, origin.Value)
		}
	}
}
