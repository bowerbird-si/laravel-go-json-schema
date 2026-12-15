# Migrating from PHP

Map `justinrainbow/json-schema` 6.16.0 classes, check modes, error structures, and exceptions to `laravel-go-json-schema` and review every deliberate difference.

## Side-by-side example

PHP (`justinrainbow/json-schema`):

```php
$data = json_decode($json);
$schema = json_decode($schemaJson);

$validator = new JsonSchema\Validator();
$validator->validate($data, $schema, JsonSchema\Constraints\Constraint::CHECK_MODE_COERCE_TYPES);

if (!$validator->isValid()) {
    foreach ($validator->getErrors() as $error) {
        printf("[%s] %s\n", $error['pointer'], $error['message']);
    }
}
```

Go (`laravel-go-json-schema`):

```go
validator := jsonschema.NewValidator()
result, err := validator.ValidateJSON(
	[]byte(jsonInput),
	[]byte(schemaJSON),
	jsonschema.CheckModeCoerceTypes,
)
if err != nil {
	return err
}
if !result.Valid() {
	for _, violation := range result.Errors() {
		fmt.Printf("[%s] %s\n", violation.Pointer, violation.Message)
	}
}
coerced := result.Value()
```

## API mapping

| PHP (`justinrainbow/json-schema`) | Go (`jsonschema` / `laraveljsonschema`) |
| --- | --- |
| `new Validator()` | `jsonschema.NewValidator(opts...)` |
| `$validator->validate(&$data, $schema, $mode)` | `validator.Validate(data, schema, mode)` or `validator.ValidatePtr(&data, schema, mode)` |
| `$validator->check($data, $schema)` | `validator.Check(data, schema)` |
| `$validator->coerce(&$data, $schema)` | `validator.Coerce(data, schema)` |
| `$validator->isValid()` | `result.Valid()` |
| `$validator->getErrors($context)` | `result.Errors()` / `result.ErrorsFor(ctx)` |
| `$validator->numErrors($context)` | `result.NumErrors(ctx)` |
| `$validator->getErrorMask()` | `result.ErrorMask()` |
| `$validator->reset()` | Not required; each call returns an independent `*Result` |
| `Constraint::CHECK_MODE_*` | `jsonschema.CheckMode*` |
| `Validator::ERROR_*` | `jsonschema.ErrorNone`, `ErrorDocumentValidation`, `ErrorSchemaValidation`, `ErrorAll` |
| `DraftIdentifiers::DRAFT_*` | `jsonschema.Draft3`, `Draft4`, `Draft6`, `Draft7`, `Draft201909` |
| `Factory::setDefaultDialect($d)` | `jsonschema.WithDefaultDialect(d)` |
| `new SchemaStorage($retriever)` | `jsonschema.NewSchemaStorage(opts...)` |
| `$storage->addSchema($id, $schema)` | `storage.AddSchema(id, schema)` / `storage.AddSchemaJSON(id, raw)` |
| `new PredefinedArray($map)` | `jsonschema.NewPredefinedRetriever(map)` |
| `new JsonPointer($str)` | `jsonschema.ParseJSONPointer(str)` |
| `new UriResolver()` | `jsonschema.URIResolver{}` |
| `ValidationException` | `*jsonschema.ValidationFailureError` (`errors.Is(err, jsonschema.ErrValidationFailed)`) |
| `UnresolvableJsonPointerException` | `jsonschema.ErrUnresolvableRef` or `jsonschema.ErrCyclicRef` |

## Deliberate differences

- **Remote `$ref` retrieval (`ref.remote_retrieval`):** Off by default (`ErrRemoteRefDisabled`). Register external schemas in `SchemaStorage` or pass `PredefinedRetriever` or a custom `Retriever`. Official Draft-03..2019-09 meta-schemas are embedded offline.
- **Constraint replacement (`Factory::setConstraintClass`):** Built-in Go assertions have fixed implementations. Register a format with `WithCustomFormat` or run application-specific assertions before or after validation.
- **URI translation (`UriRetriever::setTranslation`):** The embedded meta-schema mappings are fixed. Replace PHP's `UriRetriever::setTranslation` rules with explicit schema names or a custom `Retriever` that maps application URIs.
- **Numeric precision.** `multipleOf` and `divisibleBy` use exact decimal arithmetic with `math/big.Rat`. Inputs near a multiple that PHP accepts within its `1e-10` floating-point tolerance can fail validation in Go.
- **No standalone CLI binary (`cli.validate_json`):** The package ships as a Go library and Laravel for Go adapter without a `validate-json` binary.
- **Non-mutating `Validate`:** Calling `Validate` leaves the caller's Go maps and slices unchanged and returns coerced or default-populated output in `result.Value()`. Use `ValidatePtr(&value, schema, mode)` when you want in-place replacement.
- **Stateless concurrent `Validator`:** You can share a single `*jsonschema.Validator` across goroutines without calling `reset()` between requests.
- **Regex engine:** Pattern matching uses Go's linear-time RE2 engine with ECMA-262 shorthand conversion; lookbehind and named backreferences are not supported.
- **Resource limits:** `DefaultLimits()` caps recursion depth, `$ref` hops, pattern length, regex cache size, error count, input byte size, and `uniqueItems` comparisons.
