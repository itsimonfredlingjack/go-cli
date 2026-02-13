package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/codegentic/codegentic/internal/agent"
	"github.com/codegentic/codegentic/internal/cli/contracts"
	"github.com/codegentic/codegentic/internal/cli/usage"
	"github.com/codegentic/codegentic/internal/cli/validation"
	"github.com/codegentic/codegentic/internal/config"
	"github.com/codegentic/codegentic/internal/di"
	"github.com/codegentic/codegentic/internal/providers"
	"github.com/codegentic/codegentic/internal/tools/skills"
	"github.com/codegentic/codegentic/internal/tui"
)

var (
	version = "0.1.0"
	commit  = "dev"
	date    = "unknown"
)

type app struct {
	container *di.Container
	decoder   *validation.Decoder
	stdout    io.Writer
	stderr    io.Writer
	globals   contracts.GlobalInput
}

type exitError struct {
	code int
	err  error
}

func (e exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e exitError) Unwrap() error {
	return e.err
}

var errStopExecution = errors.New("stop execution")

func withExitCode(code int, err error) error {
	if err == nil {
		return nil
	}
	return exitError{code: code, err: err}
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	container, err := di.NewContainer(di.BootstrapOptions{
		VersionInfo: di.VersionInfo{
			Version: version,
			Commit:  commit,
			Date:    date,
		},
		LogOutput: stderr,
	})
	if err != nil {
		fmt.Fprintf(stderr, "bootstrap container: %v\n", err)
		return 1
	}

	application := &app{
		container: container,
		decoder:   validation.NewDecoder(),
		stdout:    stdout,
		stderr:    stderr,
	}

	root := application.newRootCommand()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, errStopExecution) {
			return 0
		}

		exitCode := 1
		message := err.Error()

		var coded exitError
		if errors.As(err, &coded) {
			exitCode = coded.code
			message = coded.Error()
		} else if usage.IsUsageError(err) {
			exitCode = 2
		}

		if strings.TrimSpace(message) != "" {
			fmt.Fprintln(stderr, message)
		}
		if exitCode == 2 {
			fmt.Fprintln(stderr)
			fmt.Fprintln(stderr, "Use --help for usage.")
		}

		return exitCode
	}

	return 0
}

func (a *app) newRootCommand() *cobra.Command {
	var flagConfig string
	var flagApp string
	var flagModel string
	var flagSession string
	var flagProvider string
	var flagProviderBaseURL string
	var flagProviderAPIKeyEnv string
	var flagVersion bool
	var flagAutoApprove bool

	root := &cobra.Command{
		Use:           "codegentic",
		Short:         "Pragmatic agentic coding CLI",
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return withExitCode(2, fmt.Errorf("unknown arguments: %s", strings.Join(args, " ")))
			}

			raw := map[string]any{"auto_approve": flagAutoApprove}
			chatInput, err := validation.DecodeAndValidate[contracts.ChatInput](a.decoder, raw)
			if err != nil {
				return withExitCode(2, err)
			}
			return a.handleChat(cmd.Context(), chatInput.Normalize())
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			raw := map[string]any{
				"config":               flagConfig,
				"app":                  flagApp,
				"model":                flagModel,
				"session":              flagSession,
				"provider":             flagProvider,
				"provider_base_url":    flagProviderBaseURL,
				"provider_api_key_env": flagProviderAPIKeyEnv,
			}

			globals, err := validation.DecodeAndValidate[contracts.GlobalInput](a.decoder, raw)
			if err != nil {
				return withExitCode(2, err)
			}
			a.globals = globals.Normalize()

			if flagVersion {
				a.printVersion()
				return errStopExecution
			}
			return nil
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true

	root.PersistentFlags().StringVar(&flagConfig, "config", "", "Path to an extra config TOML file")
	root.PersistentFlags().StringVar(&flagApp, "app", "", "Override app name")
	root.PersistentFlags().StringVar(&flagModel, "model", "", "Override model name")
	root.PersistentFlags().StringVar(&flagSession, "session", "", "Override session name")
	root.PersistentFlags().StringVar(&flagProvider, "provider", "", "Provider (optional). Default mock works offline; use openai|anthropic for external APIs")
	root.PersistentFlags().StringVar(&flagProviderBaseURL, "provider-base-url", "", "Override provider API base URL")
	root.PersistentFlags().StringVar(&flagProviderAPIKeyEnv, "provider-api-key-env", "", "Override provider API key env var name")
	root.PersistentFlags().BoolVarP(&flagVersion, "version", "v", false, "Show version")
	root.PersistentFlags().BoolVar(&flagAutoApprove, "auto-approve", false, "Skip tool approval prompts (all tools auto-approved)")

	root.AddCommand(a.newChatCommand(&flagAutoApprove))
	root.AddCommand(a.newConfigCommand())
	root.AddCommand(a.newDoctorCommand())
	root.AddCommand(a.newCompletionCommand())
	root.AddCommand(a.newVersionCommand())

	return root
}

func (a *app) newChatCommand(flagAutoApprove *bool) *cobra.Command {
	var flagPrompt string
	var flagTimeout string

	chatCmd := &cobra.Command{
		Use:   "chat",
		Short: "Run interactive chat or a one-shot prompt",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			raw := map[string]any{
				"prompt":       flagPrompt,
				"timeout":      flagTimeout,
				"auto_approve": flagAutoApprove != nil && *flagAutoApprove,
			}

			input, err := validation.DecodeAndValidate[contracts.ChatInput](a.decoder, raw)
			if err != nil {
				return withExitCode(2, err)
			}

			return a.handleChat(cmd.Context(), input.Normalize())
		},
	}

	chatCmd.Flags().StringVar(&flagPrompt, "prompt", "", "Run a single non-interactive prompt")
	chatCmd.Flags().StringVar(&flagTimeout, "timeout", "", "Override provider timeout, e.g. 5s")

	return chatCmd
}

func (a *app) newConfigCommand() *cobra.Command {
	configCmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect configuration",
	}

	showCmd := &cobra.Command{
		Use:   "show",
		Short: "Show effective merged configuration",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			raw := map[string]any{}
			if _, err := validation.DecodeAndValidate[contracts.ConfigShowInput](a.decoder, raw); err != nil {
				return withExitCode(2, err)
			}

			return a.handleConfigShow()
		},
	}

	configCmd.AddCommand(showCmd)
	return configCmd
}

func (a *app) newDoctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Run environment and config self-diagnosis",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return a.handleDoctor()
		},
	}
}

func (a *app) handleDoctor() error {
	cfg, err := a.container.ConfigLoader.Load(a.globals)
	if err != nil {
		return withExitCode(1, fmt.Errorf("load config: %w", err))
	}

	keyStatus := a.container.ConfigLoader.APIKeyStatus(cfg)
	sources := a.container.ConfigLoader.Sources(a.globals)
	provider := cfg.ProviderName
	if provider == "" {
		provider = "mock"
	}
	isMock := provider == "mock"
	extReady := isMock || keyStatus == "set"

	fmt.Fprintln(a.stdout, "# codegentic doctor")
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "Core: Ready (no external APIs needed)")
	fmt.Fprintln(a.stdout, "External providers: Optional (configure to enable)")
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "## Config sources")
	for _, s := range sources {
		fmt.Fprintf(a.stdout, "  %s\n", s)
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintf(a.stdout, "## Provider: %s\n", provider)
	if isMock {
		fmt.Fprintln(a.stdout, "  Mode: mock (simulated, works offline)")
		fmt.Fprintln(a.stdout, "  API key: not required")
	} else {
		fmt.Fprintf(a.stdout, "  API key env: %s\n", cfg.ProviderAPIKeyEnv)
		fmt.Fprintf(a.stdout, "  Status: %s\n", keyStatus)
		if !extReady {
			fmt.Fprintf(a.stdout, "  To enable: set %s (e.g. export %s=sk-...)\n", cfg.ProviderAPIKeyEnv, cfg.ProviderAPIKeyEnv)
		}
	}
	fmt.Fprintf(a.stdout, "  Model: %s\n", cfg.ModelName)
	if cfg.ProviderBaseURL != "" {
		fmt.Fprintf(a.stdout, "  Base URL: %s\n", cfg.ProviderBaseURL)
	}
	fmt.Fprintln(a.stdout)

	skillDirs := cfg.SkillDirs
	if len(skillDirs) == 0 {
		skillDirs = skills.DefaultSkillDirs()
	}
	loaded, _ := skills.NewLoader(skillDirs).Load()
	fmt.Fprintln(a.stdout, "## Skills")
	if len(loaded) == 0 {
		fmt.Fprintln(a.stdout, "  None loaded (add to .codegentic/skills or ~/.codegentic/skills)")
	} else {
		fmt.Fprintf(a.stdout, "  Loaded: %d\n", len(loaded))
		for _, s := range loaded {
			fmt.Fprintf(a.stdout, "    - %s\n", s.Manifest.Name)
		}
	}
	fmt.Fprintln(a.stdout)

	if extReady {
		fmt.Fprintln(a.stdout, "Verdict: Ready")
	} else {
		fmt.Fprintln(a.stdout, "Verdict: Ready (core); external provider not configured")
		fmt.Fprintln(a.stdout, "  → Run with default provider (mock) or set API key to use", provider)
	}
	return nil
}

func (a *app) newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show build version",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			raw := map[string]any{}
			if _, err := validation.DecodeAndValidate[contracts.VersionInput](a.decoder, raw); err != nil {
				return withExitCode(2, err)
			}
			a.printVersion()
			return nil
		},
	}
}

func (a *app) newCompletionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "completion [bash|zsh|fish|powershell]",
		Short: "Generate shell completion script",
		Long: strings.TrimSpace(`
Generate shell completion scripts for codegentic.

Examples:
  codegentic completion bash
  codegentic completion zsh
  codegentic completion fish
  codegentic completion powershell
`),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return withExitCode(2, errors.New("completion requires one shell argument: bash|zsh|fish|powershell"))
			}

			shell := strings.ToLower(strings.TrimSpace(args[0]))
			out := cmd.OutOrStdout()

			var err error
			switch shell {
			case "bash":
				err = cmd.Root().GenBashCompletionV2(out, true)
			case "zsh":
				err = cmd.Root().GenZshCompletion(out)
			case "fish":
				err = cmd.Root().GenFishCompletion(out, true)
			case "powershell":
				err = cmd.Root().GenPowerShellCompletionWithDesc(out)
			default:
				return withExitCode(2, fmt.Errorf("unsupported shell %q (expected one of: bash, zsh, fish, powershell)", args[0]))
			}
			if err != nil {
				return withExitCode(1, fmt.Errorf("generate %s completion: %w", shell, err))
			}
			return nil
		},
	}
}

func (a *app) handleChat(ctx context.Context, input contracts.ChatInput) error {
	cfg, err := a.container.ConfigLoader.Load(a.globals)
	if err != nil {
		return withExitCode(1, fmt.Errorf("load config: %w", err))
	}

	if timeout, ok, err := input.TimeoutDuration(); err != nil {
		return withExitCode(2, err)
	} else if ok {
		cfg.ProviderTimeout = timeout
	}

	registry, err := a.container.ToolRegistryFactory.NewRegistry(cfg)
	if err != nil {
		return withExitCode(1, fmt.Errorf("build tool registry: %w", err))
	}
	skillDirs := cfg.SkillDirs
	if len(skillDirs) == 0 {
		skillDirs = skills.DefaultSkillDirs()
	}
	loadedSkills, _ := skills.NewLoader(skillDirs).Load()

	var loopOpts []agent.LoopOption
	if input.Prompt == "" && !input.AutoApprove {
		loopOpts = append(loopOpts, agent.WithInteractiveApproval(true))
	}
	loop, err := a.container.LoopFactory.NewLoop(cfg, registry, loopOpts...)
	if err != nil {
		if errors.Is(err, providers.ErrAuth) && cfg.ProviderName != config.ProviderMock {
			fmt.Fprintf(a.stderr, "Provider %s requires an API key. Using mock instead. See: codegentic doctor\n", cfg.ProviderName)
			cfg.ProviderName = config.ProviderMock
			loop, err = a.container.LoopFactory.NewLoop(cfg, registry, loopOpts...)
		}
		if err != nil {
			return withExitCode(1, fmt.Errorf("create loop: %w", err))
		}
	}

	if input.Prompt != "" {
		if input.AutoApprove {
			fmt.Fprintln(a.stderr, "[auto-approve] Tools will run without confirmation.")
		}
		output, err := di.RunPrompt(ctx, loop, input.Prompt)
		if strings.TrimSpace(output) != "" {
			fmt.Fprintln(a.stdout, strings.TrimSpace(output))
		}
		if err != nil {
			return withExitCode(1, fmt.Errorf("prompt failed: %w", err))
		}
		return nil
	}

	options := tui.Options{
		AppName:      cfg.AppName,
		ModelName:    cfg.ModelName,
		SessionName:  cfg.SessionName,
		ProviderName: cfg.ProviderName,
		SkillCount:   len(loadedSkills),
		Loop:         loop,
		AutoApprove:  input.AutoApprove,
	}
	if initialUI, ok, err := tui.LoadUIState(cfg.SessionName); err == nil && ok {
		options.InitialUI = initialUI
	}
	model := tui.NewModel(options)
	if err := a.container.ProgramRunner.Run(model); err != nil {
		return withExitCode(1, fmt.Errorf("run tui: %w", err))
	}
	_ = tui.SaveUIState(cfg.SessionName, model.SidebarUIState())

	return nil
}

func (a *app) handleConfigShow() error {
	cfg, err := a.container.ConfigLoader.Load(a.globals)
	if err != nil {
		return withExitCode(1, fmt.Errorf("load config: %w", err))
	}

	fmt.Fprintln(a.stdout, "# source order")
	for _, source := range a.container.ConfigLoader.Sources(a.globals) {
		fmt.Fprintf(a.stdout, "- %s\n", source)
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "# external providers are optional; default (mock) works offline")
	fmt.Fprintln(a.stdout)
	fmt.Fprintf(a.stdout, "app_name = %q\n", cfg.AppName)
	fmt.Fprintf(a.stdout, "model_name = %q\n", cfg.ModelName)
	fmt.Fprintf(a.stdout, "session_name = %q\n", cfg.SessionName)
	fmt.Fprintf(a.stdout, "provider_name = %q\n", cfg.ProviderName)
	fmt.Fprintf(a.stdout, "provider_base_url = %q\n", cfg.ProviderBaseURL)
	fmt.Fprintf(a.stdout, "provider_api_key_env = %q\n", cfg.ProviderAPIKeyEnv)
	fmt.Fprintf(a.stdout, "provider_api_key_status = %q\n", a.container.ConfigLoader.APIKeyStatus(cfg))
	skillDirs := cfg.SkillDirs
	if len(skillDirs) == 0 {
		skillDirs = skills.DefaultSkillDirs()
	}
	loaded, _ := skills.NewLoader(skillDirs).Load()
	fmt.Fprintf(a.stdout, "skills_loaded = %d\n", len(loaded))
	for _, s := range loaded {
		fmt.Fprintf(a.stdout, "  - %s\n", s.Manifest.Name)
	}
	fmt.Fprintf(a.stdout, "provider_timeout = %q\n", cfg.ProviderTimeout)
	fmt.Fprintf(a.stdout, "tool_timeout = %q\n", cfg.ToolTimeout)
	fmt.Fprintf(a.stdout, "provider_max_retries = %d\n", cfg.ProviderMaxRetries)
	fmt.Fprintf(a.stdout, "tool_max_retries = %d\n", cfg.ToolMaxRetries)
	fmt.Fprintf(a.stdout, "retry_backoff = %q\n", cfg.RetryBackoff)

	return nil
}

func (a *app) printVersion() {
	fmt.Fprintf(a.stdout, "codegentic %s (%s) built %s\n", a.container.VersionInfo.Version, a.container.VersionInfo.Commit, a.container.VersionInfo.Date)
}
