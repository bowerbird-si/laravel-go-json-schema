package laraveljsonschema

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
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
	schema, err := inlineSchema(r.schema, svc.config.Limits.MaxSchemaBytes)
	if err != nil {
		return misconfigured(ctx, field, err)
	}

	message := svc.config.Message
	if strings.TrimSpace(r.message) != "" {
		message = r.message
	}
	document, err := decodeDocument(field.Value, svc.config.Limits.MaxDocumentBytes)
	if err != nil {
		return field.Fail(message)
	}

	var modes []jsonschema.CheckMode
	if r.mode != nil {
		modes = []jsonschema.CheckMode{*r.mode}
	}
	result, err := svc.validator.Validate(document, schema, modes...)
	if result != nil && result.ErrorMask()&jsonschema.ErrorSchemaValidation != 0 {
		return misconfigured(ctx, field, jsonschema.ErrInvalidSchema)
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

func inlineSchema(schema any, limit int) (any, error) {
	var err error
	switch raw := schema.(type) {
	case []byte:
		schema, err = decodeBytes(raw, limit)
	case json.RawMessage:
		schema, err = decodeBytes(raw, limit)
	case string:
		schema, err = decodeString(raw, limit)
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

func decodeString(raw string, limit int) (any, error) {
	if len(raw) > limit {
		return nil, jsonschema.ErrInputTooLarge
	}
	return jsonschema.DecodeJSON([]byte(raw))
}

func decodeDocument(value any, limit int) (any, error) {
	switch raw := value.(type) {
	case string:
		return decodeString(raw, limit)
	case []byte:
		return decodeBytes(raw, limit)
	case json.RawMessage:
		return decodeBytes(raw, limit)
	default:
		// Encode structured fields with Go's JSON tags and marshalers, stopping
		// the stream if the encoded document cannot fit the byte budget.
		dst := limitedBuffer{remaining: limit}
		if err := jsonv2.MarshalWrite(&dst, value, json.DefaultOptionsV1(), jsontext.AllowInvalidUTF8(false)); err != nil {
			return nil, err
		}
		return jsonschema.DecodeJSON(dst.buf.Bytes())
	}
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
	// A retrieval error can wrap one of the input errors. Its outer
	// classification still makes it a schema configuration error.
	for _, kind := range []error{
		jsonschema.ErrInvalidConfig, jsonschema.ErrInvalidSchema, jsonschema.ErrNoSchema,
		jsonschema.ErrRemoteRefDisabled, jsonschema.ErrUnresolvableRef, jsonschema.ErrCyclicRef,
		jsonschema.ErrUnsupportedDraft, jsonschema.ErrInvalidPattern, jsonschema.ErrPatternTooLong,
	} {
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
	return &web.Error{Status: http.StatusInternalServerError, Message: misconfiguredMessage, Err: err}
}
