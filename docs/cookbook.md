# Cookbook

Complete end-to-end recipes for validating webhook payloads with shared `$ref` schemas, coercing query/body inputs with defaults, and registering custom formats in Laravel for Go.

Every recipe below is compiled and verified by tests in [`laraveljsonschema/cookbook_test.go`](../laraveljsonschema/cookbook_test.go).

## 1. Validate webhook payloads against shared `$ref` schemas

**Goal:** Register a shared address schema and an order schema at startup, validate incoming `json.RawMessage` webhook payloads with `RuleRef`, and return pointer details on HTTP 422 failures.

**Setup:** Register both schemas in `laraveljsonschema.New(...)`. Decode `json.RawMessage` fields with `r.JSONInto(&form)` before calling `validation.Validate` (Laravel's `r.ValidateInto` binds `[]byte` as a JSON list rather than raw JSON).

```go
addressSchema := []byte(`{
	"$schema": "http://json-schema.org/draft-07/schema#",
	"$id": "https://schemas.example.test/common/address.json",
	"type": "object",
	"required": ["country"],
	"properties": {
		"country": { "type": "string", "minLength": 2, "maxLength": 2 }
	}
}`)
orderSchema := []byte(`{
	"$schema": "http://json-schema.org/draft-07/schema#",
	"$id": "https://schemas.example.test/orders/create.json",
	"type": "object",
	"required": ["order_id", "shipping"],
	"properties": {
		"order_id": { "type": "string", "minLength": 1 },
		"shipping": { "$ref": "https://schemas.example.test/common/address.json" }
	}
}`)

opts := laravel.Options{
	Packages: []laravel.Package{
		laraveljsonschema.New(func(cfg *laraveljsonschema.Config) {
			cfg.Strict = true
			cfg.DefaultDialect = jsonschema.Draft7
			cfg.SchemaJSON = map[string][]byte{
				"https://schemas.example.test/common/address.json": addressSchema,
				"https://schemas.example.test/orders/create.json":  orderSchema,
			}
		}),
	},
	Routes: laravel.Routes{
		API: func(router *routing.Router, _ *config.Config) {
			router.Post("/orders", func(r *web.Request) *web.Response {
				var form struct {
					Payload json.RawMessage `json:"payload"`
				}
				if err := r.JSONInto(&form); err != nil {
					return web.Fail(err)
				}
				fields, err := validation.Validate(r.Context(), &form,
					rule.Field(&form.Payload, rule.Required,
						laraveljsonschema.RuleRef("https://schemas.example.test/orders/create.json").IncludeDetails(true),
					),
				)
				if err != nil {
					return web.Fail(err)
				}
				if len(fields) != 0 {
					return web.Fail(&web.InputError{Fields: fields})
				}
				return web.JSON(map[string]bool{"accepted": true})
			})
		},
	},
}
```

**How it works and pitfalls:** Both schemas are compiled into memory at boot; no HTTP request is ever made to `schemas.example.test`. If a `$ref` points to an unregistered URI, the rule logs the error and returns a generic HTTP 500 instead of attempting network I/O.

## 2. Coerce request fields and apply schema defaults

**Goal:** Convert string inputs such as `"3"` into integers and fill missing defaults in a handler, returning structured errors on HTTP 422.

**Setup:** Call `laraveljsonschema.Validate` directly inside the handler when you need the transformed `result.Value()`, because `ValidationRule` validates without mutating the bound Go form struct.

```go
filterSchema := map[string]any{
	"type": "object",
	"properties": map[string]any{
		"page":   map[string]any{"type": "integer", "minimum": 1, "default": 1},
		"active": map[string]any{"type": "boolean", "default": true},
	},
}

router.Post("/search", func(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.JSONInto(&body); err != nil {
		return web.Fail(err)
	}
	res, err := laraveljsonschema.Validate(
		r.Context(),
		body,
		filterSchema,
		jsonschema.CheckModeCoerceTypes|jsonschema.CheckModeApplyDefaults,
	)
	if err != nil {
		return web.Fail(err)
	}
	if !res.Valid() {
		return web.JSON(map[string]any{"errors": res.Errors()}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.JSON(res.Value())
})
```

**How it works and pitfalls:** Sending `{"page": "3"}` returns `{"page": 3, "active": true}`. Enable `CheckModeCoerceTypes` only on endpoints that intentionally accept stringified values (such as query or form inputs).

## 3. Register a custom format assertion

**Goal:** Add a domain-specific `format: "sku"` check available to every route in the application.

**Setup:** Add the checker to `Config.CustomFormats` when registering `laraveljsonschema.New(...)`.

```go
pkg := laraveljsonschema.New(func(cfg *laraveljsonschema.Config) {
	cfg.CustomFormats = map[string]func(string) bool{
		"sku": func(s string) bool {
			return len(s) == 7 && s[:4] == "SKU-"
		},
	}
})
```

**How it works and pitfalls:** Custom format functions are invoked from concurrent requests and must be stateless or synchronized. Remember that JSON Schema `format` checks run only on string instances and are skipped when `CheckModeDisableFormat` is set.
