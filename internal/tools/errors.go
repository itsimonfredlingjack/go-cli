package tools

import "fmt"

// ToolInputError formats a pedagogical error for invalid tool input.
// Use for validation failures: "You gave X, expected Y. Example: ..."
func ToolInputError(toolName, field, given, expected, example string) error {
	msg := fmt.Sprintf("%s: invalid %s", toolName, field)
	if given != "" {
		msg += fmt.Sprintf(" (got %q)", given)
	}
	if expected != "" {
		msg += fmt.Sprintf(". Expected %s", expected)
	}
	if example != "" {
		msg += fmt.Sprintf(". Example: %s", example)
	}
	return fmt.Errorf("%s", msg)
}
