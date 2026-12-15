# Troubleshooting

Diagnose sentinel errors, reference resolution failures, resource limit rejections, and Laravel for Go form binding pitfalls.

## `ErrRemoteRefDisabled` when validating a schema with `$ref`

**Symptom:** `Validate` or `SchemaStorage.ResolveRef` returns `jsonschema.ErrRemoteRefDisabled`, or a Laravel route returns HTTP 500 with `"JSON Schema validation is misconfigured."`.

**Cause:** The schema references an `http://`, `https://`, or `file://` URI that was not registered in memory, and external retrieval is disabled by default.

**Fix:** Register the referenced schema before validating using `SchemaStorage.AddSchemaJSON`, `jsonschema.WithPredefinedSchemas`, `jsonschema.NewPredefinedRetriever`, or `laraveljsonschema.Config.SchemaJSON`.

## `ErrCyclicRef` or `ErrMaxDepthExceeded`

**Symptom:** Validation returns `jsonschema.ErrCyclicRef` or `jsonschema.ErrMaxDepthExceeded`.

**Cause:** Either two schemas reference each other without descending into a child value (for example `a -> b -> a` at the same document pointer), or a deeply nested document or recursive schema exceeds `Limits.MaxDepth` (default `64`).

**Fix:** Remove non-terminating `$ref` cycles from the schema. For legitimate deep tree documents, raise `Limits.MaxDepth` (or `JSON_SCHEMA_MAX_DEPTH`) to an explicit upper bound suitable for your memory budget.

## `ErrMaxRefStepsExceeded`

**Symptom:** Validation fails with `jsonschema.ErrMaxRefStepsExceeded`.

**Cause:** A single validation call followed more `$ref` hops than `Limits.MaxRefSteps` (default `256`), which often happens on large arrays whose item schema uses `$ref`.

**Fix:** Increase `Limits.MaxRefSteps` (or `JSON_SCHEMA_MAX_REF_STEPS`) to fit your expected payload size.

## `json.RawMessage` form field fails binding in Laravel

**Symptom:** Using `r.ValidateInto(&form, ...)` on a struct containing a `json.RawMessage` field fails or decodes bytes as a numeric list.

**Cause:** Laravel's `ValidateInto` form binder treats `[]byte` / `json.RawMessage` slices as list fields.

**Fix:** Decode the request body with `r.JSONInto(&form)` first, then call `fields, err := validation.Validate(r.Context(), &form, rule.Field(&form.Payload, rule.Required, laraveljsonschema.Rule(...)))` and return `web.Fail(&web.InputError{Fields: fields})` when `len(fields) != 0`. See the webhook recipe in [Cookbook](cookbook.md).

## `1.0` rejected as integer in Draft-04 vs accepted in Draft-07

**Symptom:** A JSON document containing `1.0` fails `{"type": "integer"}` in normal mode (Draft-04) but passes in strict Draft-06/07/2019-09 mode.

**Cause:** This matches both the JSON Schema specifications and `justinrainbow/json-schema` 6.16.0: Draft-04 treats `1.0` as a float while Draft-06 and later treat numbers with a zero fractional part as integers.

**Fix:** Pass `jsonschema.CheckModeStrict` with a Draft-06, Draft-07, or Draft 2019-09 `$schema` URI (or `WithDefaultDialect(jsonschema.Draft7)`) if you want `1.0` accepted as an integer.

## `ErrPatternTooLong` or `ErrInvalidPattern`

**Symptom:** Schema compilation fails with `ErrPatternTooLong` or `ErrInvalidPattern`.

**Cause:** A `pattern` or `patternProperties` regex exceeds `Limits.MaxPatternLength` (default `4096` bytes) or uses PCRE-only syntax such as lookbehind or backreferences not supported by Go's RE2 engine.

**Fix:** Simplify the pattern to RE2-compatible ECMA-262 syntax or raise `Limits.MaxPatternLength` for trusted schemas.
