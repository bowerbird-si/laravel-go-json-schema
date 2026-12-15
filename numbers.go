package jsonschema

import (
	"encoding/json"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var jsonNumberPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
var coerceNumberPattern = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$`)

func numberText(value any) (string, bool) {
	switch n := value.(type) {
	case json.Number:
		return string(n), true
	case int:
		return strconv.FormatInt(int64(n), 10), true
	case int64:
		return strconv.FormatInt(n, 10), true
	case uint64:
		return strconv.FormatUint(n, 10), true
	case float64:
		return strconv.FormatFloat(n, 'g', -1, 64), true
	default:
		return "", false
	}
}

func rational(text string) (*big.Rat, bool) {
	if len(text) > 10000 {
		return nil, false
	}
	if i := strings.IndexAny(text, "eE"); i >= 0 {
		exponent, err := strconv.ParseInt(text[i+1:], 10, 32)
		if err != nil || exponent > 10000 || exponent < -10000 {
			return nil, false
		}
	}
	return new(big.Rat).SetString(text)
}

func numericCost(text string) int {
	cost := len(text)
	if at := strings.IndexAny(text, "eE"); at >= 0 {
		exp, err := strconv.ParseInt(text[at+1:], 10, 32)
		if err == nil && exp <= 10000 && exp >= -10000 {
			cost += int(max(exp, -exp))
		}
	}
	return cost
}

func (e *evaluation) numberValue(value any) (*big.Rat, bool) {
	text, ok := numberText(value)
	if !ok {
		return nil, false
	}
	if !e.spend(numericCost(text)) {
		return nil, false
	}
	return rational(text)
}

func (e *evaluation) schemaNumber(value any) (*big.Rat, bool) {
	if e.fatal != nil {
		return nil, false
	}
	n, ok := e.numberValue(value)
	e.fatal = schemaInputError(e.fatal)
	return n, ok
}

func legacyInteger(value any) bool {
	switch n := value.(type) {
	case json.Number:
		return !strings.ContainsAny(string(n), ".eE")
	case int, int64, uint64:
		return true
	default:
		return false
	}
}

func (e *evaluation) equal(a, b any, depth int) bool {
	if e.fatal != nil || !e.spend(1) {
		return false
	}
	if depth > e.v.limits.MaxDepth {
		e.fatal = ErrMaxDepthExceeded
		return false
	}
	if text, ok := numberText(a); ok {
		other, ok := numberText(b)
		if !ok {
			return false
		}
		if text == other {
			return true
		}
		if !e.spend(numericCost(text) + numericCost(other)) {
			return false
		}
		x, ok := rational(text)
		y, otherOK := rational(other)
		return ok && otherOK && x.Cmp(y) == 0
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for key, element := range x {
			other, exists := y[key]
			if !exists || !e.equal(element, other, depth+1) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i, element := range x {
			if !e.equal(element, y[i], depth+1) {
				return false
			}
		}
		return true
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	default:
		return a == nil && b == nil
	}
}

func (e *evaluation) duplicate(array []any) bool {
	type primitive struct {
		kind byte
		text string
	}
	seen := make(map[primitive]bool)
	var composites []any
	for _, value := range array {
		if !e.spend(1) {
			return false
		}
		var key primitive
		switch v := value.(type) {
		case []any, map[string]any:
			for _, previous := range composites {
				e.comparisons++
				if e.comparisons > e.v.limits.MaxUniqueItemsComparisons {
					e.fatal = ErrInputTooLarge
					return false
				}
				if e.equal(value, previous, 0) {
					return true
				}
				if e.fatal != nil {
					return false
				}
			}
			composites = append(composites, value)
			continue
		case string:
			key = primitive{'s', v}
		case nil:
			key = primitive{'n', ""}
		case bool:
			key = primitive{'b', strconv.FormatBool(v)}
		default:
			r, ok := e.numberValue(v)
			if !ok {
				if e.fatal == nil {
					e.fatal = ErrInvalidJSON
				}
				return false
			}
			key = primitive{'#', r.RatString()}
			if !e.spend(len(key.text)) {
				return false
			}
		}
		if seen[key] {
			return true
		}
		seen[key] = true
	}
	return false
}
