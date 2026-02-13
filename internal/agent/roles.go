package agent

import "strings"

// AgentRole identifies which agent is responsible for an action.
type AgentRole string

const (
	RoleConductor  AgentRole = "conductor"
	RoleRepoScout  AgentRole = "repo_scout"
	RolePatchSmith AgentRole = "patch_smith"
	RoleReviewer   AgentRole = "reviewer"
)

// AgentState is the per-agent status shown in the UI.
type AgentState string

const (
	AgentStateIdle            AgentState = "idle"
	AgentStateWorking         AgentState = "working"
	AgentStateWaitingApproval AgentState = "waiting_approval"
	AgentStateDone            AgentState = "done"
)

// RoleFromTool maps a tool name to the agent role that typically uses it.
// Used for event enrichment when the actual phase is not available.
func RoleFromTool(toolName string) AgentRole {
	switch strings.TrimSpace(strings.ToLower(toolName)) {
	case "write_file", "edit_file":
		return RolePatchSmith
	case "read_file", "list_dir", "grep":
		return RoleRepoScout // or Reviewer; RepoScout for discovery, Reviewer for verification
	default:
		return RoleConductor
	}
}

// RoleDisplayName returns a short label for UI.
func (r AgentRole) DisplayName() string {
	switch r {
	case RoleConductor:
		return "Conductor"
	case RoleRepoScout:
		return "RepoScout"
	case RolePatchSmith:
		return "PatchSmith"
	case RoleReviewer:
		return "Reviewer"
	default:
		return string(r)
	}
}
