package jsonschema

import (
	"maps"
	"strconv"
)

type evaluated map[string]bool

func (e *evaluation) annotate(dst *evaluated, key string) {
	if !e.spend(1) {
		return
	}
	if *dst == nil {
		*dst = make(evaluated)
	}
	(*dst)[key] = true
}

func (e *evaluation) merge(dst *evaluated, src evaluated) {
	if len(src) == 0 || !e.spend(len(src)) {
		return
	}
	if *dst == nil {
		*dst = make(evaluated, len(src))
	}
	maps.Copy(*dst, src)
}

func (e *evaluation) eval(value *any, n *schemaNode, path *instancePath, depth int) evaluated {
	if !e.spend(1) {
		return nil
	}
	if n == nil {
		e.fatal = ErrInvalidSchema
		return nil
	}
	if !e.checked[n.doc] {
		e.checked[n.doc] = true
		e.checkPatterns(n.doc)
		if e.fatal != nil {
			return nil
		}
	}
	if depth > e.v.limits.MaxDepth {
		e.fatal = ErrMaxDepthExceeded
		return nil
	}
	location := visit{n, path}
	if e.active[location] {
		e.fatal = ErrCyclicRef
		return nil
	}
	e.active[location] = true
	defer delete(e.active, location)
	if yes, ok := n.raw.(bool); ok {
		if !yes {
			e.fail(path, ConstraintFalse)
		}
		return nil
	}
	schema := n.object()
	if _, exists := schema["$recursiveRef"]; exists && n.policy.Draft == Draft201909 {
		e.fatal = ErrInvalidSchema
		return nil
	}
	var annotations evaluated
	if _, exists := schema["$ref"]; exists {
		target := e.reference(schema["$ref"], n)
		if target == nil {
			return nil
		}
		before := e.failures
		covered := e.eval(value, target, path, depth+1)
		if n.policy.Draft != Draft201909 {
			return covered
		}
		if e.failures == before {
			annotations = covered
		}
	}
	if e.fatal != nil {
		return nil
	}
	e.checkType(value, n, path, depth)
	if e.fatal != nil {
		return nil
	}
	e.logical(value, n, path, depth, &annotations)
	if e.fatal != nil {
		return nil
	}
	if list, ok := schema["enum"].([]any); ok {
		matched := false
		for _, option := range list {
			if e.equal(*value, option, 0) {
				matched = true
				break
			}
			if e.fatal != nil {
				return nil
			}
		}
		if !matched {
			e.fail(path, ConstraintEnum, "enum", list)
		}
	}
	if constant, exists := schema["const"]; exists && (n.policy.modern() || n.policy.legacy) && !e.equal(*value, constant, 0) {
		e.fail(path, ConstraintConst, "const", constant)
	}
	switch instance := (*value).(type) {
	case map[string]any:
		e.object(value, instance, n, path, depth, &annotations)
		// In loose mode a sequential map can be used as an array.
		if arrayKeywords(schema) && e.isType(instance, "array", n.policy) {
			array := make([]any, len(instance))
			for i := range array {
				array[i] = instance[strconv.Itoa(i)]
			}
			array = e.array(array, n, path, depth, &annotations)
			for i, child := range array {
				instance[strconv.Itoa(i)] = child
			}
		}
	case []any:
		array := e.array(instance, n, path, depth, &annotations)
		if e.mode&mutationModes != 0 {
			*value = array
		}
		if e.isType(instance, "object", n.policy) {
			object := make(map[string]any)
			e.object(value, object, n, path, depth, &annotations)
		}
	case string:
		e.string(instance, n, path)
	default:
		if _, ok := numberText(instance); ok {
			e.number(instance, n, path)
		}
	}
	return annotations
}

func (e *evaluation) reference(raw any, n *schemaNode) *schemaNode {
	ref, ok := raw.(string)
	if !ok {
		e.fatal = ErrInvalidSchema
		return nil
	}
	if err := e.resolution.hop(); err != nil {
		e.fatal = err
		return nil
	}
	target, err := e.resolution.resolve(ref, n.base, n.policy)
	if err != nil {
		e.fatal = schemaInputError(err)
		return nil
	}
	e.validateResource(target)
	for resource := target.resource; resource != nil && e.fatal == nil; resource = resource.doc.enclosingResource {
		e.validateResource(resource)
	}
	return target
}

func (e *evaluation) try(value any, n *schemaNode, path *instancePath, depth int) (evaluated, any, bool) {
	if e.mode&mutationModes != 0 {
		value = e.copy(value)
	}
	before := e.failures
	e.speculative++
	annotations := e.eval(&value, n, path, depth)
	e.speculative--
	ok := before == e.failures && e.fatal == nil
	e.failures = before
	return annotations, value, ok
}

func (e *evaluation) logical(value *any, n *schemaNode, path *instancePath, depth int, annotations *evaluated) {
	schema, policy := n.object(), n.policy
	if policy.Draft != Draft3 || policy.legacy {
		for _, key := range []string{"allOf", "anyOf", "oneOf"} {
			raw, exists := schema[key]
			if !exists {
				continue
			}
			children, ok := raw.([]any)
			if !ok || len(children) == 0 {
				e.fatal = ErrInvalidSchema
				return
			}
			if key == "allOf" {
				before := e.failures
				for i := range children {
					before := e.failures
					covered := e.eval(value, n.child(key, strconv.Itoa(i)), path, depth+1)
					if e.failures == before {
						e.merge(annotations, covered)
					}
					if e.fatal != nil {
						return
					}
				}
				if e.failures != before {
					e.fail(path, ConstraintAllOf)
				}
				continue
			}
			matches := 0
			var matched any
			var covered evaluated
			for i := range children {
				branch, candidate, ok := e.try(*value, n.child(key, strconv.Itoa(i)), path, depth+1)
				if e.fatal != nil {
					return
				}
				if ok {
					matches++
					if matches == 1 {
						matched = candidate
					}
					e.merge(&covered, branch)

				}
			}
			switch {
			case key == "anyOf" && matches == 0:
				e.fail(path, ConstraintAnyOf)
			case key == "oneOf" && matches != 1:
				e.fail(path, ConstraintOneOf)
			default:
				*value = matched
				e.merge(annotations, covered)
			}
		}
		if _, exists := schema["not"]; exists {
			if _, _, ok := e.try(*value, n.child("not"), path, depth+1); ok {
				e.fail(path, ConstraintNot)
			}
		}
	}
	if policy.Draft == Draft7 || policy.Draft == Draft201909 {
		if _, exists := schema["if"]; exists {
			branch, _, ok := e.try(*value, n.child("if"), path, depth+1)
			key := "else"
			if ok {
				e.merge(annotations, branch)
				key = "then"
			}
			if _, exists := schema[key]; exists {
				before := e.failures
				covered := e.eval(value, n.child(key), path, depth+1)
				if before == e.failures {
					e.merge(annotations, covered)
				}
			}
		}
	}
	if policy.Draft == Draft3 || policy.legacy {
		if raw, exists := schema["extends"]; exists {
			apply := func(raw any, child *schemaNode) {
				if uri, ok := raw.(string); ok {
					child = e.reference(uri, n)
				}
				e.eval(value, child, path, depth+1)
			}
			if children, ok := raw.([]any); ok {
				for i, extension := range children {
					apply(extension, n.child("extends", strconv.Itoa(i)))
					if e.fatal != nil {
						return
					}
				}
			} else {
				apply(raw, n.child("extends"))
			}
		}
		if raw, exists := schema["disallow"]; exists {
			options, many := raw.([]any)
			if !many {
				options = []any{raw}
			}
			for i, option := range options {
				var matches bool
				switch name := option.(type) {
				case string:
					if !knownType(name, policy) {
						e.fatal = ErrInvalidSchema
						return
					}
					matches = e.isType(*value, name, policy)
				default:
					child := n.child("disallow")
					if many {
						child = n.child("disallow", strconv.Itoa(i))
					}
					_, _, matches = e.try(*value, child, path, depth+1)
				}
				if matches {
					e.fail(path, ConstraintDisallow)
					break
				}
			}
		}
	}
}
