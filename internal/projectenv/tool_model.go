package projectenv

import "encoding/json"

// MCPServer is inert native configuration, never an instruction to run a process.
type MCPServer struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Transport   string            `json:"transport"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Description string            `json:"description,omitempty"`
}
type ToolConfiguration struct {
	PoolItemIDs  map[string]string          `json:"poolItemIds,omitempty"`
	Connection   *ToolConnection            `json:"connection,omitempty"`
	Settings     map[string]json.RawMessage `json:"settings"`
	MCPServerIDs []string                   `json:"mcpServerIds"`
}
type SaveMCPServerRequest struct {
	Revision string    `json:"revision"`
	Server   MCPServer `json:"server"`
}
type ImportToolMCPServersRequest struct {
	Revision string `json:"revision"`
	TargetID string `json:"targetId"`
	Tool     string `json:"tool"`
}
type ToolPlanRequest struct {
	RuleID   string `json:"ruleId,omitempty"`
	TargetID string `json:"targetId"`
	PresetID string `json:"presetId"`
	Tool     string `json:"tool"`
}
type ToolFilePlan struct {
	CreatedParents    []string `json:"createdParents,omitempty"`
	Path              string   `json:"path"`
	BeforeFingerprint string   `json:"beforeFingerprint"`
	BeforeExists      bool     `json:"beforeExists"`
	BeforeMode        uint32   `json:"beforeMode"`
	BeforeContent     string   `json:"beforeContent"`
	AfterContent      string   `json:"afterContent"`
}
type ToolPlan struct {
	Environment map[string]string `json:"environment,omitempty"`
	MCPSource   ResolvedMCPSource `json:"mcpSource"`
	RuleID      string            `json:"ruleId,omitempty"`
	ID          string            `json:"id"`
	Revision    string            `json:"revision"`
	TargetID    string            `json:"targetId"`
	PresetID    string            `json:"presetId"`
	Tool        string            `json:"tool"`
	Files       []ToolFilePlan    `json:"files"`
	Blockers    []Issue           `json:"blockers"`
}
type ToolFileResult struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}
type ToolApplyResult struct {
	ID       string           `json:"id"`
	TargetID string           `json:"targetId"`
	Tool     string           `json:"tool"`
	Files    []ToolFileResult `json:"files"`
	Status   string           `json:"status"`
}
type ToolHistoryEntry struct {
	RuleID     string           `json:"ruleId,omitempty"`
	ID         string           `json:"id"`
	TargetID   string           `json:"targetId"`
	PresetID   string           `json:"presetId"`
	Tool       string           `json:"tool"`
	CreatedAt  string           `json:"createdAt"`
	Status     string           `json:"status"`
	Files      []ToolFileResult `json:"files"`
	RolledBack bool             `json:"rolledBack"`
	Plan       ToolPlan         `json:"plan"`
}

func cloneToolConfigurations(in map[string]ToolConfiguration) map[string]ToolConfiguration {
	if in == nil {
		return nil
	}
	data, _ := json.Marshal(in)
	var out map[string]ToolConfiguration
	_ = json.Unmarshal(data, &out)
	return out
}
