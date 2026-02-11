package tui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWhenUIStateFileDoesNotExistItShouldReturnNotFoundWithoutError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	state, ok, err := LoadUIState("session-a")
	if err != nil {
		t.Fatalf("load ui state: %v", err)
	}
	if ok {
		t.Fatalf("expected state to be absent")
	}
	if state.SidebarFocus != 0 {
		t.Fatalf("expected zero focus when absent, got %d", state.SidebarFocus)
	}
}

func TestWhenUIStateIsSavedItShouldRoundTripPerSession(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	if err := SaveUIState("session-a", UIState{
		SidebarFocus: 1,
		SidebarCollapsed: map[string]bool{
			sidebarSectionRuntime: true,
		},
	}); err != nil {
		t.Fatalf("save session-a ui state: %v", err)
	}
	if err := SaveUIState("session-b", UIState{
		SidebarFocus: 2,
		SidebarCollapsed: map[string]bool{
			sidebarSectionTools: true,
		},
	}); err != nil {
		t.Fatalf("save session-b ui state: %v", err)
	}

	stateA, ok, err := LoadUIState("session-a")
	if err != nil {
		t.Fatalf("load session-a ui state: %v", err)
	}
	if !ok {
		t.Fatalf("expected session-a state to exist")
	}
	if stateA.SidebarFocus != 1 {
		t.Fatalf("expected session-a focus 1, got %d", stateA.SidebarFocus)
	}
	if !stateA.SidebarCollapsed[sidebarSectionRuntime] {
		t.Fatalf("expected session-a runtime section collapsed")
	}
	if stateA.SidebarCollapsed[sidebarSectionTools] {
		t.Fatalf("expected session-a tools section expanded")
	}

	stateB, ok, err := LoadUIState("session-b")
	if err != nil {
		t.Fatalf("load session-b ui state: %v", err)
	}
	if !ok {
		t.Fatalf("expected session-b state to exist")
	}
	if stateB.SidebarFocus != 2 {
		t.Fatalf("expected session-b focus 2, got %d", stateB.SidebarFocus)
	}
	if !stateB.SidebarCollapsed[sidebarSectionTools] {
		t.Fatalf("expected session-b tools section collapsed")
	}
	if stateB.SidebarCollapsed[sidebarSectionRuntime] {
		t.Fatalf("expected session-b runtime section expanded")
	}
}

func TestWhenUIStateFileIsCorruptItShouldReturnParseError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	stateDir := filepath.Join(tempDir, ".codegentic")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir state dir: %v", err)
	}
	statePath := filepath.Join(stateDir, "ui_state.json")
	if err := os.WriteFile(statePath, []byte("{broken-json"), 0o600); err != nil {
		t.Fatalf("write corrupt state: %v", err)
	}

	_, _, err := LoadUIState("session-a")
	if err == nil {
		t.Fatalf("expected parse error for corrupt state file")
	}
}
