# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-json-schema v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-json-schema@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-json-schema v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-json-schema v0.1.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-json-schema@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-json-schema v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.1] - 2026-12-15

### Changed

- Declared the combined `MIT AND Unicode-3.0` licence in `kit.toml` and `README.md`, and shipped `LICENSES/Unicode-3.0.txt` alongside `NOTICE` for the embedded Unicode 17.0.0 IDNA mapping tables.

## [0.1.0] - 2026-12-15

### Added

- Standard-library-only `jsonschema` core porting `justinrainbow/json-schema` 6.16.0 across Draft-03, Draft-04, Draft-06, Draft-07, and Draft 2019-09 with offline embedded meta-schemas, `$ref` and anchor resolution, RFC 6901 `JSONPointer`, RFC 3986 `URIResolver`, format assertions, type coercion, deep-copied default insertion, and structured error pointers.
- `laraveljsonschema` adapter for `go.laravel.com` v0.3.0 with `Package` (`JSON_SCHEMA_*` environment configuration and startup schema validation), `Rule` / `RuleRef` validation rules, and context helpers (`From`, `ConfigFrom`, `Validate`, `ValidateJSON`, `ValidateByRef`, `Coerce`).
- Security controls for untrusted schemas and documents: remote `$ref` retrieval disabled by default (`ErrRemoteRefDisabled`), isolated embedded meta-schema resolution, cycle detection (`ErrCyclicRef`), linear-time RE2 regex matching, configurable resource limits (`DefaultLimits`), exact `math/big.Rat` numeric comparisons with exponent bounds, and five Go native fuzz targets.
- Conformance suite verified against 129 PHP parity fixtures and 7,618 cases from the official JSON Schema Test Suite, plus user documentation and compiled cookbook recipes.
