package tools

// Approval-related messages. Use these for consistent, policy-aware feedback.
const (
	// MsgApprovalDeniedByUser is shown when the user explicitly denies a tool.
	MsgApprovalDeniedByUser = "tool execution denied by user"
	// MsgApprovalDeniedCancelled is shown when approval was cancelled (e.g. context).
	MsgApprovalDeniedCancelled = "tool approval cancelled"

	// MsgApprovalPolicyPrefix explains why approval was required. Append permission.
	MsgApprovalPolicyPrefix = "policy:"
)
