package laraveljsonschema

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	laravel "go.laravel.com"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

// Package installs the per-application JSON Schema validator.
type Package struct {
	configure []func(*Config)
}

// New creates a [Package]. Configure callbacks run after Laravel reads the
// JSON_SCHEMA_* environment variables.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register validates the configuration and schemas before installing the application service.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return fmt.Errorf("laraveljsonschema: %w: construct the package with New", jsonschema.ErrInvalidConfig)
	}
	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	if err := app.Env().Err(); err != nil {
		return fmt.Errorf("laraveljsonschema: %w: %w", jsonschema.ErrInvalidConfig, err)
	}
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	svc, err := newService(cfg)
	if err != nil {
		return fmt.Errorf("laraveljsonschema: %w", err)
	}
	app.Services(svc)
	return nil
}

type service struct {
	validator *jsonschema.Validator
	config    Config
}

func newService(cfg Config) (*service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	cfg.Schemas = maps.Clone(cfg.Schemas)
	cfg.SchemaJSON = maps.Clone(cfg.SchemaJSON)
	cfg.CustomFormats = maps.Clone(cfg.CustomFormats)
	schemas := make(map[string]any, len(cfg.Schemas)+len(cfg.SchemaJSON))
	copier := schemaCopier(cfg.Limits)
	for _, uri := range slices.Sorted(maps.Keys(cfg.Schemas)) {
		schema, err := copySchema(copier, cfg.Schemas[uri])
		if err != nil {
			return nil, fmt.Errorf("%w: schema %q: %w", jsonschema.ErrInvalidConfig, uri, err)
		}
		cfg.Schemas[uri] = schema
		schemas[uri] = schema
	}
	for _, uri := range slices.Sorted(maps.Keys(cfg.SchemaJSON)) {
		raw := cfg.SchemaJSON[uri]
		schema, err := jsonschema.DecodeJSONWithLimits(raw, cfg.Limits.MaxSchemaBytes, cfg.Limits.MaxDepth)
		if err != nil {
			return nil, fmt.Errorf("%w: schema %q: %w", jsonschema.ErrInvalidConfig, uri, err)
		}
		cfg.SchemaJSON[uri] = slices.Clone(raw)
		schemas[uri] = schema
	}

	options := []jsonschema.Option{
		jsonschema.WithLimits(cfg.Limits),
		jsonschema.WithCheckMode(cfg.CheckMode()),
		jsonschema.WithPredefinedSchemas(schemas),
		jsonschema.WithRetriever(cfg.Retriever),
	}
	if cfg.DefaultDialect != "" {
		options = append(options, jsonschema.WithDefaultDialect(cfg.DefaultDialect))
	}
	for name, check := range cfg.CustomFormats {
		options = append(options, jsonschema.WithCustomFormat(name, check))
	}
	validator := jsonschema.NewValidator(options...)
	// NewValidator reports registry compilation errors on its first call.
	// A boolean schema and a null document exercise that path without resolving
	// references, calling custom formats, or applying the configured mode.
	if _, err := validator.Validate(nil, true, jsonschema.CheckModeNone); err != nil {
		return nil, err
	}
	if cfg.ValidateSchema {
		for _, uri := range slices.Sorted(maps.Keys(schemas)) {
			result, err := validator.ValidateSchema(schemas[uri])
			if err != nil {
				return nil, fmt.Errorf("%w: schema %q: %w", jsonschema.ErrInvalidConfig, uri, err)
			}
			if !result.Valid() {
				first := result.Errors()[0]
				return nil, fmt.Errorf("%w: schema %q: %w at %q: %s", jsonschema.ErrInvalidConfig, uri,
					jsonschema.ErrInvalidSchema, first.Pointer, first.Message)
			}
		}
	}
	return &service{validator: validator, config: cfg}, nil
}

// schemaCopier uses the core's bounded normalization with the schema budget.
func schemaCopier(limits jsonschema.Limits) *jsonschema.Validator {
	limits.MaxDocumentBytes = limits.MaxSchemaBytes
	return jsonschema.NewValidator(jsonschema.WithLimits(limits))
}

func copySchema(copier *jsonschema.Validator, schema any) (any, error) {
	result, err := copier.Validate(schema, true)
	if err != nil {
		return nil, err
	}
	return result.Value(), nil
}

func cloneSchema(schema any) any {
	switch value := schema.(type) {
	case map[string]any:
		object := maps.Clone(value)
		for key, child := range object {
			object[key] = cloneSchema(child)
		}
		return object
	case []any:
		array := slices.Clone(value)
		for i, child := range array {
			array[i] = cloneSchema(child)
		}
		return array
	default:
		return value
	}
}

func serviceFrom(ctx context.Context) *service {
	return laravel.ServicesOf[*service](ctx)
}

// From returns the application's validator. Like [laravel.ServicesOf], it
// panics if ctx has no application scope or the package was not registered.
func From(ctx context.Context) *jsonschema.Validator {
	return serviceFrom(ctx).validator
}

// ConfigFrom returns a copy of the validated configuration, including copies
// of its maps, nested Go schema values, and encoded schema bytes.
func ConfigFrom(ctx context.Context) Config {
	cfg := serviceFrom(ctx).config
	cfg.Schemas = maps.Clone(cfg.Schemas)
	for uri, schema := range cfg.Schemas {
		cfg.Schemas[uri] = cloneSchema(schema)
	}
	cfg.SchemaJSON = maps.Clone(cfg.SchemaJSON)
	for uri, raw := range cfg.SchemaJSON {
		cfg.SchemaJSON[uri] = slices.Clone(raw)
	}
	cfg.CustomFormats = maps.Clone(cfg.CustomFormats)
	return cfg
}

// Validate checks a JSON-compatible Go value with the application's validator.
// PHP equivalent: JsonSchema\Validator::validate.
func Validate(ctx context.Context, value any, schema any, modes ...jsonschema.CheckMode) (*jsonschema.Result, error) {
	return From(ctx).Validate(value, schema, modes...)
}

// ValidateJSON checks encoded JSON with the application's validator.
// PHP equivalent: json_decode followed by JsonSchema\Validator::validate.
func ValidateJSON(ctx context.Context, data, schema []byte, modes ...jsonschema.CheckMode) (*jsonschema.Result, error) {
	return From(ctx).ValidateJSON(data, schema, modes...)
}

// ValidateByRef checks a value using a reference to a registered schema.
// PHP equivalent: JsonSchema\Validator::validate with a $ref schema.
func ValidateByRef(ctx context.Context, value any, uri string, modes ...jsonschema.CheckMode) (*jsonschema.Result, error) {
	if strings.TrimSpace(uri) == "" {
		return nil, jsonschema.ErrNoSchema
	}
	return Validate(ctx, value, map[string]any{"$ref": uri}, modes...)
}

// Coerce validates with type coercion and returns the transformed copy.
// PHP equivalent: JsonSchema\Validator::coerce.
func Coerce(ctx context.Context, value any, schema any) (any, *jsonschema.Result, error) {
	return From(ctx).Coerce(value, schema)
}
