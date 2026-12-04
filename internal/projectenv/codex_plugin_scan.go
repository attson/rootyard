package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const codexPluginPackagePrefix = "codex-plugin:"

type codexPluginSource struct {
	packageInfo recognizedSkillPackage
	skillRoot   string
}

type codexPluginVersion struct {
	raw        string
	core       [3]string
	prerelease []string
}

func discoverCodexPluginSources(ctx context.Context, configPath string) ([]codexPluginSource, []Issue) {
	if strings.TrimSpace(configPath) == "" {
		return nil, nil
	}
	snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(configPath, string(AdapterCodex)))
	if err != nil {
		return nil, []Issue{codexPluginScanIssue("", configPath, err)}
	}
	if !snapshot.Exists {
		return nil, nil
	}
	var config struct {
		Plugins map[string]struct {
			Enabled bool `toml:"enabled"`
		} `toml:"plugins"`
	}
	if err := toml.Unmarshal(snapshot.NativeContent, &config); err != nil {
		return nil, []Issue{codexPluginScanIssue("", configPath, fmt.Errorf("parse Codex configuration: %w", err))}
	}
	keys := make([]string, 0, len(config.Plugins))
	for key, plugin := range config.Plugins {
		if plugin.Enabled {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	result := make([]codexPluginSource, 0, len(keys))
	warnings := []Issue{}
	cacheRoot := filepath.Join(filepath.Dir(configPath), "plugins", "cache")
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return result, warnings
		}
		plugin, marketplace, ok := parseCodexPluginKey(key)
		if !ok {
			warnings = append(warnings, codexPluginScanIssue(key, configPath, fmt.Errorf("invalid Codex plugin key")))
			continue
		}
		pluginRoot := filepath.Join(cacheRoot, marketplace, plugin)
		version, versionRoot, err := currentCodexPluginVersion(pluginRoot)
		if err != nil {
			warnings = append(warnings, codexPluginScanIssue(key, pluginRoot, err))
			continue
		}
		manifestFile, err := readSkillFile(ctx, versionRoot, ".codex-plugin/plugin.json", 1<<20, false)
		if err != nil {
			warnings = append(warnings, codexPluginScanIssue(key, versionRoot, fmt.Errorf("read plugin manifest: %w", err)))
			continue
		}
		var manifest struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(manifestFile.data, &manifest); err != nil {
			warnings = append(warnings, codexPluginScanIssue(key, filepath.Join(versionRoot, ".codex-plugin", "plugin.json"), fmt.Errorf("parse plugin manifest: %w", err)))
			continue
		}
		if manifest.Name != plugin || manifest.Version != version.raw {
			warnings = append(warnings, codexPluginScanIssue(key, filepath.Join(versionRoot, ".codex-plugin", "plugin.json"), fmt.Errorf("plugin manifest identity does not match cache path")))
			continue
		}
		skillRoot := filepath.Join(versionRoot, "skills")
		info, err := os.Lstat(skillRoot)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			if err == nil {
				err = fmt.Errorf("plugin Skills path must be a directory")
			}
			warnings = append(warnings, codexPluginScanIssue(key, skillRoot, err))
			continue
		}
		source := codexPluginPackagePrefix + key
		result = append(result, codexPluginSource{
			skillRoot: skillRoot,
			packageInfo: recognizedSkillPackage{
				ID:      stableSkillPackageID(source),
				Name:    plugin,
				Source:  source,
				Version: version.raw,
				Members: []recognizedSkillPackageMember{},
			},
		})
	}
	return result, warnings
}

func codexPluginScanIssue(key, path string, err error) Issue {
	return Issue{
		Code:    ErrScanWarning,
		Message: "unable to inspect Codex plugin",
		Detail:  err.Error(),
		Key:     key,
		Path:    path,
	}
}

func parseCodexPluginKey(key string) (string, string, bool) {
	plugin, marketplace, found := strings.Cut(key, "@")
	if !found || strings.Contains(marketplace, "@") || !safePluginComponent(plugin) || !safePluginComponent(marketplace) {
		return "", "", false
	}
	return plugin, marketplace, true
}

func safePluginComponent(value string) bool {
	return value != "" && value != "." && value != ".." && filepath.Base(value) == value && !strings.ContainsAny(value, `/\\`)
}

func currentCodexPluginVersion(pluginRoot string) (codexPluginVersion, string, error) {
	dir, err := openTransactionDir(pluginRoot, false)
	if err != nil {
		return codexPluginVersion{}, "", fmt.Errorf("read plugin cache: %w", err)
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return codexPluginVersion{}, "", fmt.Errorf("read plugin versions: %w", err)
	}
	versions := make([]codexPluginVersion, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if version, ok := parseCodexPluginVersion(entry.Name()); ok {
			versions = append(versions, version)
		}
	}
	if len(versions) == 0 {
		return codexPluginVersion{}, "", fmt.Errorf("plugin cache has no semantic version")
	}
	sort.Slice(versions, func(i, j int) bool {
		comparison := compareCodexPluginVersion(versions[i], versions[j])
		if comparison != 0 {
			return comparison > 0
		}
		return versions[i].raw > versions[j].raw
	})
	root := filepath.Join(pluginRoot, versions[0].raw)
	verified, err := openTransactionDir(root, false)
	if err != nil {
		return codexPluginVersion{}, "", fmt.Errorf("open current plugin version: %w", err)
	}
	verified.Close()
	return versions[0], root, nil
}

func parseCodexPluginVersion(value string) (codexPluginVersion, bool) {
	version := codexPluginVersion{raw: value}
	base, build, hasBuild := strings.Cut(value, "+")
	if hasBuild && !validCodexSemverIdentifiers(build, false) {
		return codexPluginVersion{}, false
	}
	release, prerelease, hasPrerelease := strings.Cut(base, "-")
	core := strings.Split(release, ".")
	if len(core) != len(version.core) {
		return codexPluginVersion{}, false
	}
	for index, part := range core {
		if !validCodexSemverNumber(part) {
			return codexPluginVersion{}, false
		}
		version.core[index] = part
	}
	if hasPrerelease {
		if !validCodexSemverIdentifiers(prerelease, true) {
			return codexPluginVersion{}, false
		}
		version.prerelease = strings.Split(prerelease, ".")
	}
	return version, true
}

func compareCodexPluginVersion(left, right codexPluginVersion) int {
	for index := range left.core {
		if comparison := compareCodexSemverNumber(left.core[index], right.core[index]); comparison != 0 {
			return comparison
		}
	}
	if len(left.prerelease) == 0 || len(right.prerelease) == 0 {
		if len(left.prerelease) == len(right.prerelease) {
			return 0
		}
		if len(left.prerelease) == 0 {
			return 1
		}
		return -1
	}
	for index := 0; index < len(left.prerelease) && index < len(right.prerelease); index++ {
		leftNumeric := codexSemverDigits(left.prerelease[index])
		rightNumeric := codexSemverDigits(right.prerelease[index])
		switch {
		case leftNumeric && rightNumeric:
			if comparison := compareCodexSemverNumber(left.prerelease[index], right.prerelease[index]); comparison != 0 {
				return comparison
			}
		case leftNumeric && !rightNumeric:
			return -1
		case !leftNumeric && rightNumeric:
			return 1
		case left.prerelease[index] < right.prerelease[index]:
			return -1
		case left.prerelease[index] > right.prerelease[index]:
			return 1
		}
	}
	if len(left.prerelease) < len(right.prerelease) {
		return -1
	}
	if len(left.prerelease) > len(right.prerelease) {
		return 1
	}
	return 0
}

func validCodexSemverNumber(value string) bool {
	return codexSemverDigits(value) && (len(value) == 1 || value[0] != '0')
}

func codexSemverDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func validCodexSemverIdentifiers(value string, rejectNumericLeadingZero bool) bool {
	if value == "" {
		return false
	}
	for _, identifier := range strings.Split(value, ".") {
		if identifier == "" || rejectNumericLeadingZero && codexSemverDigits(identifier) && !validCodexSemverNumber(identifier) {
			return false
		}
		for _, character := range identifier {
			if character >= '0' && character <= '9' || character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' || character == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func compareCodexSemverNumber(left, right string) int {
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}
