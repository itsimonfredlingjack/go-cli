package di

import "github.com/codegentic/codegentic/internal/tools"

// DefaultToolRegistryFactory registers built-in tools.
type DefaultToolRegistryFactory struct{}

func (DefaultToolRegistryFactory) NewRegistry() (*tools.Registry, error) {
	registry := tools.NewRegistry()
	if err := registry.Register(tools.EchoTool{}); err != nil {
		return nil, err
	}
	return registry, nil
}
