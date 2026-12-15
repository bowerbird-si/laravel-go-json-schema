# Validation and modes

Control JSON Schema draft selection, type coercion, default insertion, format checking, meta-schema validation, and structured error inspection with `CheckMode` flags.

## Supported drafts

Pass a schema with a `$schema` URI or set a fallback dialect with `jsonschema.WithDefaultDialect(draft)`:

| Constant | Canonical URI | Notes |
| --- | --- | --- |
| `jsonschema.Draft3` | `http://json-schema.org/draft-03/schema#` | Supports `disallow`, `extends`, `divisibleBy`, boolean `required`, `requires` |
| `jsonschema.Draft4` | `http://json-schema.org/draft-04/schema#` | Array `required`, boolean `exclusiveMinimum`/`exclusiveMaximum`, `id` |
| `jsonschema.Draft6` | `http://json-schema.org/draft-06/schema#` | Boolean schemas, `$id`, `const`, `contains`, `propertyNames`, numeric bounds |
| `jsonschema.Draft7` | `http://json-schema.org/draft-07/schema#` | Adds `if`/`then`/`else`, `contentEncoding`, `contentMediaType`, IRI and pointer formats |
| `jsonschema.Draft201909` | `https://json-schema.org/draft/2019-09/schema` | Adds `$defs`, `$anchor`, `$ref` sibling keywords, `dependentRequired`, `dependentSchemas`, `minContains`/`maxContains`, `unevaluatedProperties`, `unevaluatedItems`, `uuid`, `duration` |

When `CheckModeStrict` is enabled, the validator dispatches strictly according to `$schema` (or the configured default dialect, which defaults to `Draft6` in strict mode, matching `justinrainbow/json-schema`). Without `CheckModeStrict`, normal mode supports Draft-03 and Draft-04 schemas along with common extensions.

## CheckMode flags

Combine flags with bitwise OR (`|`) and pass them to `WithCheckMode` or per-call as arguments to `Validate`, `ValidatePtr`, or `ValidateJSON`:

| Flag | Behaviour |
| --- | --- |
| `CheckModeNormal` | Default validation without mutating values |
| `CheckModeTypeCast` | Treats empty arrays and maps loosely for object/array type checks |
| `CheckModeCoerceTypes` | Converts compatible strings, numbers, booleans, nulls, and single-element arrays to the expected schema type |
| `CheckModeEarlyCoerce` | Used with `CheckModeCoerceTypes`; coerces on the first matching type in a union `type` array instead of checking exact matches first |
| `CheckModeApplyDefaults` | Inserts deep-copied `default` values for missing object properties and array items |
| `CheckModeOnlyRequiredDefaults` | Used with `CheckModeApplyDefaults`; applies defaults only for required properties |
| `CheckModeExceptions` | Stops on the first failure and returns `*jsonschema.ValidationFailureError` wrapping `jsonschema.ErrValidationFailed` |
| `CheckModeDisableFormat` | Skips all `format` assertions |
| `CheckModeValidateSchema` | Validates the schema against its embedded meta-schema before validating the document |
| `CheckModeStrict` | Enforces strict draft rules (Draft-06, Draft-07, Draft 2019-09) |

## Type coercion and defaults

`Validate` and `ValidateJSON` never mutate the caller's Go maps or slices. Read the coerced or default-populated output from `result.Value()`, or use `ValidatePtr(&value, schema, mode)` to replace `*value` in place:

```go
validator := jsonschema.NewValidator()
document := []byte(`{"quantity":"2"}`)
schema := []byte(`{
	"type": "object",
	"properties": {
		"quantity": { "type": "integer", "minimum": 1 },
		"active": { "type": "boolean", "default": true }
	}
}`)

result, err := validator.ValidateJSON(
	document,
	schema,
	jsonschema.CheckModeCoerceTypes|jsonschema.CheckModeApplyDefaults,
)
if err != nil {
	return err
}
coerced := result.Value().(map[string]any)
```

Applied defaults are always deep-copied from the schema so mutating the returned map cannot affect future validations.

## Inspecting errors

Every validation violation is returned as a `jsonschema.ValidationError`:

- `Property`: dot/bracket path such as `items[0].price` (empty string at the root).
- `Pointer`: RFC 6901 JSON Pointer such as `/items/0/price` (empty string at the root).
- `Message`: human-readable constraint message matching `justinrainbow/json-schema`.
- `Constraint`: `ConstraintDetail{Name, Params}` with typed `ConstraintName` constants (`ConstraintType`, `ConstraintRequired`, `ConstraintMinimum`, and others).
- `Context`: `ErrorDocumentValidation` (`1`) or `ErrorSchemaValidation` (`2`).

Use `result.ErrorsFor(jsonschema.ErrorSchemaValidation)` and `result.ErrorMask()` to distinguish schema meta-validation failures from document violations.

## Format assertions

Format assertions are enabled by default unless `CheckModeDisableFormat` is set. Built-in formats cover `date`, `time`, `date-time`, `utc-millisec`, `duration`, `email`, `idn-email`, `hostname`, `host-name`, `idn-hostname`, `ipv4`, `ip-address`, `ipv6`, `uri`, `uriref`, `uri-reference`, `iri`, `iri-reference`, `uri-template`, `json-pointer`, `relative-json-pointer`, `uuid`, `regex`, `color`, `style`, and `phone`. Unknown format names succeed without error.

Register custom format checkers with `jsonschema.WithCustomFormat(name, fn)` (or `Config.CustomFormats` in `laraveljsonschema`). Custom format functions must be safe for concurrent calls.
