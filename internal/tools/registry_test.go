package tools

import (
	"context"
	"errors"
	"testing"
)

type testTool struct {
	name string
}

func (t testTool) Name() string { return t.name }
func (t testTool) Description() string {
	return "test tool"
}
func (t testTool) Run(_ context.Context, _ string) (string, error) {
	return "ok", nil
}

func TestWhenRegisteringAToolItShouldBeRetrievable(t *testing.T) {
	registry := NewRegistry()
	tool := testTool{name: "echo"}

	if err := registry.Register(tool); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	got, ok := registry.Get("echo")
	if !ok {
		t.Fatalf("expected tool to exist")
	}
	if got.Name() != "echo" {
		t.Fatalf("unexpected tool name: %s", got.Name())
	}
}

func TestWhenRegisteringDuplicateToolItShouldReturnDuplicateError(t *testing.T) {
	registry := NewRegistry()
	tool := testTool{name: "echo"}

	if err := registry.Register(tool); err != nil {
		t.Fatalf("register initial tool: %v", err)
	}

	err := registry.Register(tool)
	if err == nil {
		t.Fatalf("expected duplicate registration error")
	}
	if !errors.Is(err, errDuplicateTool) {
		t.Fatalf("expected duplicate error, got: %v", err)
	}
}
