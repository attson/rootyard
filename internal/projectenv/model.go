package projectenv

const CurrentConfigVersion = 3
const UserTargetID = "target_user"
const SystemTargetID = "target_system"

type ResourceKind string

const (
	ResourceSetting   ResourceKind = "setting"
	ResourceSkill     ResourceKind = "skill"
	ResourceMCPServer ResourceKind = "mcpServer"
)

type ResourceSelectionMode string

const (
	ResourceSelectionInherit   ResourceSelectionMode = "inherit"
	ResourceSelectionCustom    ResourceSelectionMode = "custom"
	ResourceSelectionUnmanaged ResourceSelectionMode = "unmanaged"
)

type ResourceSelection struct {
	Mode        ResourceSelectionMode `json:"mode"`
	ResourceIDs []string              `json:"resourceIds"`
}

type SkillResource struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	ContentHash string   `json:"contentHash"`
	Artifact    string   `json:"artifact"`
	Files       []string `json:"files"`
	CreatedAt   string   `json:"createdAt"`
}

type SkillPackageMember struct {
	Name    string `json:"name"`
	SkillID string `json:"skillId,omitempty"`
}

type SkillPackage struct {
	ID      string               `json:"id"`
	Name    string               `json:"name"`
	Source  string               `json:"source"`
	Version string               `json:"version,omitempty"`
	Members []SkillPackageMember `json:"members"`
}

type Resources struct {
	MCPServers      []MCPServer       `json:"mcpServers,omitempty"`
	Settings        []PoolItem        `json:"settings"`
	IgnoredSettings []IgnoredPoolItem `json:"ignoredSettings"`
	Skills          []SkillResource   `json:"skills"`
	SkillPackages   []SkillPackage    `json:"skillPackages"`
}

type TargetKind string

const (
	TargetUser      TargetKind = "user"
	TargetSystem    TargetKind = "system"
	TargetDirectory TargetKind = "directory"
)

type ManagedTarget struct {
	PendingSkillImport bool                         `json:"pendingSkillImport,omitempty"`
	Tools              map[string]ToolConfiguration `json:"tools,omitempty"`
	SkillSource        *ResourceSelection           `json:"skillSource,omitempty"`
	MCPSources         map[string]ResourceSelection `json:"mcpSources,omitempty"`
	ID                 string                       `json:"id"`
	Kind               TargetKind                   `json:"kind"`
	Path               string                       `json:"path"`
	Name               string                       `json:"name,omitempty"`
	PresetID           string                       `json:"presetId,omitempty"`
	Git                FieldMap                     `json:"git,omitempty"`
	Codex              FieldMap                     `json:"codex,omitempty"`
	CreatedAt          string                       `json:"createdAt"`
}

type Mode string

const (
	ModeInherit Mode = "inherit"
	ModeSet     Mode = "set"
	ModeClear   Mode = "clear"
)

var SupportedGitKeys = []string{
	"user.name",
	"user.email",
	"user.signingKey",
	"commit.gpgSign",
	"tag.gpgSign",
	"gpg.format",
}

var SupportedCodexKeys = []string{
	"model",
	"model_reasoning_effort",
	"sandbox_mode",
	"approval_policy",
	"web_search",
}

type AdapterName string

const (
	AdapterGit         AdapterName = "git"
	AdapterCodex       AdapterName = "codex"
	AdapterClaude      AdapterName = "claude"
	AdapterAntigravity AdapterName = "antigravity"
)

type PoolItem struct {
	ID          string         `json:"id"`
	Adapter     AdapterName    `json:"adapter"`
	Field       string         `json:"field"`
	Value       string         `json:"value"`
	Source      ResourceSource `json:"source,omitempty"`
	Name        string         `json:"name,omitempty"`
	Description string         `json:"description,omitempty"`
	CreatedAt   string         `json:"createdAt"`
	UpdatedAt   string         `json:"updatedAt"`
}

type IgnoredPoolItem struct {
	Adapter   AdapterName    `json:"adapter"`
	Field     string         `json:"field"`
	Value     string         `json:"value"`
	Source    ResourceSource `json:"source,omitempty"`
	IgnoredAt string         `json:"ignoredAt"`
}

type Pool struct {
	Items   []PoolItem        `json:"items"`
	Ignored []IgnoredPoolItem `json:"ignored"`
}

type FieldIntent struct {
	Mode       Mode   `json:"mode"`
	Value      string `json:"value,omitempty"`
	PoolItemID string `json:"poolItemId,omitempty"`
}

type FieldMap map[string]FieldIntent

type EnvironmentFields struct {
	Git   FieldMap `json:"git,omitempty"`
	Codex FieldMap `json:"codex,omitempty"`
}

type LayerConfig struct {
	Tools    map[string]ToolConfiguration `json:"tools,omitempty"`
	PresetID string                       `json:"presetId,omitempty"`
	Git      FieldMap                     `json:"git,omitempty"`
	Codex    FieldMap                     `json:"codex,omitempty"`
}

type Preset struct {
	LaunchEnv   map[string]string            `json:"launchEnv"`
	Tools       map[string]ToolConfiguration `json:"tools,omitempty"`
	ID          string                       `json:"id"`
	Name        string                       `json:"name"`
	Description string                       `json:"description,omitempty"`
	Git         FieldMap                     `json:"git,omitempty"`
	Codex       FieldMap                     `json:"codex,omitempty"`
	SkillIDs    []string                     `json:"skillIds"`
}

type Rule struct {
	Tools        map[string]ToolConfiguration `json:"tools,omitempty"`
	ID           string                       `json:"id"`
	Name         string                       `json:"name"`
	Path         string                       `json:"path"`
	Recursive    bool                         `json:"recursive"`
	AutoDiscover bool                         `json:"autoDiscover"`
	PresetID     string                       `json:"presetId,omitempty"`
	Git          FieldMap                     `json:"git,omitempty"`
	Codex        FieldMap                     `json:"codex,omitempty"`
}

type Config struct {
	SettingFields       []SettingField    `json:"settingFields,omitempty"`
	LaunchEnvPresets    []LaunchEnvPreset `json:"launchEnvPresets,omitempty"`
	SkillDiscoveryPaths []string          `json:"skillDiscoveryPaths,omitempty"`
	Version             int               `json:"version"`
	Resources           Resources         `json:"resources"`
	Defaults            LayerConfig       `json:"defaults"`
	Presets             []Preset          `json:"presets"`
	Rules               []Rule            `json:"rules"`
	Targets             []ManagedTarget   `json:"targets"`
}

type Document struct {
	Config   Config `json:"config"`
	Revision string `json:"revision"`
}

type SourceKind string

const (
	SourceDefault SourceKind = "default"
	SourcePreset  SourceKind = "preset"
	SourceRule    SourceKind = "rule"
	SourceSession SourceKind = "session"
	SourceTarget  SourceKind = "target"
)

type Source struct {
	Kind SourceKind `json:"kind"`
	ID   string     `json:"id,omitempty"`
	Name string     `json:"name,omitempty"`
}

type ResolvedField struct {
	Intent FieldIntent `json:"intent"`
	Source Source      `json:"source"`
}

type ResolvedEnvironment struct {
	RepoPath        string                   `json:"repoPath"`
	MatchingRuleIDs []string                 `json:"matchingRuleIds"`
	Git             map[string]ResolvedField `json:"git"`
	Codex           map[string]ResolvedField `json:"codex"`
}
