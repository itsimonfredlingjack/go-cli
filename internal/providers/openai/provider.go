package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/codegentic/codegentic/internal/providers"
)

const defaultBaseURL = "https://api.openai.com"

// Options controls OpenAI adapter initialization.
type Options struct {
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
}

// Provider sends OpenAI chat completions via HTTP streaming (SSE).
type Provider struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client
}

// NewProvider creates an OpenAI adapter provider.
func NewProvider(opts Options) *Provider {
	baseURL := strings.TrimSpace(opts.BaseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	client := opts.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	return &Provider{
		apiKey:     strings.TrimSpace(opts.APIKey),
		baseURL:    baseURL,
		model:      strings.TrimSpace(opts.Model),
		httpClient: client,
	}
}

// Name returns the provider identifier.
func (p *Provider) Name() string {
	return "openai"
}

// Complete aggregates streaming chunks into one response.
func (p *Provider) Complete(ctx context.Context, req providers.Request) (providers.Response, error) {
	stream, err := p.Stream(ctx, req)
	if err != nil {
		return providers.Response{}, err
	}

	var out strings.Builder
	for event := range stream {
		switch event.Kind {
		case providers.EventTextChunk:
			out.WriteString(event.Text)
		case providers.EventError:
			return providers.Response{}, errors.New(event.Text)
		}
	}

	return providers.Response{Content: out.String()}, nil
}

// Stream opens a streaming OpenAI chat completion and maps SSE chunks into provider events.
func (p *Provider) Stream(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return nil, providers.MarkAuth(fmt.Errorf("missing OpenAI API key"))
	}

	openAIReq, err := buildChatCompletionsRequest(req, p.model)
	if err != nil {
		return nil, providers.MarkPermanent(err)
	}

	endpoint, err := buildEndpoint(p.baseURL)
	if err != nil {
		return nil, providers.MarkPermanent(fmt.Errorf("invalid OpenAI base URL: %w", err))
	}

	payload, err := json.Marshal(openAIReq)
	if err != nil {
		return nil, providers.MarkPermanent(fmt.Errorf("encode OpenAI request: %w", err))
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, providers.MarkPermanent(fmt.Errorf("build OpenAI request: %w", err))
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, providers.MarkTransient(fmt.Errorf("OpenAI request failed: %w", err))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, classifyHTTPError(resp.StatusCode, resp.Header.Get("Retry-After"), resp.Body)
	}

	out := make(chan providers.StreamEvent)
	go p.streamLoop(ctx, resp.Body, out)
	return providers.EnforceStreamContract(ctx, out), nil
}

func (p *Provider) streamLoop(ctx context.Context, body io.ReadCloser, out chan<- providers.StreamEvent) {
	defer close(out)
	defer body.Close()

	emit(ctx, out, providers.StreamEvent{Kind: providers.EventThinking, Text: "Thinking..."})

	accumulators := map[int]*toolCallAccumulator{}
	sawTerminal := false

	err := parseSSEStream(ctx, body, func(payload string) error {
		if payload == "[DONE]" {
			flushToolCalls(ctx, out, accumulators)
			emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			sawTerminal = true
			return io.EOF
		}

		var chunk streamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return fmt.Errorf("decode OpenAI SSE payload: %w", err)
		}

		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				emit(ctx, out, providers.StreamEvent{Kind: providers.EventTextChunk, Text: choice.Delta.Content})
			}

			for _, call := range choice.Delta.ToolCalls {
				acc := accumulators[call.Index]
				if acc == nil {
					acc = &toolCallAccumulator{Index: call.Index}
					accumulators[call.Index] = acc
				}
				if strings.TrimSpace(call.ID) != "" {
					acc.ID = call.ID
				}
				if strings.TrimSpace(call.Function.Name) != "" {
					acc.Name = call.Function.Name
				}
				if call.Function.Arguments != "" {
					_, _ = acc.Input.WriteString(call.Function.Arguments)
				}
			}

			if choice.FinishReason != nil {
				switch strings.TrimSpace(*choice.FinishReason) {
				case "tool_calls":
					flushToolCalls(ctx, out, accumulators)
					emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
					sawTerminal = true
					return io.EOF
				case "stop":
					flushToolCalls(ctx, out, accumulators)
					emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
					sawTerminal = true
					return io.EOF
				}
			}
		}

		return nil
	})

	if errors.Is(err, io.EOF) {
		if sawTerminal || ctx.Err() != nil {
			return
		}
		emit(ctx, out, providers.StreamEvent{Kind: providers.EventError, Text: "OpenAI stream ended before completion"})
		return
	}
	if err == nil || ctx.Err() != nil {
		return
	}

	emit(ctx, out, providers.StreamEvent{Kind: providers.EventError, Text: err.Error()})
}

func emit(ctx context.Context, out chan<- providers.StreamEvent, event providers.StreamEvent) bool {
	select {
	case <-ctx.Done():
		return false
	case out <- event:
		return true
	}
}

func flushToolCalls(ctx context.Context, out chan<- providers.StreamEvent, accumulators map[int]*toolCallAccumulator) {
	if len(accumulators) == 0 {
		return
	}

	indexes := make([]int, 0, len(accumulators))
	for index := range accumulators {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)

	for _, index := range indexes {
		acc := accumulators[index]
		if acc == nil {
			continue
		}

		toolName := strings.TrimSpace(acc.Name)
		if toolName == "" {
			toolName = "tool_call"
		}
		toolInput := strings.TrimSpace(acc.Input.String())
		if toolInput == "" {
			toolInput = "{}"
		}

		emit(ctx, out, providers.StreamEvent{
			Kind:      providers.EventToolCallStart,
			ToolName:  toolName,
			ToolInput: toolInput,
		})
	}

	for index := range accumulators {
		delete(accumulators, index)
	}
}

func buildEndpoint(baseURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("base URL must include scheme and host")
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/chat/completions"
	return parsed.String(), nil
}

func classifyHTTPError(status int, retryAfter string, body io.Reader) error {
	message := readErrorMessage(body)
	if message == "" {
		message = http.StatusText(status)
	}

	prefix := fmt.Sprintf("OpenAI API error (%d): %s", status, message)
	if status == http.StatusTooManyRequests {
		if parsedRetry := strings.TrimSpace(retryAfter); parsedRetry != "" {
			if seconds, ok := parseRetryAfterSeconds(parsedRetry); ok {
				prefix = fmt.Sprintf("%s (retry-after: %ds)", prefix, seconds)
			} else {
				prefix = fmt.Sprintf("%s (retry-after: %s)", prefix, parsedRetry)
			}
		}
	}

	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return providers.MarkAuth(errors.New(prefix))
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
		return providers.MarkPermanent(errors.New(prefix))
	case http.StatusTooManyRequests:
		return providers.MarkRateLimited(errors.New(prefix))
	case http.StatusInternalServerError:
		return providers.MarkTransient(errors.New(prefix))
	case http.StatusBadGateway, http.StatusServiceUnavailable:
		return providers.MarkUnavailable(errors.New(prefix))
	case http.StatusGatewayTimeout:
		return providers.MarkTimeout(errors.New(prefix))
	default:
		if status >= 500 {
			return providers.MarkTransient(errors.New(prefix))
		}
		return providers.MarkPermanent(errors.New(prefix))
	}
}

func readErrorMessage(body io.Reader) string {
	if body == nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		return ""
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}

	var envelope openAIErrorEnvelope
	if err := json.Unmarshal(raw, &envelope); err == nil {
		if strings.TrimSpace(envelope.Error.Message) != "" {
			return strings.TrimSpace(envelope.Error.Message)
		}
	}
	return trimmed
}

func parseRetryAfterSeconds(value string) (int, bool) {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds < 0 {
		return 0, false
	}
	return seconds, true
}
