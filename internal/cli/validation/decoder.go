package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
)

// Decoder decodes raw JSON maps into typed contracts and validates them.
type Decoder struct {
	validator *validator.Validate
}

// NewDecoder constructs a decoder with project-specific validators.
func NewDecoder() *Decoder {
	v := validator.New()
	_ = v.RegisterValidation("duration_gt_zero", func(fl validator.FieldLevel) bool {
		value := strings.TrimSpace(fl.Field().String())
		if value == "" {
			return true
		}

		d, err := time.ParseDuration(value)
		if err != nil {
			return false
		}
		return d > 0
	})

	return &Decoder{validator: v}
}

// DecodeAndValidate converts a raw map to a strongly typed contract and validates it.
func DecodeAndValidate[T any](decoder *Decoder, raw map[string]any) (T, error) {
	var out T

	payload, err := json.Marshal(raw)
	if err != nil {
		return out, fmt.Errorf("encode input: %w", err)
	}

	jsonDecoder := json.NewDecoder(bytes.NewReader(payload))
	jsonDecoder.DisallowUnknownFields()
	if err := jsonDecoder.Decode(&out); err != nil {
		return out, &DecodeError{Message: "decode input", Err: err}
	}

	if err := decoder.validator.Struct(out); err != nil {
		if fieldErrors, ok := err.(validator.ValidationErrors); ok {
			msg := formatValidationErrors(fieldErrors)
			return out, &ValidationError{Message: msg}
		}
		return out, &ValidationError{Message: "Validation failed.\nSee: codegentic --help"}
	}

	return out, nil
}

func formatValidationErrors(fieldErrors validator.ValidationErrors) string {
	var b strings.Builder
	for i, fieldErr := range fieldErrors {
		if i > 0 {
			b.WriteString("\n\n")
		}
		field := fieldErr.Field()
		tag := fieldErr.Tag()
		key := field + "," + tag

		if hint, ok := TagHints[key]; ok {
			b.WriteString(fmt.Sprintf("Invalid value for %s: %s.", hint.Flag, hint.Format))
			if hint.Example != "" {
				b.WriteString("\nExample: ")
				b.WriteString(hint.Example)
			}
			if hint.HelpRef != "" {
				b.WriteString("\nSee: ")
				b.WriteString(hint.HelpRef)
			}
		} else if flag, ok := FieldFlag[field]; ok {
			b.WriteString(fmt.Sprintf("Invalid value for %s: %s.", flag, tagToMessage(tag)))
			b.WriteString("\nSee: codegentic --help")
		} else {
			name := strings.ToLower(field)
			b.WriteString(fmt.Sprintf("Invalid %s: %s.", name, tagToMessage(tag)))
			b.WriteString("\nSee: codegentic --help")
		}
	}
	return b.String()
}

// ValidationError indicates validation failure; implements usage.UsageError.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func (e *ValidationError) UsageError() {}

// DecodeError indicates JSON/decode failure; implements usage.UsageError.
type DecodeError struct {
	Message string
	Err     error
}

func (e *DecodeError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *DecodeError) Unwrap() error { return e.Err }

func (e *DecodeError) UsageError() {}

func tagToMessage(tag string) string {
	switch tag {
	case "duration_gt_zero":
		return "use Go duration format, e.g. 5s, 1m"
	case "oneof":
		return "value must match one of the allowed options"
	case "max":
		return "value exceeds maximum length"
	default:
		return tag
	}
}
