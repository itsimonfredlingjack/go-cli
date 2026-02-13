package tools

// Permission describes what a tool may do to the system.
type Permission string

const (
	PermissionReadOnly Permission = "read"
	PermissionWrite    Permission = "write"
	PermissionShell    Permission = "shell"
	PermissionNet      Permission = "net"
)

// RequiresApproval returns true if the permission typically needs user confirmation.
func (p Permission) RequiresApproval() bool {
	switch p {
	case PermissionWrite, PermissionShell, PermissionNet:
		return true
	default:
		return false
	}
}
