package validation

// FieldFlag maps struct field names to CLI flag names for user-facing errors.
var FieldFlag = map[string]string{
	"ConfigPath":        "--config",
	"AppName":           "--app",
	"ModelName":         "--model",
	"Session":           "--session",
	"ProviderName":      "--provider",
	"ProviderBaseURL":   "--provider-base-url",
	"ProviderAPIKeyEnv": "--provider-api-key-env",
	"Prompt":            "--prompt",
	"Timeout":           "--timeout",
}

// Hint describes an actionable suggestion for a validation failure.
type Hint struct {
	Flag    string
	Format  string
	Example string
	HelpRef string // e.g. "codegentic --help" or "codegentic chat --help"
}

// TagHints maps validation tag + field to user-friendly hints.
// When a hint exists, formatValidationErrors uses it instead of raw tag names.
var TagHints = map[string]Hint{
	"Timeout,duration_gt_zero": {
		Flag:    "--timeout",
		Format:  "must be a positive duration",
		Example: "--timeout 5s",
		HelpRef: "codegentic chat --help",
	},
	"ProviderName,oneof": {
		Flag:    "--provider",
		Format:  "one of: mock, openai, anthropic",
		Example: "--provider openai",
		HelpRef: "codegentic --help",
	},
	"ConfigPath,max": {
		Flag:    "--config",
		Format:  "path at most 2048 characters",
		HelpRef: "codegentic --help",
	},
	"AppName,max": {
		Flag:    "--app",
		Format:  "at most 128 characters",
		HelpRef: "codegentic --help",
	},
	"ModelName,max": {
		Flag:    "--model",
		Format:  "at most 128 characters",
		HelpRef: "codegentic --help",
	},
	"Session,max": {
		Flag:    "--session",
		Format:  "at most 128 characters",
		HelpRef: "codegentic --help",
	},
	"ProviderBaseURL,max": {
		Flag:    "--provider-base-url",
		Format:  "URL at most 512 characters",
		HelpRef: "codegentic --help",
	},
	"ProviderAPIKeyEnv,max": {
		Flag:    "--provider-api-key-env",
		Format:  "env var name at most 128 characters",
		HelpRef: "codegentic --help",
	},
	"Prompt,max": {
		Flag:    "--prompt",
		Format:  "at most 32768 characters",
		HelpRef: "codegentic chat --help",
	},
}
