package laraveljsonschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/config"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

const defaultMessage = ":attribute does not match the JSON schema."

// Config configures the application's JSON Schema validator. Start with [DefaultConfig]
// or set individual fields in the callback passed to [New].
type Config struct {
	// DefaultDialect selects the draft for schemas that omit $schema. An empty value
	// uses the validator's mode-dependent default.
	DefaultDialect jsonschema.Draft
	// Strict enables strict, draft-specific validation.
	Strict bool
	// DisableFormat skips format assertions.
	DisableFormat bool
	// ValidateSchema checks the supplied schema against its meta-schema.
	ValidateSchema bool
	// CoerceTypes enables type coercion in the validation result.
	CoerceTypes bool
	// ApplyDefaults inserts schema defaults in the validation result.
	ApplyDefaults bool
	// Limits bounds schema and document processing.
	Limits jsonschema.Limits
	// Schemas maps registration names or URIs to JSON-compatible Go schemas.
	Schemas map[string]any
	// SchemaJSON maps registration names or URIs to encoded JSON schemas.
	SchemaJSON map[string][]byte
	// Retriever optionally authorizes external reference retrieval. The default is nil.
	// An implementation must be safe for concurrent calls.
	Retriever jsonschema.Retriever
	// CustomFormats adds or overrides format checks. Each check must be safe for concurrent calls.
	CustomFormats map[string]func(string) bool
	// Message is the public failure template. Laravel replaces :attribute with the field label.
	Message string
}

// DefaultConfig returns the validator's standard limits and message with external retrieval disabled.
func DefaultConfig() Config {
	return Config{Limits: jsonschema.DefaultLimits(), Message: defaultMessage}
}

// CheckMode combines the configured flags for calls that supply no explicit mode.
// PHP equivalent: JsonSchema\Constraints\Factory::setConfig.
func (c Config) CheckMode() jsonschema.CheckMode {
	mode := jsonschema.CheckModeNormal
	for _, flag := range []struct {
		enabled bool
		mode    jsonschema.CheckMode
	}{
		{c.Strict, jsonschema.CheckModeStrict},
		{c.DisableFormat, jsonschema.CheckModeDisableFormat},
		{c.ValidateSchema, jsonschema.CheckModeValidateSchema},
		{c.CoerceTypes, jsonschema.CheckModeCoerceTypes},
		{c.ApplyDefaults, jsonschema.CheckModeApplyDefaults},
	} {
		if flag.enabled {
			mode |= flag.mode
		}
	}
	return mode
}

// Validate checks the settings before the application registers its schemas.
func (c Config) Validate() error {
	limits := c.Limits
	if limits.MaxDepth <= 0 || limits.MaxRefSteps <= 0 || limits.MaxErrors <= 0 ||
		limits.MaxPatternLength <= 0 || limits.MaxRegexCacheEntries <= 0 ||
		limits.MaxSchemaBytes <= 0 || limits.MaxDocumentBytes <= 0 || limits.MaxUniqueItemsComparisons <= 0 {
		return fmt.Errorf("%w: all resource limits must be positive", jsonschema.ErrInvalidConfig)
	}
	if c.DefaultDialect != "" {
		if _, err := parseDialect(string(c.DefaultDialect)); err != nil {
			return fmt.Errorf("%w: default dialect: %w", jsonschema.ErrInvalidConfig, err)
		}
	}
	if strings.TrimSpace(c.Message) == "" {
		return fmt.Errorf("%w: validation message is empty", jsonschema.ErrInvalidConfig)
	}
	for name, check := range c.CustomFormats {
		if name == "" || !utf8.ValidString(name) || strings.ContainsFunc(name, invalidFormatRune) || check == nil {
			return fmt.Errorf("%w: invalid custom format %q", jsonschema.ErrInvalidConfig, name)
		}
	}
	for uri := range c.Schemas {
		if strings.TrimSpace(uri) == "" {
			return fmt.Errorf("%w: empty schema name", jsonschema.ErrInvalidConfig)
		}
	}
	for uri, raw := range c.SchemaJSON {
		if strings.TrimSpace(uri) == "" {
			return fmt.Errorf("%w: empty schema name", jsonschema.ErrInvalidConfig)
		}
		if schema, exists := c.Schemas[uri]; exists {
			if err := c.checkDuplicate(uri, schema, raw); err != nil {
				return err
			}
		}
	}
	return nil
}

// String summarizes settings without printing schemas, the retriever, or the message.
func (c Config) String() string {
	return fmt.Sprintf("laraveljsonschema.Config{DefaultDialect:%q, CheckMode:%d, Limits:%+v, Schemas:%d, SchemaJSON:%d, CustomFormats:%d, ExternalRetrieval:%t}",
		c.DefaultDialect, c.CheckMode(), c.Limits, len(c.Schemas), len(c.SchemaJSON), len(c.CustomFormats), c.Retriever != nil)
}

// GoString returns the same redacted summary for %#v.
func (c Config) GoString() string { return c.String() }

func (c *Config) readFrom(env *config.Env) {
	c.DefaultDialect = env.Value("JSON_SCHEMA_DEFAULT_DIALECT", c.DefaultDialect, parseDialect)
	c.Strict = env.Bool("JSON_SCHEMA_STRICT", c.Strict)
	c.DisableFormat = env.Bool("JSON_SCHEMA_DISABLE_FORMAT", c.DisableFormat)
	c.ValidateSchema = env.Bool("JSON_SCHEMA_VALIDATE_SCHEMA", c.ValidateSchema)
	c.CoerceTypes = env.Bool("JSON_SCHEMA_COERCE_TYPES", c.CoerceTypes)
	c.ApplyDefaults = env.Bool("JSON_SCHEMA_APPLY_DEFAULTS", c.ApplyDefaults)
	c.Limits.MaxDepth = env.Value("JSON_SCHEMA_MAX_DEPTH", c.Limits.MaxDepth, parseLimit)
	c.Limits.MaxRefSteps = env.Value("JSON_SCHEMA_MAX_REF_STEPS", c.Limits.MaxRefSteps, parseLimit)
	c.Limits.MaxErrors = env.Value("JSON_SCHEMA_MAX_ERRORS", c.Limits.MaxErrors, parseLimit)
	c.Limits.MaxPatternLength = env.Value("JSON_SCHEMA_MAX_PATTERN_LENGTH", c.Limits.MaxPatternLength, parseLimit)
	c.Limits.MaxSchemaBytes = env.Value("JSON_SCHEMA_MAX_SCHEMA_BYTES", c.Limits.MaxSchemaBytes, parseLimit)
	c.Limits.MaxDocumentBytes = env.Value("JSON_SCHEMA_MAX_DOCUMENT_BYTES", c.Limits.MaxDocumentBytes, parseLimit)
	c.Message = env.String("JSON_SCHEMA_VALIDATION_MESSAGE", c.Message)
}

func invalidFormatRune(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }

func parseDialect(raw string) (jsonschema.Draft, error) {
	draft, err := jsonschema.ParseDraft(raw)
	if err != nil || draft == jsonschema.Draft202012 {
		return "", jsonschema.ErrUnsupportedDraft
	}
	return draft, nil
}

func parseLimit(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, errors.New("isn't a positive integer")
	}
	return n, nil
}

func (c Config) checkDuplicate(uri string, schema any, raw []byte) error {
	left, err := copySchema(schemaCopier(c.Limits), schema)
	if err != nil {
		return fmt.Errorf("%w: schema %q: %w", jsonschema.ErrInvalidConfig, uri, err)
	}
	right, err := jsonschema.DecodeJSONWithLimits(raw, c.Limits.MaxSchemaBytes, c.Limits.MaxDepth)
	if err != nil {
		return fmt.Errorf("%w: schema %q: %w", jsonschema.ErrInvalidConfig, uri, err)
	}
	// The encoding compares canonical objects independent of map order and Go
	// numeric types. Both inputs have already been bounded and normalized.
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		return fmt.Errorf("%w: conflicting schemas registered for %q", jsonschema.ErrInvalidConfig, uri)
	}
	return nil
}
