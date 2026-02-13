package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
	"github.com/codegentic/codegentic/internal/tools"
)

// EventKind is the kind of event emitted from the agent loop.
type EventKind string

const (
	EventTextChunk          EventKind = "text_chunk"
	EventToolCallStart      EventKind = "tool_call_start"
	EventToolCallDone       EventKind = "tool_call_done"
	EventToolApprovalNeeded EventKind = "tool_approval_needed"
	EventThinking           EventKind = "thinking"
	EventError              EventKind = "error"
	EventDone               EventKind = "done"
)

// Event describes one output emitted by an agent loop iteration.
type Event struct {
	Kind       EventKind
	Content    string
	ToolName   string
	ToolInput  string
	ToolCallID string
	// Role is the agent responsible for this event (e.g. PatchSmith for write_file).
	Role AgentRole
	// Permission, when set for EventToolApprovalNeeded, explains why approval is required.
	Permission string
	// ApprovalResponseChan, when set for EventToolApprovalNeeded, receives the user's decision.
	ApprovalResponseChan chan tools.ApprovalResult
}

// Loop is the streaming agent orchestration interface.
type Loop interface {
	RunTurn(ctx context.Context, userText string) (<-chan Event, error)
}

// RuntimeLoop is the default loop implementation.
type RuntimeLoop struct {
	provider     providers.Provider
	toolRegistry *tools.Registry
	approver     tools.Approver
	systemPrompt string
	policy       LoopPolicy

	mu      sync.Mutex
	history []providers.Message
}

// NewLoop creates a new runtime agent loop.
func NewLoop(provider providers.Provider, toolRegistry *tools.Registry, systemPrompt string, opts ...LoopOption) *RuntimeLoop {
	loop := &RuntimeLoop{
		provider:     provider,
		toolRegistry: toolRegistry,
		approver:     tools.AutoApprover{},
		systemPrompt: systemPrompt,
		policy:       DefaultLoopPolicy(),
		history:      make([]providers.Message, 0, 16),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(loop)
		}
	}
	loop.policy = normalizeLoopPolicy(loop.policy)

	return loop
}

// RunTurn executes one user turn and streams loop events.
func (l *RuntimeLoop) RunTurn(ctx context.Context, userText string) (<-chan Event, error) {
	userText = strings.TrimSpace(userText)
	if userText == "" {
		return nil, fmt.Errorf("user text must not be empty")
	}

	l.appendHistory(providers.Message{Role: "user", Content: userText})

	out := make(chan Event)
	go l.run(ctx, out)
	return out, nil
}

func (l *RuntimeLoop) run(ctx context.Context, out chan<- Event) {
	defer close(out)

	toolResults := make([]providers.ToolResult, 0, 4)
	var assistant strings.Builder
	toolIterations := 0

	for {
		if ctx.Err() != nil {
			return
		}

		req := providers.Request{
			SystemPrompt: l.systemPrompt,
			Messages:     l.snapshotHistory(),
			Tools:        l.toolDefinitions(),
			ToolResults:  append([]providers.ToolResult(nil), toolResults...),
		}

		needsProviderFollowUp, terminal := l.runProviderRequest(ctx, req, out, &assistant, &toolResults, &toolIterations)
		if terminal {
			return
		}
		if needsProviderFollowUp {
			continue
		}

		assistantText := strings.TrimSpace(assistant.String())
		if assistantText != "" {
			l.appendHistory(providers.Message{
				Role:    "assistant",
				Content: assistantText,
			})
		}
		emit(ctx, out, Event{Kind: EventDone})
		return
	}
}

func (l *RuntimeLoop) runProviderRequest(
	ctx context.Context,
	req providers.Request,
	out chan<- Event,
	assistant *strings.Builder,
	toolResults *[]providers.ToolResult,
	toolIterations *int,
) (bool, bool) {
	initialAssistantLen := assistant.Len()
	initialToolResultLen := len(*toolResults)

	for attempt := 0; ; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, l.policy.ProviderTimeout)
		stream, err := l.provider.Stream(attemptCtx, req)
		if err != nil {
			cancel()
			if l.shouldRetryProvider(err, attempt) {
				if !l.waitForRetry(ctx, attempt) {
					return false, true
				}
				continue
			}
			if !emit(ctx, out, Event{Kind: EventError, Content: fmt.Sprintf("provider stream: %v", err)}) {
				return false, true
			}
			emit(ctx, out, Event{Kind: EventDone})
			return false, true
		}

		needsProviderFollowUp := false
		timedOut := false

		streamOpen := true
		for streamOpen {
			select {
			case <-ctx.Done():
				cancel()
				return false, true
			case <-attemptCtx.Done():
				if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
					timedOut = true
				}
				streamOpen = false
			case providerEvent, ok := <-stream:
				if !ok {
					streamOpen = false
					continue
				}

				switch providerEvent.Kind {
				case providers.EventTextChunk:
					assistant.WriteString(providerEvent.Text)
					if !emit(ctx, out, Event{
						Kind:    EventTextChunk,
						Content: providerEvent.Text,
					}) {
						cancel()
						return false, true
					}
				case providers.EventThinking:
					if !emit(ctx, out, Event{
						Kind:    EventThinking,
						Content: providerEvent.Text,
					}) {
						cancel()
						return false, true
					}
				case providers.EventToolCallStart:
					*toolIterations = *toolIterations + 1
					if *toolIterations > l.policy.MaxToolIterations {
						if !emit(ctx, out, Event{
							Kind:    EventError,
							Content: fmt.Sprintf("max tool iterations exceeded (%d)", l.policy.MaxToolIterations),
						}) {
							cancel()
							return false, true
						}
						emit(ctx, out, Event{Kind: EventDone})
						cancel()
						return false, true
					}

					name := strings.TrimSpace(providerEvent.ToolName)
					if name == "" {
						name = "tool_call"
					}
					input := providerEvent.ToolInput
					toolCallID := fmt.Sprintf("tool-%d", *toolIterations)

					role := RoleFromTool(name)
					if !emit(ctx, out, Event{
						Kind:       EventToolCallStart,
						ToolName:   name,
						ToolInput:  input,
						ToolCallID: toolCallID,
						Role:       role,
						Content:    strings.TrimSpace(providerEvent.Text),
					}) {
						cancel()
						return false, true
					}

					// Human-in-the-loop: request approval for write tools or when skill requires it
					if approved, abort := l.requestToolApproval(ctx, out, name, input, toolCallID); abort {
						cancel()
						return false, true
					} else if !approved {
						result := providers.ToolResult{
							Name:  name,
							Input: input,
							Error: tools.MsgApprovalDeniedByUser,
						}
						*toolResults = append(*toolResults, result)
						l.appendHistory(providers.Message{Role: "tool", Content: formatToolHistory(result)})
						if !emit(ctx, out, Event{
							Kind:       EventToolCallDone,
							ToolName:   name,
							ToolInput:  input,
							ToolCallID: toolCallID,
							Role:       role,
							Content:    result.Error,
						}) {
							cancel()
							return false, true
						}
						needsProviderFollowUp = true
						continue
					}

					result, loopErr := l.executeTool(ctx, name, input)
					*toolResults = append(*toolResults, result)
					l.appendHistory(providers.Message{
						Role:    "tool",
						Content: formatToolHistory(result),
					})

					doneContent := result.Output
					if result.Error != "" {
						doneContent = result.Error
					}
					if !emit(ctx, out, Event{
						Kind:       EventToolCallDone,
						ToolName:   name,
						ToolInput:  input,
						ToolCallID: toolCallID,
						Role:       role,
						Content:    doneContent,
					}) {
						cancel()
						return false, true
					}

					if loopErr != nil {
						if !emit(ctx, out, Event{
							Kind:    EventError,
							Content: fmt.Sprintf("tool %s failed: %v", name, loopErr),
						}) {
							cancel()
							return false, true
						}
					}
					needsProviderFollowUp = true

				case providers.EventToolCallDone:
					// Provider-level acknowledgement; loop-level tool lifecycle is authoritative for UI events.
				case providers.EventError:
					message := strings.TrimSpace(providerEvent.Text)
					if message == "" {
						message = "provider error"
					}
					if !emit(ctx, out, Event{Kind: EventError, Content: message}) {
						cancel()
						return false, true
					}
					emit(ctx, out, Event{Kind: EventDone})
					cancel()
					return false, true
				case providers.EventDone:
				}
			}
		}

		attemptErr := attemptCtx.Err()
		cancel()

		if timedOut {
			timeoutErr := fmt.Errorf("provider timeout after %s", l.policy.ProviderTimeout)
			madeProgress := assistant.Len() != initialAssistantLen || len(*toolResults) != initialToolResultLen
			if !madeProgress && l.shouldRetryProvider(context.DeadlineExceeded, attempt) {
				if !l.waitForRetry(ctx, attempt) {
					return false, true
				}
				continue
			}

			if !emit(ctx, out, Event{Kind: EventError, Content: timeoutErr.Error()}) {
				return false, true
			}
			emit(ctx, out, Event{Kind: EventDone})
			return false, true
		}

		if errors.Is(attemptErr, context.Canceled) && ctx.Err() != nil {
			return false, true
		}

		return needsProviderFollowUp, false
	}
}

func (l *RuntimeLoop) executeTool(ctx context.Context, name, input string) (providers.ToolResult, error) {
	result := providers.ToolResult{
		Name:  name,
		Input: input,
	}

	tool, ok := l.toolRegistry.Get(name)
	if !ok {
		err := fmt.Errorf("tool %s not found", name)
		result.Error = err.Error()
		return result, err
	}

	attempts := l.policy.ToolMaxRetries + 1
	lastErr := error(nil)
	lastAttempt := 0
	for attempt := 0; attempt < attempts; attempt++ {
		lastAttempt = attempt + 1
		attemptCtx, cancel := context.WithTimeout(ctx, l.policy.ToolTimeout)
		output, err := tool.Run(attemptCtx, input)
		cancel()
		if err == nil {
			result.Output = output
			return result, nil
		}

		lastErr = err
		if !l.shouldRetryTool(err, attempt) {
			break
		}

		if !l.waitForRetry(ctx, attempt) {
			lastErr = context.Canceled
			break
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("tool failed without error")
	}
	result.Error = fmt.Sprintf("attempt %d/%d: %v", lastAttempt, attempts, lastErr)
	return result, lastErr
}

func (l *RuntimeLoop) shouldRetryProvider(err error, attempt int) bool {
	if attempt >= l.policy.ProviderMaxRetries {
		return false
	}
	return providers.ClassifyError(err) == providers.RetryClassTransient
}

func (l *RuntimeLoop) shouldRetryTool(err error, attempt int) bool {
	if attempt >= l.policy.ToolMaxRetries {
		return false
	}
	return tools.ClassifyError(err) == tools.RetryClassTransient
}

func (l *RuntimeLoop) waitForRetry(ctx context.Context, attempt int) bool {
	delay := l.retryDelay(attempt)
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (l *RuntimeLoop) retryDelay(attempt int) time.Duration {
	delay := l.policy.RetryBackoff
	for i := 0; i < attempt; i++ {
		delay *= 2
		if delay >= 5*time.Second {
			return 5 * time.Second
		}
	}
	return delay
}

func (l *RuntimeLoop) snapshotHistory() []providers.Message {
	l.mu.Lock()
	defer l.mu.Unlock()

	out := make([]providers.Message, len(l.history))
	copy(out, l.history)
	return out
}

func (l *RuntimeLoop) appendHistory(message providers.Message) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.history = append(l.history, message)
}

func (l *RuntimeLoop) toolDefinitions() []providers.ToolDefinition {
	registered := l.toolRegistry.List()
	out := make([]providers.ToolDefinition, 0, len(registered))
	for _, tool := range registered {
		meta := tools.SkillInfo(tool)
		schema := tools.SchemaFor(tool)
		def := providers.ToolDefinition{
			Name:        tool.Name(),
			Description: tool.Description(),
			Permission:  string(meta.Permission),
			InputSchema: schemaToMap(schema),
		}
		if meta.RequiresApproval || meta.Permission.RequiresApproval() {
			def.Description = def.Description + " [requires user approval]"
		}
		out = append(out, def)
	}
	return out
}

func schemaToMap(s tools.ParameterSchema) map[string]any {
	out := map[string]any{
		"type":       s.Type,
		"properties": map[string]any{},
	}
	if s.Type == "" {
		out["type"] = "object"
	}
	if s.Description != "" {
		out["description"] = s.Description
	}
	if len(s.Properties) > 0 {
		props := make(map[string]any)
		for k, v := range s.Properties {
			props[k] = map[string]any{
				"type":        v.Type,
				"description": v.Description,
			}
		}
		out["properties"] = props
	}
	if len(s.Required) > 0 {
		out["required"] = s.Required
	}
	return out
}

// requestToolApproval returns (approved, abort). When abort is true, the caller should cancel and return.
func (l *RuntimeLoop) requestToolApproval(ctx context.Context, out chan<- Event, name, input, toolCallID string) (approved bool, abort bool) {
	tool, ok := l.toolRegistry.Get(name)
	if !ok {
		return true, false // executeTool will handle "not found"
	}
	meta := tools.SkillInfo(tool)
	if meta.Permission == tools.PermissionReadOnly && !meta.RequiresApproval {
		return true, false
	}

	if l.policy.InteractiveApproval {
		respChan := make(chan tools.ApprovalResult, 1)
		role := RoleFromTool(name)
		if !emit(ctx, out, Event{
			Kind:                 EventToolApprovalNeeded,
			ToolName:             name,
			ToolInput:            input,
			ToolCallID:           toolCallID,
			Role:                 role,
			Permission:           string(meta.Permission),
			ApprovalResponseChan: respChan,
		}) {
			return false, true
		}
		select {
		case <-ctx.Done():
			return false, true
		case result := <-respChan:
			return result.Approved, false
		}
	}

	req := tools.ApprovalRequest{ToolName: name, Input: input, Permission: meta.Permission}
	result, err := l.approver.RequestApproval(ctx, req)
	if err != nil {
		if ctx.Err() != nil {
			return false, true
		}
		return false, false
	}
	return result.Approved, false
}

func formatToolHistory(result providers.ToolResult) string {
	if result.Error != "" {
		return fmt.Sprintf("%s error: %s", result.Name, result.Error)
	}
	return fmt.Sprintf("%s output: %s", result.Name, result.Output)
}

func emit(ctx context.Context, out chan<- Event, event Event) bool {
	select {
	case <-ctx.Done():
		return false
	case out <- event:
		return true
	}
}
