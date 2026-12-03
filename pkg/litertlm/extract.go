package litertlm

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// extractJSONForType extracts a JSON value matching t from a model's free-form
// response. Structs/maps extract a {...} object, slices/arrays extract a [...]
// array, and scalar primitives extract the appropriate JSON scalar literal.
func extractJSONForType(text string, t reflect.Type) (string, error) {
	if isScalarType(t) {
		return extractJSONScalar(text, t)
	}
	return extractJSON(text, isArrayType(t))
}

func extractJSONScalar(text string, t reflect.Type) (string, error) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	text = stripCodeFences(strings.TrimSpace(text))
	if text == "" {
		return "", fmt.Errorf("empty response for scalar type %s", t)
	}

	if t == timeType || isByteSliceType(t) || t.Kind() == reflect.String {
		if text[0] == '"' {
			if tok, ok := scanJSONStringToken(text); ok {
				return tok, nil
			}
		}
		raw, err := json.Marshal(text)
		if err != nil {
			return "", fmt.Errorf("marshal string scalar: %w", err)
		}
		return string(raw), nil
	}

	switch t.Kind() {
	case reflect.Bool:
		fields := strings.Fields(text)
		if len(fields) > 0 {
			tok := strings.ToLower(strings.Trim(fields[0], "\"'`.,!;"))
			if tok == "true" || tok == "false" {
				return tok, nil
			}
		}
		return "", fmt.Errorf("no JSON boolean found in response")

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		if tok, ok := scanJSONNumberToken(text); ok {
			return tok, nil
		}
		return "", fmt.Errorf("no JSON number found in response")

	default:
		return "", fmt.Errorf("unsupported scalar type %s", t)
	}
}

func scanJSONStringToken(s string) (string, bool) {
	if len(s) < 2 || s[0] != '"' {
		return "", false
	}
	escape := false
	for i := 1; i < len(s); i++ {
		c := s[i]
		if escape {
			escape = false
			continue
		}
		switch c {
		case '\\':
			escape = true
		case '"':
			cand := s[:i+1]
			if json.Valid([]byte(cand)) {
				return cand, true
			}
			return "", false
		}
	}
	return "", false
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func scanJSONNumberToken(s string) (string, bool) {
	for i := range len(s) {
		pos := i
		if s[pos] == '-' {
			pos++
		}
		if pos >= len(s) || !isASCIIDigit(s[pos]) {
			continue
		}
		if s[pos] == '0' {
			pos++
			if pos < len(s) && isASCIIDigit(s[pos]) {
				continue
			}
		} else {
			for pos < len(s) && isASCIIDigit(s[pos]) {
				pos++
			}
		}
		if pos+1 < len(s) && s[pos] == '.' && isASCIIDigit(s[pos+1]) {
			pos++
			for pos < len(s) && isASCIIDigit(s[pos]) {
				pos++
			}
		}
		if pos < len(s) && (s[pos] == 'e' || s[pos] == 'E') {
			expPos := pos + 1
			if expPos < len(s) && (s[expPos] == '+' || s[expPos] == '-') {
				expPos++
			}
			if expPos < len(s) && isASCIIDigit(s[expPos]) {
				pos = expPos
				for pos < len(s) && isASCIIDigit(s[pos]) {
					pos++
				}
			}
		}
		cand := s[i:pos]
		if json.Valid([]byte(cand)) {
			if _, err := strconv.ParseFloat(cand, 64); err == nil {
				return cand, true
			}
		}
	}
	return "", false
}

// extractJSON pulls a JSON object or array out of a model's free-form
// response. Tolerates markdown code fences (```json...```), prose
// preambles ("Sure, here it is: {...}"), and trailing commentary.
// Returns the substring containing exactly one balanced top-level
// {...} or [...] (whichever wantArray asks for), ready for
// json.Unmarshal.
//
// The first balanced match wins; subsequent objects in the text are
// ignored. That matches the typical "model returns one block then
// chats about it" failure mode.
func extractJSON(text string, wantArray bool) (string, error) {
	text = stripCodeFences(strings.TrimSpace(text))

	open, closing := byte('{'), byte('}')
	if wantArray {
		open, closing = '[', ']'
	}

	start := strings.IndexByte(text, open)
	if start < 0 {
		return "", fmt.Errorf("no %c found in response", open)
	}

	// Walk the bytes tracking depth and respecting string literals so
	// braces inside strings (`{"msg":"oh {hi"}`) don't fool the counter.
	depth := 0
	inStr := false
	escape := false
	for i := start; i < len(text); i++ {
		c := text[i]
		if escape {
			escape = false
			continue
		}
		if inStr {
			switch c {
			case '\\':
				escape = true
			case '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case open:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return text[start : i+1], nil
			}
		}
	}
	return "", fmt.Errorf("unbalanced %c...%c in response", open, closing)
}

// stripCodeFences removes a leading ```...``` or ```lang...``` wrapper
// when present. Strips the opening fence line when text starts with ```
// and truncates at the last closing fence line (`\n```...`) if present,
// so ``` sequences inside JSON string values are preserved when unclosed.
func stripCodeFences(text string) string {
	if !strings.HasPrefix(text, "```") {
		return text
	}
	_, inner, ok := strings.Cut(text, "\n")
	if !ok {
		return text
	}
	if strings.HasPrefix(inner, "```") {
		return ""
	}
	if i := strings.LastIndex(inner, "\n```"); i >= 0 {
		inner = inner[:i]
	}
	return strings.TrimSpace(inner)
}
