# Security

Review the trust boundaries, default protections, resource limits, and application responsibilities when validating untrusted JSON documents and schemas.

## Remote `$ref` retrieval is disabled by default

`SchemaStorage`, `Validator`, and `laraveljsonschema` never perform outbound HTTP requests, DNS lookups, or local file reads by default.

- Official Draft-03, Draft-04, Draft-06, Draft-07, and Draft 2019-09 meta-schemas are embedded in the package and resolved offline.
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
| `MaxRegexCacheEntries` | `1024` | Unbounded cache growth from unique untrusted patterns |
| `MaxSchemaBytes` | `4 MiB` | Oversized raw schema JSON passed to `ValidateJSON` or `AddSchemaJSON` |
| `MaxDocumentBytes` | `16 MiB` | Oversized raw document JSON passed to `ValidateJSON` or `laraveljsonschema` |
| `MaxUniqueItemsComparisons` | `1,000,000` | Quadratic `uniqueItems` comparison DoS on large arrays |

Additional built-in controls:

- **Cycle detection:** Both `$ref` resolution and validation recursion track active schema/pointer pairs and fail closed with `jsonschema.ErrCyclicRef`.
- **Linear-time regexes:** Pattern matching uses Go's RE2 `regexp` engine, avoiding exponential backtracking.
- **Exact numeric bounds:** Numeric comparisons use `math/big.Rat` with an exponent magnitude guard so inputs with extreme exponents do not trigger giant integer allocations.
- **Deep-copied defaults:** `CheckModeApplyDefaults` clones schema defaults on every insertion so mutating a validated document cannot corrupt shared schemas across concurrent requests.

## HTTP error boundary in `laraveljsonschema`

`laraveljsonschema.Rule` and `RuleRef` separate untrusted document failures from schema/configuration errors:

- Document violations, malformed JSON, and document size/depth/step limits return HTTP 422 (`validation.Failure`).
- Missing schemas, invalid schemas, disabled remote `$ref` lookups, cyclic `$ref` errors, and invalid regex patterns log structured details server-side and return a generic HTTP 500 (`"JSON Schema validation is misconfigured."`) without exposing internal schema URIs or paths.
- `IncludeDetails(true)` is opt-in and quotes/truncates violation pointers and messages; enable it only when schema field names and constraint messages are safe to return to API clients.

## Fuzzing and threat model

Five Go native fuzz targets (`FuzzValidateJSON`, `FuzzJSONPointer`, `FuzzURIResolve`, `FuzzFormats`, `FuzzEcmaPattern`) cover every parser of untrusted input with committed seed corpora under `testdata/fuzz/`. The full threat analysis lives in [design/threat-model.md](../design/threat-model.md).

## Reporting vulnerabilities

Report security issues privately by following [SECURITY.md](../SECURITY.md).
