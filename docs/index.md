# laravel-go-json-schema

Go port of [`justinrainbow/json-schema`](https://github.com/jsonrainbow/json-schema): JSON Schema validation for Go and Laravel for Go across Draft-03, Draft-04, Draft-06, Draft-07, and Draft 2019-09.

It provides a standard-library-only core package (`jsonschema`) with embedded offline meta-schemas, `$ref` and anchor resolution, format assertions, type coercion, default insertion, and structured error pointers, plus a Laravel for Go adapter (`laraveljsonschema`) with form validation rules and application-wide schema registration.

| If you want to… | Read |
| --- | --- |
| Install the module and run your first validation | [Getting started](getting-started.md) |
| Understand drafts, check modes, coercion, defaults, and formats | [Validation and modes](validation-and-modes.md) |
| Register schemas, resolve `$ref` pointers and anchors, or add a custom retriever | [References and storage](refs-and-storage.md) |
| Configure `laraveljsonschema` via `JSON_SCHEMA_*` environment variables and options | [Configuration](configuration.md) |
| Follow end-to-end recipes for webhooks, coercion handlers, and custom formats | [Cookbook](cookbook.md) |
| Map PHP `justinrainbow/json-schema` classes, flags, and exceptions to Go | [Migrating from PHP](migrating-from-php.md) |
| Diagnose common validation, reference, limit, or adapter errors | [Troubleshooting](troubleshooting.md) |
| Review trust boundaries, SSRF prevention, resource limits, and fuzz coverage | [Security](security.md) |

See the [README](../README.md#differences-from-php) for the summary of every deliberate difference from PHP.

Community package, not affiliated with Laravel.
