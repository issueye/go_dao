package mcp

// JSON-schema builders for tool input definitions.

func SchemaObject(required []string, properties map[string]any) map[string]any {
	s := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func PropString(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func PropStringEnum(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

func PropInt(description string, minimum, maximum int) map[string]any {
	return map[string]any{"type": "integer", "description": description, "minimum": minimum, "maximum": maximum}
}

func PropBool(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func PropStringArray(description string) map[string]any {
	return map[string]any{"type": "array", "description": description, "items": map[string]any{"type": "string"}}
}

func PropIntArray(description string) map[string]any {
	return map[string]any{"type": "array", "description": description, "items": map[string]any{"type": "integer"}}
}

func ReadOnlyAnnotations() *ToolAnnotations {
	return &ToolAnnotations{ReadOnlyHint: true}
}
