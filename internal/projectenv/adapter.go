package projectenv

import "context"

type Adapter interface {
	Name() string
	Identify(context.Context, string) (Target, error)
	Inspect(context.Context, Target) (Snapshot, error)
	Plan(ResolvedEnvironment, Snapshot) ChangePlan
	Apply(context.Context, ChangePlan) ApplyResult
	Doctor(context.Context, Target, ResolvedEnvironment) []Issue
}

// DirectoryTargetIdentifier resolves a managed directory exactly, without
// repository discovery changing its boundary. Legacy scans still use Identify.
type DirectoryTargetIdentifier interface {
	IdentifyDirectory(context.Context, string) (Target, error)
}

func identifyManagedTarget(ctx context.Context, adapter Adapter, target ManagedTarget) (Target, error) {
	if directory, ok := adapter.(DirectoryTargetIdentifier); ok && target.Kind == TargetDirectory {
		return directory.IdentifyDirectory(ctx, target.Path)
	}
	return adapter.Identify(ctx, target.Path)
}

type PoolDefaultsInspector interface {
	InspectPoolDefaults(context.Context) (Snapshot, error)
}

type PoolRepositoryInspector interface {
	InspectPoolRepository(context.Context, string) (Snapshot, error)
}

type Target struct {
	Adapter      string `json:"adapter"`
	ID           string `json:"id"`
	WorktreePath string `json:"worktreePath"`
	CommonDir    string `json:"commonDir"`
	ConfigPath   string `json:"configPath"`
}

type OriginValue struct {
	Value      string `json:"value"`
	Origin     string `json:"origin"`
	MainConfig bool   `json:"mainConfig"`
}

type Snapshot struct {
	Target        Target                   `json:"target"`
	Values        map[string][]OriginValue `json:"values"`
	Fingerprint   string                   `json:"fingerprint"`
	Issues        []Issue                  `json:"issues"`
	Exists        bool                     `json:"exists"`
	NativeContent []byte                   `json:"-"`
}

type TextEdit struct {
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Replacement string `json:"replacement"`
}

type Operation string

const (
	OperationUnmanaged Operation = "unmanaged"
	OperationUnchanged Operation = "unchanged"
	OperationSet       Operation = "set"
	OperationReplace   Operation = "replace"
	OperationClear     Operation = "clear"
	OperationBlocked   Operation = "blocked"
)

type Change struct {
	Key       string        `json:"key"`
	Operation Operation     `json:"operation"`
	Current   []OriginValue `json:"current"`
	Desired   FieldIntent   `json:"desired"`
	Source    Source        `json:"source"`
	Issues    []Issue       `json:"issues,omitempty"`
}

type ChangePlan struct {
	Adapter         string                 `json:"adapter"`
	Target          Target                 `json:"target"`
	RepoPath        string                 `json:"repoPath"`
	Aliases         []RepositoryAlias      `json:"aliases,omitempty"`
	MatchingRuleIDs []string               `json:"matchingRuleIds,omitempty"`
	Snapshot        Snapshot               `json:"snapshot"`
	Fingerprint     string                 `json:"fingerprint"`
	Desired         map[string]FieldIntent `json:"desired"`
	Changes         []Change               `json:"changes"`
	Warnings        []Issue                `json:"warnings,omitempty"`
	Blockers        []Issue                `json:"blockers,omitempty"`
	NativeEdits     []TextEdit             `json:"nativeEdits,omitempty"`
	NativeDiff      []string               `json:"nativeDiff,omitempty"`
}

type ApplyStatus string

const (
	ApplySuccess   ApplyStatus = "success"
	ApplyUnchanged ApplyStatus = "unchanged"
	ApplySkipped   ApplyStatus = "skipped"
	ApplyStale     ApplyStatus = "stale"
	ApplyBlocked   ApplyStatus = "blocked"
	ApplyFailed    ApplyStatus = "failed"
)

type ApplyResult struct {
	// PublicationStarted becomes true immediately before publishing native state.
	// It stays true when a failure may have happened after the native rename.
	PublicationStarted bool `json:"publicationStarted"`
	// NativeFingerprint identifies the file mode and bytes expected after publication,
	// including ambiguous failures. Recovery does not require semantic inspection.
	NativeFingerprint string      `json:"nativeFingerprint,omitempty"`
	Target            Target      `json:"target"`
	Status            ApplyStatus `json:"status"`
	Fingerprint       string      `json:"fingerprint,omitempty"`
	Changes           []Change    `json:"changes,omitempty"`
	Issues            []Issue     `json:"issues,omitempty"`
}
