package projectenv

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

type ResourceSourceKind string

const (
	ResourceSourceManual     ResourceSourceKind = "manual"
	ResourceSourceNative     ResourceSourceKind = "native"
	ResourceSourceProcessEnv ResourceSourceKind = "process-env"
	ResourceSourceCCSwitch   ResourceSourceKind = "cc-switch"
)

type ResourceSource struct {
	Kind  ResourceSourceKind `json:"kind"`
	ID    string             `json:"id"`
	Label string             `json:"label"`
}

func stableResourceSourceID(kind ResourceSourceKind, parts ...string) string {
	input := string(kind) + "\x00" + strings.Join(parts, "\x00")
	sum := sha256.Sum256([]byte(input))
	return "src_" + hex.EncodeToString(sum[:16])
}

func nativeResourceSource(path string, adapter AdapterName) ResourceSource {
	canonical := filepath.Clean(path)
	if absolute, err := filepath.Abs(canonical); err == nil {
		canonical = absolute
	}
	label := canonical
	if strings.TrimSpace(label) == "" || label == "." {
		label = string(adapter) + " native configuration"
	}
	return ResourceSource{
		Kind:  ResourceSourceNative,
		ID:    stableResourceSourceID(ResourceSourceNative, canonical),
		Label: label,
	}
}

func validResourceSource(source ResourceSource) bool {
	if source.Kind == "" && source.ID == "" && source.Label == "" {
		return true
	}
	return oneOf(string(source.Kind), string(ResourceSourceManual), string(ResourceSourceNative), string(ResourceSourceProcessEnv), string(ResourceSourceCCSwitch)) &&
		strings.TrimSpace(source.ID) != "" && strings.TrimSpace(source.Label) != ""
}

func poolResourceIdentity(source ResourceSource, adapter AdapterName, field, value string, configs ...Config) string {
	base := poolIdentity(adapter, field, value, configs...)
	if source.Kind == "" && source.ID == "" {
		return base
	}
	return string(source.Kind) + "\x00" + source.ID + "\x00" + base
}

func poolItemIdentity(item PoolItem, configs ...Config) string {
	source := item.Source
	if source.Kind == "" && source.ID == "" {
		source = ResourceSource{Kind: ResourceSourceKind("legacy"), ID: item.ID}
	}
	return poolResourceIdentity(source, item.Adapter, item.Field, item.Value, configs...)
}

func ignoredPoolItemIdentity(item IgnoredPoolItem, configs ...Config) string {
	return poolResourceIdentity(item.Source, item.Adapter, item.Field, item.Value, configs...)
}
