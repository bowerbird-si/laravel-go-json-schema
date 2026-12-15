package jsonschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DecodeJSON parses a single JSON value, retaining exact number lexemes. PHP equivalent: json_decode with error checking.
func DecodeJSON(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, ErrInvalidJSON
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, ErrInvalidJSON
	}
	return value, nil
}

// DecodeJSONWithLimits checks byte length and nesting before decoding a single JSON
// value. PHP equivalent: json_decode with a depth limit, plus an input size limit.
// For example, DecodeJSONWithLimits(raw, 4096, 32) bounds an encoded form field.
func DecodeJSONWithLimits(raw []byte, max, maxDepth int) (any, error) {
	if len(raw) > max {
		return nil, ErrInputTooLarge
	}
	depth := 0
	quoted, escaped := false, false
	for _, c := range raw {
		if quoted {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		if depth > maxDepth && c != ']' && c != '}' && c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			return nil, ErrMaxDepthExceeded
		}
		switch c {
		case '"':
			quoted = true
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth < 0 {
				return nil, ErrInvalidJSON
			}
		}
	}
	return DecodeJSON(raw)
}

func copyJSONValue(value any, maxDepth, maxBytes int) (any, error) {
	budget := maxBytes
	return copyValue(reflect.ValueOf(value), 0, maxDepth, 1, &budget)
}

func copyValue(value reflect.Value, depth, maxDepth, nodeCost int, budget *int) (any, error) {
	if depth > maxDepth {
		return nil, ErrMaxDepthExceeded
	}
	*budget -= nodeCost
	if *budget < 0 {
		return nil, ErrInputTooLarge
	}
	for value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) {
		if value.IsNil() {
			return nil, nil
		}
		if value.Kind() == reflect.Pointer {
			depth++
			if depth > maxDepth {
				return nil, ErrMaxDepthExceeded
			}
		}
		value = value.Elem()
	}
	if !value.IsValid() {
		return nil, nil
	}
	if value.Type() == reflect.TypeFor[json.Number]() {
		text := value.String()
		if !validNumber(text) {
			return nil, ErrInvalidJSON
		}
		*budget -= len(text)
		if *budget < 0 {
			return nil, ErrInputTooLarge
		}
		return json.Number(text), nil
	}
	switch value.Kind() {
	case reflect.Map:
		if value.IsNil() {
			return nil, nil
		}
		if value.Type().Key().Kind() != reflect.String {
			return nil, ErrInvalidJSON
		}
		if value.Len() > *budget/nodeCost {
			return nil, ErrInputTooLarge
		}
		object := make(map[string]any, value.Len())
		for entry := value.MapRange(); entry.Next(); {
			key := entry.Key().String()
			if len(key) >= *budget {
				return nil, ErrInputTooLarge
			}
			if !utf8.ValidString(key) {
				return nil, ErrInvalidJSON
			}
			*budget -= len(key)
			child, err := copyValue(entry.Value(), depth+1, maxDepth, nodeCost, budget)
			if err != nil {
				return nil, err
			}
			object[key] = child
		}
		return object, nil
	case reflect.Array, reflect.Slice:
		if value.Kind() == reflect.Slice && value.IsNil() {
			return nil, nil
		}
		if value.Len() > *budget/nodeCost {
			return nil, ErrInputTooLarge
		}
		array := make([]any, value.Len())
		for i := range array {
			child, err := copyValue(value.Index(i), depth+1, maxDepth, nodeCost, budget)
			if err != nil {
				return nil, err
			}
			array[i] = child
		}
		return array, nil
	case reflect.String:
		text := value.String()
		*budget -= len(text)
		if *budget < 0 {
			return nil, ErrInputTooLarge
		}
		if !utf8.ValidString(text) {
			return nil, ErrInvalidJSON
		}
		return text, nil
	case reflect.Bool:
		return value.Bool(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if value.Kind() == reflect.Int {
			return int(value.Int()), nil
		}
		return value.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return value.Uint(), nil
	case reflect.Float32, reflect.Float64:
		n := value.Float()
		if math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, ErrInvalidJSON
		}
		if value.Kind() == reflect.Float32 {
			n, _ = strconv.ParseFloat(strconv.FormatFloat(n, 'g', -1, 32), 64)
		}
		return n, nil
	default:
		return nil, fmt.Errorf("%w: expected JSON-compatible Go value", ErrInvalidJSON)
	}
}

func validNumber(text string) bool {
	if len(text) > 10000 || !jsonNumberPattern.MatchString(text) {
		return false
	}
	if i := strings.IndexAny(text, "eE"); i >= 0 {
		exp, err := strconv.ParseInt(text[i+1:], 10, 32)
		return err == nil && exp >= -10000 && exp <= 10000
	}
	return true
}
