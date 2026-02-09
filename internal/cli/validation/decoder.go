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
		return out, fmt.Errorf("decode input: %w", err)
	}

	if err := decoder.validator.Struct(out); err != nil {
		if fieldErrors, ok := err.(validator.ValidationErrors); ok {
			return out, fmt.Errorf("validation failed: %s", formatValidationErrors(fieldErrors))
		}
		return out, fmt.Errorf("validation failed: %w", err)
	}

	return out, nil
}

func formatValidationErrors(fieldErrors validator.ValidationErrors) string {
	parts := make([]string, 0, len(fieldErrors))
	for _, fieldErr := range fieldErrors {
		name := strings.ToLower(fieldErr.Field())
		tag := fieldErr.Tag()
		parts = append(parts, fmt.Sprintf("%s(%s)", name, tag))
	}
	return strings.Join(parts, ", ")
}
