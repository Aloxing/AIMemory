// Package redact removes provider reasoning content from JSON structures for
// clients that do not hold the reasoning:read permission. It is a defensive,
// structural filter: known reasoning fields, reasoning content-block types,
// reasoning items, and reasoning stream events are removed recursively.
package redact

import "strings"

var restrictedKeys = map[string]bool{
	"reasoning_content": true,
	"reasoning":         true,
	"thinking":          true,
	"reasoning_text":    true,
	"summary_text":      true,
	"encrypted_content": true,
	"redacted_thinking": true,
	"reasoning_details": true,
	"reasoning_summary": true,
}

var restrictedTypes = map[string]bool{
	"reasoning":         true,
	"reasoning_summary": true,
	"reasoning_text":    true,
	"summary_text":      true,
	"thinking":          true,
	"redacted_thinking": true,
	"reasoning_delta":   true,
}

// Value returns a sanitized deep copy of v. Structs should be converted to
// generic JSON values (map[string]any / []any) before calling.
func Value(v any) any {
	switch t := v.(type) {
	case map[string]any:
		if strings.EqualFold(str(t["canonical_event_type"]), "reasoning_delta") {
			return nil
		}
		if prov := strings.ToLower(str(t["provider_event_type"])); strings.Contains(prov, "reasoning") || strings.Contains(prov, "thinking") {
			return nil
		}
		for _, key := range []string{"type", "item_type", "provider_type"} {
			if restrictedTypes[strings.ToLower(str(t[key]))] && (key != "provider_type" || shouldDropProviderType(t)) {
				return nil
			}
		}
		out := make(map[string]any, len(t))
		for k, vv := range t {
			if restrictedKeys[k] {
				continue
			}
			// Do not descend into opaque provider blobs that are themselves
			// reasoning state.
			if k == "raw_payload" || k == "metadata" {
				if cleaned, ok := cleanNested(vv); ok {
					out[k] = cleaned
				}
				continue
			}
			cleaned := Value(vv)
			if cleaned == nil {
				// Preserve explicit JSON null values, but drop values that were
				// removed because they were reasoning containers.
				if vv == nil {
					out[k] = nil
				}
				continue
			}
			if vv == nil {
				out[k] = nil
				continue
			}
			out[k] = cleaned
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for _, item := range t {
			cleaned := Value(item)
			if cleaned == nil && item != nil {
				continue
			}
			out = append(out, cleaned)
		}
		return out
	default:
		return v
	}
}

// cleanNested sanitizes nested JSON stored as strings or objects. It returns
// false when the whole value should be dropped.
func cleanNested(v any) (any, bool) {
	if v == nil {
		return nil, true
	}
	cleaned := Value(v)
	if cleaned == nil && v != nil {
		return nil, false
	}
	return cleaned, true
}

// shouldDropProviderType keeps provider_type labels that are merely metadata
// on non-reasoning parts. A provider_type of "reasoning" on a custom part still
// indicates reasoning data and is removed.
func shouldDropProviderType(m map[string]any) bool {
	if typ := str(m["type"]); typ != "" {
		return false
	}
	return true
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
