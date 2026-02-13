package usage

import (
	"errors"
	"strings"
)

// UsageError marks errors that indicate incorrect CLI usage (exit code 2).
type UsageError interface {
	error
	UsageError()
}

// IsUsageError returns true if err indicates a usage error (exit code 2).
// Uses errors.As for structured types first; falls back to Cobra-originated
// patterns for errors we do not control.
func IsUsageError(err error) bool {
	if err == nil {
		return false
	}
	var u UsageError
	if errors.As(err, &u) {
		return true
	}
	return matchesCobraUsagePattern(err)
}

// matchesCobraUsagePattern checks for error prefixes that Cobra produces.
// Kept narrow to avoid accidental matches. Cobra emits: "unknown command %s",
// "unknown flag: %s", "required flag(s) %s not set".
func matchesCobraUsagePattern(err error) bool {
	s := err.Error()
	return strings.HasPrefix(s, "unknown command ") ||
		strings.HasPrefix(s, "unknown flag") ||
		strings.HasPrefix(s, "required flag")
}
