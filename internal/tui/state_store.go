package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/codegentic/codegentic/internal/config"
)

const uiStateSchemaVersion = 2

type persistedUIStateFile struct {
	SchemaVersion int                               `json:"schema_version"`
	Sessions      map[string]persistedSessionRecord `json:"sessions"`
}

type persistedSessionRecord struct {
	SidebarFocus      int             `json:"sidebar_focus"`
	SidebarCollapsed  map[string]bool `json:"sidebar_collapsed"`
	WorkspaceExpanded bool            `json:"workspace_expanded"`
}

// LoadUIState loads persisted UI state for a session.
func LoadUIState(sessionName string) (UIState, bool, error) {
	path, err := config.UserStatePath()
	if err != nil {
		return UIState{}, false, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return UIState{}, false, nil
		}
		return UIState{}, false, fmt.Errorf("read ui state file: %w", err)
	}

	var file persistedUIStateFile
	if err := json.Unmarshal(data, &file); err != nil {
		return UIState{}, false, fmt.Errorf("parse ui state file: %w", err)
	}
	if file.Sessions == nil {
		return UIState{}, false, nil
	}

	key := normalizeSessionStateKey(sessionName)
	record, ok := file.Sessions[key]
	if !ok {
		return UIState{}, false, nil
	}

	state := normalizeUIState(UIState{
		SidebarFocus:      record.SidebarFocus,
		SidebarCollapsed:  record.SidebarCollapsed,
		WorkspaceExpanded: record.WorkspaceExpanded,
	})
	return state, true, nil
}

// SaveUIState saves persisted UI state for a session.
func SaveUIState(sessionName string, state UIState) error {
	path, err := config.UserStatePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create ui state dir: %w", err)
	}

	file := persistedUIStateFile{
		SchemaVersion: uiStateSchemaVersion,
		Sessions:      map[string]persistedSessionRecord{},
	}

	existing, err := os.ReadFile(path)
	if err == nil {
		if unmarshalErr := json.Unmarshal(existing, &file); unmarshalErr != nil {
			return fmt.Errorf("parse existing ui state file: %w", unmarshalErr)
		}
		if file.Sessions == nil {
			file.Sessions = map[string]persistedSessionRecord{}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read existing ui state file: %w", err)
	}

	normalized := normalizeUIState(state)
	file.SchemaVersion = uiStateSchemaVersion
	file.Sessions[normalizeSessionStateKey(sessionName)] = persistedSessionRecord{
		SidebarFocus:      normalized.SidebarFocus,
		SidebarCollapsed:  normalized.SidebarCollapsed,
		WorkspaceExpanded: normalized.WorkspaceExpanded,
	}

	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode ui state file: %w", err)
	}
	encoded = append(encoded, '\n')

	tempFile, err := os.CreateTemp(filepath.Dir(path), ".ui_state_*.tmp")
	if err != nil {
		return fmt.Errorf("create temp ui state file: %w", err)
	}
	tempPath := tempFile.Name()
	if _, err := tempFile.Write(encoded); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
		return fmt.Errorf("write temp ui state file: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close temp ui state file: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("replace ui state file: %w", err)
	}

	return nil
}

func normalizeSessionStateKey(sessionName string) string {
	key := strings.TrimSpace(sessionName)
	if key == "" {
		return config.DefaultConfig().SessionName
	}
	return key
}
