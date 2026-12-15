package laraveljsonschema

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

const misconfiguredMessage = "JSON Schema validation is misconfigured."

// ValidationRule checks a Laravel field with the application's JSON Schema validator.
// PHP equivalent: calling JsonSchema\Validator::validate from a custom rule.
type ValidationRule struct {
	schema         any
	mode           *jsonschema.CheckMode
	message        string
	includeDetails bool
}

var _ validation.Rule = ValidationRule{}

// Rule returns a rule for a boolean schema, a schema object, or JSON encoding
// either form. Treat Go schema maps as read-only after passing them to Rule.
// For a form with a json.RawMessage field, decode the request with
// [web.Request.JSONInto] before applying Laravel's [validation.Validate].
func Rule(schema any) ValidationRule {
	switch value := schema.(type) {
	case []byte:
		schema = slices.Clone(value)
	case json.RawMessage:
		schema = slices.Clone(value)
	}
	return ValidationRule{schema: schema}
}

// RuleRef returns a rule for a reference to a registered URI or name.
// For example, pass RuleRef("profile") to rule.Field for a schema registered as "profile".
func RuleRef(uri string) ValidationRule {
	if strings.TrimSpace(uri) == "" {
		return Rule(nil)
	}
	return Rule(map[string]any{"$ref": uri})
}

// Mode returns a copy with the given check mode replacing the application mode.
func (r ValidationRule) Mode(mode jsonschema.CheckMode) ValidationRule {
	r.mode = &mode
	return r
}

// Message returns a copy with an overridden failure template. The template
// can use :attribute for the field label.
func (r ValidationRule) Message(msg string) ValidationRule {
	r.message = msg
	return r
}

// IncludeDetails returns a copy that optionally appends the first document
// violation's pointer and message. Enable it only when document and schema
// values referenced by violation messages may be disclosed to the client.
func (r ValidationRule) IncludeDetails(enabled bool) ValidationRule {
	r.includeDetails = enabled
	return r
}

// Implicit tells Laravel to run the rule for supplied blank values, such as a
// string containing no JSON. Validate accepts nil to leave presence to rule.Required.
func (r ValidationRule) Implicit() bool { return true }

// Validate checks a non-nil field, treating strings and byte slices as encoded
// JSON. Successful coercion and default application do not mutate the field.
func (r ValidationRule) Validate(ctx context.Context, field validation.Field) error {
	if field.Value == nil {
		return nil
	}

	svc := serviceFrom(ctx)
	schema, err := inlineSchema(r.schema, svc.config.Limits)
	if err != nil {
		return misconfigured(ctx, field, err)
	}

	message := svc.config.Message
	if strings.TrimSpace(r.message) != "" {
		message = r.message
	}
	document, err := decodeDocument(field.Value, svc.config.Limits)
	if err != nil {
		return field.Fail(message)
	}

	var modes []jsonschema.CheckMode
	if r.mode != nil {
		modes = []jsonschema.CheckMode{*r.mode}
	}
	result, err := svc.validator.Validate(document, schema, modes...)
	if result != nil && result.ErrorMask()&jsonschema.ErrorSchemaValidation != 0 {
		if err == nil {
			first := result.ErrorsFor(jsonschema.ErrorSchemaValidation)[0]
			err = fmt.Errorf("%w at %q: %s", jsonschema.ErrInvalidSchema, first.Pointer, first.Message)
		}
		return misconfigured(ctx, field, err)
	}
	switch {
	case err != nil && !documentError(err):
		return misconfigured(ctx, field, err)
	case result != nil && !result.Valid():
		if docErrs := result.ErrorsFor(jsonschema.ErrorDocumentValidation); r.includeDetails && len(docErrs) > 0 {
			return detailedFailure(message, docErrs[0])
		}
		return field.Fail(message)
	case err != nil:
		return field.Fail(message)
	default:
		return nil
	}
}

func inlineSchema(schema any, limits jsonschema.Limits) (any, error) {
	var err error
	switch raw := schema.(type) {
	case []byte:
		schema, err = jsonschema.DecodeJSONWithLimits(raw, limits.MaxSchemaBytes, limits.MaxDepth)
	case json.RawMessage:
		schema, err = jsonschema.DecodeJSONWithLimits(raw, limits.MaxSchemaBytes, limits.MaxDepth)
	case string:
		schema, err = decodeString(raw, limits.MaxSchemaBytes, limits.MaxDepth)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", jsonschema.ErrInvalidSchema, err)
	}
	switch schema.(type) {
	case nil:
		return nil, jsonschema.ErrNoSchema
	case map[string]any, bool:
		return schema, nil
	default:
		return nil, jsonschema.ErrInvalidSchema
	}
}

func decodeString(raw string, limit, depth int) (any, error) {
	if len(raw) > limit {
		return nil, jsonschema.ErrInputTooLarge
	}
	return jsonschema.DecodeJSONWithLimits([]byte(raw), limit, depth)
}

func decodeDocument(value any, limits jsonschema.Limits) (any, error) {
	switch raw := value.(type) {
	case string:
		return decodeString(raw, limits.MaxDocumentBytes, limits.MaxDepth)
	case []byte:
		return jsonschema.DecodeJSONWithLimits(raw, limits.MaxDocumentBytes, limits.MaxDepth)
	case json.RawMessage:
		return jsonschema.DecodeJSONWithLimits(raw, limits.MaxDocumentBytes, limits.MaxDepth)
	default:
		remaining := limits.MaxDocumentBytes
		return copyDocument(value, limits.MaxDepth, &remaining)
	}
}

// copyDocument preflights ordinary form fields without serializing them. It
// keeps the JSON number representation used by the binder's previous round trip.
func copyDocument(value any, depth int, remaining *int) (any, error) {
	if depth < 0 {
		return nil, jsonschema.ErrMaxDepthExceeded
	}
	if !chargeDocument(remaining, 1) {
		return nil, jsonschema.ErrInputTooLarge
	}
	switch raw := value.(type) {
	case map[string]any:
		if raw == nil {
			return nil, nil
		}
		if len(raw) > *remaining {
			return nil, jsonschema.ErrInputTooLarge
		}
		object := make(map[string]any, len(raw))
		for key, child := range raw {
			if !chargeDocument(remaining, len(key)) {
				return nil, jsonschema.ErrInputTooLarge
			}
			copied, err := copyDocument(child, depth-1, remaining)
			if err != nil {
				return nil, err
			}
			object[key] = copied
		}
		return object, nil
	case []any:
		if raw == nil {
			return nil, nil
		}
		if len(raw) > *remaining {
			return nil, jsonschema.ErrInputTooLarge
		}
		array := make([]any, len(raw))
		for i, child := range raw {
			copied, err := copyDocument(child, depth-1, remaining)
			if err != nil {
				return nil, err
			}
			array[i] = copied
		}
		return array, nil
	case nil, bool, int, int64:
		return value, nil
	case string:
		if !chargeDocument(remaining, len(raw)) {
			return nil, jsonschema.ErrInputTooLarge
		}
		return raw, nil
	case float64:
		if math.IsInf(raw, 0) || math.IsNaN(raw) {
			return nil, jsonschema.ErrInvalidJSON
		}
		format := byte('f')
		if absolute := math.Abs(raw); absolute != 0 && (absolute < 1e-6 || absolute >= 1e21) {
			format = 'e'
		}
		return copyDocumentNumber(json.Number(strconv.FormatFloat(raw, format, -1, 64)), remaining)
	case json.Number:
		return copyDocumentNumber(raw, remaining)
	default:
		if copied, handled, err := copyOrdinaryContainer(value, depth, remaining); handled {
			return copied, err
		}
		// Encode custom Go types with JSON tags and marshalers, stopping the
		// stream if the encoded value cannot fit the remaining budget.
		dst := limitedBuffer{remaining: *remaining}
		if err := jsonv2.MarshalWrite(&dst, value, json.DefaultOptionsV1(), jsontext.AllowInvalidUTF8(false)); err != nil {
			return nil, err
		}
		*remaining = dst.remaining
		return jsonschema.DecodeJSONWithLimits(dst.buf.Bytes(), dst.buf.Len(), depth)
	}
}

var (
	jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
)

func hasCustomMarshaler(t reflect.Type) bool {
	return t.Implements(jsonMarshalerType) || t.Implements(textMarshalerType) ||
		reflect.PointerTo(t).Implements(jsonMarshalerType) || reflect.PointerTo(t).Implements(textMarshalerType)
}

// copyOrdinaryContainer preflights ordinary typed Go slices, arrays, maps with
// string keys, and basic scalars without allocating through MarshalWrite.
func copyOrdinaryContainer(value any, depth int, remaining *int) (any, bool, error) {
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return nil, true, nil
	}
	rt := rv.Type()
	if hasCustomMarshaler(rt) {
		return nil, false, nil
	}
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil, true, nil
		}
		copied, err := copyDocument(rv.Elem().Interface(), depth, remaining)
		return copied, true, err
	case reflect.Bool:
		return rv.Bool(), true, nil
	case reflect.String:
		s := rv.String()
		if !chargeDocument(remaining, len(s)) {
			return nil, true, jsonschema.ErrInputTooLarge
		}
		return s, true, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), true, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		copied, err := copyDocumentNumber(json.Number(strconv.FormatUint(rv.Uint(), 10)), remaining)
		return copied, true, err
	case reflect.Float32, reflect.Float64:
		bits := 64
		if rv.Kind() == reflect.Float32 {
			bits = 32
		}
		f := rv.Float()
		if math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, true, jsonschema.ErrInvalidJSON
		}
		format := byte('f')
		if absolute := math.Abs(f); absolute != 0 && (absolute < 1e-6 || absolute >= 1e21) {
			format = 'e'
		}
		copied, err := copyDocumentNumber(json.Number(strconv.FormatFloat(f, format, -1, bits)), remaining)
		return copied, true, err
	case reflect.Slice, reflect.Array:
		// Preserve Go JSON base64 semantics for []byte when nested in a container.
		if rv.Kind() == reflect.Slice && rt.Elem().Kind() == reflect.Uint8 {
			return nil, false, nil
		}
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return nil, true, nil
		}
		n := rv.Len()
		if n > *remaining {
			return nil, true, jsonschema.ErrInputTooLarge
		}
		out := make([]any, n)
		for i := range n {
			copied, err := copyDocument(rv.Index(i).Interface(), depth-1, remaining)
			if err != nil {
				return nil, true, err
			}
			out[i] = copied
		}
		return out, true, nil
	case reflect.Map:
		if rt.Key().Kind() != reflect.String {
			return nil, false, nil
		}
		if rv.IsNil() {
			return nil, true, nil
		}
		n := rv.Len()
		if n > *remaining {
			return nil, true, jsonschema.ErrInputTooLarge
		}
		out := make(map[string]any, n)
		iter := rv.MapRange()
		for iter.Next() {
			k := iter.Key().String()
			if !chargeDocument(remaining, len(k)) {
				return nil, true, jsonschema.ErrInputTooLarge
			}
			copied, err := copyDocument(iter.Value().Interface(), depth-1, remaining)
			if err != nil {
				return nil, true, err
			}
			out[k] = copied
		}
		return out, true, nil
	default:
		return nil, false, nil
	}
}

func chargeDocument(remaining *int, bytes int) bool {
	*remaining -= bytes
	return *remaining >= 0
}

func copyDocumentNumber(number json.Number, remaining *int) (any, error) {
	if !chargeDocument(remaining, len(number)) {
		return nil, jsonschema.ErrInputTooLarge
	}
	return number, nil
}

type limitedBuffer struct {
	buf       bytes.Buffer
	remaining int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.remaining {
		return 0, jsonschema.ErrInputTooLarge
	}
	b.remaining -= len(p)
	return b.buf.Write(p)
}

func documentError(err error) bool {
	for _, kind := range schemaErrorKinds {
		if errors.Is(err, kind) {
			return false
		}
	}
	return errors.Is(err, jsonschema.ErrValidationFailed) ||
		errors.Is(err, jsonschema.ErrInvalidJSON) || errors.Is(err, jsonschema.ErrInputTooLarge) ||
		errors.Is(err, jsonschema.ErrMaxDepthExceeded) || errors.Is(err, jsonschema.ErrMaxRefStepsExceeded)
}

func detailedFailure(template string, violation jsonschema.ValidationError) error {
	// Replacement values are inserted literally by Laravel and cannot inject
	// message placeholders. Quote control characters and bound the output size.
	message := quoteDetail(violation.Message)
	return &validation.Failure{
		Message: template + " (:schema_detail)",
		Replace: map[string]string{
			"schema_detail": quoteDetail(violation.Pointer) + ": " + message[1:len(message)-1],
		},
	}
}

func quoteDetail(value string) string {
	const maxRunes = 160
	n := 0
	for end := range value {
		if n == maxRunes {
			return strconv.QuoteToASCII(value[:end] + "…")
		}
		n++
	}
	return strconv.QuoteToASCII(value)
}

func misconfigured(ctx context.Context, field validation.Field, err error) error {
	slog.ErrorContext(ctx, "JSON Schema rule failed", "field", field.Path, "error", err)
	return &web.Error{Status: http.StatusInternalServerError, Message: misconfiguredMessage, Err: sanitizeSchemaError(err)}
}

var schemaErrorKinds = []error{
	jsonschema.ErrInvalidConfig, jsonschema.ErrInvalidSchema, jsonschema.ErrNoSchema,
	jsonschema.ErrRemoteRefDisabled, jsonschema.ErrUnresolvableRef, jsonschema.ErrCyclicRef,
	jsonschema.ErrUnsupportedDraft, jsonschema.ErrInvalidPattern, jsonschema.ErrPatternTooLong,
}

func sanitizeSchemaError(err error) error {
	for _, kind := range schemaErrorKinds {
		if errors.Is(err, kind) {
			return kind
		}
	}
	for _, kind := range []error{jsonschema.ErrInputTooLarge, jsonschema.ErrMaxDepthExceeded,
		jsonschema.ErrInvalidJSON, jsonschema.ErrMaxRefStepsExceeded} {
		if errors.Is(err, kind) {
			return kind
		}
	}
	return jsonschema.ErrInvalidSchema
}
