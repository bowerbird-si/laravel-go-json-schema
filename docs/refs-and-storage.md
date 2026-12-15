# References and storage

Pre-register schemas, resolve internal JSON Pointers, base URIs, and anchors, and control external reference retrieval safely with `SchemaStorage` and `Retriever`.

## Internal references and anchors

Internal `$ref` values pointing to `#`, `#/definitions/...`, `#/$defs/...`, Draft-04..07 plain-name `id`/`$id` fragments (`"#node"`), and Draft 2019-09 `$anchor` identifiers resolve automatically without any external I/O:

```go
schema := []byte(`{
	"$schema": "https://json-schema.org/draft/2019-09/schema",
	"$id": "https://schemas.example.test/root.json",
	"$defs": {
		"positive": {
			"$anchor": "pos",
			"type": "integer",
			"minimum": 1
		}
	},
	"$ref": "#pos",
	"maximum": 100
}`)
```

In Draft-03 through Draft-07, keywords placed beside `$ref` are ignored. In Draft 2019-09, sibling keywords (such as `maximum` above) are evaluated alongside `$ref`.

## Pre-registering shared schemas

Register reusable schemas in memory with `WithPredefinedSchemas` or a `SchemaStorage`:

```go
storage := jsonschema.NewSchemaStorage()
if err := storage.AddSchemaJSON(
	"https://schemas.example.test/common/address.json",
	addressSchemaBytes,
); err != nil {
	return err
}

validator := jsonschema.NewValidator(jsonschema.WithStorage(storage))
```

In `laraveljsonschema`, register schemas once at startup through `Config.Schemas` or `Config.SchemaJSON`, then reference them from routes using `laraveljsonschema.RuleRef("https://schemas.example.test/common/address.json")` or `laraveljsonschema.ValidateByRef(ctx, value, uri)`.

## Embedded meta-schemas

The official Draft-03, Draft-04, Draft-06, Draft-07, and Draft 2019-09 meta-schemas are embedded in the binary. `CheckModeValidateSchema` and `$ref` targets pointing to `http(s)://json-schema.org/draft-0{3,4,6,7}/schema#` or `https://json-schema.org/draft/2019-09/schema` resolve offline without touching the network or disk.

## Remote retrieval policy

External `http://`, `https://`, and `file://` retrieval is **disabled by default**. Any `$ref` that is not registered in `SchemaStorage` or an embedded meta-schema fails closed with `jsonschema.ErrRemoteRefDisabled`.

To serve schemas from an in-memory map on demand, pass `jsonschema.NewPredefinedRetriever(entries)` (equivalent to PHP's `PredefinedArray` retriever):

```go
retriever := jsonschema.NewPredefinedRetriever(map[string][]byte{
	"https://schemas.example.test/types.json": typesSchemaBytes,
})
validator := jsonschema.NewValidator(jsonschema.WithRetriever(retriever))
```

If you supply a custom `jsonschema.Retriever`, enforce host allowlists, response size limits, and timeouts inside your retriever. See [Security](security.md) for the full trust model.

## JSON Pointers and URI resolution

Use `jsonschema.ParseJSONPointer` and `jsonschema.URIResolver` directly when manipulating schema references:

- `ParseJSONPointer("https://example.test/s.json#/a~1b/c~0d")` decodes RFC 6901 escapes (`~1` -> `/`, `~0` -> `~`, `%25` -> `%`) and supports `WithAppendedPath`, `PropertyPaths`, `PropertyPathString`, and `ToPropertyPath`.
- `URIResolver.Resolve("../common/types.json#/definitions/id", "https://example.test/v1/orders/order.json")` performs RFC 3986 relative resolution, `Parse` splits components, and `Generate` rebuilds a URI string.
