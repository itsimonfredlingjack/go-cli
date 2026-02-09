package agent

import "time"

const defaultMaxToolIterations = 10

// LoopPolicy controls retries and timeouts for provider and tool operations.
type LoopPolicy struct {
	ProviderTimeout    time.Duration
	ToolTimeout        time.Duration
	ProviderMaxRetries int
	ToolMaxRetries     int
	RetryBackoff       time.Duration
	MaxToolIterations  int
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

// LoopOption configures RuntimeLoop.
type LoopOption func(*RuntimeLoop)

// WithPolicy applies a custom loop execution policy.
func WithPolicy(policy LoopPolicy) LoopOption {
	return func(loop *RuntimeLoop) {
		loop.policy = normalizeLoopPolicy(policy)
	}
}
