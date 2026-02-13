package agent

import (
	"time"

	"github.com/codegentic/codegentic/internal/tools"
)

const defaultMaxToolIterations = 10

// LoopPolicy controls retries and timeouts for provider and tool operations.
type LoopPolicy struct {
	ProviderTimeout     time.Duration
	ToolTimeout         time.Duration
	ProviderMaxRetries  int
	ToolMaxRetries      int
	RetryBackoff        time.Duration
	MaxToolIterations   int
	InteractiveApproval bool // when true, emit EventToolApprovalNeeded and wait on channel instead of calling Approver
}

// DefaultLoopPolicy returns the default execution policy.
func DefaultLoopPolicy() LoopPolicy {
	return LoopPolicy{
		ProviderTimeout:    20 * time.Second,
		ToolTimeout:        10 * time.Second,
		ProviderMaxRetries: 2,
		ToolMaxRetries:     2,
		RetryBackoff:       200 * time.Millisecond,
		MaxToolIterations:  defaultMaxToolIterations,
	}
}

func normalizeLoopPolicy(policy LoopPolicy) LoopPolicy {
	defaults := DefaultLoopPolicy()

	if policy.ProviderTimeout <= 0 {
		policy.ProviderTimeout = defaults.ProviderTimeout
	}
	if policy.ToolTimeout <= 0 {
		policy.ToolTimeout = defaults.ToolTimeout
	}
	if policy.ProviderMaxRetries < 0 {
		policy.ProviderMaxRetries = defaults.ProviderMaxRetries
	}
	if policy.ToolMaxRetries < 0 {
		policy.ToolMaxRetries = defaults.ToolMaxRetries
	}
	if policy.RetryBackoff <= 0 {
		policy.RetryBackoff = defaults.RetryBackoff
	}
	if policy.MaxToolIterations <= 0 {
		policy.MaxToolIterations = defaults.MaxToolIterations
	}

	return policy
}

// WithInteractiveApproval enables approval via event stream (for TUI) instead of Approver.
func WithInteractiveApproval(enabled bool) LoopOption {
	return func(loop *RuntimeLoop) {
		loop.policy.InteractiveApproval = enabled
	}
}

// LoopOption configures RuntimeLoop.
type LoopOption func(*RuntimeLoop)

// WithPolicy applies a custom loop execution policy.
func WithPolicy(policy LoopPolicy) LoopOption {
	return func(loop *RuntimeLoop) {
		loop.policy = normalizeLoopPolicy(policy)
	}
}

// WithApprover sets the human-in-the-loop approver for tools that require consent.
func WithApprover(approver tools.Approver) LoopOption {
	return func(loop *RuntimeLoop) {
		if approver != nil {
			loop.approver = approver
		}
	}
}
