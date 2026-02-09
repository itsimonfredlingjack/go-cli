package openai

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
)

type sseParser struct {
	reader *bufio.Reader
}

func newSSEParser(r io.Reader) *sseParser {
	return &sseParser{reader: bufio.NewReader(r)}
}

func (p *sseParser) nextEventData(ctx context.Context) (string, error) {
	dataLines := make([]string, 0, 2)

	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}

		line, err := p.reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}

		if err == io.EOF && len(line) == 0 {
			if len(dataLines) > 0 {
				return strings.Join(dataLines, "\n"), nil
			}
			return "", io.EOF
		}

		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			if len(dataLines) > 0 {
				return strings.Join(dataLines, "\n"), nil
			}
			if err == io.EOF {
				return "", io.EOF
			}
			continue
		}

		if strings.HasPrefix(trimmed, ":") {
			if err == io.EOF {
				return "", io.EOF
			}
			continue
		}

		if strings.HasPrefix(trimmed, "data:") {
			value := strings.TrimPrefix(trimmed, "data:")
			if strings.HasPrefix(value, " ") {
				value = value[1:]
			}
			dataLines = append(dataLines, value)
		}

		if err == io.EOF {
			if len(dataLines) > 0 {
				return strings.Join(dataLines, "\n"), nil
			}
			return "", io.EOF
		}
	}
}

func parseSSEStream(ctx context.Context, r io.Reader, onData func(string) error) error {
	parser := newSSEParser(r)

	for {
		payload, err := parser.nextEventData(ctx)
		if err != nil {
			if err == io.EOF {
				return io.EOF
			}
			return err
		}

		if strings.TrimSpace(payload) == "" {
			continue
		}
		if err := onData(payload); err != nil {
			return err
		}
	}
}

func parseDataLine(line string) (string, error) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "data:") {
		return "", fmt.Errorf("invalid data line")
	}
	value := strings.TrimPrefix(line, "data:")
	if strings.HasPrefix(value, " ") {
		value = value[1:]
	}
	return value, nil
}
