package laraveljsonschema_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"strings"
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

const integerObject = `{"type":"object","required":["count"],"properties":{"count":{"type":"integer"}}}`

type typedDocument struct {
	Count int `json:"count"`
}

func documentRoute[T any](rules ...validation.Rule) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		var form struct {
			Document T `json:"document"`
		}
		if err := r.ValidateInto(&form, rule.Field(&form.Document, rules...)); err != nil {
			return web.Fail(err)
		}
		return web.Text("ok")
	}
}

func ruleApp(t *testing.T, pkg *laraveljsonschema.Package, env map[string]string, register func(*routing.Router)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			API: func(router *routing.Router, _ *config.Config) { register(router) },
		},
	}, laraveltest.Env(env))
}

func TestInlineRuleHTTP(t *testing.T) {
	t.Parallel()
	inline := laraveljsonschema.Rule(integerObject)
	app := ruleApp(t, laraveljsonschema.New(), nil, func(r *routing.Router) {
		r.Post("/payload", documentRoute[any](inline))
		r.Post("/required", documentRoute[any](rule.Required, inline))
		// JSONInto preserves the JSON representation of RawMessage. ValidateInto
		// uses Laravel's list binding for byte slices.
		r.Post("/raw", func(req *web.Request) *web.Response {
			var form struct {
				Document json.RawMessage `json:"document"`
			}
			if err := req.JSONInto(&form); err != nil {
				return web.Fail(err)
			}
			fields, err := validation.Validate(req.Context(), &form,
				rule.Field(&form.Document, laraveljsonschema.Rule([]byte(integerObject))))
			if err != nil {
				return web.Fail(err)
			}
			if len(fields) != 0 {
				return web.Fail(&web.InputError{Fields: fields})
			}
			return web.Text("ok")
		})
		r.Post("/string", documentRoute[string](laraveljsonschema.Rule(json.RawMessage(integerObject))))
		r.Post("/struct", documentRoute[typedDocument](inline))
		r.Post("/false", documentRoute[any](laraveljsonschema.Rule(false)))
	})

	for _, path := range []string{"payload", "required", "raw", "struct"} {
		app.PostJSON("/api/"+path, map[string]any{"document": map[string]any{"count": 2}}).AssertOK()
	}
	app.PostJSON("/api/string", map[string]any{"document": `{"count":2}`}).AssertOK()
	for _, value := range []any{`{"count":`, `{"count":"bad"}`, `{"count":2} {"count":3}`} {
		app.PostJSON("/api/string", map[string]any{"document": value}).AssertStatus(http.StatusUnprocessableEntity).
			AssertJSONPath("errors.document.0", "document does not match the JSON schema.")
	}
	for _, path := range []string{"payload", "raw", "struct"} {
		app.PostJSON("/api/"+path, map[string]any{"document": map[string]any{}}).AssertStatus(http.StatusUnprocessableEntity)
		app.PostJSON("/api/"+path, map[string]any{}).AssertOK()
	}
	app.PostJSON("/api/payload", map[string]any{"document": nil}).AssertOK()
	app.PostJSON("/api/required", map[string]any{}).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.document.0", "The document field is required.")
	app.PostJSON("/api/false", map[string]any{"document": false}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestReferencesAndSchemaFailuresHTTP(t *testing.T) {
	t.Parallel()
	const inaccessible = "http://unregistered.invalid/private-schema"
	pkg := laraveljsonschema.New(func(c *laraveljsonschema.Config) {
		c.Schemas = map[string]any{"entry": map[string]any{"$ref": "target"}}
		c.SchemaJSON = map[string][]byte{"target": []byte(integerObject)}
	})
	app := ruleApp(t, pkg, map[string]string{"APP_DEBUG": "true"}, func(r *routing.Router) {
		for path, check := range map[string]laraveljsonschema.ValidationRule{
			"entry":       laraveljsonschema.RuleRef("entry"),
			"remote":      laraveljsonschema.RuleRef(inaccessible),
			"bad-pattern": laraveljsonschema.Rule(map[string]any{"pattern": "("}),
			"bad-json":    laraveljsonschema.Rule(`{bad JSON`),
			"bad-schema":  laraveljsonschema.Rule(`{"type":5}`).Mode(jsonschema.CheckModeValidateSchema | jsonschema.CheckModeExceptions),
			"no-schema":   laraveljsonschema.Rule(nil),
			"bad-mode":    laraveljsonschema.Rule(true).Mode(jsonschema.CheckModeStrict << 1),
		} {
			r.Post("/"+path, documentRoute[any](check))
		}
	})

	doc := map[string]any{"document": map[string]any{"count": 2}}
	app.PostJSON("/api/entry", doc).AssertOK()
	app.PostJSON("/api/entry", map[string]any{"document": map[string]any{"count": false}}).
		AssertStatus(http.StatusUnprocessableEntity)
	for _, path := range []string{"remote", "bad-pattern", "bad-json", "bad-schema", "no-schema", "bad-mode"} {
		res := app.PostJSON("/api/"+path, doc).AssertStatus(http.StatusInternalServerError).
			AssertJSONPath("message", "JSON Schema validation is misconfigured.")
		for _, private := range []string{inaccessible, "private-schema", "external schema retrieval", "trace"} {
			if strings.Contains(res.Body, private) {
				t.Fatalf("%s exposed %q in its response", path, private)
			}
		}
	}

	production := ruleApp(t, pkg, map[string]string{"APP_DEBUG": "false"}, func(r *routing.Router) {
		r.Post("/remote", documentRoute[any](laraveljsonschema.RuleRef(inaccessible)))
	})
	production.PostJSON("/api/remote", doc).AssertStatus(http.StatusInternalServerError).
		AssertJSONPath("message", "Server Error")
}

func TestMessagesAndModeOverridesHTTP(t *testing.T) {
	t.Parallel()
	const formatSchema = `{"type":"string","format":"slug"}`
	format := laraveljsonschema.Rule(formatSchema)
	legacy := laraveljsonschema.Rule(`{"type":"object","properties":{"count":{"type":"integer","required":true}}}`)
	detailed := laraveljsonschema.Rule(integerObject).Message("Invalid :attribute.").IncludeDetails(true)
	app := ruleApp(t, laraveljsonschema.New(func(c *laraveljsonschema.Config) {
		c.CustomFormats = map[string]func(string) bool{"slug": func(s string) bool { return s == "valid" }}
	}), map[string]string{"JSON_SCHEMA_VALIDATION_MESSAGE": "Check :attribute against the schema."}, func(r *routing.Router) {
		r.Post("/format", documentRoute[any](format))
		r.Post("/no-format", documentRoute[any](format.Mode(jsonschema.CheckModeDisableFormat)))
		r.Post("/legacy", documentRoute[any](legacy))
		r.Post("/strict", documentRoute[any](legacy.Mode(jsonschema.CheckModeStrict)))
		r.Post("/detail", documentRoute[any](detailed.Mode(jsonschema.CheckModeExceptions)))
		r.Post("/plain", documentRoute[any](detailed.IncludeDetails(false)))
	})
	invalid := map[string]any{"document": `"wrong"`}
	app.PostJSON("/api/format", invalid).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.document.0", "Check document against the schema.")
	app.PostJSON("/api/no-format", invalid).AssertOK()
	app.PostJSON("/api/format", map[string]any{"document": `"valid"`}).AssertOK()

	missing := map[string]any{"document": map[string]any{}}
	app.PostJSON("/api/legacy", missing).AssertStatus(http.StatusUnprocessableEntity)
	app.PostJSON("/api/strict", missing).AssertOK()

	wrongType := map[string]any{"document": map[string]any{"count": "bad"}}
	app.PostJSON("/api/plain", wrongType).AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.document.0", "Invalid document.")
	res := app.PostJSON("/api/detail", wrongType).AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(res.Body, "/count") || !strings.Contains(res.Body, "integer") {
		t.Fatalf("expected a pointer and a violation message, got %s", res.Body)
	}
}

func TestUntrustedInputLimitsHTTP(t *testing.T) {
	t.Parallel()
	app := ruleApp(t, laraveljsonschema.New(func(c *laraveljsonschema.Config) {
		c.Schemas = map[string]any{
			"entry":  map[string]any{"$ref": "target"},
			"target": true,
		}
	}), map[string]string{
		"JSON_SCHEMA_MAX_DOCUMENT_BYTES": "32",
		"JSON_SCHEMA_MAX_DEPTH":          "3",
		"JSON_SCHEMA_MAX_REF_STEPS":      "1",
	}, func(r *routing.Router) {
		r.Post("/limits", documentRoute[any](laraveljsonschema.Rule(true)))
		r.Post("/refs", documentRoute[any](laraveljsonschema.RuleRef("entry")))
	})
	app.PostJSON("/api/limits", map[string]any{"document": `{"x":0}`}).AssertOK()
	for _, value := range []any{
		`[` + strings.Repeat(" ", 40) + `null]`,
		`[[[[[0]]]]]`,
		map[string]any{"x": strings.Repeat("x", 40)},
		map[string]any{"x": []any{[]any{[]any{0}}}},
	} {
		app.PostJSON("/api/limits", map[string]any{"document": value}).AssertStatus(http.StatusUnprocessableEntity).
			AssertJSONPath("errors.document.0", "document does not match the JSON schema.")
	}
	app.PostJSON("/api/refs", map[string]any{"document": true}).AssertStatus(http.StatusUnprocessableEntity)
}

func buildApp(t *testing.T, pkg *laraveljsonschema.Package, env map[string]string) (*laravel.App, error) {
	t.Helper()
	vars := map[string]string{
		"APP_ENV":          "testing",
		"APP_KEY":          "base64:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=",
		"APP_URL":          "https://example.test",
		"SESSION_DRIVER":   "memory",
		"CACHE_STORE":      "memory",
		"QUEUE_CONNECTION": "sync",
	}
	maps.Copy(vars, env)
	app, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(vars),
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Packages: []laravel.Package{pkg},
	})
	if err == nil {
		t.Cleanup(func() { app.Close() })
	}
	return app, err
}

func TestRegisterAndConfig(t *testing.T) {
	t.Parallel()
	app, err := buildApp(t, laraveljsonschema.New(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defaults := laraveljsonschema.ConfigFrom(app.Context(context.Background()))
	if defaults.Limits != jsonschema.DefaultLimits() || defaults.DefaultDialect != "" ||
		defaults.CheckMode() != jsonschema.CheckModeNormal || defaults.Retriever != nil ||
		defaults.Message != ":attribute does not match the JSON schema." {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}

	app, err = buildApp(t, laraveljsonschema.New(nil, func(c *laraveljsonschema.Config) {
		if c.Limits.MaxDepth != 55 || c.Message != "Check :attribute." {
			t.Fatal("configuration callback did not receive environment settings")
		}
		c.Limits.MaxDepth = 60
	}), map[string]string{
		"JSON_SCHEMA_DEFAULT_DIALECT":    "draft7",
		"JSON_SCHEMA_STRICT":             "on",
		"JSON_SCHEMA_DISABLE_FORMAT":     "1",
		"JSON_SCHEMA_VALIDATE_SCHEMA":    "true",
		"JSON_SCHEMA_COERCE_TYPES":       "yes",
		"JSON_SCHEMA_APPLY_DEFAULTS":     "true",
		"JSON_SCHEMA_MAX_DEPTH":          "55",
		"JSON_SCHEMA_MAX_REF_STEPS":      "250",
		"JSON_SCHEMA_MAX_ERRORS":         "20",
		"JSON_SCHEMA_MAX_PATTERN_LENGTH": "128",
		"JSON_SCHEMA_MAX_SCHEMA_BYTES":   "65536",
		"JSON_SCHEMA_MAX_DOCUMENT_BYTES": "32768",
		"JSON_SCHEMA_VALIDATION_MESSAGE": "Check :attribute.",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := laraveljsonschema.ConfigFrom(app.Context(context.Background()))
	wantLimits := jsonschema.DefaultLimits()
	wantLimits.MaxDepth, wantLimits.MaxRefSteps, wantLimits.MaxErrors = 60, 250, 20
	wantLimits.MaxPatternLength, wantLimits.MaxSchemaBytes, wantLimits.MaxDocumentBytes = 128, 65536, 32768
	wantMode := jsonschema.CheckModeNormal | jsonschema.CheckModeStrict | jsonschema.CheckModeDisableFormat |
		jsonschema.CheckModeValidateSchema | jsonschema.CheckModeCoerceTypes | jsonschema.CheckModeApplyDefaults
	if got.Limits != wantLimits || got.CheckMode() != wantMode || got.DefaultDialect != jsonschema.Draft7 {
		t.Fatalf("unexpected configured values: %+v", got)
	}
}

func TestRegisterRejectsInvalidSettings(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]string{
		"JSON_SCHEMA_DEFAULT_DIALECT":    "draft2020-12",
		"JSON_SCHEMA_STRICT":             "maybe",
		"JSON_SCHEMA_DISABLE_FORMAT":     "maybe",
		"JSON_SCHEMA_VALIDATE_SCHEMA":    "maybe",
		"JSON_SCHEMA_COERCE_TYPES":       "maybe",
		"JSON_SCHEMA_APPLY_DEFAULTS":     "maybe",
		"JSON_SCHEMA_MAX_DEPTH":          "-1",
		"JSON_SCHEMA_MAX_REF_STEPS":      "0",
		"JSON_SCHEMA_MAX_ERRORS":         "many",
		"JSON_SCHEMA_MAX_PATTERN_LENGTH": "20.5",
		"JSON_SCHEMA_MAX_SCHEMA_BYTES":   "99999999999999999999999",
		"JSON_SCHEMA_MAX_DOCUMENT_BYTES": "0",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := buildApp(t, laraveljsonschema.New(func(c *laraveljsonschema.Config) {
				t.Fatal("callback received malformed environment")
			}), map[string]string{name: value})
			if !errors.Is(err, jsonschema.ErrInvalidConfig) || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected boot error for %s, got %v", name, err)
			}
		})
	}

	type cfg = laraveljsonschema.Config
	for name, change := range map[string]func(*cfg){
		"empty message": func(c *cfg) { c.Message = " " },
		"zero limit":    func(c *cfg) { c.Limits.MaxRegexCacheEntries = 0 },
		"unknown draft": func(c *cfg) { c.DefaultDialect = "future" },
		"nil format":    func(c *cfg) { c.CustomFormats = map[string]func(string) bool{"slug": nil} },
		"bad format": func(c *cfg) {
			c.CustomFormats = map[string]func(string) bool{"invalid name": func(string) bool { return true }}
		},
		"empty name": func(c *cfg) { c.Schemas = map[string]any{"": true} },
		"bad URI":    func(c *cfg) { c.Schemas = map[string]any{"http://[": true} },
		"conflicting duplicate": func(c *cfg) {
			c.Schemas = map[string]any{"same": true}
			c.SchemaJSON = map[string][]byte{"same": []byte("false")}
		},
		"scalar schema": func(c *cfg) { c.Schemas = map[string]any{"example": "not a schema"} },
		"invalid JSON":  func(c *cfg) { c.SchemaJSON = map[string][]byte{"example": []byte(`{"type":`)} },
		"null schema":   func(c *cfg) { c.SchemaJSON = map[string][]byte{"example": []byte("null")} },
		"schema byte limit": func(c *cfg) {
			c.Limits.MaxSchemaBytes = 4
			c.SchemaJSON = map[string][]byte{"example": []byte(" true")}
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := buildApp(t, laraveljsonschema.New(change), nil); !errors.Is(err, jsonschema.ErrInvalidConfig) {
				t.Fatalf("expected invalid config, got %v", err)
			}
		})
	}
}

func TestHelpersAndServiceIsolation(t *testing.T) {
	t.Parallel()
	nested := map[string]any{"type": "object", "required": []any{"count"}}
	encoded := []byte(`{"type":"object","required":["count"]}`)
	configure := func(c *laraveljsonschema.Config) {
		c.Schemas = map[string]any{"same": nested}
		c.SchemaJSON = map[string][]byte{"same": encoded, "encoded": []byte(integerObject)}
		c.CustomFormats = map[string]func(string) bool{"original": func(string) bool { return true }}
		c.Message = "private template"
	}
	app, err := buildApp(t, laraveljsonschema.New(configure), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := app.Context(context.Background())
	first := laraveljsonschema.ConfigFrom(ctx)
	nested["required"].([]any)[0] = "changed"
	encoded[0] = '!'
	first.Schemas["same"].(map[string]any)["required"].([]any)[0] = "also changed"
	first.SchemaJSON["same"][0] = '?'
	delete(first.CustomFormats, "original")
	again := laraveljsonschema.ConfigFrom(ctx)
	if again.Schemas["same"].(map[string]any)["required"].([]any)[0] != "count" ||
		again.SchemaJSON["same"][0] != '{' || again.CustomFormats["original"] == nil {
		t.Fatalf("configuration snapshot was mutated: %v", again)
	}
	for _, summary := range []string{fmt.Sprint(again), fmt.Sprintf("%#v", again)} {
		if strings.Contains(summary, "private template") || strings.Contains(summary, integerObject) {
			t.Fatal("configuration summary printed its contents")
		}
	}

	requireValid := func(res *jsonschema.Result, err error) {
		t.Helper()
		if err != nil || res == nil || !res.Valid() {
			t.Fatalf("expected valid result, got %v, %v", res, err)
		}
	}
	document := map[string]any{"count": 2}
	requireValid(laraveljsonschema.From(ctx).Validate(document, true))
	requireValid(laraveljsonschema.Validate(ctx, document, true, jsonschema.CheckModeStrict))
	requireValid(laraveljsonschema.ValidateJSON(ctx, []byte(`{"count":2}`), []byte(integerObject)))
	requireValid(laraveljsonschema.ValidateByRef(ctx, document, "same"))
	requireValid(laraveljsonschema.ValidateByRef(ctx, document, "encoded", jsonschema.CheckModeStrict))
	coerced, result, err := laraveljsonschema.Coerce(ctx, "2", map[string]any{"type": "integer"})
	requireValid(result, err)
	if coerced == "2" {
		t.Fatalf("expected coerced integer, got %T %v", coerced, coerced)
	}

	check := laraveljsonschema.Rule(integerObject)
	for _, empty := range []string{"", " "} {
		var failure *validation.Failure
		err := check.Validate(ctx, validation.Field{Path: "document", Value: empty, Present: true})
		if !errors.As(err, &failure) {
			t.Fatalf("expected invalid JSON failure for %q, got %v", empty, err)
		}
	}
	for _, value := range []any{typedDocument{Count: 2}, []byte(`{"count":2}`), json.RawMessage(`{"count":2}`)} {
		if err := check.Validate(ctx, validation.Field{Path: "document", Value: value, Present: true}); err != nil {
			t.Fatalf("%T: %v", value, err)
		}
	}
}

func TestRegisteredSchemaMetaValidation(t *testing.T) {
	t.Parallel()
	const malformed = `{"required":"not-an-array"}`
	for name, register := range map[string]func(*laraveljsonschema.Config){
		"structured": func(c *laraveljsonschema.Config) {
			c.Schemas = map[string]any{"invalid": map[string]any{"required": "not-an-array"}}
		},
		"encoded": func(c *laraveljsonschema.Config) {
			c.SchemaJSON = map[string][]byte{"invalid": []byte(malformed)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := buildApp(t, laraveljsonschema.New(register, func(c *laraveljsonschema.Config) {
				c.ValidateSchema = true
			}), nil)
			if !errors.Is(err, jsonschema.ErrInvalidConfig) || !errors.Is(err, jsonschema.ErrInvalidSchema) {
				t.Fatalf("expected boot failure for invalid registered schema, got %v", err)
			}
			app := ruleApp(t, laraveljsonschema.New(register), nil, func(r *routing.Router) {
				r.Post("/schema", documentRoute[any](laraveljsonschema.RuleRef("invalid").Mode(jsonschema.CheckModeValidateSchema)))
			})
			app.PostJSON("/api/schema", map[string]any{"document": true}).AssertStatus(http.StatusInternalServerError)
		})
	}
}

type failingRetriever struct{}

func (failingRetriever) Retrieve(string) ([]byte, error) {
	return nil, errors.New("secret-internal-host-10.0.0.42/private.json")
}

func TestDebugResponsesHideRetrieverErrors(t *testing.T) {
	t.Parallel()
	pkg := laraveljsonschema.New(func(c *laraveljsonschema.Config) {
		c.Retriever = failingRetriever{}
	})
	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{
			Web: func(r *routing.Router, _ *config.Config) {
				r.Get("/retrieval", func(req *web.Request) *web.Response {
					check := laraveljsonschema.RuleRef("https://example.test/schema")
					if err := check.Validate(req.Context(), validation.Field{Path: "document", Value: true}); err != nil {
						return web.Fail(err)
					}
					return web.Text("ok")
				})
			},
		},
	}, laraveltest.Env(map[string]string{"APP_DEBUG": "true"}))
	for _, accept := range []string{"application/json", "text/html"} {
		t.Run(accept, func(t *testing.T) {
			res := app.WithHeader("Accept", accept).Get("/retrieval").
				AssertStatus(http.StatusInternalServerError)
			if contentType := res.Header.Get("Content-Type"); !strings.HasPrefix(contentType, accept) {
				t.Fatalf("Content-Type = %q, want %s", contentType, accept)
			}
			for _, secret := range []string{"secret-internal-host", "private.json"} {
				if strings.Contains(res.Body, secret) {
					t.Fatalf("response exposed %q", secret)
				}
			}
		})
	}
}

func TestSchemaAndDocumentErrorOriginsHTTP(t *testing.T) {
	t.Parallel()
	const largeURI = "https://example.test/large"
	const deepURI = "https://example.test/deep"
	const numericURI = "https://example.test/numeric"
	large := `{"description":"` + strings.Repeat("x", 200) + `"}`
	deep := `{"not":{"not":{"not":{"not":{"not":true}}}}}`
	invalidNumber := `{"minimum":1e10001}`
	app := ruleApp(t, laraveljsonschema.New(func(c *laraveljsonschema.Config) {
		c.Limits.MaxSchemaBytes, c.Limits.MaxDepth, c.Limits.MaxPatternLength = 128, 4, 8
		c.Retriever = jsonschema.NewPredefinedStringRetriever(map[string]string{
			largeURI: large, deepURI: deep, numericURI: invalidNumber,
		})
	}), nil, func(r *routing.Router) {
		for path, check := range map[string]laraveljsonschema.ValidationRule{
			"large-inline":    laraveljsonschema.Rule(map[string]any{"description": strings.Repeat("x", 200)}),
			"deep-inline":     laraveljsonschema.Rule(deep),
			"large-retrieved": laraveljsonschema.RuleRef(largeURI),
			"deep-retrieved":  laraveljsonschema.RuleRef(deepURI),
			"bad-number":      laraveljsonschema.RuleRef(numericURI),
			"regex-format":    laraveljsonschema.Rule(`{"format":"regex"}`),
		} {
			r.Post("/"+path, documentRoute[any](check))
		}
	})
	for _, path := range []string{"large-inline", "deep-inline", "large-retrieved", "deep-retrieved", "bad-number"} {
		app.PostJSON("/api/"+path, map[string]any{"document": true}).AssertStatus(http.StatusInternalServerError)
	}
	app.PostJSON("/api/regex-format", map[string]any{"document": `"123456789"`}).
		AssertStatus(http.StatusUnprocessableEntity)
}

func TestOrdinaryTypedContainersPreflightedHTTP(t *testing.T) {
	t.Parallel()
	app := ruleApp(t, laraveljsonschema.New(func(c *laraveljsonschema.Config) {
		c.Limits.MaxDocumentBytes = 64
	}), nil, func(r *routing.Router) {
		r.Post("/tags", func(req *web.Request) *web.Response {
			var form struct {
				Tags []string `json:"tags"`
			}
			if err := req.ValidateInto(&form, rule.Field(&form.Tags, laraveljsonschema.Rule(`{"type":"array","items":{"type":"string"}}`))); err != nil {
				return web.Fail(err)
			}
			return web.Text("ok")
		})
		r.Post("/labels", func(req *web.Request) *web.Response {
			var form struct {
				Labels map[string]string `json:"labels"`
			}
			if err := req.ValidateInto(&form, rule.Field(&form.Labels, laraveljsonschema.Rule(`{"type":"object","additionalProperties":{"type":"string"}}`))); err != nil {
				return web.Fail(err)
			}
			return web.Text("ok")
		})
	})

	app.PostJSON("/api/tags", map[string]any{"tags": []string{"a", "b"}}).AssertOK()
	app.PostJSON("/api/tags", map[string]any{"tags": []string{strings.Repeat("x", 80)}}).AssertStatus(http.StatusUnprocessableEntity)
	app.PostJSON("/api/labels", map[string]any{"labels": map[string]string{"env": "prod"}}).AssertOK()
	app.PostJSON("/api/labels", map[string]any{"labels": map[string]string{"env": strings.Repeat("y", 80)}}).AssertStatus(http.StatusUnprocessableEntity)
}
