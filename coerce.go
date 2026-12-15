package jsonschema

import (
	"encoding/json"
	"strconv"
	"strings"
)

func (e *evaluation) checkType(value *any, n *schemaNode, path *instancePath, depth int) {
	raw, exists := n.object()["type"]
	if !exists {
		return
	}
	types, many := raw.([]any)
	if !many {
		types = []any{raw}
	}
	isMatch := func(coerce bool) bool {
		for i, candidate := range types {
			if !e.spend(1) {
				return false
			}
			if name, ok := candidate.(string); ok {
				if !knownType(name, n.policy) {
					e.fatal = ErrInvalidSchema
					return false
				}
				if e.isType(*value, name, n.policy) {
					return true
				}
				if coerce {
					converted := e.coerceTo(*value, name)
					if e.isType(converted, name, n.policy) {
						*value = converted
						return true
					}
				}
			} else if n.policy.Draft == Draft3 || n.policy.legacy {
				child := n.child("type")
				if many {
					child = n.child("type", strconv.Itoa(i))
				}
				if child == nil {
					e.fatal = ErrInvalidSchema
					return false
				}
				if _, converted, ok := e.try(*value, child, path, depth+1); ok {
					*value = converted
					return true
				}
			} else {
				e.fatal = ErrInvalidSchema
				return false
			}
			if e.fatal != nil {
				return false
			}
		}
		return false
	}
	coerce := e.mode&CheckModeCoerceTypes != 0
	early := coerce && e.mode&CheckModeEarlyCoerce != 0
	if isMatch(early) || (coerce && !early && e.fatal == nil && isMatch(true)) || e.fatal != nil {
		return
	}
	if e.speculative != 0 || !e.typeDiagnosticFits(len(types)) {
		e.fail(path, ConstraintType)
		return
	}
	if n.policy.modern() && e.mode&CheckModeStrict != 0 {
		expected := make([]string, len(types))
		for i, candidate := range types {
			name, ok := candidate.(string)
			if !ok {
				e.fatal = ErrInvalidSchema
				return
			}
			expected[i] = name
		}
		e.fail(path, ConstraintType, "found", strings.ToLower(phpType(*value)), "expected", strings.Join(expected, ", "))
		return
	}
	expected := make([]string, 0, len(types))
	for _, candidate := range types {
		name, ok := candidate.(string)
		if !ok {
			name = "object"
		}
		article := "a "
		if name == "integer" || name == "array" || name == "object" {
			article = "an "
		}
		expected = append(expected, article+name)
	}
	wording := strings.Join(expected, ", ")
	if len(expected) > 1 {
		wording = strings.Join(expected[:len(expected)-1], ", ") + " or " + expected[len(expected)-1]
	}
	e.fail(path, ConstraintType, "found", phpType(*value), "expected", wording)
}

func knownType(name string, policy dialect) bool {
	switch name {
	case "null", "boolean", "string", "object", "array", "number", "integer":
		return true
	case "any":
		return policy.legacy || policy.Draft == Draft3
	default:
		return false
	}
}

func (e *evaluation) isType(value any, name string, policy dialect) bool {
	switch name {
	case "any":
		return true
	case "null":
		return value == nil
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "object":
		if _, ok := value.(map[string]any); ok {
			return true
		}
		array, ok := value.([]any)
		return e.mode&CheckModeTypeCast != 0 && ok && len(array) == 0
	case "array":
		if _, ok := value.([]any); ok {
			return true
		}
		object, ok := value.(map[string]any)
		if !ok || e.mode&CheckModeTypeCast == 0 {
			return false
		}
		for i := 0; i < len(object); i++ {
			if !e.spend(1) {
				return false
			}
			if _, ok := object[strconv.Itoa(i)]; !ok {
				return false
			}
		}
		return true
	case "number":
		_, ok := numberText(value)
		return ok
	case "integer":
		if !policy.modern() || e.mode&CheckModeStrict == 0 {
			return legacyInteger(value)
		}
		n, ok := e.numberValue(value)
		return ok && n.IsInt()
	}
	return false
}

func phpType(value any) string {
	switch value.(type) {
	case nil:
		return "NULL"
	case bool:
		return "boolean"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		if legacyInteger(value) {
			return "integer"
		}
		return "double"
	}
}

func (e *evaluation) coerceTo(value any, name string) any {
	if array, ok := value.([]any); ok && len(array) == 1 && name != "array" && name != "object" {
		return e.coerceTo(array[0], name)
	}
	switch name {
	case "array":
		switch value.(type) {
		case map[string]any, []any:
			return value
		default:
			return []any{value}
		}
	case "boolean":
		if text, ok := value.(string); ok {
			switch text {
			case "1", "true":
				return true
			case "0", "false":
				return false
			}
		}
		if value == nil || integerIs(value, "0") {
			return false
		}
		if integerIs(value, "1") {
			return true
		}
	case "number", "integer":
		input := value
		switch v := value.(type) {
		case string:
			text := strings.TrimSpace(v)
			if len(text) > 10000 || !coerceNumberPattern.MatchString(text) {
				return value
			}
			if !e.spend(numericCost(text)) {
				return value
			}
			r, ok := rational(text)
			if !ok {
				return value
			}
			// Remove PHP numeric-string forms that are illegal in a JSON number.
			if !jsonNumberPattern.MatchString(text) {
				if r.IsInt() {
					text = r.Num().String()
				} else {
					text = normalizeDecimal(text)
				}
			}
			if !validNumber(text) {
				return value
			}
			input = json.Number(text)
		case nil:
			input = 0
		case bool:
			input = 0
			if v {
				input = 1
			}
		}
		if name == "number" {
			return input
		}
		if r, ok := e.numberValue(input); ok && r.IsInt() {
			if r.Num().IsInt64() {
				return r.Num().Int64()
			}
			if text := r.Num().String(); validNumber(text) {
				return json.Number(text)
			}
		}
	case "string":
		if text, ok := numberText(value); ok {
			return text
		}
		if b, ok := value.(bool); ok {
			return strconv.FormatBool(b)
		}
		if value == nil {
			return ""
		}
	case "null":
		if value == "" || value == false || integerIs(value, "0") {
			return nil
		}
	}
	return value
}

func integerIs(value any, expected string) bool {
	text, ok := numberText(value)
	return ok && legacyInteger(value) && (text == expected || (expected == "0" && text == "-0"))
}

func normalizeDecimal(text string) string {
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign = "-"
	}
	text = strings.TrimLeft(text, "+-")
	i := strings.IndexAny(text, "eE")
	exp := ""
	if i >= 0 {
		text, exp = text[:i], text[i:]
	}
	before, after, fraction := strings.Cut(text, ".")
	before = strings.TrimLeft(before, "0")
	if before == "" {
		before = "0"
	}
	if fraction && after != "" {
		before += "." + after
	}
	return sign + before + exp
}
