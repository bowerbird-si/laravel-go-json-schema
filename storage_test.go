package jsonschema

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDraftAndPointer(t *testing.T) {
	for name, want := range map[string]Draft{
		"draft03": Draft3, "draft4": Draft4, "draft6": Draft6, "draft07": Draft7,
		"draft2019-09": Draft201909, "draft2020-12": Draft202012,
		"https://json-schema.org/draft-04/schema": Draft4,
	} {
		draft, err := ParseDraft(name)
		if err != nil || draft != want || draft.ConstraintName() == "" {
			t.Errorf("ParseDraft(%q) = %s, %v", name, draft, err)
		}
	}
	p, err := ParseJSONPointer("https://example.test/s#/%25~0~1//0")
	if err != nil || p.Filename() != "https://example.test/s" || p.Pointer() != "/%~0~1//0" ||
		p.String() != "https://example.test/s#/%25~0~1//0" || !reflect.DeepEqual(p.PropertyPaths(), []string{"%~/", "", "0"}) {
		t.Fatalf("pointer=%v, %v", p, err)
	}
	q := p.WithPropertyPaths([]string{"foo", "bar"}).WithAppendedPath(0)
	if q.ToPropertyPath() != "foo.bar[0]" || q.PropertyPathString() != "#/foo/bar/0" {
		t.Fatal(q)
	}
	original := p.PropertyPaths()
	original[0] = "changed"
	if p.PropertyPaths()[0] != "%~/" {
		t.Fatal("pointer paths are shared")
	}
	if _, err := ParseJSONPointer("#/~2"); !errors.Is(err, ErrUnresolvableRef) {
		t.Fatal(err)
	}
}

func TestURIResolution(t *testing.T) {
	resolver := URIResolver{}
	for _, tc := range []struct{ ref, base, want string }{
		{"../s#x", "https://example.test/a/b", "https://example.test/s#x"},
		{"./../s", "https://example.test/a/b/", "https://example.test/a/s"},
		{"#anchor", "urn:example:schema#old", "urn:example:schema#anchor"},
		{"", "urn:example:schema#old", "urn:example:schema"},
		{"?new", "https://example.test/a?old#x", "https://example.test/a?new"},
		{"#/%25", "https://example.test/a", "https://example.test/a#/%25"},
	} {
		got, err := resolver.Resolve(tc.ref, tc.base)
		if got != tc.want || err != nil {
			t.Errorf("Resolve(%q, %q) = %q, %v", tc.ref, tc.base, got, err)
		}
	}
	for _, invalid := range []string{"1:x", "/bad%", "http://[xyz]/", "http://a@b@c", "/no spaces"} {
		if resolver.IsValid(invalid) {
			t.Errorf("%q considered a valid URI", invalid)
		}
	}
}

func TestStorageRetrievalScopesAndSnapshots(t *testing.T) {
	const origin = "https://example.test/"
	store := NewSchemaStorage(WithRetriever(NewPredefinedStringRetriever(map[string]string{
		origin + "remote": `{"definitions":{"inner":{"const":3}}}`,
	})), WithDefaultDialect(Draft201909))
	raw := []byte(`{"$id":"urn:test:schema","$defs":{"x":{"$anchor":"a","const":2},"enum":{"$id":"urn:test:enum","const":3}},"enum":[{"$id":"urn:test:bad"}]}`)
	if err := store.AddSchemaJSON(origin+"root", raw); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ uri, number string }{
		{"urn:test:schema#a", "2"}, {"urn:test:enum", "3"}, {origin + "remote#/definitions/inner", "3"},
	} {
		got, err := store.ResolveRef(tc.uri)
		if err != nil || got.(map[string]any)["const"] != json.Number(tc.number) {
			t.Fatalf("ResolveRef %s: %v, %v", tc.uri, got, err)
		}
		got.(map[string]any)["const"] = -1
	}
	if _, err := store.GetSchema("urn:test:bad"); !errors.Is(err, ErrUnresolvableRef) {
		t.Fatalf("literal registered an $id: %v", err)
	}
	if _, err := store.ResolveRefSchema(map[string]any{"$ref": origin + "remote#/definitions/inner"}); err != nil {
		t.Fatal(err)
	}
	clone := store.Clone()
	if err := clone.AddSchema(origin+"root", true); err != nil {
		t.Fatal(err)
	}
	if _, err := clone.GetSchema("urn:test:schema#a"); !errors.Is(err, ErrUnresolvableRef) {
		t.Fatalf("stale anchor: %v", err)
	}
	if _, err := store.GetSchema("urn:test:schema#a"); err != nil {
		t.Fatal(err)
	}
	requireValidation(t, NewValidator(WithStorage(store)), `2`, `{"$ref":"urn:test:schema#a"}`, true)
	requireValidation(t, NewValidator(), `2`, `{"properties":{"next":{"$ref":"#"}}}`, true)
	requireValidation(t, NewValidator(), `{"next":{"next":{}}}`, `{"properties":{"next":{"$ref":"#"}}}`, true)
}

func TestResolvedAnchorIndexBudget(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxSchemaBytes = 1024
	storage := NewSchemaStorage(WithLimits(limits), WithDefaultDialect(Draft201909))
	base := "https://example.test/" + strings.Repeat("x", 300)
	schema := map[string]any{"$defs": map[string]any{"a": map[string]any{"$anchor": "a"}}}
	if err := storage.AddSchema(base, schema); err != nil {
		t.Fatal(err)
	}
	schema["$defs"].(map[string]any)["b"] = map[string]any{"$anchor": "b"}
	schema["$defs"].(map[string]any)["c"] = map[string]any{"$anchor": "c"}
	if err := storage.AddSchema(base, schema); !errors.Is(err, ErrInvalidSchema) || !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("expected resolved identifier budget error, got %v", err)
	}
	if _, err := storage.GetSchema(base + "#a"); err != nil {
		t.Fatalf("failed registration removed the original anchor: %v", err)
	}
}

func TestURITranslationUsesExplicitRetriever(t *testing.T) {
	const alias = "https://example.test/alias"
	storage := NewSchemaStorage(WithRetriever(NewPredefinedStringRetriever(map[string]string{
		alias: "false",
		"https://json-schema.org/draft-07/schema": "false",
	})))
	if schema, err := storage.GetSchema(alias); err != nil || schema != false {
		t.Fatalf("explicit mapping: %v, %v", schema, err)
	}
	builtin, err := storage.GetSchema("https://json-schema.org/draft-07/schema#")
	if _, ok := builtin.(map[string]any); err != nil || !ok {
		t.Fatalf("expected the embedded meta-schema: %v, %v", builtin, err)
	}
}
