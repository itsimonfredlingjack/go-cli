package tools

import "context"

// ApprovalRequest describes a tool execution awaiting user approval.
type ApprovalRequest struct {
	ToolName   string
	Input      string
	Permission Permission
}

// ApprovalResult is the outcome of an approval decision.
type ApprovalResult struct {
	Approved bool
	Reason   string
}

// Approver handles human-in-the-loop consent for tool execution.
type Approver interface {
	// RequestApproval blocks until the user approves or rejects, or ctx is cancelled.
	RequestApproval(ctx context.Context, req ApprovalRequest) (ApprovalResult, error)
}

// AutoApprover always approves immediately; used when no human approval is configured.
type AutoApprover struct{}

func (AutoApprover) RequestApproval(_ context.Context, _ ApprovalRequest) (ApprovalResult, error) {
	return ApprovalResult{Approved: true}, nil
}
