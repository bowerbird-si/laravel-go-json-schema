# laravel-go-json-schema

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-json-schema/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-json-schema/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-json-schema) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-json-schema/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20129%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND Unicode-3.0](https://img.shields.io/badge/licence-MIT%20AND%20Unicode--3.0-blue?style=flat)](#status-and-licence) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`justinrainbow/json-schema`](https://github.com/jsonrainbow/json-schema): JSON Schema validator with drafts 3, 4, 6, 7 and 2019-09, `$ref` resolution, format assertions, type coercion, and structured error pointers.

It ships as a standard-library-only core package (`jsonschema`) plus a Laravel for Go adapter (`laraveljsonschema`), verified against 129 PHP-generated parity fixtures and 7,618 cases from the official JSON Schema Test Suite.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-json-schema
```

Validate JSON directly with the framework-free core package:

```go
package jsonschema_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

func Example() {
	validator := jsonschema.NewValidator()
	schema := []byte(`{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type": "object",
		"required": ["name", "age"],
		"properties": {
			"name": { "type": "string", "minLength": 1 },
			"age": { "type": "integer", "minimum": 0 }
		}
	}`)
	document := []byte(`{"name": "Ada", "age": -1}`)

	result, err := validator.ValidateJSON(document, schema, jsonschema.CheckModeStrict)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Valid())
	for _, violation := range result.Errors() {
		fmt.Printf("%s (%s): %s\n", violation.Pointer, violation.Constraint.Name, violation.Message)
	}
	// Output:
	// false
	// /age (minimum): Must have a minimum value greater than or equal to 0
}
```

The same code lives in [`example_test.go`](example_test.go) and runs in CI. For Laravel for Go route validation, register `laraveljsonschema.New()` and attach `laraveljsonschema.Rule(schema)` or `laraveljsonschema.RuleRef(uri)` — see [`laraveljsonschema/example_test.go`](laraveljsonschema/example_test.go) (compiled in CI; mount inside a `laravel.New` application).

## PHP parity

<!-- kit:parity -->
Follows [justinrainbow/json-schema](https://github.com/jsonrainbow/json-schema) 6.16.0 (commit `17a3a7903640`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 61 | 59 | 2 | 0 | 129 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-json-schema/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **`ref.remote_retrieval`:** Remote `http://`, `https://`, and `file://` `$ref` retrieval is disabled by default (`ErrRemoteRefDisabled`). Official Draft-03 through Draft 2019-09 meta-schemas are embedded offline; register application schemas via `SchemaStorage.AddSchema`, `PredefinedRetriever`, or an explicit custom `Retriever`.
- **Constraint overrides (`Factory::setConstraintClass`):** Built-in constraints have fixed Go implementations. Use `WithCustomFormat` for string formats and application code for additional assertions.
- **URI translation (`UriRetriever::setTranslation`):** Embedded meta-schema URIs have fixed mappings. Use registered schema names or configure a `Retriever` to map application URIs explicitly.
- **Numeric precision:** `multipleOf` and `divisibleBy` use exact decimal arithmetic with `math/big.Rat` instead of PHP's `1e-10` floating-point tolerance.
- **`cli.validate_json`:** Ships as a Go library and Laravel for Go adapter package rather than a standalone CLI executable.
- **Immutability and concurrency:** `Validator.Validate` does not mutate the caller's Go value and is safe for concurrent use across goroutines. Coerced or default-populated output is returned via `Result.Value()` (or written in place with `Validator.ValidatePtr`).
- **Resource bounds and linear-time regex:** `Limits` enforces defaults for recursion depth, `$ref` hops, error count, pattern length, regex cache size, input bytes, and `uniqueItems` comparisons. Pattern matching uses Go's RE2 engine (linear time; lookbehind and named backreferences are not supported).

## Installation and configuration

See the [guide](docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-json-schema` | `go.laravel.com` v0.7.0 | v0.7.0 | v0.7.0 | 1.27 |
<!-- /kit:compatibility -->

The `laraveljsonschema` adapter integrates with `go.laravel.com` v0.7.0. The root `jsonschema` package imports only the Go standard library.

<!-- kit:counts -->
44 tests · 129 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-json-schema`](https://github.com/bowerbird-si/laravel-rust-json-schema): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [`justinrainbow/json-schema`](https://github.com/jsonrainbow/json-schema) (MIT). Also tested against the official [`json-schema-org/JSON-Schema-Test-Suite`](https://github.com/json-schema-org/JSON-Schema-Test-Suite) (MIT) and uses derived IDNA tables from Unicode 17.0.0 (Unicode-3.0). All third-party notices and data licences are in [NOTICE](NOTICE) and [LICENSES/](LICENSES/).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND Unicode-3.0`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
