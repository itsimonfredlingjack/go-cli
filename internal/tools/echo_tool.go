package tools

import (
	"context"
	"fmt"
)

// EchoTool is the default built-in command tool used by local development.
type EchoTool struct{}

func (EchoTool) Name() string { return "echo_tool" }

func (EchoTool) Description() string {
	return "Returns a simulated repository lookup summary"
}

func (EchoTool) Run(_ context.Context, input string) (string, error) {
	return fmt.Sprintf("simulated search completed for %q", input), nil
}
