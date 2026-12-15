package jsonschema

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Limits bounds validation and reference resolution. Use DefaultLimits and adjust individual fields.
type Limits struct {
	// MaxDepth bounds both input nesting and recursive evaluation.
	MaxDepth int
	// MaxRefSteps bounds total reference hops per validation.
	MaxRefSteps int
	// MaxErrors caps the number of recorded failures.
	MaxErrors int
	// MaxPatternLength bounds the byte length of each pattern.
	MaxPatternLength int
	// MaxRegexCacheEntries caps the compiled regex cache.
	MaxRegexCacheEntries int
	// MaxSchemaBytes limits encoded and in-memory schema input.
	MaxSchemaBytes int
	// MaxDocumentBytes limits encoded and in-memory document input.
	MaxDocumentBytes int
	// MaxUniqueItemsComparisons caps pairwise comparisons of composite array items.
	MaxUniqueItemsComparisons int
}

// DefaultLimits returns conservative limits for untrusted schemas and documents.
func DefaultLimits() Limits {
	return Limits{
		MaxDepth: 64, MaxRefSteps: 256, MaxErrors: 1000, MaxPatternLength: 4096,
		MaxRegexCacheEntries: 1024, MaxSchemaBytes: 4 << 20, MaxDocumentBytes: 16 << 20,
		MaxUniqueItemsComparisons: 1_000_000,
	}
}

func (l Limits) valid() bool {
	return l.MaxDepth > 0 && l.MaxRefSteps > 0 && l.MaxErrors > 0 && l.MaxPatternLength > 0 &&
		l.MaxRegexCacheEntries > 0 && l.MaxSchemaBytes > 0 && l.MaxDocumentBytes > 0 && l.MaxUniqueItemsComparisons > 0
}

// Option configures a Validator. PHP equivalent: configuration of JsonSchema\Constraints\Factory.
type Option interface{ configureValidator(*Validator) }
type optionFunc func(*Validator)

func (f optionFunc) configureValidator(v *Validator) { f(v) }

type sharedOption struct {
	validator optionFunc
	storage   func(*SchemaStorage)
}

func (o sharedOption) configureValidator(v *Validator)   { o.validator(v) }
func (o sharedOption) configureStorage(s *SchemaStorage) { o.storage(s) }

// WithStorage uses a registry, snapshotting it for each validation. PHP equivalent: configuring JsonSchema\Constraints\Factory with a SchemaStorage.
func WithStorage(storage *SchemaStorage) Option {
	return optionFunc(func(v *Validator) {
		if storage == nil {
			v.configErr = ErrInvalidConfig
		}
		v.storage = storage
	})
}

// WithRetriever configures optional external retrieval. PHP equivalent: injecting a JsonSchema\UriRetrieverInterface.
func WithRetriever(retriever Retriever) interface {
	Option
	StorageOption
} {
	return sharedOption{
		func(v *Validator) { v.retriever, v.retrieverSet = retriever, true },
		func(s *SchemaStorage) { s.retriever = retriever },
	}
}

// WithPredefinedSchemas registers a URI-to-schema map. PHP equivalent: JsonSchema\SchemaStorage::addSchema.
func WithPredefinedSchemas(schemas map[string]any) Option {
	return optionFunc(func(v *Validator) {
		for id, schema := range schemas {
			v.predefined[id] = schema
		}
	})
}

// WithCheckMode selects flags used when a call supplies no mode. PHP equivalent: JsonSchema\Constraints\Factory::setConfig.
func WithCheckMode(mode CheckMode) Option { return optionFunc(func(v *Validator) { v.mode = mode }) }

// WithDefaultDialect sets the dialect for schemas without $schema. PHP equivalent: JsonSchema\Constraints\Factory::setDefaultDialect.
func WithDefaultDialect(draft Draft) interface {
	Option
	StorageOption
} {
	return sharedOption{
		func(v *Validator) {
			d, err := ParseDraft(string(draft))
			if err != nil || d == Draft202012 {
				v.configErr = ErrUnsupportedDraft
			}
			v.draft = d
		},
		func(s *SchemaStorage) {
			d, err := ParseDraft(string(draft))
			if err != nil || d == Draft202012 {
				s.configErr = ErrUnsupportedDraft
			}
			s.policy = dialect{Draft: d}
		},
	}
}

// WithLimits applies the supplied resource limits.
func WithLimits(limits Limits) interface {
	Option
	StorageOption
} {
	return sharedOption{
		func(v *Validator) { v.limits = limits },
		func(s *SchemaStorage) { s.limits = limits },
	}
}

// WithCustomFormat adds or overrides a string format assertion. The function must be safe for concurrent calls.
func WithCustomFormat(name string, check func(string) bool) Option {
	return optionFunc(func(v *Validator) {
		if name == "" || check == nil {
			v.configErr = ErrInvalidConfig
			return
		}
		v.formats[name] = check
	})
}

// Validator validates JSON-compatible Go values and encoded JSON. PHP equivalent: JsonSchema\Validator.
type Validator struct {
	storage      *SchemaStorage
	configured   *SchemaStorage
	limits       Limits
	mode         CheckMode
	draft        Draft
	retriever    Retriever
	retrieverSet bool
	predefined   map[string]any
	formats      map[string]func(string) bool
	configErr    error
	regex        regexCache
}

// NewValidator creates a concurrent-safe validator. PHP equivalent: JsonSchema\Validator::__construct.
func NewValidator(opts ...Option) *Validator {
	v := &Validator{
		limits: DefaultLimits(), mode: CheckModeNormal,
		predefined: make(map[string]any), formats: make(map[string]func(string) bool),
	}
	for _, opt := range opts {
		if opt == nil {
			v.configErr = ErrInvalidConfig
			continue
		}
		opt.configureValidator(v)
	}
	if !v.limits.valid() || v.mode >= CheckModeStrict<<1 {
		v.configErr = ErrInvalidConfig
	}
	v.configured = NewSchemaStorage(WithLimits(v.limits))
	if v.configErr == nil {
		for _, id := range sortedKeys(v.predefined) {
			if _, err := v.configured.add(id, v.predefined[id], v.policy(v.mode)); err != nil {
				v.configErr = fmt.Errorf("%w: %w", ErrInvalidConfig, err)
				break
			}
		}
	}
	v.predefined = nil
	return v
}

func (v *Validator) policy(mode CheckMode) dialect {
	if v.draft != "" {
		return dialect{Draft: v.draft}
	}
	if mode&CheckModeStrict != 0 {
		return dialect{Draft: Draft6}
	}
	return dialect{Draft4, true}
}

// Validate returns a result without modifying the supplied value. PHP equivalent: JsonSchema\Validator::validate.
func (v *Validator) Validate(value any, schema any, modes ...CheckMode) (*Result, error) {
	return v.validate(value, schema, modes)
}

// ValidatePtr replaces *value with the validated copy when mutation modes are enabled. PHP equivalent: JsonSchema\Validator::validate with a by-reference value.
func (v *Validator) ValidatePtr(value *any, schema any, modes ...CheckMode) (*Result, error) {
	if value == nil {
		return nil, ErrInvalidConfig
	}
	result, err := v.validate(*value, schema, modes)
	if result != nil && v.selectedMode(modes)&mutationModes != 0 {
		*value = result.Value()
	}
	return result, err
}

// ValidateJSON checks byte limits, decodes JSON and validates the document. PHP equivalent: json_decode followed by JsonSchema\Validator::validate.
func (v *Validator) ValidateJSON(data, schema []byte, modes ...CheckMode) (*Result, error) {
	if v.configErr != nil {
		return nil, v.configErr
	}
	if len(data) > v.limits.MaxDocumentBytes || len(schema) > v.limits.MaxSchemaBytes {
		return nil, ErrInputTooLarge
	}
	if len(schema) == 0 {
		return nil, ErrNoSchema
	}
	decodedSchema, err := decodeLimited(schema, v.limits.MaxSchemaBytes, v.limits.MaxDepth)
	if err != nil {
		return nil, err
	}
	value, err := decodeLimited(data, v.limits.MaxDocumentBytes, v.limits.MaxDepth)
	if err != nil {
		return nil, err
	}
	if decodedSchema == nil {
		return invalidSchemaResult(value, v.selectedMode(modes), ErrInvalidSchema)
	}
	return v.validate(value, decodedSchema, modes)
}

// Check is an alias for Validate. PHP equivalent: JsonSchema\Validator::check.
func (v *Validator) Check(value, schema any) (*Result, error) { return v.Validate(value, schema) }

// Coerce validates with type coercion and returns the transformed value. PHP equivalent: JsonSchema\Validator::coerce.
func (v *Validator) Coerce(value, schema any) (any, *Result, error) {
	result, err := v.Validate(value, schema, CheckModeCoerceTypes)
	if result == nil {
		return nil, nil, err
	}
	return result.Value(), result, err
}

const mutationModes = CheckModeCoerceTypes | CheckModeApplyDefaults

func (v *Validator) selectedMode(modes []CheckMode) CheckMode {
	if len(modes) == 0 {
		return v.mode
	}
	var mode CheckMode
	for _, flags := range modes {
		mode |= flags
	}
	return mode
}

func (v *Validator) validate(value, schema any, modes []CheckMode) (*Result, error) {
	if v.configErr != nil {
		return nil, v.configErr
	}
	if schema == nil {
		if obj, ok := value.(map[string]any); ok {
			if inline, exists := obj["$schema"]; exists {
				schema = inline
			}
		}
	}
	if schema == nil {
		return nil, ErrNoSchema
	}
	mode := v.selectedMode(modes)
	if mode >= CheckModeStrict<<1 {
		return nil, ErrInvalidConfig
	}
	owned, err := copyJSONValue(value, v.limits.MaxDepth, v.limits.MaxDocumentBytes)
	if err != nil {
		return nil, err
	}
	policy := v.policy(mode)
	store := v.configured.Clone()
	if v.storage != nil {
		external := v.storage.Clone()
		if external.configErr != nil {
			return nil, external.configErr
		}
		for id, node := range external.index {
			if _, exists := store.index[id]; !exists {
				store.index[id] = node
			}
		}
		store.retriever = external.retriever
	}
	if v.retrieverSet {
		store.retriever = v.retriever
	}
	root, err := store.add(anonymousURI, schema, policy)
	if err != nil {
		return invalidSchemaResult(owned, mode, err)
	}

	e := &evaluation{
		v: v, resolution: newResolution(store), mode: mode, context: ErrorDocumentValidation,
		active: make(map[visit]bool), checked: make(map[*schemaDocument]bool),
		work: min(max(v.limits.MaxDocumentBytes, v.limits.MaxSchemaBytes), int(^uint(0)>>1)/8) * 8,
	}
	if mode&CheckModeValidateSchema != 0 {
		meta, err := e.resolution.resolve(string(root.policy.Draft), anonymousURI, root.policy)
		if err != nil {
			return nil, err
		}
		e.mode, e.context = mode&^(mutationModes|CheckModeTypeCast), ErrorSchemaValidation
		schemaValue := root.raw
		e.eval(&schemaValue, meta, JSONPointer{}, 0)
		if e.failures != 0 {
			if len(e.errors) == v.limits.MaxErrors {
				e.errors = e.errors[:len(e.errors)-1]
			}
			e.fail(JSONPointer{}, ConstraintInvalidSchema)
		}
		e.mode, e.context = mode, ErrorDocumentValidation
	}
	if e.failures == 0 {
		e.eval(&owned, root, JSONPointer{}, 0)
	}
	if e.fatal != nil {
		return nil, e.fatal
	}
	result := &Result{value: owned, errors: deduplicate(e.errors)}
	if !result.Valid() && mode&CheckModeExceptions != 0 {
		return result, &ValidationFailureError{Violation: result.errors[0]}
	}
	return result, nil
}

func invalidSchemaResult(value any, mode CheckMode, err error) (*Result, error) {
	if mode&CheckModeValidateSchema == 0 || !errors.Is(err, ErrInvalidSchema) {
		return nil, err
	}
	failure := ValidationError{
		Message:    constraintMessages[ConstraintInvalidSchema],
		Context:    ErrorSchemaValidation,
		Constraint: ConstraintDetail{Name: string(ConstraintInvalidSchema), Params: map[string]any{}},
	}
	result := &Result{value: value, errors: []ValidationError{failure}}
	if mode&CheckModeExceptions != 0 {
		return result, &ValidationFailureError{Violation: failure}
	}
	return result, nil
}

type visit struct {
	node    *schemaNode
	pointer string
	role    string
}

type evaluation struct {
	v                           *Validator
	resolution                  *resolution
	mode                        CheckMode
	context                     ErrorContext
	active                      map[visit]bool
	errors                      []ValidationError
	failures, comparisons, work int
	fatal                       error
	checked                     map[*schemaDocument]bool
}

func (e *evaluation) spend(units int) bool {
	if e.fatal != nil {
		return false
	}
	if units > e.work {
		e.fatal = ErrInputTooLarge
		return false
	}
	e.work -= units
	return true
}

type evaluationMark struct{ failures, recorded int }

func (e *evaluation) mark() evaluationMark { return evaluationMark{e.failures, len(e.errors)} }

func (e *evaluation) restore(mark evaluationMark) bool {
	ok := mark.failures == e.failures && e.fatal == nil
	clear(e.errors[mark.recorded:])
	e.errors = e.errors[:mark.recorded]
	e.failures = mark.failures
	return ok
}

func (e *evaluation) fail(path JSONPointer, name ConstraintName, pairs ...any) {
	e.failures++
	if len(e.errors) >= e.v.limits.MaxErrors {
		return
	}
	params := make(map[string]any, len(pairs)/2)
	message := constraintMessages[name]
	args := make([]any, 0, strings.Count(message, "%"))
	for i := 0; i < len(pairs); i += 2 {
		key, value := pairs[i].(string), pairs[i+1]
		params[key] = value
		switch typed := value.(type) {
		case string:
			if !e.spend(len(typed)) {
				return
			}
		case nil, map[string]any, []any:
			params[key] = e.copy(value)
			if e.fatal != nil {
				return
			}
		}
		if len(args) == cap(args) {
			continue
		}
		switch value.(type) {
		case nil, map[string]any, []any:
			encoded, err := json.Marshal(value)
			if err != nil || !e.spend(len(encoded)) {
				return
			}
			args = append(args, string(encoded))
		default:
			args = append(args, value)
		}
	}
	if len(args) != 0 {
		message = fmt.Sprintf(message, args...)
	}
	message = strings.ToUpper(message[:1]) + message[1:]
	e.errors = append(e.errors, ValidationError{
		Property: path.ToPropertyPath(), Pointer: path.Pointer(), Message: message,
		Constraint: ConstraintDetail{Name: string(name), Params: params}, Context: e.context,
	})
}

func deduplicate(failures []ValidationError) []ValidationError {
	seen := make(map[string]bool, len(failures))
	out := failures[:0]
	for _, failure := range failures {
		key, _ := json.Marshal(failure)
		if !seen[string(key)] {
			seen[string(key)] = true
			out = append(out, failure)
		}
	}
	clear(failures[len(out):])
	return out
}

func (e *evaluation) copy(value any) any {
	if e.fatal != nil {
		return nil
	}
	copy, err := copyValue(reflect.ValueOf(value), 0, e.v.limits.MaxDepth, &e.work)
	if err != nil {
		e.fatal = err
	}
	return copy
}
