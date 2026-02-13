package tools

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxGrepResults = 100

// GrepTool searches for a pattern in files under the workspace.
type GrepTool struct {
	WorkspaceRoot string
}

// NewGrepTool creates a grep tool.
func NewGrepTool(root string) GrepTool {
	return GrepTool{WorkspaceRoot: strings.TrimSpace(root)}
}

func (t GrepTool) Name() string { return "grep" }

func (t GrepTool) Description() string {
	return "Search for a regex pattern in files. Read-only. Use for finding relevant code."
}

func (t GrepTool) InputSchema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]SchemaField{
			"pattern": {
				Type:        "string",
				Description: "Regex pattern to search for",
			},
			"path": {
				Type:        "string",
				Description: "Directory or file to search (default: \".\")",
			},
			"glob": {
				Type:        "string",
				Description: "File glob, e.g. \"*.go\" (optional)",
			},
		},
		Required: []string{"pattern"},
	}
}

func (t GrepTool) SkillMetadata() SkillMetadata {
	return SkillMetadata{
		Permission:       PermissionReadOnly,
		RequiresApproval: false,
	}
}

func (t GrepTool) Run(ctx context.Context, input string) (string, error) {
	var params struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
		Glob    string `json:"glob"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", ToolInputError("grep", "input", "", "JSON with pattern", `{"pattern":"func.*Test","path":".","glob":"*.go"}`)
	}
	pattern := strings.TrimSpace(params.Pattern)
	if pattern == "" {
		return "", ToolInputError("grep", "pattern", params.Pattern, "non-empty regex", `{"pattern":"func main"}`)
	}
	path := strings.TrimSpace(params.Path)
	if path == "" {
		path = "."
	}
	globPat := strings.TrimSpace(params.Glob)

	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", ToolInputError("grep", "pattern", pattern, "valid regex", `{"pattern":"func main"}`)
	}

	root := t.WorkspaceRoot
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("cannot resolve workspace: %w", err)
		}
		root = wd
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("invalid workspace root: %w", err)
	}

	searchRoot, err := resolveWithinWorkspace(root, path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(searchRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("path not found: %s", path)
		}
		return "", fmt.Errorf("stat %s: %w", path, err)
	}

	var results []string
	if info.IsDir() {
		err = filepath.Walk(searchRoot, func(p string, fi os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if fi.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			if rel == ".." || strings.HasPrefix(rel, "..") {
				return filepath.SkipDir
			}
			if globPat != "" {
				ok, _ := filepath.Match(globPat, fi.Name())
				if !ok {
					return nil
				}
			}
			grepFile(p, re, root, &results)
			return nil
		})
	} else {
		grepFile(searchRoot, re, root, &results)
	}

	if err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "no matches", nil
	}
	return strings.Join(results, "\n"), nil
}

func grepFile(absPath string, re *regexp.Regexp, root string, out *[]string) {
	f, err := os.Open(absPath)
	if err != nil {
		return
	}
	defer f.Close()
	rel, _ := filepath.Rel(root, absPath)
	sc := bufio.NewScanner(f)
	lineNum := 0
	for sc.Scan() {
		lineNum++
		if len(*out) >= maxGrepResults {
			*out = append(*out, fmt.Sprintf("... (truncated at %d results)", maxGrepResults))
			return
		}
		if re.MatchString(sc.Text()) {
			*out = append(*out, fmt.Sprintf("%s:%d:%s", rel, lineNum, sc.Text()))
		}
	}
}
