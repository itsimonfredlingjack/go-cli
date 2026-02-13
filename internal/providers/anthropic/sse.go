package anthropic

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
)

// sseEvent holds one SSE event (event type + data payload).
type sseEvent struct {
	EventType string
	Data      string
}

// parseAnthropicSSE reads the SSE stream and yields (eventType, data) pairs.
func parseAnthropicSSE(ctx context.Context, r io.Reader) <-chan sseEvent {
	ch := make(chan sseEvent)
	reader := bufio.NewReader(r)

	go func() {
		defer close(ch)
		var currentEvent, currentData strings.Builder

		for {
			if ctx.Err() != nil {
				return
			}

			line, err := reader.ReadString('\n')
			trimmed := strings.TrimRight(line, "\r\n")

			if trimmed == "" {
				if currentData.Len() > 0 {
					ev := sseEvent{
						EventType: strings.TrimSpace(currentEvent.String()),
						Data:      strings.TrimSpace(currentData.String()),
					}
					select {
					case ch <- ev:
					case <-ctx.Done():
						return
					}
					currentEvent.Reset()
					currentData.Reset()
				}
				if err == io.EOF {
					return
				}
				continue
			}

			if strings.HasPrefix(trimmed, "event:") {
				currentEvent.Reset()
				currentEvent.WriteString(strings.TrimSpace(strings.TrimPrefix(trimmed, "event:")))
			} else if strings.HasPrefix(trimmed, "data:") {
				value := strings.TrimPrefix(trimmed, "data:")
				if strings.HasPrefix(value, " ") {
					value = value[1:]
				}
				currentData.Reset()
				currentData.WriteString(value)
			}

			if err == io.EOF {
				if currentData.Len() > 0 {
					select {
					case ch <- sseEvent{
						EventType: strings.TrimSpace(currentEvent.String()),
						Data:      strings.TrimSpace(currentData.String()),
					}:
					case <-ctx.Done():
					}
				}
				return
			}
		}
	}()

	return ch
}

func parseEventData(data string, v interface{}) error {
	return json.Unmarshal([]byte(data), v)
}
