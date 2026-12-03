package litertlm

import (
	"fmt"
	"reflect"
	"strings"
	"time"
)

var timeType = reflect.TypeFor[time.Time]()

func isByteSliceType(t reflect.Type) bool {
	return t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8
}

type jsonStructField struct {
	name     string
	typ      reflect.Type
	desc     string
	optional bool
}

func jsonFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "-"
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "" {
		return strings.ToLower(f.Name)
	}
	return name
}

// collectStructFields returns exported, JSON-visible fields of struct t,
// promoting exported fields from anonymous embedded structs with outer-field
// shadowing matching encoding/json.
func collectStructFields(t reflect.Type) []jsonStructField {
	type queueItem struct {
		typ      reflect.Type
		optional bool
	}
	seenTypes := map[reflect.Type]bool{t: true}
	seenNames := map[string]bool{}
	var out []jsonStructField

	queue := []queueItem{{typ: t, optional: false}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		var nextEmbedded []queueItem
		for f := range cur.typ.Fields() {
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			tagName, _, _ := strings.Cut(tag, ",")

			// Anonymous embedded structs (without an explicit JSON tag rename) promote
			// their fields even when the embedded struct type itself is unexported,
			// matching encoding/json.
			if f.Anonymous && tagName == "" {
				ft := f.Type
				ptr := ft.Kind() == reflect.Pointer
				for ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if ft.Kind() == reflect.Struct && ft != timeType && !seenTypes[ft] {
					seenTypes[ft] = true
					nextEmbedded = append(nextEmbedded, queueItem{typ: ft, optional: cur.optional || ptr})
					continue
				}
			}

			if !f.IsExported() {
				continue
			}

			name := jsonFieldName(f)
			if seenNames[name] {
				continue
			}
			seenNames[name] = true
			out = append(out, jsonStructField{
				name:     name,
				typ:      f.Type,
				desc:     f.Tag.Get("description"),
				optional: cur.optional || f.Type.Kind() == reflect.Pointer,
			})
		}
		queue = append(queue, nextEmbedded...)
	}
	return out
}

// shapeOf returns a compact JSON-shape hint for type t. The output is
// not formal JSON Schema — it's an instruction-friendly hint format
// that local LLMs follow more reliably than a full schema document.
//
// Examples:
//
//	struct{Name string; Age int}      → {"name": <string>, "age": <number>}
//	[]string                          → [<string>]
//	*Recipe                           → (recursed)
//	map[string]int                    → {"<key>": <number>}
//
// Unsupported kinds (channel, interface, func, complex, unsafe.Pointer)
// return an error so callers see the failure at GenerateData time
// rather than from a confused model.
func shapeOf(t reflect.Type) (string, error) {
	return shapeOfDepth(t, 0)
}

func shapeOfDepth(t reflect.Type, depth int) (string, error) {
	if depth > 32 {
		return "", fmt.Errorf("schema: type %s nests deeper than 32 levels", t)
	}

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == timeType || isByteSliceType(t) {
		return "<string>", nil
	}

	switch t.Kind() {
	case reflect.String:
		return "<string>", nil
	case reflect.Bool:
		return "<boolean>", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "<number>", nil
	case reflect.Slice, reflect.Array:
		elem, err := shapeOfDepth(t.Elem(), depth+1)
		if err != nil {
			return "", err
		}
		return "[" + elem + "]", nil
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return "", fmt.Errorf("schema: map key must be string; got %s", t.Key())
		}
		val, err := shapeOfDepth(t.Elem(), depth+1)
		if err != nil {
			return "", err
		}
		return `{"<key>": ` + val + "}", nil
	case reflect.Struct:
		fields := collectStructFields(t)
		var b strings.Builder
		b.WriteString("{")
		for i, f := range fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(`"`)
			b.WriteString(f.name)
			b.WriteString(`": `)
			inner, err := shapeOfDepth(f.typ, depth+1)
			if err != nil {
				return "", err
			}
			b.WriteString(inner)
		}
		b.WriteString("}")
		return b.String(), nil
	default:
		return "", fmt.Errorf("schema: unsupported kind %s for type %s", t.Kind(), t)
	}
}

// isArrayType reports whether t (after pointer unwrap) is a non-[]byte slice
// or array. Used to pick top-level [...] vs {...} for the JSON extractor.
func isArrayType(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if isByteSliceType(t) {
		return false
	}
	return t.Kind() == reflect.Slice || t.Kind() == reflect.Array
}

func isScalarType(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == timeType || isByteSliceType(t) {
		return true
	}
	switch t.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}
