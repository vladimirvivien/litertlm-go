package litertlm

import (
	"reflect"
	"testing"
	"time"
)

func TestExtractJSON_Object(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"pure object", `{"a":1}`, `{"a":1}`},
		{"trimmed whitespace", "   {\"a\":1}\n", `{"a":1}`},
		{"fenced json", "```json\n{\"a\":1}\n```", `{"a":1}`},
		{"fenced no lang", "```\n{\"a\":1}\n```", `{"a":1}`},
		{"preamble", `Sure: {"a":1}`, `{"a":1}`},
		{"trailing prose", `{"a":1} - that's the answer!`, `{"a":1}`},
		{"preamble and trailing", `Here you go: {"a":1}. Hope that helps!`, `{"a":1}`},
		{"nested", `{"a":{"b":1}}`, `{"a":{"b":1}}`},
		{"string with brace", `{"msg":"oh {hi"}`, `{"msg":"oh {hi"}`},
		{"string with escaped quote", `{"msg":"a \"b\" c"}`, `{"msg":"a \"b\" c"}`},
		{"string with escaped close brace", `{"msg":"\"close: }"}`, `{"msg":"\"close: }"}`},
		{"first balanced wins", `{"a":1} then {"b":2}`, `{"a":1}`},
		{"multiline pretty", "{\n  \"a\": 1,\n  \"b\": 2\n}", "{\n  \"a\": 1,\n  \"b\": 2\n}"},
		{"empty object", `{}`, `{}`},
		{"deeply nested", `{"a":{"b":{"c":{"d":1}}}}`, `{"a":{"b":{"c":{"d":1}}}}`},
		{"multi-line preamble", "Sure, here is the recipe:\n\n{\"a\":1}", `{"a":1}`},
		{"markdown bold preamble", "**Result:**\n{\"a\":1}", `{"a":1}`},
		{"markdown bold around json", `**{"a":1}**`, `{"a":1}`},
		{"uppercase fence lang", "```JSON\n{\"a\":1}\n```", `{"a":1}`},
		{"fence with trailing prose", "```json\n{\"a\":1}\n```\n\nLet me know if you need more!", `{"a":1}`},
		{"whitespace inside fence", "```json\n   {\"a\":1}   \n```", `{"a":1}`},
		{"fence on single line", "```json {\"a\":1} ```", `{"a":1}`},
		{"unicode escape in string", `{"x":"é"}`, `{"x":"é"}`},
		{"emoji in string", `{"label":"🎯 target"}`, `{"label":"🎯 target"}`},
		{"second fence ignored", "```json\n{\"a\":1}\n```\n\nAnd: ```\n{\"b\":2}\n```", `{"a":1}`},
		{"key with brace literal", `{"open":"{","close":"}"}`, `{"open":"{","close":"}"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractJSON(tt.input, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got  = %q\nwant = %q", got, tt.want)
			}
		})
	}
}

func TestExtractJSON_Array(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"pure array", `[1,2,3]`, `[1,2,3]`},
		{"fenced array", "```json\n[1,2,3]\n```", `[1,2,3]`},
		{"array of objects", `[{"a":1},{"a":2}]`, `[{"a":1},{"a":2}]`},
		{"preamble + array", `Result: [1,2,3]`, `[1,2,3]`},
		{"empty array", `[]`, `[]`},
		{"nested arrays", `[[1,2],[3,4]]`, `[[1,2],[3,4]]`},
		{"array with bracket-in-string", `["[bracket]","plain"]`, `["[bracket]","plain"]`},
		{"first array wins", `[1,2] and [3,4]`, `[1,2]`},
		{"trailing newline after fenced array", "```json\n[1,2,3]\n```\n", `[1,2,3]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractJSON(tt.input, true)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got  = %q\nwant = %q", got, tt.want)
			}
		})
	}
}

func TestExtractJSON_Errors(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantArray bool
	}{
		{"no JSON object", `just words`, false},
		{"no JSON array", `just words`, true},
		{"unbalanced object", `{"a":1`, false},
		{"unbalanced array", `[1,2,3`, true},
		{"object when array wanted", `{"a":1}`, true},
		{"empty input", ``, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := extractJSON(tt.input, tt.wantArray)
			if err == nil {
				t.Errorf("expected error, got nil")
			}
		})
	}
}

func TestStripCodeFences(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"plain text", "plain text"},
		{"```json\n{}\n```", "{}"},
		{"```\n[1]\n```", "[1]"},
		{"```yaml\nfoo: bar\n```", "foo: bar"},
		{"```\nno closing fence\n", "no closing fence"}, // best effort
		{"   ```json\n{}\n```", "   ```json\n{}\n```"},  // doesn't strip when prefix isn't ```
	}
	for _, c := range cases {
		if got := stripCodeFences(c.in); got != c.want {
			t.Errorf("stripCodeFences(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestStripCodeFences_PreservesInlineBackticks(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"closed fence with inline backticks", "```json\n{\"a\":\"x```y\"}\n```", `{"a":"x` + "```" + `y"}`},
		{"unclosed fence with inline backticks", "```json\n{\"a\":\"x```y\"}", `{"a":"x` + "```" + `y"}`},
		{"empty fenced block", "```\n```", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripCodeFences(tc.in); got != tc.want {
				t.Errorf("stripCodeFences(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestExtractJSONForType_Scalars(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		typ     reflect.Type
		want    string
		wantErr bool
	}{
		{"quoted string", `"hello"`, reflect.TypeFor[string](), `"hello"`, false},
		{"quoted string trailing prose", "\"hello\"\nexplanation", reflect.TypeFor[string](), `"hello"`, false},
		{"bare string", "hello world", reflect.TypeFor[string](), `"hello world"`, false},
		{"int", "42", reflect.TypeFor[int](), "42", false},
		{"hyphenated range picks first number", "The score is 42-50", reflect.TypeFor[int](), "42", false},
		{"trailing period stripped from number", "42.", reflect.TypeFor[int](), "42", false},
		{"float", "approx -3.14e-2 units", reflect.TypeFor[float64](), "-3.14e-2", false},
		{"bool true", "True.", reflect.TypeFor[bool](), "true", false},
		{"bool false", `"false"`, reflect.TypeFor[bool](), "false", false},
		{"time", "2026-01-02T03:04:05Z", reflect.TypeFor[time.Time](), `"2026-01-02T03:04:05Z"`, false},
		{"bytes", "AQID", reflect.TypeFor[[]byte](), `"AQID"`, false},
		{"empty scalar", "   ", reflect.TypeFor[int](), "", true},
		{"missing bool", "maybe", reflect.TypeFor[bool](), "", true},
		{"missing number", "none", reflect.TypeFor[int](), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := extractJSONForType(tc.input, tc.typ)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("extractJSONForType: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
