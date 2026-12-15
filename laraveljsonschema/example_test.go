package laraveljsonschema_test

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-json-schema/laraveljsonschema"
)

func Example() {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"name"},
		"properties": map[string]any{
			"name": map[string]any{"type": "string", "minLength": 1},
		},
	}
	_ = laravel.Options{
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
}
