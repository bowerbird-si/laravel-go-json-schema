# Threat Model: laravel-go-json-schema

`laravel-go-json-schema` is a security-sensitive package (`security_sensitive = true`) because applications pass untrusted JSON documents — and sometimes untrusted or semi-trusted JSON Schemas — directly into the validator, reference resolver, format checkers, and coercion engine.

## Assets and Security Objectives

1. **Application network and filesystem boundary**: validating a schema or document must never trigger outbound HTTP requests, DNS lookups, or local file reads unless the application explicitly supplies a `Retriever` implementation.
2. **Process availability (CPU, memory, and stack)**: hostile schemas or documents must not trigger stack overflows, infinite loops, exponential regex backtracking (ReDoS), or unbounded memory allocation.
3. **Validation integrity (fail-closed)**: unresolvable references, cyclic references, invalid regex patterns, exceeded resource limits, and invalid schemas in `CheckModeValidateSchema` must fail validation or return a typed error rather than silently accepting input.
4. **Input isolation**: when type coercion or default application is enabled, callers must know whether values are mutated, and schema defaults must be deep-copied so mutating one validated document cannot corrupt shared schema state or subsequent validations.
5. **Error sanitization in HTTP responses**: the Laravel adapter must never leak internal schema storage details, system paths, or stack internals in HTTP 500 responses when infrastructure/configuration errors occur.

## Trust Boundaries

| Boundary | Input | Trust Level | Mitigations |
| --- | --- | --- | --- |
| Document JSON / Go values | Request payloads, webhooks, API bodies | Untrusted | Input byte limit (`MaxDocumentBytes`), depth limit (`MaxDepth`), linear-time RE2 regex matching, bounded `uniqueItems` comparisons, error count cap (`MaxErrors`) |
| Schema JSON / Go values | Config files, database schemas, user-defined schemas | Untrusted or semi-trusted | Input byte limit (`MaxSchemaBytes`), depth limit (`MaxDepth`), pattern length limit (`MaxPatternLength`), bounded regex cache (`MaxRegexCacheEntries`), `$ref` hop limit (`MaxRefSteps`), cycle detection |
| `$ref` URIs | `$ref`, `id`, `$id`, `$anchor`, `extends` | Untrusted | Remote and filesystem retrieval disabled by default (`ErrRemoteRefDisabled`), offline embedded official meta-schemas, explicit `PredefinedRetriever` / `SchemaStorage.AddSchema` allowlist, strict RFC 3986 resolution |
| Laravel validation adapter | HTTP form fields, JSON payloads | Untrusted | Rejects invalid/missing schemas fail-closed, respects `Limits`, separates validation errors (HTTP 422) from misconfiguration/internal errors (generic HTTP 500) |

## Threat Analysis

### T1. Server-Side Request Forgery (SSRF) and Local File Disclosure via `$ref`

- **Attack**: A schema contains `{"$ref": "http://169.254.169.254/latest/meta-data/"}`, `{"$ref": "file:///etc/passwd"}`, or `{"extends": "http://internal.example.test/secret.json"}`.
- **Control**:
  - `SchemaStorage` and `Validator` ship with **no default network or filesystem retriever**.
  - Official JSON Schema meta-schemas (Draft-03, Draft-04, Draft-06, Draft-07, Draft 2019-09) are embedded in the binary via `//go:embed` and served strictly from memory.
  - Any `$ref` or `extends` URI that is not already registered in `SchemaStorage` or an embedded meta-schema returns `ErrRemoteRefDisabled` when no custom `Retriever` is configured, or fails closed if the custom `Retriever` rejects it.
  - `PredefinedRetriever` resolves only exact keys from an in-memory map.
  - In `laraveljsonschema`, configuration defaults keep remote retrieval off and register only caller-provided schemas in memory.

### T2. Infinite Loops and Stack Exhaustion via Cyclic `$ref` or Deep Nesting

- **Attack**:
  - Direct or indirect `$ref` cycle: `{"$ref": "#"}`, `{"definitions": {"a": {"$ref": "#/definitions/b"}, "b": {"$ref": "#/definitions/a"}}, "$ref": "#/definitions/a"}`.
  - Deeply nested documents or schemas (e.g., 10,000 nested objects/arrays or `allOf` chains) causing Go stack overflow or CPU exhaustion.
  - Recursive schema (`{"properties": {"next": {"$ref": "#"}}}`) applied to deeply nested data or self-referential Go maps/slices.
- **Control**:
  - **Cycle detection in reference resolution**: `SchemaStorage.ResolveRef` / `ResolveRefSchema` tracks the active resolution chain by canonical URI/pointer identity and returns `ErrCyclicRef` immediately upon detecting a direct or indirect `$ref` cycle without making progress into a document child.
  - **Cycle detection during validation**: The validator tracks `(canonicalSchemaNode, documentPointer)` pairs on the active call stack; revisiting the same schema node at the same document pointer returns `ErrCyclicRef`.
  - **Bounded recursion depth**: `Limits.MaxDepth` (default `64`) bounds both schema traversal (`scanMembersForSubschemas`, `expandRefs`, `DeepCopy`, `DeepEqual`) and validation recursion, returning `ErrMaxDepthExceeded`.
  - **Bounded `$ref` hops**: `Limits.MaxRefSteps` (default `256`) bounds total `$ref` dereferences per validation call, returning `ErrMaxRefStepsExceeded`.

### T3. Regular Expression Denial of Service (ReDoS)

- **Attack**: Hostile `pattern`, `patternProperties`, or `format: "regex"` containing nested quantifiers such as `(a+)+$` or huge character classes causing exponential backtracking or memory exhaustion during compilation.
- **Control**:
  - Go's standard library `regexp` package implements RE2, guaranteeing linear `O(n)` matching time with zero catastrophic backtracking.
  - Pattern byte length is capped at `Limits.MaxPatternLength` (default `4096`); patterns exceeding the limit fail closed with `ErrPatternTooLong` (or invalid pattern error).
  - Format validators (`date`, `time`, `date-time`, `email`, `idn-email`, `hostname`, `idn-hostname`, `uri`, `uri-reference`, `iri`, `iri-reference`, `uri-template`, `json-pointer`, `relative-json-pointer`, `uuid`, `duration`, `ipv4`, `ipv6`, `color`, `style`, `phone`) use linear-time Go parsers or RE2 expressions without catastrophic backtracking and enforce input length sanity bounds where applicable.
  - Compiled pattern regexes are cached in a size-bounded map (`Limits.MaxRegexCacheEntries`, default `1024`) to prevent memory exhaustion from unique patterns across requests.

### T4. Algorithmic Complexity and Memory Exhaustion

- **Attack**:
  - Large arrays under `uniqueItems: true` causing `O(n^2)` deep comparisons.
  - Combinators (`oneOf`, `anyOf`, `allOf`) combined with large payloads generating millions of errors or deep-copying huge objects repeatedly under `CheckModeCoerceTypes` / `CheckModeApplyDefaults`.
  - Oversized raw JSON payloads passed to `ValidateJSON` or the Laravel adapter.
- **Control**:
  - `Limits.MaxDocumentBytes` (default 16 MiB) and `Limits.MaxSchemaBytes` (default 4 MiB) bound raw JSON helper inputs before decoding.
  - `Limits.MaxErrors` (default `1000`) caps total collected `ValidationError` entries per validation call.
  - `Limits.MaxUniqueItemsComparisons` (default `1_000_000`) bounds pairwise comparisons (and primitive arrays use hash-accelerated deduplication where exact JSON equality allows).
  - `DeepCopy` enforces `MaxDepth` so `anyOf`/`oneOf` speculative coercion and `default` cloning cannot recurse unboundedly.

### T5. Shared State Mutation via Schema Defaults or Storage Reuse

- **Attack**: A schema defines `"default": {"roles": ["viewer"]}`. Request A applies defaults and mutates the resulting map/slice; Request B sees Request A's mutated default if the schema's default value was shared by reference.
- **Control**:
  - Applying a default always deep-copies the default value (`deepCopyValue`) before inserting it into the target document.
  - `SchemaStorage` protects its schema and anchor maps with a `sync.RWMutex`, and `Validator.Validate` snapshots/isolates per-call schema storage so concurrent requests sharing one `*Validator` cannot race or pollute each other's schemas.

### T6. Type Confusion and Precision Loss in Numbers

- **Attack**: Large numbers (`> 2^53`), floating-point `multipleOf` rounding (`0.1`, `0.01`, `1e-8`), or `"1.0"` vs `"1"` causing validation bypasses (`integer` check, `enum`, `const`, `minimum`, `maximum`, `multipleOf`).
- **Control**:
  - `ValidateJSON` decodes JSON with `json.Decoder.UseNumber()`, preserving exact numeric lexemes.
  - Numeric comparisons (`minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `divisibleBy`, `DeepEqual`) use exact `math/big.Rat` arithmetic (with bounded exponent guards to prevent `big.Rat` memory bombs on inputs like `1e99999999`!).
  - Extreme exponents (e.g., `|exp| > 10000`) are rejected or handled safely without allocating giant `big.Int` values!

### T7. Coercion and Defaults Bypassing Subsequent Constraints

- **Attack**: In `CheckModeCoerceTypes` or `CheckModeApplyDefaults`, coerced values or inserted defaults skip validation or bypass `required` / `additionalProperties`.
- **Control**:
  - Coercion runs before type/value constraint evaluation, and applied defaults are tracked (`fromDefault`) consistently with `justinrainbow/json-schema`.
  - `CheckModeCoerceTypes` and `CheckModeApplyDefaults` are **off by default** (`CheckModeNormal`), matching upstream.

## Fuzz Targets

Every parser and evaluator of untrusted input has a Go native fuzz target in `fuzz_test.go` with committed seed corpora under `testdata/fuzz/`:

1. `FuzzValidateJSON`: arbitrary `(schemaJSON, dataJSON, modeBits)` inputs across all drafts and check modes, verifying no panics, no hangs, and no remote I/O.
2. `FuzzJSONPointer`: arbitrary RFC 6901 pointer strings and URI fragments.
3. `FuzzURIResolve`: arbitrary `(ref, base)` URI pairs.
4. `FuzzFormats`: arbitrary format names and string values across all Draft-03..2019-09 format validators.
5. `FuzzEcmaPattern`: arbitrary ECMA-262 regex pattern strings and test inputs.

## Residual Risks and Application Responsibilities

- If an application registers a custom `Retriever` that fetches HTTP URLs or reads files, the application is responsible for URL allowlisting, private-IP blocking (DNS rebinding protection), timeouts, response size limits, and path traversal checks.
- Applications exposing untrusted user-authored schemas should keep `Limits` conservative and avoid enabling custom network retrievers.
- Report vulnerabilities privately following [SECURITY.md](../SECURITY.md).
