package skills

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/codegentic/codegentic/internal/tools"
)

const manifestName = "skill.json"

// Loader finds and loads skill manifests from directories.
type Loader struct {
	dirs []string
}

// NewLoader creates a loader that scans the given directories (e.g. repo + user).
func NewLoader(dirs []string) *Loader {
	return &Loader{dirs: dirs}
}

// DefaultSkillDirs returns repo and user skill directories.
// Repo: .codegentic/skills, then ./skills
// User: ~/.codegentic/skills
func DefaultSkillDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := make([]string, 0, 4)
	dirs = append(dirs, ".codegentic/skills", "skills")
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".codegentic", "skills"))
	}
	return dirs
}

// LoadedSkill pairs a manifest with its base directory for entrypoint resolution.
type LoadedSkill struct {
	Manifest tools.Manifest
	BaseDir  string
}

// Load returns loaded skills from all configured directories.
func (l *Loader) Load() ([]LoadedSkill, error) {
	seen := make(map[string]bool)
	var out []LoadedSkill
	for _, dir := range l.dirs {
		loadedFromDir, err := loadFromDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("load skills from %s: %w", dir, err)
		}
		for _, s := range loadedFromDir {
			key := strings.TrimSpace(s.Manifest.Name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, s)
		}
	}
	return out, nil
}

func loadFromDir(dir string) ([]LoadedSkill, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []LoadedSkill
	for _, e := range entries {
		if e.IsDir() {
			subDir := filepath.Join(dir, e.Name())
			sub := filepath.Join(subDir, manifestName)
			m, err := loadManifest(sub)
			if err != nil {
				continue
			}
			if m.Name == "" {
				m.Name = e.Name()
			}
			out = append(out, LoadedSkill{Manifest: m, BaseDir: subDir})
		} else if strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			m, err := loadManifest(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			out = append(out, LoadedSkill{Manifest: m, BaseDir: dir})
		}
	}
	return out, nil
}

func loadManifest(path string) (tools.Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return tools.Manifest{}, err
	}
	var m tools.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return tools.Manifest{}, err
	}
	return m, nil
}
