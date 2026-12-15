package jsonschema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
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
	return v.validate(value, schema, modes, false)
}

// ValidatePtr replaces *value with the validated copy when mutation modes are enabled. PHP equivalent: JsonSchema\Validator::validate with a by-reference value.
func (v *Validator) ValidatePtr(value *any, schema any, modes ...CheckMode) (*Result, error) {
	if value == nil {
		return nil, ErrInvalidConfig
	}
	result, err := v.validate(*value, schema, modes, false)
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
	if len(schema) > v.limits.MaxSchemaBytes {
		return nil, schemaInputError(ErrInputTooLarge)
	}
	if len(data) > v.limits.MaxDocumentBytes {
		return nil, ErrInputTooLarge
	}
	if len(schema) == 0 {
		return nil, ErrNoSchema
	}
	decodedSchema, err := DecodeJSONWithLimits(schema, v.limits.MaxSchemaBytes, v.limits.MaxDepth)
	if err != nil {
		return nil, schemaInputError(err)
	}
	value, err := DecodeJSONWithLimits(data, v.limits.MaxDocumentBytes, v.limits.MaxDepth)
	if err != nil {
		return nil, err
	}
	if decodedSchema == nil {
		return invalidSchemaResult(value, v.selectedMode(modes), ErrInvalidSchema)
	}
	return v.validate(value, decodedSchema, modes, false)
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

// ValidateSchema checks a schema against its embedded meta-schema. It returns
// schema violations without evaluating a document or following the submitted
// schema's references. PHP equivalent: CHECK_MODE_VALIDATE_SCHEMA's schema pass.
// For example, call v.ValidateSchema(schema) before registering a schema.
func (v *Validator) ValidateSchema(schema any) (*Result, error) {
	if schema == nil {
		return invalidSchemaResult(nil, CheckModeValidateSchema, ErrInvalidSchema)
	}
	return v.validate(nil, schema, []CheckMode{v.mode | CheckModeValidateSchema}, true)
}

func (v *Validator) validate(value, schema any, modes []CheckMode, schemaOnly bool) (*Result, error) {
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
	var store *SchemaStorage
	if schemaOnly {
		store = NewSchemaStorage(WithLimits(v.limits))
	} else {
		store = v.configured.Clone()
	}
	if !schemaOnly && v.storage != nil {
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
		validatedRoots:   make(map[*schemaNode]bool),
		work:             min(max(v.limits.MaxDocumentBytes, v.limits.MaxSchemaBytes), int(^uint(0)>>1)/8) * 8,
		diagnosticBudget: min(max(min(v.limits.MaxErrors, 2048)*512, 4096), v.limits.MaxDocumentBytes),
		defaultBudget:    v.limits.MaxDocumentBytes,
	}
	e.run(&owned, root, schemaOnly)
	if e.fatal != nil {
		return nil, e.fatal
	}
	if e.failures != 0 && len(e.errors) == 0 {
		e.errors = []ValidationError{e.first}
	}
	result := &Result{value: owned, errors: deduplicate(e.errors)}
	if !result.Valid() && mode&CheckModeExceptions != 0 {
		return result, &ValidationFailureError{Violation: result.errors[0]}
	}
	return result, nil
}

// stopValidation unwinds the evaluator after a committed exception or an invalid
// meta-schema result. Speculative branch failures are handled by try.
type stopValidation struct{}

func (e *evaluation) run(value *any, root *schemaNode, schemaOnly bool) {
	defer func() {
		if stopped := recover(); stopped != nil {
			if _, ok := stopped.(stopValidation); !ok {
				panic(stopped)
			}
		}
	}()
	e.validateResource(root)
	if e.fatal != nil {
		return
	}
	if schemaOnly {
		e.checkPatterns(root.doc)
	} else {
		e.eval(value, root, nil, 0)
	}
}

func (e *evaluation) validateResource(root *schemaNode) {
	if e.fatal != nil || root == nil || e.context == ErrorSchemaValidation ||
		e.mode&CheckModeValidateSchema == 0 || e.validatedRoots[root] {
		return
	}
	e.validatedRoots[root] = true
	meta, err := embeddedMetaSchema(root.policy.Draft.WithoutFragment())
	if err != nil {
		e.fatal = schemaInputError(err)
		return
	}

	mode, context, resolution, active, speculative := e.mode, e.context, e.resolution, e.active, e.speculative
	defer func() {
		e.mode, e.context, e.resolution, e.active, e.speculative = mode, context, resolution, active, speculative
		e.fatal = schemaInputError(e.fatal)
	}()
	if e.metaResolution == nil {
		e.metaResolution = newResolution(NewSchemaStorage(WithLimits(e.v.limits)))
	}
	e.resolution, e.context = e.metaResolution, ErrorSchemaValidation
	e.active = make(map[visit]bool)
	e.mode = (mode &^ (mutationModes | CheckModeTypeCast | CheckModeDisableFormat)) | CheckModeStrict
	e.speculative = 0

	previousErrors, previousFailures, previousFirst := e.errors, e.failures, e.first
	e.errors, e.failures, e.first = nil, 0, ValidationError{}
	schema := root.raw
	e.eval(&schema, meta, nil, 0)
	if e.failures != 0 && e.fatal == nil {
		if len(e.errors) == e.v.limits.MaxErrors {
			e.errors[len(e.errors)-1] = plainFailure(ErrorSchemaValidation, ConstraintInvalidSchema)
		} else {
			e.errors = append(e.errors, plainFailure(ErrorSchemaValidation, ConstraintInvalidSchema))
		}
		panic(stopValidation{})
	}
	e.errors, e.failures, e.first = previousErrors, previousFailures, previousFirst
}

func invalidSchemaResult(value any, mode CheckMode, err error) (*Result, error) {
	if mode&CheckModeValidateSchema == 0 || err != ErrInvalidSchema {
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

// A linked path provides a fixed-size identity for cycle detection. Only
// diagnostics that fit the byte budget materialize the full path.
type instancePath struct {
	parent *instancePath
	key    string
	depth  int
}

func (p *instancePath) child(key string) *instancePath {
	depth := 1
	if p != nil {
		depth += p.depth
	}
	return &instancePath{parent: p, key: key, depth: depth}
}

func (p *instancePath) pointer() JSONPointer {
	if p == nil {
		return JSONPointer{}
	}
	parts := make([]string, p.depth)
	for ; p != nil; p = p.parent {
		parts[p.depth-1] = p.key
	}
	return JSONPointer{paths: parts}
}

type visit struct {
	node *schemaNode
	path *instancePath
}

type evaluation struct {
	v                                *Validator
	resolution, metaResolution       *resolution
	mode                             CheckMode
	context                          ErrorContext
	active                           map[visit]bool
	errors                           []ValidationError
	first                            ValidationError
	failures, comparisons, work      int
	speculative                      int
	diagnosticBudget, defaultBudget  int
	fatal                            error
	checked                          map[*schemaDocument]bool
	validatedRoots                   map[*schemaNode]bool
	schemaPatterns, documentPatterns evaluationPatterns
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

func plainFailure(context ErrorContext, name ConstraintName) ValidationError {
	message := constraintMessages[name]
	if strings.Contains(message, "%") {
		message = "Constraint failed"
	}
	return ValidationError{
		Message: strings.ToUpper(message[:1]) + message[1:], Context: context,
		Constraint: ConstraintDetail{Name: string(name), Params: map[string]any{}},
	}
}

// reserveDiagnostic charges an upper bound for retained fields and their JSON
// deduplication key. It avoids formatting or copying rejected diagnostics while
// still spending evaluation work on every traversed node.
func (e *evaluation) reserveDiagnostic(path *instancePath, template string, pairs []any) bool {
	if !e.spend(1) {
		return false
	}
	budget := e.diagnosticBudget - 256 - len(template)*2
	if !e.chargeDiagnosticPath(&budget, path) {
		return false
	}
	for i := 0; i < len(pairs); i += 2 {
		if !e.spend(1) {
			return false
		}
		budget -= len(pairs[i].(string)) + 16
		if !e.chargeDiagnosticValue(&budget, pairs[i+1]) {
			return false
		}
	}
	e.diagnosticBudget = budget
	return true
}

func chargeDiagnosticText(budget *int, text string, multiplier int) bool {
	if *budget < 0 || len(text) > *budget/multiplier {
		return false
	}
	*budget -= len(text) * multiplier
	return true
}

func (e *evaluation) chargeDiagnosticPath(budget *int, path *instancePath) bool {
	for ; path != nil; path = path.parent {
		if !e.spend(1) {
			return false
		}
		*budget -= 32
		if !chargeDiagnosticText(budget, path.key, 24) {
			return false
		}
	}
	return *budget >= 0
}

type quotedDiagnostic string

func (e *evaluation) chargeDiagnosticValue(budget *int, value any) bool {
	if !e.spend(1) {
		return false
	}
	*budget -= 32
	if *budget < 0 {
		return false
	}
	switch v := value.(type) {
	case string:
		return chargeDiagnosticText(budget, v, 32)
	case quotedDiagnostic:
		return chargeDiagnosticText(budget, string(v), 64)
	case json.Number:
		return chargeDiagnosticText(budget, string(v), 2)
	case *instancePath:
		return e.chargeDiagnosticPath(budget, v)
	case map[string]any:
		for key, child := range v {
			if !e.spend(1) || !chargeDiagnosticText(budget, key, 64) || !e.chargeDiagnosticValue(budget, child) {
				return false
			}
		}
	case []any:
		for _, child := range v {
			if !e.spend(1) || !e.chargeDiagnosticValue(budget, child) {
				return false
			}
		}
	}
	return true
}

func (e *evaluation) typeDiagnosticFits(alternatives int) bool {
	// Every supported type name and its surrounding wording take at most
	// sixteen bytes, before reserving space for JSON-escaped diagnostics.
	return alternatives <= e.diagnosticBudget/(16*32)
}

func (e *evaluation) fail(path *instancePath, name ConstraintName, pairs ...any) {
	if e.fatal != nil {
		return
	}
	e.failures++
	if e.speculative != 0 {
		return
	}
	if e.failures == 1 {
		e.first = plainFailure(e.context, name)
	}
	message := constraintMessages[name]
	if len(pairs) == 0 && strings.Contains(message, "%") {
		message = "Constraint failed"
	}
	if len(e.errors) < e.v.limits.MaxErrors && e.reserveDiagnostic(path, message, pairs) {
		params := make(map[string]any, len(pairs)/2)
		args := make([]any, 0, strings.Count(message, "%"))
		for i := 0; i < len(pairs); i += 2 {
			key, value := pairs[i].(string), pairs[i+1]
			switch v := value.(type) {
			case *instancePath:
				value = v.pointer().ToPropertyPath()
			case quotedDiagnostic:
				value = strconv.Quote(string(v))
			case map[string]any, []any:
				value, _ = copyJSONValue(value, e.v.limits.MaxDepth, e.v.limits.MaxSchemaBytes)
			}
			params[key] = value
			if len(args) == cap(args) {
				continue
			}
			switch value.(type) {
			case nil, map[string]any, []any:
				encoded, _ := json.Marshal(value)
				args = append(args, string(encoded))
			default:
				args = append(args, value)
			}
		}
		if len(args) != 0 {
			message = fmt.Sprintf(message, args...)
		}
		pointer := path.pointer()
		e.errors = append(e.errors, ValidationError{
			Property: pointer.ToPropertyPath(), Pointer: pointer.Pointer(),
			Message:    strings.ToUpper(message[:1]) + message[1:],
			Constraint: ConstraintDetail{Name: string(name), Params: params}, Context: e.context,
		})
	}
	if e.mode&CheckModeExceptions != 0 {
		panic(stopValidation{})
	}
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
	copy, err := copyValue(reflect.ValueOf(value), 0, e.v.limits.MaxDepth, 1, &e.work)
	if err != nil {
		e.fatal = err
	}
	return copy
}

func (e *evaluation) copyDefault(value any, depth, keyBytes int) (any, int) {
	// Charge the new collection entry as well as the normalized value, even
	// when the value is null or a small scalar.
	const nodeBytes = 17
	budget := min(e.defaultBudget, e.work)
	if keyBytes > budget {
		e.fatal = ErrInputTooLarge
		return nil, 0
	}
	remaining := budget - keyBytes
	copied, err := copyValue(reflect.ValueOf(value), depth, e.v.limits.MaxDepth, nodeBytes, &remaining)
	if err != nil {
		e.fatal = err
		return nil, 0
	}
	cost := budget - remaining
	e.work -= cost
	e.defaultBudget -= cost
	return copied, cost
}
