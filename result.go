package jsonschema

import "maps"

// Result holds the value and the assertion failures for one call. PHP equivalent: JsonSchema\Validator after validate.
type Result struct {
	value  any
	errors []ValidationError
}

// Valid reports whether all assertions passed. PHP equivalent: JsonSchema\Validator::isValid.
func (r *Result) Valid() bool { return len(r.errors) == 0 }

// Errors returns the recorded failures. PHP equivalent: JsonSchema\Validator::getErrors.
func (r *Result) Errors() []ValidationError { return r.ErrorsFor(ErrorAll) }

// ErrorsFor returns failures matching ctx. PHP equivalent: JsonSchema\Validator::getErrors.
func (r *Result) ErrorsFor(ctx ErrorContext) []ValidationError {
	var failures []ValidationError
	for _, failure := range r.errors {
		if failure.Context&ctx != 0 {
			failure.Constraint.Params = maps.Clone(failure.Constraint.Params)
			failures = append(failures, failure)
		}
	}
	return failures
}

// NumErrors counts recorded failures in ctx. PHP equivalent: JsonSchema\Validator::numErrors.
func (r *Result) NumErrors(ctx ErrorContext) int {
	count := 0
	for _, failure := range r.errors {
		if failure.Context&ctx != 0 {
			count++
		}
	}
	return count
}

// ErrorMask reports the contexts that failed. PHP equivalent: JsonSchema\Validator::getErrorMask.
func (r *Result) ErrorMask() ErrorContext {
	var mask ErrorContext
	for _, failure := range r.errors {
		mask |= failure.Context
	}
	return mask
}

// Value returns the validated value with any requested coercion and defaults. PHP equivalent: the value passed by reference to JsonSchema\Validator::validate.
func (r *Result) Value() any { return r.value }
