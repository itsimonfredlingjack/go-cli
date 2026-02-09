package providers

import "context"

// EnforceStreamContract normalizes provider streams so consumers observe at most
// one terminal event (EventDone or EventError) followed by channel close.
func EnforceStreamContract(ctx context.Context, in <-chan StreamEvent) <-chan StreamEvent {
	out := make(chan StreamEvent)

	go func() {
		defer close(out)

		if in == nil {
			emitStreamEvent(ctx, out, StreamEvent{Kind: EventError, Text: "provider stream is nil"})
			return
		}

		terminalSeen := false
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-in:
				if !ok {
					if ctx.Err() != nil {
						return
					}
					if !terminalSeen {
						emitStreamEvent(ctx, out, StreamEvent{Kind: EventDone})
					}
					return
				}

				switch event.Kind {
				case EventDone, EventError:
					if !terminalSeen {
						terminalSeen = true
						emitStreamEvent(ctx, out, event)
					}
					return
				default:
					if terminalSeen {
						continue
					}
					if !emitStreamEvent(ctx, out, event) {
						return
					}
				}
			}
		}
	}()

	return out
}

func emitStreamEvent(ctx context.Context, out chan<- StreamEvent, event StreamEvent) bool {
	select {
	case <-ctx.Done():
		return false
	case out <- event:
		return true
	}
}
