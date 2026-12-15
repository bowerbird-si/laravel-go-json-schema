# Getting started

Install `laravel-go-json-schema`, validate a JSON payload with the standard-library core package, and wire JSON Schema rules into a Laravel for Go application.

## Prerequisites

- Go 1.27 or newer.
- Optional: `go.laravel.com` v0.3.0 if you use the `laraveljsonschema` adapter. The root `jsonschema` package has no external dependencies.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-json-schema
```

## Validate with the core package

Create a concurrent-safe `*jsonschema.Validator` and pass raw JSON bytes to `ValidateJSON` (or decoded Go values to `Validate`):

```go
package main

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

func main() {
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
}
```

Output:

```text
false
/age (minimum): Must have a minimum value greater than or equal to 0
```

`ValidateJSON` enforces `Limits.MaxDocumentBytes` and `Limits.MaxSchemaBytes`, decodes numbers with `UseNumber()` for exact numeric checks, and returns a `*jsonschema.Result` with structured `ValidationError` entries.

## Validate in Laravel for Go

Register `laraveljsonschema.New()` in `laravel.Options.Packages` and attach `laraveljsonschema.Rule(schema)` to a field:

```go
schema := map[string]any{
	"type":     "object",
	"required": []any{"name"},
	"properties": map[string]any{
		"name": map[string]any{"type": "string", "minLength": 1},
	},
}

opts := laravel.Options{
	Packages: []laravel.Package{laraveljsonschema.New()},
	Routes: laravel.Routes{
		API: func(router *routing.Router, _ *config.Config) {
			router.Post("/profiles", func(r *web.Request) *web.Response {
				var form struct {
					Profile map[string]any `json:"profile"`
				}
				if err := r.ValidateInto(&form,
					rule.Field(&form.Profile, rule.Required, laraveljsonschema.Rule(schema)),
				); err != nil {
					return web.Fail(err)
				}
				return web.Text("Accepted profile")
			})
		},
	},
}
```

Invalid documents fail with HTTP 422. Misconfigured schemas, unresolvable references, or disabled remote `$ref` lookups log an error and return a generic HTTP 500 without leaking internal schema details.

## Next

- Learn about drafts, coercion, defaults, and format assertions in [Validation and modes](validation-and-modes.md).
- Pre-register reusable schemas and `$ref` targets in [References and storage](refs-and-storage.md).
- Configure limits and defaults in [Configuration](configuration.md).
