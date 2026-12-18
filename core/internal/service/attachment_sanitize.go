package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const longBase64Threshold = 2048

// stripAttachmentData removes inline media binaries (data URLs and base64
// fields) from a JSON document before it is persisted. It is used for
// model-proxy recordings: the request forwarded upstream is untouched, while
// the local history keeps the text structure and token usage without the
// attachment payloads.
func stripAttachmentData(data []byte) ([]byte, bool, error) {
	if !mayContainAttachmentData(data) {
		return data, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, false, err
	}
	cleaned, changed := stripAttachmentValue(value, "")
	if !changed {
		return data, false, nil
	}
	out, err := json.Marshal(cleaned)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

func mayContainAttachmentData(data []byte) bool {
	tokens := []string{
		"data:", `"data"`, `"file_data"`, `"b64_json"`,
		`"image_base64"`, `"audio_base64"`, `"video_base64"`,
		`"input_audio"`, `"inlineData"`, `"inline_data"`,
		`"image_generation_call"`, `"media_type"`, `"mimeType"`,
		`base64`,
	}
	for _, token := range tokens {
		if bytes.Contains(data, []byte(token)) {
			return true
		}
	}
	return false
}

var attachmentContainerKeys = map[string]bool{
	"input_audio": true,
	"audio":       true,
	"inline_data": true,
	"inlinedata":  true,
	"image":       true,
	"file":        true,
	"input_file":  true,
	"document":    true,
	"video":       true,
}

func stripAttachmentValue(value any, parentKey string) (any, bool) {
	switch v := value.(type) {
	case map[string]any:
		objType := ""
		if t, ok := v["type"].(string); ok {
			objType = strings.ToLower(strings.TrimSpace(t))
		}
		mime := firstMimeField(v)
		mediaContext := objType == "base64" || isBinaryMIME(mime) || attachmentContainerKeys[strings.ToLower(parentKey)]
		changed := false
		for key, raw := range v {
			lowerKey := strings.ToLower(key)
			if str, ok := raw.(string); ok {
				if replacement, replaced := stripAttachmentString(str, lowerKey, objType, mediaContext); replaced {
					v[key] = replacement
					changed = true
				}
				continue
			}
			if replacement, replaced := stripAttachmentValue(raw, key); replaced {
				v[key] = replacement
				changed = true
			}
		}
		return v, changed
	case []any:
		changed := false
		for i := range v {
			if replacement, replaced := stripAttachmentValue(v[i], parentKey); replaced {
				v[i] = replacement
				changed = true
			}
		}
		return v, changed
	case string:
		replacement, changed := stripAttachmentString(v, strings.ToLower(parentKey), "", false)
		return replacement, changed
	default:
		return value, false
	}
}

func stripAttachmentString(s, key, objType string, mediaContext bool) (string, bool) {
	if s == "" || strings.HasPrefix(s, "[AIMemory attachment omitted:") {
		return s, false
	}
	changed := false
	if replaced, ok := replaceDataURLs(s); ok {
		s = replaced
		changed = true
	}
	if isAttachmentField(key, objType, mediaContext) && isBase64Like(s, 8) {
		return omittedAttachment(len(s)), true
	}
	if len(s) >= longBase64Threshold && isBase64Like(s, longBase64Threshold) {
		return omittedAttachment(len(s)), true
	}
	return s, changed
}

func isAttachmentField(key, objType string, mediaContext bool) bool {
	switch key {
	case "file_data", "b64_json", "image_base64", "audio_base64", "video_base64", "base64", "image_data", "audio_data", "video_data":
		return true
	case "result":
		return objType == "image_generation_call"
	case "data":
		return mediaContext
	}
	return false
}

func firstMimeField(object map[string]any) string {
	for _, key := range []string{"media_type", "mime_type", "mimeType", "content_type", "mime"} {
		if value, ok := object[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func isBinaryMIME(mime string) bool {
	lower := strings.ToLower(strings.TrimSpace(mime))
	return strings.HasPrefix(lower, "image/") ||
		strings.HasPrefix(lower, "audio/") ||
		strings.HasPrefix(lower, "video/") ||
		strings.HasPrefix(lower, "application/pdf") ||
		strings.HasPrefix(lower, "application/octet-stream")
}

func omittedAttachment(size int) string {
	return fmt.Sprintf("[AIMemory attachment omitted: %d chars]", size)
}

func isBase64Like(s string, minimum int) bool {
	count := 0
	for _, r := range s {
		switch {
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			continue
		case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '+' || r == '/' || r == '=':
			count++
		default:
			return false
		}
	}
	return count >= minimum
}

// replaceDataURLs replaces every data: URL found in a string with a short
// placeholder. Base64 data URL payloads are the usual shape of inline image,
// audio and file attachments.
func replaceDataURLs(s string) (string, bool) {
	var out strings.Builder
	changed := false
	pos := 0
	for {
		rel := indexFoldASCII(s, "data:", pos)
		if rel < 0 {
			break
		}
		start := rel
		if start > 0 && isASCIIWordByte(asciiLower(s[start-1])) {
			pos = start + 4
			continue
		}
		comma := strings.Index(s[start:], ",")
		if comma < 0 || comma > 512 {
			pos = start + 5
			continue
		}
		header := s[start+5 : start+comma]
		if !strings.Contains(header, "/") || strings.ContainsAny(header, " \t\r\n") {
			pos = start + 5
			continue
		}
		payloadStart := start + comma + 1
		end := payloadStart
		for end < len(s) {
			c := s[end]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '"' || c == '\'' || c == '<' || c == '>' || c == ')' || c == ']' || c == '}' {
				break
			}
			end++
		}
		if end == payloadStart {
			pos = start + 5
			continue
		}
		mime := header
		if i := strings.IndexByte(mime, ';'); i >= 0 {
			mime = mime[:i]
		}
		out.WriteString(s[pos:start])
		fmt.Fprintf(&out, "[AIMemory attachment omitted: %s, %d chars]", mime, end-payloadStart)
		changed = true
		pos = end
	}
	if !changed {
		return s, false
	}
	out.WriteString(s[pos:])
	return out.String(), true
}

func isASCIIWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func asciiLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func indexFoldASCII(s, needle string, from int) int {
	if from < 0 {
		from = 0
	}
	for i := from; i+len(needle) <= len(s); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if asciiLower(s[i+j]) != asciiLower(needle[j]) {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
