package tools

// ParameterSchema represents a JSON Schema for tool input parameters.
// Used by providers (OpenAI, Anthropic) for structured tool calling.
// See https://json-schema.org and provider-specific docs.
type ParameterSchema struct {
	Type        string                 `json:"type,omitempty"`
	Description string                 `json:"description,omitempty"`
	Properties  map[string]SchemaField `json:"properties,omitempty"`
	Required    []string               `json:"required,omitempty"`
}

// SchemaField describes one parameter property.
type SchemaField struct {
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
}

// SchemaTool extends Tool with an explicit input parameter schema.
// When implemented, providers use this for robust structured tool calling.
type SchemaTool interface {
	Tool
	InputSchema() ParameterSchema
}

// SchemaFor returns the parameter schema for a tool.
func SchemaFor(tool Tool) ParameterSchema {
	if st, ok := tool.(SchemaTool); ok {
		return st.InputSchema()
	}
	return ParameterSchema{
		Type:       "object",
		Properties: map[string]SchemaField{},
	}
}
