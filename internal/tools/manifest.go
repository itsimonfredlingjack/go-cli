package tools

// Manifest describes a skill/tool in the minimal plugin protocol.
// Inspired by Deep Agents and agent CLI skill formats (aider, windy, Cline).
type Manifest struct {
	Name             string           `json:"name"`
	Description      string           `json:"description"`
	Permission       string           `json:"permission,omitempty"`        // "read", "write", "shell", "net"
	RequiresApproval bool             `json:"requires_approval,omitempty"` // when true, always ask user
	InputSchema      *ParameterSchema `json:"input_schema,omitempty"`      // JSON Schema for parameters
	Entrypoint       string           `json:"entrypoint,omitempty"`        // optional: path to binary or script
	Args             []string         `json:"args,omitempty"`              // optional: args for entrypoint
}

// PermissionFromManifest parses manifest permission or returns default.
func PermissionFromManifest(m Manifest) Permission {
	switch m.Permission {
	case "write":
		return PermissionWrite
	case "shell":
		return PermissionShell
	case "net":
		return PermissionNet
	case "read":
		return PermissionReadOnly
	default:
		return PermissionReadOnly
	}
}
