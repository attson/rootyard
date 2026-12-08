package projectenv

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const poolTestTimestamp = "2026-11-28T09:00:00Z"

func validPoolItem(id string, adapter AdapterName, field, value string) PoolItem {
	return PoolItem{
		ID:        id,
		Adapter:   adapter,
		Field:     field,
		Value:     value,
		CreatedAt: poolTestTimestamp,
		UpdatedAt: poolTestTimestamp,
	}
}

func TestValidateConfigAcceptsMatchingPresetPoolReference(t *testing.T) {
	cfg := Config{
		Version: 3,
		Resources: Resources{Settings: []PoolItem{{
			ID:        "pool_email",
			Adapter:   AdapterGit,
			Field:     "user.email",
			Value:     "dev@example.com",
			CreatedAt: poolTestTimestamp,
			UpdatedAt: poolTestTimestamp,
		}}},
		Presets: []Preset{{
			ID:   "company",
			Name: "Company",
			Git: FieldMap{
				"user.email": {Mode: ModeSet, PoolItemID: "pool_email"},
			},
		}},
	}

	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateConfigRejectsMismatchedPresetPoolReference(t *testing.T) {
	cfg := Config{
		Version: 3,
		Resources: Resources{Settings: []PoolItem{{
			ID:        "pool_model",
			Adapter:   AdapterCodex,
			Field:     "model",
			Value:     "gpt-6",
			CreatedAt: poolTestTimestamp,
			UpdatedAt: poolTestTimestamp,
		}}},
		Presets: []Preset{{
			ID:   "company",
			Name: "Company",
			Git: FieldMap{
				"user.email": {Mode: ModeSet, PoolItemID: "pool_model"},
			},
		}},
	}

	if err := ValidateConfig(cfg); !IsCode(err, ErrPoolReferenceMismatch) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateConfigRejectsDuplicatePoolIDsAndIdentities(t *testing.T) {
	tests := []struct {
		name string
		pool Pool
	}{
		{
			name: "duplicate ID",
			pool: Pool{Items: []PoolItem{
				validPoolItem("pool_same", AdapterGit, "user.name", "Ada"),
				validPoolItem("pool_same", AdapterGit, "user.email", "ada@example.com"),
			}},
		},
		{
			name: "duplicate active identity",
			pool: Pool{Items: []PoolItem{
				func() PoolItem {
					item := validPoolItem("pool_one", AdapterGit, "user.email", "ada@example.com")
					item.Source = ResourceSource{Kind: ResourceSourceNative, ID: "same", Label: "same"}
					return item
				}(),
				func() PoolItem {
					item := validPoolItem("pool_two", AdapterGit, "user.email", "ada@example.com")
					item.Source = ResourceSource{Kind: ResourceSourceNative, ID: "same", Label: "same"}
					return item
				}(),
			}},
		},
		{
			name: "duplicate ignored identity",
			pool: Pool{Ignored: []IgnoredPoolItem{
				{Adapter: AdapterCodex, Field: "model", Value: "gpt-6", IgnoredAt: poolTestTimestamp},
				{Adapter: AdapterCodex, Field: "model", Value: "gpt-6", IgnoredAt: poolTestTimestamp},
			}},
		},
		{
			name: "active and ignored identity",
			pool: Pool{
				Items: []PoolItem{func() PoolItem {
					item := validPoolItem("pool_model", AdapterCodex, "model", "gpt-6")
					item.Source = ResourceSource{Kind: ResourceSourceNative, ID: "same", Label: "same"}
					return item
				}()},
				Ignored: []IgnoredPoolItem{{Adapter: AdapterCodex, Field: "model", Value: "gpt-6", Source: ResourceSource{Kind: ResourceSourceNative, ID: "same", Label: "same"}, IgnoredAt: poolTestTimestamp}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateConfig(Config{Version: 3, Resources: Resources{Settings: tt.pool.Items, IgnoredSettings: tt.pool.Ignored}}); err == nil {
				t.Fatal("expected duplicate pool validation error")
			}
		})
	}
}

func TestValidateConfigRejectsInvalidPoolTimestamps(t *testing.T) {
	tests := []Pool{
		{Items: []PoolItem{{
			ID: "pool", Adapter: AdapterGit, Field: "user.name", Value: "Ada",
			CreatedAt: "yesterday", UpdatedAt: poolTestTimestamp,
		}}},
		{Items: []PoolItem{{
			ID: "pool", Adapter: AdapterGit, Field: "user.name", Value: "Ada",
			CreatedAt: poolTestTimestamp, UpdatedAt: "2026-11-28T10:00:00+01:00",
		}}},
		{Ignored: []IgnoredPoolItem{{
			Adapter: AdapterCodex, Field: "model", Value: "gpt-6", IgnoredAt: "not-a-time",
		}}},
	}

	for index, pool := range tests {
		if err := ValidateConfig(Config{Version: 3, Resources: Resources{Settings: pool.Items, IgnoredSettings: pool.Ignored}}); !IsCode(err, ErrInvalidEnvironment) {
			t.Fatalf("case %d err = %v", index, err)
		}
	}
}

func TestValidateConfigEnforcesUserTargetMCPSources(t *testing.T) {
	server := MCPServer{ID: "mcp_one", Name: "one", Transport: "stdio", Command: "one"}
	valid := Config{
		Version:   CurrentConfigVersion,
		Resources: Resources{MCPServers: []MCPServer{server}},
		Targets: []ManagedTarget{{
			ID: UserTargetID, Kind: TargetUser, Path: "/tmp/user-skills", CreatedAt: poolTestTimestamp,
			MCPSources: map[string]ResourceSelection{
				"codex":       {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_one"}},
				"claude":      {Mode: ResourceSelectionCustom, ResourceIDs: []string{}},
				"antigravity": {Mode: ResourceSelectionUnmanaged, ResourceIDs: []string{}},
			},
		}},
	}
	if err := ValidateConfig(valid); err != nil {
		t.Fatalf("valid MCP sources rejected: %v", err)
	}

	tests := []struct {
		name      string
		target    ManagedTarget
		resources []MCPServer
	}{
		{name: "non-user target", target: ManagedTarget{ID: SystemTargetID, Kind: TargetSystem, MCPSources: map[string]ResourceSelection{"codex": {Mode: ResourceSelectionCustom}}}, resources: []MCPServer{}},
		{name: "unknown client", target: ManagedTarget{ID: UserTargetID, Kind: TargetUser, MCPSources: map[string]ResourceSelection{"other": {Mode: ResourceSelectionCustom}}}, resources: []MCPServer{}},
		{name: "invalid mode", target: ManagedTarget{ID: UserTargetID, Kind: TargetUser, MCPSources: map[string]ResourceSelection{"codex": {Mode: "legacy"}}}, resources: []MCPServer{}},
		{name: "inherit with ids", target: ManagedTarget{ID: UserTargetID, Kind: TargetUser, MCPSources: map[string]ResourceSelection{"codex": {Mode: ResourceSelectionInherit, ResourceIDs: []string{"mcp_one"}}}}, resources: []MCPServer{server}},
		{name: "unmanaged with ids", target: ManagedTarget{ID: UserTargetID, Kind: TargetUser, MCPSources: map[string]ResourceSelection{"claude": {Mode: ResourceSelectionUnmanaged, ResourceIDs: []string{"mcp_one"}}}}, resources: []MCPServer{server}},
		{name: "missing resource", target: ManagedTarget{ID: UserTargetID, Kind: TargetUser, MCPSources: map[string]ResourceSelection{"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"missing"}}}}, resources: []MCPServer{server}},
		{name: "duplicate resource", target: ManagedTarget{ID: UserTargetID, Kind: TargetUser, MCPSources: map[string]ResourceSelection{"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_one", "mcp_one"}}}}, resources: []MCPServer{server}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.target.Path = "/tmp/" + strings.ReplaceAll(tt.name, " ", "-")
			tt.target.CreatedAt = poolTestTimestamp
			cfg := Config{Version: CurrentConfigVersion, Resources: Resources{MCPServers: tt.resources}, Targets: []ManagedTarget{tt.target}}
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("invalid MCP source accepted")
			}
		})
	}
}

func TestValidateConfigRejectsPayloadForWrongFieldContext(t *testing.T) {
	item := validPoolItem("pool_email", AdapterGit, "user.email", "ada@example.com")
	tests := []struct {
		name string
		cfg  Config
	}{
		{
			name: "preset set also has concrete value",
			cfg: Config{Version: 3, Resources: Resources{Settings: []PoolItem{item}}, Presets: []Preset{{
				ID: "preset", Name: "Preset", Git: FieldMap{
					"user.email": {Mode: ModeSet, Value: "copy@example.com", PoolItemID: item.ID},
				},
			}}},
		},
		{
			name: "preset clear has pool reference",
			cfg: Config{Version: 3, Resources: Resources{Settings: []PoolItem{item}}, Presets: []Preset{{
				ID: "preset", Name: "Preset", Git: FieldMap{
					"user.email": {Mode: ModeClear, PoolItemID: item.ID},
				},
			}}},
		},
		{
			name: "defaults set has pool reference",
			cfg: Config{Version: 3, Resources: Resources{Settings: []PoolItem{item}}, Defaults: LayerConfig{Git: FieldMap{
				"user.email": {Mode: ModeSet, Value: "ada@example.com", PoolItemID: item.ID},
			}}},
		},
		{
			name: "rule inherit has pool reference",
			cfg: Config{Version: 3, Resources: Resources{Settings: []PoolItem{item}}, Rules: []Rule{{
				ID: "rule", Path: t.TempDir(), Git: FieldMap{
					"user.email": {Mode: ModeInherit, PoolItemID: item.ID},
				},
			}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateConfig(tt.cfg); !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestValidateConfigRejectsDuplicateNormalizedRulePaths(t *testing.T) {
	root := t.TempDir()
	cfg := Config{Version: 3, Rules: []Rule{
		{ID: "one", Name: "One", Path: root},
		{ID: "two", Name: "Two", Path: filepath.Join(root, ".")},
	}}

	err := ValidateConfig(cfg)
	if !IsCode(err, ErrDuplicateRulePath) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateConfigRejectsMissingPresetReference(t *testing.T) {
	cfg := Config{
		Version:  3,
		Defaults: LayerConfig{PresetID: "missing"},
	}
	if err := ValidateConfig(cfg); !IsCode(err, ErrPresetNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateConfigRejectsInvalidFields(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		intent FieldIntent
	}{
		{name: "unknown key", key: "core.editor", intent: FieldIntent{Mode: ModeSet, Value: "vim"}},
		{name: "unknown mode", key: "user.name", intent: FieldIntent{Mode: Mode("merge"), Value: "A"}},
		{name: "set missing value", key: "user.name", intent: FieldIntent{Mode: ModeSet}},
		{name: "inherit with value", key: "user.name", intent: FieldIntent{Mode: ModeInherit, Value: "A"}},
		{name: "clear with value", key: "user.name", intent: FieldIntent{Mode: ModeClear, Value: "A"}},
		{name: "invalid boolean", key: "commit.gpgSign", intent: FieldIntent{Mode: ModeSet, Value: "yes"}},
		{name: "invalid format", key: "gpg.format", intent: FieldIntent{Mode: ModeSet, Value: "pem"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{Version: 3, Defaults: LayerConfig{Git: FieldMap{tt.key: tt.intent}}}
			if err := ValidateConfig(cfg); !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestValidateConfigAcceptsSupportedFieldValues(t *testing.T) {
	cfg := Config{Version: 3, Defaults: LayerConfig{Git: FieldMap{
		"user.name":       {Mode: ModeSet, Value: "Ada"},
		"user.email":      {Mode: ModeSet, Value: "ada@example.com"},
		"user.signingKey": {Mode: ModeClear},
		"commit.gpgSign":  {Mode: ModeSet, Value: "true"},
		"tag.gpgSign":     {Mode: ModeSet, Value: "false"},
		"gpg.format":      {Mode: ModeSet, Value: "ssh"},
	}}}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateConfigAcceptsSupportedCodexFieldValues(t *testing.T) {
	cfg := Config{Version: 3, Defaults: LayerConfig{Codex: FieldMap{
		"model":                  {Mode: ModeSet, Value: "custom-model"},
		"model_reasoning_effort": {Mode: ModeSet, Value: "future-effort"},
		"sandbox_mode":           {Mode: ModeSet, Value: "workspace-write"},
		"approval_policy":        {Mode: ModeSet, Value: "granular"},
		"web_search":             {Mode: ModeSet, Value: "indexed"},
	}}}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateConfigRejectsInvalidCodexFields(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		intent FieldIntent
	}{
		{name: "unknown key", key: "mcp_servers", intent: FieldIntent{Mode: ModeSet, Value: "enabled"}},
		{name: "blank model", key: "model", intent: FieldIntent{Mode: ModeSet, Value: "  "}},
		{name: "blank reasoning", key: "model_reasoning_effort", intent: FieldIntent{Mode: ModeSet, Value: ""}},
		{name: "invalid sandbox", key: "sandbox_mode", intent: FieldIntent{Mode: ModeSet, Value: "full"}},
		{name: "invalid approval", key: "approval_policy", intent: FieldIntent{Mode: ModeSet, Value: "always"}},
		{name: "boolean web search", key: "web_search", intent: FieldIntent{Mode: ModeSet, Value: "true"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{Version: 3, Defaults: LayerConfig{Codex: FieldMap{tt.key: tt.intent}}}
			if err := ValidateConfig(cfg); !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func skillValidationFixture() Config {
	now := poolTestTimestamp
	return Config{Version: 3, Resources: Resources{
		Settings:        []PoolItem{{ID: "pool_model", Adapter: AdapterCodex, Field: "model", Value: "gpt-5", CreatedAt: now, UpdatedAt: now}},
		IgnoredSettings: []IgnoredPoolItem{},
		Skills: []SkillResource{
			{ID: "skill_review_a", Name: "review", ContentHash: strings.Repeat("a", 64), Artifact: "skills/skill_review_a", Files: []string{"SKILL.md"}, CreatedAt: now},
			{ID: "skill_review_b", Name: "review", ContentHash: strings.Repeat("b", 64), Artifact: "skills/skill_review_b", Files: []string{"SKILL.md"}, CreatedAt: now},
		}}, Presets: []Preset{{ID: "preset_work", Name: "Work", SkillIDs: []string{"skill_review_a"}}}}
}

func TestValidateConfigRejectsConflictingSkillVersions(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ids   []string
		valid bool
	}{
		{"one version", []string{"skill_review_a"}, true},
		{"two versions", []string{"skill_review_a", "skill_review_b"}, false},
		{"duplicate ID", []string{"skill_review_a", "skill_review_a"}, false},
		{"missing ID", []string{"missing"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := skillValidationFixture()
			cfg.Presets[0].SkillIDs = tc.ids
			err := ValidateConfig(cfg)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func skillPackageValidationFixture() Config {
	cfg := skillValidationFixture()
	cfg.Resources.SkillPackages = []SkillPackage{{
		ID:      "skill_package_lark",
		Name:    "Lark CLI",
		Source:  "cli:lark-cli",
		Version: "1.0.100",
		Members: []SkillPackageMember{
			{Name: "review", SkillID: "skill_review_a"},
			{Name: "missing"},
		},
	}}
	return cfg
}

// Break: malformed or ambiguous package relationships can otherwise enter the
// persisted graph and make package selection resolve to the wrong Skill.
func TestValidateConfigRejectsInvalidSkillPackages(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(*Config)
	}{
		{"blank package ID", func(cfg *Config) { cfg.Resources.SkillPackages[0].ID = " " }},
		{"blank package name", func(cfg *Config) { cfg.Resources.SkillPackages[0].Name = " " }},
		{"blank package source", func(cfg *Config) { cfg.Resources.SkillPackages[0].Source = " " }},
		{"blank member name", func(cfg *Config) { cfg.Resources.SkillPackages[0].Members[0].Name = " " }},
		{"duplicate package ID", func(cfg *Config) {
			other := cfg.Resources.SkillPackages[0]
			other.Source = "codex:system"
			cfg.Resources.SkillPackages = append(cfg.Resources.SkillPackages, other)
		}},
		{"duplicate package source", func(cfg *Config) {
			other := cfg.Resources.SkillPackages[0]
			other.ID = "skill_package_other"
			cfg.Resources.SkillPackages = append(cfg.Resources.SkillPackages, other)
		}},
		{"duplicate member name", func(cfg *Config) {
			cfg.Resources.SkillPackages[0].Members = append(cfg.Resources.SkillPackages[0].Members, SkillPackageMember{Name: "review"})
		}},
		{"missing referenced Skill", func(cfg *Config) { cfg.Resources.SkillPackages[0].Members[0].SkillID = "skill_missing" }},
		{"member and Skill names differ", func(cfg *Config) { cfg.Resources.SkillPackages[0].Members[0].Name = "other" }},
		{"Skill claimed by multiple packages", func(cfg *Config) {
			cfg.Resources.SkillPackages = append(cfg.Resources.SkillPackages, SkillPackage{
				ID:     "skill_package_codex",
				Name:   "Codex System Skills",
				Source: "codex:system",
				Members: []SkillPackageMember{{
					Name:    "review",
					SkillID: "skill_review_a",
				}},
			})
		}},
	}

	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			cfg := skillPackageValidationFixture()
			tc.mutate(&cfg)
			if err := ValidateConfig(cfg); !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("invalid Skill Package accepted: %v", err)
			}
		})
	}
}

func TestValidateConfigAcceptsInstalledAndMissingSkillPackageMembers(t *testing.T) {
	if err := ValidateConfig(skillPackageValidationFixture()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateConfigRejectsDuplicateTargetPaths(t *testing.T) {
	root := normalizePath(t.TempDir())
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		targets []ManagedTarget
		valid   bool
	}{
		{"builtins", []ManagedTarget{builtInUserTarget(filepath.Join(root, "user"), now), builtInSystemTarget(filepath.Join(root, "system"), now)}, true},
		{"duplicate path", []ManagedTarget{{ID: "target_one", Kind: TargetDirectory, Path: root, CreatedAt: poolTestTimestamp}, {ID: "target_two", Kind: TargetDirectory, Path: root, CreatedAt: poolTestTimestamp}}, false},
		{"duplicate ID", []ManagedTarget{{ID: "target_one", Kind: TargetDirectory, Path: root, CreatedAt: poolTestTimestamp}, {ID: "target_one", Kind: TargetDirectory, Path: filepath.Join(root, "other"), CreatedAt: poolTestTimestamp}}, false},
		{"reserved ID", []ManagedTarget{{ID: UserTargetID, Kind: TargetDirectory, Path: root, CreatedAt: poolTestTimestamp}}, false},
		{"missing preset", []ManagedTarget{{ID: "target_one", Kind: TargetDirectory, Path: root, CreatedAt: poolTestTimestamp, PresetID: "missing"}}, false},
		{"relative path", []ManagedTarget{{ID: "target_one", Kind: TargetDirectory, Path: "relative", CreatedAt: poolTestTimestamp}}, false},
		{"unknown kind", []ManagedTarget{{ID: "target_one", Kind: "unknown", Path: root, CreatedAt: poolTestTimestamp}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := skillValidationFixture()
			cfg.Targets = tc.targets
			err := ValidateConfig(cfg)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestValidateConfigRejectsUnsafeSkillMetadata(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*SkillResource)
	}{
		{"absolute artifact", func(s *SkillResource) { s.Artifact = "/tmp/skill" }},
		{"escaping artifact", func(s *SkillResource) { s.Artifact = "../skill" }},
		{"unclean artifact", func(s *SkillResource) { s.Artifact = "skills/../skill" }},
		{"blank name", func(s *SkillResource) { s.Name = " " }},
		{"invalid hash", func(s *SkillResource) { s.ContentHash = "abc" }},
		{"invalid timestamp", func(s *SkillResource) { s.CreatedAt = "yesterday" }},
		{"escaping file", func(s *SkillResource) { s.Files = []string{"SKILL.md", "../outside"} }},
		{"missing skill file", func(s *SkillResource) { s.Files = []string{"README.md"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := skillValidationFixture()
			tc.mutate(&cfg.Resources.Skills[0])
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("invalid metadata accepted")
			}
		})
	}
}

func TestValidateConfigRequiresOpaqueDirectoryTargetIDs(t *testing.T) {
	root := normalizePath(t.TempDir())
	for _, tc := range []struct {
		name, id string
		kind     TargetKind
		valid    bool
	}{
		{"opaque directory", "target_a1b2c3", TargetDirectory, true},
		{"nonempty suffix", "target_x", TargetDirectory, true},
		{"arbitrary ID", "directory-a1b2c3", TargetDirectory, false},
		{"bare prefix", "target_", TargetDirectory, false},
		{"blank suffix", "target_   ", TargetDirectory, false},
		{"empty ID", "", TargetDirectory, false},
		{"reserved user as directory", "target_user", TargetDirectory, false},
		{"reserved system as directory", "target_system", TargetDirectory, false},
		{"built-in user", "target_user", TargetUser, true},
		{"built-in system", "target_system", TargetSystem, true},
		{"wrong user ID", "target_other", TargetUser, false},
		{"wrong system ID", "target_other", TargetSystem, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := skillValidationFixture()
			cfg.Targets = []ManagedTarget{{ID: tc.id, Kind: tc.kind, Path: root, CreatedAt: poolTestTimestamp}}
			err := ValidateConfig(cfg)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

// Break: native path cleaning rejects portable nested paths on Windows and
// accepts backslash/drive/NUL payloads on Unix that escape when used elsewhere.
func TestValidateConfigRequiresPortableSkillResourcePaths(t *testing.T) {
	cases := []struct {
		name, value string
		valid       bool
	}{
		{"nested", "skills/nested/resource", true},
		{"nested-hidden", "references/.notes/example.md", true},
		{"backslash", `skills\resource`, false},
		{"drive", "C:/secret", false},
		{"drive-relative", "C:secret", false},
		{"stream", "file:stream", false},
		{"nul", "skills/secret\x00suffix", false},
		{"absolute", "/secret", false},
		{"empty", "", false},
		{"dot", ".", false},
		{"parent", "..", false},
		{"escaping", "../secret", false},
		{"interior-parent", "skills/../secret", false},
		{"interior-dot", "skills/./secret", false},
		{"double-slash", "skills//secret", false},
		{"trailing-slash", "skills/secret/", false},
	}
	for _, tc := range cases {
		for _, field := range []string{"artifact", "file"} {
			t.Run(tc.name+"/"+field, func(t *testing.T) {
				cfg := skillValidationFixture()
				if field == "artifact" {
					cfg.Resources.Skills[0].Artifact = tc.value
				} else {
					cfg.Resources.Skills[0].Files = []string{"SKILL.md", tc.value}
				}
				err := ValidateConfig(cfg)
				if tc.valid && err != nil {
					t.Fatalf("portable path rejected: %v", err)
				}
				if !tc.valid && !IsCode(err, ErrInvalidEnvironment) {
					t.Fatalf("nonportable path %q accepted: %v", tc.value, err)
				}
			})
		}
	}
}
