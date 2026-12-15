# Security

Review the trust boundaries, default protections, resource limits, and application responsibilities when validating untrusted JSON documents and schemas.

## Remote `$ref` retrieval is disabled by default

`SchemaStorage`, `Validator`, and `laraveljsonschema` never perform outbound HTTP requests, DNS lookups, or local file reads by default.

- Official Draft-03, Draft-04, Draft-06, Draft-07, and Draft 2019-09 meta-schemas are embedded and resolved from an isolated registry. Their URIs always resolve to the built-in schemas.
- Any `$ref` or Draft-03 `extends` URI that is not already registered in `SchemaStorage` fails closed with `jsonschema.ErrRemoteRefDisabled`.
- `PredefinedRetriever` resolves only exact keys from an in-memory map.

If your application installs a custom `jsonschema.Retriever`, your retriever is responsible for host allowlisting, private IP / DNS-rebinding checks, TLS verification, request timeouts, and response byte caps.

## Cycle detection and resource bounds

Every validation call runs inside configurable `jsonschema.Limits` (`DefaultLimits()`):

| Limit | Default | Protects against |
| --- | --- | --- |
| `MaxDepth` | `64` | Stack exhaustion from deeply nested documents, schemas, or deep copies |
| `MaxRefSteps` | `256` | CPU exhaustion from long or repeated `$ref` chains |
| `MaxErrors` | `1000` | Memory exhaustion from combinators over large failing arrays/objects |
| `MaxPatternLength` | `4096` bytes | Regex compiler memory exhaustion from oversized patterns |
| `MaxRegexCacheEntries` | `1024` | Unbounded cache growth and aggregate compile cost from unique patterns |
| `MaxSchemaBytes` | `4 MiB` | Oversized schema input and resolved schema identifiers, including anchor URIs |
| `MaxDocumentBytes` | `16 MiB` | Oversized document input and generated defaults |
| `MaxUniqueItemsComparisons` | `1,000,000` | Quadratic `uniqueItems` comparison DoS on large arrays |

Additional built-in controls:

- **Cycle detection:** Both `$ref` resolution and validation recursion track schema nodes and compact instance locations and fail closed with `jsonschema.ErrCyclicRef`.
- **Diagnostics.** Validation checks the diagnostic byte budget before formatting paths or messages. A failure still makes the result invalid when its details exceed the budget.
- **Linear-time regexes:** Pattern matching uses Go's RE2 `regexp` engine, avoiding exponential backtracking.
- **Exact numeric bounds:** Numeric comparisons use `math/big.Rat` with an exponent magnitude guard so inputs with extreme exponents do not trigger giant integer allocations.
- **Deep-copied defaults:** `CheckModeApplyDefaults` charges each generated value against the document budget and copies it before insertion.

## HTTP error boundary in `laraveljsonschema`

`laraveljsonschema.Rule` and `RuleRef` separate untrusted document failures from schema/configuration errors:

- Document violations, malformed JSON, and document size and depth limits return HTTP 422 (`validation.Failure`). An overlong document value under `format: "regex"` is a format violation.
- Missing or invalid schemas, schema size or depth errors, disabled remote lookups, and cyclic references return HTTP 500. The adapter logs the underlying cause server-side and passes a package sentinel to Laravel for both JSON and debug HTML responses.
- `IncludeDetails(true)` is opt-in and quotes/truncates violation pointers and messages; enable it only when schema field names and constraint messages are safe to return to API clients.

The adapter checks the byte length and nesting of encoded fields before decoding. It copies ordinary structured fields directly. Custom `json.Marshaler` implementations are trusted application code and must bound their own allocations and side effects.

When schema validation is enabled in the Laravel configuration, the application checks registered schemas at startup. Each validation call checks the supplied schema and newly resolved reference resources against the embedded meta-schemas.

## Fuzzing and threat model

Five Go native fuzz targets (`FuzzValidateJSON`, `FuzzJSONPointer`, `FuzzURIResolve`, `FuzzFormats`, `FuzzEcmaPattern`) exercise JSON validation, pointer and URI processing, format checks, and regex processing with committed seeds under `testdata/fuzz/`. The validation target checks result consistency and the configured diagnostic count cap. The full threat analysis lives in [design/threat-model.md](../design/threat-model.md).

## Reporting vulnerabilities

Report security issues privately by following [SECURITY.md](../SECURITY.md).
