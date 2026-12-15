package jsonschema

import (
	"fmt"
	"math/big"
	"strconv"
)

func (e *evaluation) object(value *any, object map[string]any, n *schemaNode, path *instancePath, depth int, annotations *evaluated) {
	schema, policy := n.object(), n.policy
	keys := sortedKeys(object)
	properties, _ := schema["properties"].(map[string]any)
	required := make(map[string]bool)
	if names, ok := schema["required"].([]any); ok && (policy.Draft != Draft3 || policy.legacy) {
		for _, name := range names {
			if !e.spend(1) {
				return
			}
			key, ok := name.(string)
			if !ok {
				e.fatal = ErrInvalidSchema
				return
			}
			required[key] = true
		}
	}
	propertyKeys := sortedKeys(properties)
	defaulted := false
	for _, key := range propertyKeys {
		if !e.spend(1) {
			return
		}
		property := n.child("properties", key)
		if property == nil {
			e.fatal = ErrInvalidSchema
			return
		}
		if flag, _ := property.object()["required"].(bool); flag && (policy.Draft == Draft3 || policy.legacy) {
			required[key] = true
		}
		_, exists := object[key]
		if !exists && e.mode&CheckModeApplyDefaults != 0 && (e.mode&CheckModeOnlyRequiredDefaults == 0 || required[key]) {
			if candidate, ok := e.propertyDefault(property); ok {
				copied, _ := e.copyDefault(candidate, path.child(key).depth, len(key))
				if e.fatal != nil {
					return
				}
				object[key] = copied
				defaulted = true
			}
		}
	}
	if defaulted {
		keys = sortedKeys(object)
		// A loose empty array used as an object becomes a JSON object when populated.
		*value = object
	}
	for _, name := range sortedKeys(required) {
		if !e.spend(1) {
			return
		}
		if _, exists := object[name]; !exists {
			e.fail(path.child(name), ConstraintRequired, "property", name)
		}
	}
	e.checkCount(len(object), schema, path, ConstraintMinProperties, ConstraintMaxProperties, false)
	patterns, _ := schema["patternProperties"].(map[string]any)
	patternKeys := sortedKeys(patterns)

	for _, key := range keys {
		if !e.spend(1) {
			return
		}
		childPath := path.child(key)
		child := object[key]
		_, defined := properties[key]
		matched := defined
		if defined {
			e.eval(&child, n.child("properties", key), childPath, depth+1)
		}
		for _, pattern := range patternKeys {
			if !e.spend(len(key) + 1) {
				return
			}
			re, err := e.pattern(pattern, true)
			if err != nil {
				if e.fatal == nil {
					e.fatal = schemaInputError(err)
				}
				return
			}
			if e.matchPattern(re, key) {
				matched = true
				e.eval(&child, n.child("patternProperties", pattern), childPath, depth+1)
			}
		}
		if !matched {
			if extra, exists := schema["additionalProperties"]; exists {
				if extra == false {
					e.fail(path, ConstraintAdditionalProperties, "property", key)
				} else {
					e.eval(&child, n.child("additionalProperties"), childPath, depth+1)
				}
				matched = true
			}
		}
		if matched && policy.Draft == Draft201909 {
			e.annotate(annotations, key)
		}
		if e.mode&mutationModes != 0 {
			object[key] = child
		}
		if _, exists := schema["propertyNames"]; exists && policy.modern() {
			// A property name is a distinct instance for cycle detection.
			namePath := path.child(key)
			if _, _, ok := e.try(key, n.child("propertyNames"), namePath, depth+1); !ok && e.fatal == nil {
				e.fail(path, ConstraintPropertyNames, "property", key)
			}
		}
	}
	e.dependencies(value, object, n, path, depth, annotations)
	if _, exists := schema["unevaluatedProperties"]; exists && policy.Draft == Draft201909 {
		for _, key := range sortedKeys(object) {
			if !e.spend(1) {
				return
			}
			if (*annotations)[key] {
				continue
			}
			if schema["unevaluatedProperties"] == false {
				e.fail(path.child(key), ConstraintUnevaluatedProperties, "property", key)
			} else {
				child := object[key]
				e.eval(&child, n.child("unevaluatedProperties"), path.child(key), depth+1)
				if e.mode&mutationModes != 0 {
					object[key] = child
				}
			}
			e.annotate(annotations, key)
		}
	}
}

func (e *evaluation) propertyDefault(n *schemaNode) (any, bool) {
	seen := make(map[*schemaNode]bool)
	for n != nil && e.fatal == nil {
		if seen[n] {
			e.fatal = ErrCyclicRef
			break
		}
		if len(seen) >= e.v.limits.MaxDepth {
			e.fatal = schemaInputError(ErrMaxDepthExceeded)
			break
		}
		seen[n] = true
		schema := n.object()
		ref, hasRef := schema["$ref"]
		if value, ok := schema["default"]; ok && (!hasRef || n.policy.Draft == Draft201909) {
			return value, true
		}
		if !hasRef {
			break
		}
		n = e.reference(ref, n)
	}
	return nil, false
}

func (e *evaluation) dependencies(value *any, object map[string]any, n *schemaNode, path *instancePath, depth int, annotations *evaluated) {
	keys := []string{"dependencies"}
	if n.policy.Draft == Draft201909 {
		keys = append(keys, "dependentRequired", "dependentSchemas")
	}
	if n.policy.Draft == Draft3 || n.policy.legacy {
		properties, _ := n.object()["properties"].(map[string]any)
		for _, key := range sortedKeys(properties) {
			if _, exists := object[key]; !exists {
				continue
			}
			nodes := n.child("properties", key)
			if nodes == nil {
				continue
			}
			required, _ := nodes.object()["requires"].(string)
			if _, exists := object[required]; required != "" && !exists {
				e.fail(path, ConstraintRequires, "property", key, "requires", required)
			}
		}
	}
	for _, keyword := range keys {
		entries, _ := n.object()[keyword].(map[string]any)
		for _, key := range sortedKeys(entries) {
			if !e.spend(1) {
				return
			}
			if _, exists := object[key]; !exists {
				continue
			}
			raw := entries[key]
			if keyword != "dependentSchemas" {
				names, ok := raw.([]any)
				if name, ok := raw.(string); ok && (n.policy.Draft == Draft3 || n.policy.legacy) {
					names = []any{name}
				}
				if ok || names != nil {
					for _, member := range names {
						if !e.spend(1) {
							return
						}
						name, ok := member.(string)
						if !ok {
							e.fatal = ErrInvalidSchema
							return
						}
						if _, exists := object[name]; !exists {
							e.fail(path, ConstraintDependencies, "property", key, "dependency", name)
						}
					}
					continue
				}
				if keyword == "dependentRequired" {
					e.fatal = ErrInvalidSchema
					return
				}
			}
			before := e.failures
			covered := e.eval(value, n.child(keyword, key), path, depth+1)
			if e.failures == before {
				e.merge(annotations, covered)
			}
		}
	}
}

func arrayKeywords(schema map[string]any) bool {
	for _, key := range []string{"items", "minItems", "maxItems", "uniqueItems", "contains", "unevaluatedItems"} {
		if _, ok := schema[key]; ok {
			return true
		}
	}
	return false
}

func (e *evaluation) array(array []any, n *schemaNode, path *instancePath, depth int, annotations *evaluated) []any {
	schema, policy := n.object(), n.policy
	items, hasItems := schema["items"]
	tuple, isTuple := items.([]any)
	if hasItems && e.mode&CheckModeApplyDefaults != 0 && e.mode&CheckModeOnlyRequiredDefaults == 0 {
		end := len(tuple)
		if !isTuple {
			end = e.limit(schema, "minItems", len(array))
		}
		childDepth := 1
		if path != nil {
			childDepth += path.depth
		}
		var repeated any
		start := len(array)
		for i := start; i < end && e.spend(1); i++ {
			if isTuple || i == start {
				item := n.child("items")
				if isTuple {
					item = n.child("items", strconv.Itoa(i))
				}
				candidate, ok := e.propertyDefault(item)
				if !ok {
					break
				}
				repeated = candidate
			}
			copied, cost := e.copyDefault(repeated, childDepth, 0)
			if e.fatal != nil {
				return array
			}
			if !isTuple && i == start && end-i-1 > e.defaultBudget/cost {
				e.fatal = ErrInputTooLarge
				return array
			}
			array = append(array, copied)
		}
	}
	e.checkCount(len(array), schema, path, ConstraintMinItems, ConstraintMaxItems, true)
	if unique, _ := schema["uniqueItems"].(bool); unique && e.duplicate(array) {
		e.fail(path, ConstraintUniqueItems)
	}
	for i, child := range array {
		if !hasItems || !e.spend(1) {
			break
		}
		index := strconv.Itoa(i)
		childPath := path.child(index)
		childNode := n.child("items")
		if isTuple {
			if i < len(tuple) {
				childNode = n.child("items", index)
			} else {
				extra, exists := schema["additionalItems"]
				if !exists {
					break
				}
				if extra == false {
					e.fail(path, ConstraintAdditionalItems, "property", path, "index", index)
					continue
				}
				childNode = n.child("additionalItems")
			}
		}
		e.eval(&child, childNode, childPath, depth+1)
		if e.mode&mutationModes != 0 {
			array[i] = child
		}
		if policy.Draft == Draft201909 {
			e.annotate(annotations, index)
		}
	}
	if _, exists := schema["contains"]; exists && policy.modern() {
		count := 0
		minimum, maximum := 1, -1
		if policy.Draft == Draft201909 {
			minimum = e.limit(schema, "minContains", minimum)
			maximum = e.limit(schema, "maxContains", maximum)
		}
		for i, element := range array {
			if !e.spend(1) {
				return array
			}
			index := strconv.Itoa(i)
			if _, candidate, ok := e.try(element, n.child("contains"), path.child(index), depth+1); ok {
				count++
				if e.mode&mutationModes != 0 {
					array[i] = candidate
				}
				if policy.Draft != Draft201909 {
					break
				}
			}
		}
		if count < minimum {
			if _, explicit := schema["minContains"]; policy.Draft == Draft201909 && explicit {
				e.fail(path, ConstraintMinContains, "minContains", minimum, "found", count)
			} else {
				e.fail(path, ConstraintContains)
			}
		} else if maximum >= 0 && count > maximum {
			e.fail(path, ConstraintMaxContains, "maxContains", maximum, "found", count)
		}
	}
	if _, exists := schema["unevaluatedItems"]; exists && policy.Draft == Draft201909 {
		for i, child := range array {
			if !e.spend(1) {
				return array
			}
			index := strconv.Itoa(i)
			if (*annotations)[index] {
				continue
			}
			if schema["unevaluatedItems"] == false {
				e.fail(path.child(index), ConstraintUnevaluatedItems, "index", i)
			} else {
				e.eval(&child, n.child("unevaluatedItems"), path.child(index), depth+1)
				if e.mode&mutationModes != 0 {
					array[i] = child
				}
			}
			e.annotate(annotations, index)
		}
	}
	return array
}

func (e *evaluation) limit(schema map[string]any, key string, fallback int) int {
	value, exists := schema[key]
	if !exists {
		return fallback
	}
	n, ok := e.schemaNumber(value)
	if !ok || !n.IsInt() || n.Sign() < 0 {
		if e.fatal == nil {
			e.fatal = ErrInvalidSchema
		}
		return fallback
	}
	const maxInt = int(^uint(0) >> 1)
	if !n.Num().IsInt64() || n.Num().Int64() > int64(maxInt) {
		return maxInt
	}
	return int(n.Num().Int64())
}

func (e *evaluation) checkCount(count int, schema map[string]any, path *instancePath, minName, maxName ConstraintName, showCount bool) {
	for _, name := range []ConstraintName{minName, maxName} {
		key := string(name)
		limit := e.limit(schema, key, -1)
		if limit >= 0 && ((name == minName && count < limit) || (name == maxName && count > limit)) {
			if showCount {
				e.fail(path, name, key, limit, "found", count)
			} else {
				e.fail(path, name, key, limit)
			}
		}
	}
}

func (e *evaluation) number(instance any, n *schemaNode, path *instancePath) {
	schema, policy := n.object(), n.policy
	if schema["minimum"] == nil && schema["maximum"] == nil && schema["exclusiveMinimum"] == nil &&
		schema["exclusiveMaximum"] == nil && schema["multipleOf"] == nil && schema["divisibleBy"] == nil {
		return
	}
	value, ok := e.numberValue(instance)
	if !ok {
		if e.fatal == nil {
			e.fatal = ErrInvalidJSON
		}
		return
	}
	for _, rule := range []struct {
		inclusive, exclusive, missing ConstraintName
		minimum                       bool
	}{
		{ConstraintMinimum, ConstraintExclusiveMinimum, ConstraintMissingMinimum, true},
		{ConstraintMaximum, ConstraintExclusiveMaximum, ConstraintMissingMaximum, false},
	} {
		for _, key := range []ConstraintName{rule.inclusive, rule.exclusive} {
			limit, exists := schema[string(key)]
			if !exists {
				continue
			}
			if key == rule.exclusive && !policy.modern() {
				if exclusive, ok := limit.(bool); ok {
					if _, hasLimit := schema[string(rule.inclusive)]; exclusive && !hasLimit && policy.legacy {
						e.fail(path, rule.missing)
					}
					continue
				}
				if !policy.legacy {
					e.fatal = ErrInvalidSchema
					return
				}
			}
			bound, ok := e.schemaNumber(limit)
			if !ok {
				if e.fatal == nil {
					e.fatal = ErrInvalidSchema
				}
				return
			}
			name := key
			if key == rule.inclusive && !policy.modern() && schema[string(rule.exclusive)] == true {
				name = rule.exclusive
			}
			order := value.Cmp(bound)
			if (order < 0 && rule.minimum) || (order > 0 && !rule.minimum) || (order == 0 && name == rule.exclusive) {
				if policy.modern() {
					e.fail(path, name, string(key), limit, "found", instance)
				} else {
					e.fail(path, name, string(rule.inclusive), limit)
				}
			}
		}
	}
	for _, name := range []ConstraintName{ConstraintMultipleOf, ConstraintDivisibleBy} {
		if name == ConstraintDivisibleBy && policy.Draft != Draft3 && !policy.legacy {
			continue
		}
		if name == ConstraintMultipleOf && policy.Draft == Draft3 && !policy.legacy {
			continue
		}
		if raw, exists := schema[string(name)]; exists {
			divisor, ok := e.schemaNumber(raw)
			if !ok || divisor.Sign() <= 0 {
				if e.fatal == nil {
					e.fatal = fmt.Errorf("%w: %s", ErrInvalidSchema, name)
				}
				return
			}
			if !new(big.Rat).Quo(value, divisor).IsInt() {
				if policy.modern() {
					e.fail(path, name, string(name), raw, "found", instance)
				} else {
					e.fail(path, name, string(name), raw)
				}
			}
		}
	}
}
