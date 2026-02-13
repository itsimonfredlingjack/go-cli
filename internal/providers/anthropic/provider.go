package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/codegentic/codegentic/internal/providers"
)

// Options controls Anthropic adapter initialization.
type Options struct {
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
}

// Provider is an Anthropic Messages API adapter with real HTTP streaming.
type Provider struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client

	mu             sync.Mutex
	lastToolBlocks []anthropicContentBlock
}

// NewProvider creates an Anthropic adapter provider.
func NewProvider(opts Options) *Provider {
	baseURL := strings.TrimSpace(opts.BaseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = defaultModel
	}
	client := opts.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &Provider{
		apiKey:     strings.TrimSpace(opts.APIKey),
		baseURL:    baseURL,
		model:      model,
		httpClient: client,
	}
}

// Name returns the provider identifier.
func (p *Provider) Name() string {
	return "anthropic"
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

// Stream performs HTTP SSE streaming against the Anthropic Messages API.
func (p *Provider) Stream(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return nil, providers.MarkPermanent(fmt.Errorf("%w: missing Anthropic API key", providers.ErrAuth))
	}

	p.mu.Lock()
	toolBlocks := p.lastToolBlocks
	if len(req.ToolResults) > 0 {
		p.lastToolBlocks = nil
	}
	p.mu.Unlock()

	apiReq, err := buildMessagesRequest(req, p.model, toolBlocks, req.ToolResults)
	if err != nil {
		return nil, providers.MarkPermanent(err)
	}

	endpoint, err := buildEndpoint(p.baseURL)
	if err != nil {
		return nil, providers.MarkPermanent(fmt.Errorf("invalid Anthropic base URL: %w", err))
	}

	payload, err := json.Marshal(apiReq)
	if err != nil {
		return nil, providers.MarkPermanent(fmt.Errorf("encode Anthropic request: %w", err))
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, providers.MarkPermanent(fmt.Errorf("build Anthropic request: %w", err))
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", defaultVersion)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, providers.MarkTransient(fmt.Errorf("Anthropic request failed: %w", err))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, classifyHTTPError(resp.StatusCode, resp.Header.Get("retry-after"), resp.Body)
	}

	out := make(chan providers.StreamEvent)
	go p.streamLoop(ctx, resp.Body, out, req)
	return providers.EnforceStreamContract(ctx, out), nil
}

func (p *Provider) streamLoop(ctx context.Context, body io.ReadCloser, out chan<- providers.StreamEvent, req providers.Request) {
	defer close(out)
	defer body.Close()

	emit(ctx, out, providers.StreamEvent{Kind: providers.EventThinking, Text: "Thinking..."})

	accumulators := make(map[int]*accumulatedToolUse)
	var currentBlocks []anthropicContentBlock
	sawTerminal := false

	for sse := range parseAnthropicSSE(ctx, body) {
		if ctx.Err() != nil {
			return
		}

		eventType := sse.EventType
		data := sse.Data

		if strings.TrimSpace(data) == "" {
			continue
		}

		if eventType == "error" {
			var errEv errorEvent
			if parseEventData(data, &errEv) == nil && errEv.Error.Message != "" {
				emit(ctx, out, providers.StreamEvent{Kind: providers.EventError, Text: errEv.Error.Message})
			} else {
				emit(ctx, out, providers.StreamEvent{Kind: providers.EventError, Text: data})
			}
			sawTerminal = true
			return
		}

		switch eventType {
		case "message_start":
			currentBlocks = nil
			accumulators = make(map[int]*accumulatedToolUse)

		case "content_block_start":
			var ev contentBlockStartEvent
			if err := parseEventData(data, &ev); err != nil {
				continue
			}
			blk := ev.ContentBlock
			switch blk.Type {
			case "text":
				currentBlocks = append(currentBlocks, anthropicContentBlock{Type: "text", Text: blk.Text})
			case "tool_use":
				acc := &accumulatedToolUse{ID: blk.ID, Name: blk.Name}
				accumulators[ev.Index] = acc
				currentBlocks = append(currentBlocks, anthropicContentBlock{
					Type:  "tool_use",
					ID:    blk.ID,
					Name:  blk.Name,
					Input: map[string]interface{}{},
				})
			case "thinking":
				currentBlocks = append(currentBlocks, anthropicContentBlock{Type: "thinking", Text: blk.Text})
			}

		case "content_block_delta":
			var ev contentBlockDeltaEvent
			if err := parseEventData(data, &ev); err != nil {
				continue
			}
			d := ev.Delta
			switch d.Type {
			case "text_delta":
				if d.Text != "" {
					emit(ctx, out, providers.StreamEvent{Kind: providers.EventTextChunk, Text: d.Text})
				}
				if ev.Index < len(currentBlocks) && currentBlocks[ev.Index].Type == "text" {
					currentBlocks[ev.Index].Text += d.Text
				}
			case "input_json_delta":
				if acc := accumulators[ev.Index]; acc != nil {
					acc.Input += d.PartialJSON
				}
			case "thinking_delta":
				if d.Thinking != "" {
					emit(ctx, out, providers.StreamEvent{Kind: providers.EventThinking, Text: d.Thinking})
				}
			}

		case "content_block_stop":
			var ev contentBlockStopEvent
			if err := parseEventData(data, &ev); err != nil {
				continue
			}
			if acc := accumulators[ev.Index]; acc != nil {
				toolInput := acc.Input
				var inputMap map[string]interface{}
				if json.Unmarshal([]byte(acc.Input), &inputMap) == nil {
					if b, e := json.Marshal(inputMap); e == nil {
						toolInput = string(b)
					}
				}
				if toolInput == "" {
					toolInput = "{}"
				}
				if ev.Index < len(currentBlocks) {
					if inputMap == nil {
						inputMap = map[string]interface{}{}
					}
					currentBlocks[ev.Index].Input = inputMap
				}
				emit(ctx, out, providers.StreamEvent{
					Kind:      providers.EventToolCallStart,
					ToolName:  acc.Name,
					ToolInput: toolInput,
					Text:      acc.Name,
				})
			}

		case "message_delta":
			var ev messageDeltaEvent
			if err := parseEventData(data, &ev); err != nil {
				continue
			}
			if ev.Delta.StopReason != nil && *ev.Delta.StopReason == "tool_use" {
				p.mu.Lock()
				p.lastToolBlocks = make([]anthropicContentBlock, len(currentBlocks))
				copy(p.lastToolBlocks, currentBlocks)
				p.mu.Unlock()
			}

		case "message_stop":
			emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			sawTerminal = true
			return
		}
	}

	if !sawTerminal && ctx.Err() == nil {
		emit(ctx, out, providers.StreamEvent{Kind: providers.EventError, Text: "Anthropic stream ended before completion"})
	}
}

func emit(ctx context.Context, out chan<- providers.StreamEvent, event providers.StreamEvent) bool {
	select {
	case <-ctx.Done():
		return false
	case out <- event:
		return true
	}
}

func classifyHTTPError(status int, retryAfter string, body io.Reader) error {
	message := readErrorMessage(body)
	if message == "" {
		message = http.StatusText(status)
	}
	prefix := fmt.Sprintf("Anthropic API error (%d): %s", status, message)
	if status == http.StatusTooManyRequests && retryAfter != "" {
		prefix = fmt.Sprintf("%s (retry-after: %s)", prefix, strings.TrimSpace(retryAfter))
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return providers.MarkAuth(errors.New(prefix))
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
		return providers.MarkPermanent(errors.New(prefix))
	case http.StatusTooManyRequests:
		return providers.MarkRateLimited(errors.New(prefix))
	case 529:
		return providers.MarkTransient(errors.New(prefix))
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable:
		return providers.MarkTransient(errors.New(prefix))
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
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Message != "" {
		return envelope.Error.Message
	}
	return strings.TrimSpace(string(raw))
}
