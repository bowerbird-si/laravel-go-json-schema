package jsonschema

import (
	"errors"
	"fmt"
)

// CheckMode combines validator options. PHP equivalent: JsonSchema\Constraints\Constraint::CHECK_MODE_*.
type CheckMode uint32

const (
	// CheckModeNone supplies no option flags. PHP equivalent: Constraint::CHECK_MODE_NONE.
	CheckModeNone CheckMode = 0
	// CheckModeNormal enables regular validation. PHP equivalent: Constraint::CHECK_MODE_NORMAL.
	CheckModeNormal CheckMode = 1 << (iota - 1)
	// CheckModeTypeCast accepts PHP-style array and object representations. PHP equivalent: Constraint::CHECK_MODE_TYPE_CAST.
	CheckModeTypeCast
	// CheckModeCoerceTypes converts values to declared types where possible. PHP equivalent: Constraint::CHECK_MODE_COERCE_TYPES.
	CheckModeCoerceTypes
	// CheckModeApplyDefaults inserts schema defaults. PHP equivalent: Constraint::CHECK_MODE_APPLY_DEFAULTS.
	CheckModeApplyDefaults
	// CheckModeExceptions returns a ValidationFailureError for invalid results. PHP equivalent: Constraint::CHECK_MODE_EXCEPTIONS.
	CheckModeExceptions
	// CheckModeDisableFormat skips format assertions. PHP equivalent: Constraint::CHECK_MODE_DISABLE_FORMAT.
	CheckModeDisableFormat
	// CheckModeEarlyCoerce tries coercion in type declaration order. PHP equivalent: Constraint::CHECK_MODE_EARLY_COERCE.
	CheckModeEarlyCoerce
	// CheckModeOnlyRequiredDefaults limits default insertion to required properties. PHP equivalent: Constraint::CHECK_MODE_ONLY_REQUIRED_DEFAULTS.
	CheckModeOnlyRequiredDefaults
	// CheckModeValidateSchema checks the supplied schema against its meta-schema. PHP equivalent: Constraint::CHECK_MODE_VALIDATE_SCHEMA.
	CheckModeValidateSchema
	// CheckModeStrict uses the selected dialect without legacy extensions. PHP equivalent: Constraint::CHECK_MODE_STRICT.
	CheckModeStrict
)

// ErrorContext identifies where validation failed. PHP equivalent: JsonSchema\Validator::ERROR_*.
type ErrorContext int

const (
	// ErrorNone indicates no validation failures. PHP equivalent: JsonSchema\Validator::ERROR_NONE.
	ErrorNone ErrorContext = 0
	// ErrorDocumentValidation selects instance errors. PHP equivalent: JsonSchema\Validator::ERROR_DOCUMENT_VALIDATION.
	ErrorDocumentValidation ErrorContext = 1
	// ErrorSchemaValidation selects meta-schema errors. PHP equivalent: JsonSchema\Validator::ERROR_SCHEMA_VALIDATION.
	ErrorSchemaValidation ErrorContext = 2
	// ErrorAll selects all contexts. PHP equivalent: JsonSchema\Validator::ERROR_ALL.
	ErrorAll ErrorContext = -1
)

var (
	// ErrValidationFailed classifies assertion failures in exception mode. PHP equivalent: JsonSchema\Exception\ValidationException.
	ErrValidationFailed = errors.New("validation failed")
	// ErrInvalidSchema marks an invalid schema. PHP equivalent: JsonSchema\Exception\InvalidSchemaException.
	ErrInvalidSchema = errors.New("invalid schema")
	// ErrNoSchema indicates a missing schema.
	ErrNoSchema = errors.New("no schema supplied")
	// ErrRemoteRefDisabled indicates an unregistered reference with retrieval disabled.
	ErrRemoteRefDisabled = errors.New("external schema retrieval disabled")
	// ErrUnresolvableRef indicates a missing reference target. PHP equivalent: JsonSchema\Exception\UnresolvableJsonPointerException.
	ErrUnresolvableRef = errors.New("unresolvable schema reference")
	// ErrCyclicRef indicates a reference cycle at the same instance location.
	ErrCyclicRef = errors.New("cyclic schema reference")
	// ErrMaxDepthExceeded indicates nesting exceeds the configured depth.
	ErrMaxDepthExceeded = errors.New("maximum depth exceeded")
	// ErrMaxRefStepsExceeded indicates the validation exhausted its reference budget.
	ErrMaxRefStepsExceeded = errors.New("maximum reference steps exceeded")
	// ErrInvalidPattern indicates a pattern cannot be interpreted safely.
	ErrInvalidPattern = errors.New("invalid or unsupported regular expression")
	// ErrPatternTooLong indicates a pattern exceeds the configured byte limit.
	ErrPatternTooLong = errors.New("regular expression too long")
	// ErrInvalidJSON indicates malformed or unsupported JSON input. PHP equivalent: JsonSchema\Exception\JsonDecodingException.
	ErrInvalidJSON = errors.New("invalid JSON")
	// ErrInputTooLarge indicates input exceeds an applicable resource limit.
	ErrInputTooLarge = errors.New("input exceeds resource limit")
	// ErrInvalidConfig indicates invalid validator or storage configuration. PHP equivalent: JsonSchema\Exception\InvalidConfigException.
	ErrInvalidConfig = errors.New("invalid configuration")
	// ErrUnsupportedDraft indicates an unknown or unsupported dialect.
	ErrUnsupportedDraft = errors.New("unsupported schema dialect")
)

// schemaInputError preserves the specific failure while identifying its source.
func schemaInputError(err error) error {
	if err == nil || errors.Is(err, ErrInvalidSchema) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrInvalidSchema, err)
}

// ConstraintDetail describes the failed assertion. PHP equivalent: the constraint entry from JsonSchema\Validator::getErrors.
type ConstraintDetail struct {
	// Name is the assertion identifier, such as "required".
	Name string
	// Params contains the values used to construct the message.
	Params map[string]any
}

// ValidationError describes a single assertion failure. PHP equivalent: an entry from JsonSchema\Validator::getErrors.
type ValidationError struct {
	// Property is the dot/bracket property path.
	Property string
	// Pointer is the RFC 6901 pointer to the instance or schema location.
	Pointer string
	// Message is the human-readable assertion failure.
	Message string
	// Constraint supplies the identifier and parameters for the failure.
	Constraint ConstraintDetail
	// Context indicates whether the document or schema failed.
	Context ErrorContext
}

// ValidationFailureError carries the first assertion failure. PHP equivalent: JsonSchema\Exception\ValidationException.
type ValidationFailureError struct {
	// Violation is the first reported failure.
	Violation ValidationError
}

// Error returns the PHP-style exception message. PHP equivalent: ValidationException::getMessage.
func (e *ValidationFailureError) Error() string {
	return fmt.Sprintf("Error validating %s: %s", e.Violation.Pointer, e.Violation.Message)
}

// Unwrap returns ErrValidationFailed for errors.Is.
func (e *ValidationFailureError) Unwrap() error { return ErrValidationFailed }
