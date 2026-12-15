# Configuration

Configure `laraveljsonschema` through `JSON_SCHEMA_*` environment variables and `laraveljsonschema.New(...)` callbacks, or pass options directly to `jsonschema.NewValidator`.

## Laravel for Go package setup

`laraveljsonschema.New` reads `JSON_SCHEMA_*` environment variables first and then applies each configure callback in order. Configuration and pre-registered schemas are validated during `Package.Register` so misconfigurations stop startup immediately.

```go
pkg := laraveljsonschema.New(func(cfg *laraveljsonschema.Config) {
	cfg.Strict = true
	cfg.DefaultDialect = jsonschema.Draft7
	cfg.Limits.MaxDocumentBytes = 2 << 20
	cfg.SchemaJSON = map[string][]byte{
		"https://schemas.example.test/order.json": orderSchemaBytes,
	}
})
```

## Environment variables

| Variable | `Config` field | Default | Notes |
| --- | --- | --- | --- |
| `JSON_SCHEMA_DEFAULT_DIALECT` | `DefaultDialect` | `""` | Accepts `draft3`, `draft4`, `draft6`, `draft7`, `draft2019-09`, or canonical URIs |
| `JSON_SCHEMA_STRICT` | `Strict` | `false` | Enables `CheckModeStrict` |
| `JSON_SCHEMA_DISABLE_FORMAT` | `DisableFormat` | `false` | Enables `CheckModeDisableFormat` |
| `JSON_SCHEMA_VALIDATE_SCHEMA` | `ValidateSchema` | `false` | Enables `CheckModeValidateSchema` |
| `JSON_SCHEMA_COERCE_TYPES` | `CoerceTypes` | `false` | Enables `CheckModeCoerceTypes` in `Result.Value()` |
| `JSON_SCHEMA_APPLY_DEFAULTS` | `ApplyDefaults` | `false` | Enables `CheckModeApplyDefaults` in `Result.Value()` |
| `JSON_SCHEMA_MAX_DEPTH` | `Limits.MaxDepth` | `64` | Maximum schema and document recursion depth |
| `JSON_SCHEMA_MAX_REF_STEPS` | `Limits.MaxRefSteps` | `256` | Maximum `$ref` hops per validation |
| `JSON_SCHEMA_MAX_ERRORS` | `Limits.MaxErrors` | `1000` | Maximum `ValidationError` entries collected |
| `JSON_SCHEMA_MAX_PATTERN_LENGTH` | `Limits.MaxPatternLength` | `4096` | Maximum regex pattern length in bytes |
| `JSON_SCHEMA_MAX_SCHEMA_BYTES` | `Limits.MaxSchemaBytes` | `4194304` (4 MiB) | Maximum encoded schema byte size |
| `JSON_SCHEMA_MAX_DOCUMENT_BYTES` | `Limits.MaxDocumentBytes` | `16777216` (16 MiB) | Maximum encoded document byte size |
| `JSON_SCHEMA_VALIDATION_MESSAGE` | `Message` | `":attribute does not match the JSON schema."` | Public 422 message template |

## Programmatic-only fields

These `laraveljsonschema.Config` fields are set in Go code rather than environment variables:

- `Schemas map[string]any`: pre-registered Go map/bool schemas keyed by URI or name.
- `SchemaJSON map[string][]byte`: pre-registered raw JSON schemas decoded and validated at boot.
- `Retriever jsonschema.Retriever`: optional external reference retriever (`nil` by default; remote retrieval stays off).
- `CustomFormats map[string]func(string) bool`: custom string format checkers (must be safe for concurrent calls).
- `Limits.MaxRegexCacheEntries` (default `1024`) and `Limits.MaxUniqueItemsComparisons` (default `1000000`).

## Per-rule overrides

Override application defaults on an individual `ValidationRule` without affecting other routes:

- `Rule(schema).Mode(jsonschema.CheckModeStrict | jsonschema.CheckModeDisableFormat)`
- `Rule(schema).Message(":attribute failed payload validation.")`
- `Rule(schema).IncludeDetails(true)` appends the first document violation pointer and quoted message (disabled by default so schema details are not exposed unless intended).
