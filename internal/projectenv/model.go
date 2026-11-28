package projectenv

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
	AdapterGit   AdapterName = "git"
	AdapterCodex AdapterName = "codex"
)

type PoolItem struct {
	ID          string      `json:"id"`
	Adapter     AdapterName `json:"adapter"`
	Field       string      `json:"field"`
	Value       string      `json:"value"`
	Name        string      `json:"name,omitempty"`
	Description string      `json:"description,omitempty"`
	CreatedAt   string      `json:"createdAt"`
	UpdatedAt   string      `json:"updatedAt"`
}

type IgnoredPoolItem struct {
	Adapter   AdapterName `json:"adapter"`
	Field     string      `json:"field"`
	Value     string      `json:"value"`
	IgnoredAt string      `json:"ignoredAt"`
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
	PresetID string   `json:"presetId,omitempty"`
	Git      FieldMap `json:"git,omitempty"`
	Codex    FieldMap `json:"codex,omitempty"`
}

type Preset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Git         FieldMap `json:"git,omitempty"`
	Codex       FieldMap `json:"codex,omitempty"`
}

type Rule struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Recursive    bool     `json:"recursive"`
	AutoDiscover bool     `json:"autoDiscover"`
	PresetID     string   `json:"presetId,omitempty"`
	Git          FieldMap `json:"git,omitempty"`
	Codex        FieldMap `json:"codex,omitempty"`
}

type Config struct {
	Version  int         `json:"version"`
	Pool     Pool        `json:"pool"`
	Defaults LayerConfig `json:"defaults"`
	Presets  []Preset    `json:"presets"`
	Rules    []Rule      `json:"rules"`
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
