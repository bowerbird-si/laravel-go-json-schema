package laraveljsonschema_test

import (
	"encoding/json"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-json-schema"
	"github.com/bowerbird-si/laravel-go-json-schema/laraveljsonschema"
)

func TestCookbookWebhookValidationWithSharedRefs(t *testing.T) {
	t.Parallel()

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

	app := laraveltest.New(t, laravel.Options{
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
	})

	app.WithHeader("Accept", "application/json").
		PostJSON("/api/orders", map[string]any{
			"payload": map[string]any{
				"order_id": "ord-100",
				"shipping": map[string]any{"country": "BE"},
			},
		}).
		AssertStatus(http.StatusOK)

	app.WithHeader("Accept", "application/json").
		PostJSON("/api/orders", map[string]any{
			"payload": map[string]any{
				"order_id": "ord-100",
				"shipping": map[string]any{"country": "BEL"},
			},
		}).
		AssertStatus(http.StatusUnprocessableEntity)
}

func TestCookbookCoercionAndDefaultsHandler(t *testing.T) {
	t.Parallel()

	filterSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"page":   map[string]any{"type": "integer", "minimum": 1, "default": 1},
			"active": map[string]any{"type": "boolean", "default": true},
		},
	}

	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveljsonschema.New()},
		Routes: laravel.Routes{
			API: func(router *routing.Router, _ *config.Config) {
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
			},
		},
	})

	res := app.WithHeader("Accept", "application/json").
		PostJSON("/api/search", map[string]any{"page": "3"}).
		AssertStatus(http.StatusOK)

	var out map[string]any
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if out["page"] != float64(3) || out["active"] != true {
		t.Fatalf("unexpected coerced output: %#v", out)
	}
}

func TestCookbookCustomFormatRegistration(t *testing.T) {
	t.Parallel()

	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laraveljsonschema.New(func(cfg *laraveljsonschema.Config) {
				cfg.CustomFormats = map[string]func(string) bool{
					"sku": func(s string) bool {
						return len(s) == 7 && s[:4] == "SKU-"
					},
				}
			}),
		},
		Routes: laravel.Routes{
			API: func(router *routing.Router, _ *config.Config) {
				router.Post("/items", func(r *web.Request) *web.Response {
					var form struct {
						Item map[string]any `json:"item"`
					}
					schema := map[string]any{
						"type": "object",
						"properties": map[string]any{
							"code": map[string]any{"type": "string", "format": "sku"},
						},
						"required": []any{"code"},
					}
					if err := r.ValidateInto(&form, rule.Field(&form.Item, rule.Required, laraveljsonschema.Rule(schema))); err != nil {
						return web.Fail(err)
					}
					return web.Text("ok")
				})
			},
		},
	})

	app.WithHeader("Accept", "application/json").
		PostJSON("/api/items", map[string]any{"item": map[string]any{"code": "SKU-101"}}).
		AssertStatus(http.StatusOK)

	app.WithHeader("Accept", "application/json").
		PostJSON("/api/items", map[string]any{"item": map[string]any{"code": "BAD"}}).
		AssertStatus(http.StatusUnprocessableEntity)
}
