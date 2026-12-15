package jsonschema

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func requireValidation(t *testing.T, v *Validator, document, schema string, want bool, modes ...CheckMode) *Result {
	t.Helper()
	r, err := v.ValidateJSON([]byte(document), []byte(schema), modes...)
	if err != nil {
		t.Fatal(err)
	}
	if r.Valid() != want {
		t.Fatalf("valid=%v, want %v: %v", r.Valid(), want, r.Errors())
	}
	return r
}

func TestModeDispatch(t *testing.T) {
	v := NewValidator()
	requireValidation(t, v, `"s"`, `{"type":"integer"}`, false, CheckModeNone)
	requireValidation(t, v, `1.0`, `{"type":"integer"}`, false, CheckModeNormal)
	requireValidation(t, v, `1.0`, `{"type":"integer"}`, true, CheckModeStrict)
	const draft7Integer = `{"$schema":"http://json-schema.org/draft-07/schema#","type":"integer"}`
	requireValidation(t, v, `1.0`, draft7Integer, false, CheckModeNormal)
	requireValidation(t, v, `1.0`, draft7Integer, true, CheckModeStrict)
	result := requireValidation(t, v, `"42"`, `{"type":"integer"}`, false)
	if result.Value() != "42" {
		t.Fatalf("default mode coerced the document: %#v", result.Value())
	}
	requireValidation(t, v, `{}`, `{"type":"array"}`, false)
	requireValidation(t, v, `{}`, `{"type":"array"}`, true, CheckModeTypeCast)
	requireValidation(t, v, `{"0":"s"}`, `{"items":{"type":"number"}}`, false, CheckModeTypeCast)
	requireValidation(t, v, `"invalid"`, `{"format":"date"}`, false)
	requireValidation(t, v, `"invalid"`, `{"format":"date"}`, true, CheckModeDisableFormat)
	requireValidation(t, v, `"no"`, `{"format":"internal"}`, true)
	custom := NewValidator(WithCustomFormat("internal", func(s string) bool { return s == "ok" }))
	requireValidation(t, custom, `"no"`, `{"format":"internal"}`, false)
	requireValidation(t, custom, `"ok"`, `{"format":"internal"}`, true)
}

func TestCoercionAndSpeculation(t *testing.T) {
	v := NewValidator(WithCheckMode(CheckModeCoerceTypes))
	for _, tc := range []struct{ in, schema, output string }{
		{`"1"`, `{"type":"boolean"}`, `true`},
		{`null`, `{"type":"boolean"}`, `false`},
		{`"  +.25  "`, `{"type":"number","multipleOf":0.25}`, `0.25`},
		{`"4.0"`, `{"type":"integer"}`, `4`},
		{`true`, `{"type":"array"}`, `[true]`},
		{`[false]`, `{"type":"string"}`, `"false"`},
		{`""`, `{"type":"null"}`, `null`},
		{`"4"`, `{"type":["integer","string"]}`, `"4"`},
		{`"4"`, `{"anyOf":[{"type":"integer","minimum":5},{"type":"string"}]}`, `"4"`},
		{`"4"`, `{"oneOf":[{"type":"integer"},{"type":"boolean"}]}`, `4`},
	} {
		t.Run(tc.schema+" "+tc.in, func(t *testing.T) {
			result := requireValidation(t, v, tc.in, tc.schema, true)
			raw, err := json.Marshal(result.Value())
			if err != nil || string(raw) != tc.output {
				t.Fatalf("value=%s, err=%v", raw, err)
			}
		})
	}
	result := requireValidation(t, v, `"4"`, `{"type":["integer","string"]}`, true, CheckModeCoerceTypes|CheckModeEarlyCoerce)
	if result.Value() != int64(4) {
		t.Fatalf("early coercion = %#v", result.Value())
	}
	source := map[string]any{"port": "8080"}
	schema := map[string]any{"properties": map[string]any{"port": map[string]any{"type": "integer"}}}
	converted, checked, err := v.Coerce(source, schema)
	if err != nil || !checked.Valid() || converted.(map[string]any)["port"] != int64(8080) || source["port"] != "8080" {
		t.Fatalf("Coerce got %v, %v, source %v", converted, err, source)
	}
	var ptr any = source
	_, err = v.ValidatePtr(&ptr, schema)
	if err != nil || ptr.(map[string]any)["port"] != int64(8080) {
		t.Fatalf("ValidatePtr: %v, %v", ptr, err)
	}
}

func TestDefaultsAndMutationIsolation(t *testing.T) {
	const defaultSchema = `{
	  "required": ["settings"],
	  "properties": {
	    "settings": {"$ref":"#/definitions/settings"},
	    "optional": {"default":"unused"}
	  },
	  "definitions": {"settings":{"default":{"roles":["viewer"]},"type":"object"}}
	}`
	raw, err := DecodeJSON([]byte(defaultSchema))
	if err != nil {
		t.Fatal(err)
	}
	v := NewValidator(WithCheckMode(CheckModeApplyDefaults | CheckModeOnlyRequiredDefaults))
	result, err := v.Validate(map[string]any{}, raw)
	if err != nil || !result.Valid() {
		t.Fatalf("default failed: %v", err)
	}
	changed := result.Value().(map[string]any)
	changed["settings"].(map[string]any)["roles"].([]any)[0] = "administrator"
	if _, exists := changed["optional"]; exists {
		t.Fatal("applied optional default")
	}
	again, err := v.Check(map[string]any{}, raw)
	if err != nil || again.Value().(map[string]any)["settings"].(map[string]any)["roles"].([]any)[0] != "viewer" {
		t.Fatalf("shared default changed: %v, %v", again, err)
	}
	requireValidation(t, v, `{}`, `{"properties":{"x":{"default":"bad","type":"integer"}}}`, false, CheckModeApplyDefaults)
	requireValidation(t, v, `{}`, `{"properties":{"x":{"default":5}},"maxProperties":0}`, false, CheckModeApplyDefaults)
	requireValidation(t, v, `{}`, `{"properties":{"x":{"default":5,"required":true}}}`, true, CheckModeApplyDefaults|CheckModeOnlyRequiredDefaults)
	result = requireValidation(t, v, `[]`, `{"minItems":2,"items":{"type":"integer","default":1}}`, true, CheckModeApplyDefaults)
	if got := result.Value().([]any); len(got) != 2 || got[0] != json.Number("1") {
		t.Fatalf("array defaults %v", got)
	}
}

func TestErrorsAndMetaValidation(t *testing.T) {
	v := NewValidator()
	raw := []byte(`{"a/b~": [false]}`)
	schema := []byte(`{"properties":{"a/b~":{"items":{"allOf":[{"type":"object"},{"type":"object"}]}}}}`)
	result, err := v.ValidateJSON(raw, schema, CheckModeExceptions)
	var typed *ValidationFailureError
	if !errors.Is(err, ErrValidationFailed) || !errors.As(err, &typed) {
		t.Fatalf("exception = %v", err)
	}
	got := result.Errors()
	if len(got) != 1 || got[0].Pointer != "/a~1b~0/0" || got[0].Property != "a/b~[0]" ||
		got[0].Message != "Boolean value found, but an object is required" ||
		result.ErrorMask() != ErrorDocumentValidation || result.NumErrors(ErrorDocumentValidation) != 1 ||
		result.NumErrors(ErrorSchemaValidation) != 0 {
		t.Fatalf("errors = %#v", got)
	}
	requireValidation(t, v, `null`, `null`, false, CheckModeValidateSchema)
	requireValidation(t, v, `null`, `5`, false, CheckModeValidateSchema)
	for _, draft := range []Draft{Draft3, Draft4, Draft6, Draft7, Draft201909} {
		check := NewValidator(WithDefaultDialect(draft))
		requireValidation(t, check, `"text"`, `{"type":"string","minLength":1}`, true, CheckModeValidateSchema)
		result := requireValidation(t, check, `"text"`, `{"type":"string","minLength":-1}`, false, CheckModeValidateSchema)
		if result.ErrorMask() != ErrorSchemaValidation ||
			result.Errors()[len(result.Errors())-1].Constraint.Name != string(ConstraintInvalidSchema) {
			t.Fatalf("%s: %v", draft, result.Errors())
		}
		for _, prefix := range []string{"http:", "https:"} {
			_, suffix, _ := strings.Cut(draft.WithoutFragment(), ":")
			requireValidation(t, check, `{"type":"string"}`, fmt.Sprintf(`{"$ref":%q}`, prefix+suffix+"#"), true)
		}
	}
	limits := DefaultLimits()
	limits.MaxErrors = 1
	limited := NewValidator(WithLimits(limits))
	result = requireValidation(t, limited, `null`, `{"type":"wrong"}`, false, CheckModeValidateSchema)
	if result.Errors()[0].Constraint.Name != string(ConstraintInvalidSchema) {
		t.Fatal(result.Errors())
	}
	result = requireValidation(t, limited, `[false,false,false]`, `{"items":{"type":"object"}}`, false)
	if result.NumErrors(ErrorAll) != 1 {
		t.Fatal(result.Errors())
	}
}

func TestResourceLimits(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxDepth, limits.MaxRefSteps = 8, 3
	limits.MaxPatternLength, limits.MaxRegexCacheEntries = 8, 2
	limits.MaxUniqueItemsComparisons = 1
	limits.MaxDocumentBytes, limits.MaxSchemaBytes = 256, 512
	v := NewValidator(WithLimits(limits))
	for _, tc := range []struct {
		document, schema string
		want             error
	}{
		{`0`, `{"$ref":"http://192.0.2.1/schema"}`, ErrRemoteRefDisabled},
		{`0`, `{"$ref":"file:///private/schema"}`, ErrRemoteRefDisabled},
		{`0`, `{"extends":"file:///private/schema"}`, ErrRemoteRefDisabled},
		{`0`, `{"$ref":"#/missing"}`, ErrUnresolvableRef},
		{`0`, `{"anyOf":[{},{"$ref":"#/missing"}]}`, ErrUnresolvableRef},
		{`0`, `{"$ref":"#"}`, ErrCyclicRef},
		{`0`, `{"$ref":"#/definitions/a","definitions":{"a":{"$ref":"#/definitions/b"},"b":{"$ref":"#/definitions/a"}}}`, ErrCyclicRef},
		{`[0,0,0,0]`, `{"items":{"$ref":"#/definitions/a"},"definitions":{"a":{"type":"integer"}}}`, ErrMaxRefStepsExceeded},
		{strings.Repeat("[", 10) + "0" + strings.Repeat("]", 10), `{}`, ErrMaxDepthExceeded},
		{`0`, strings.Repeat(`{"not":`, 10) + `true` + strings.Repeat("}", 10), ErrMaxDepthExceeded},
		{`"a"`, `{"pattern":"123456789"}`, ErrPatternTooLong},
		{`"a"`, `{"format":"regex","pattern":"["}`, ErrInvalidPattern},
		{`null`, `{"anyOf":[{},{"pattern":"["}]}`, ErrInvalidPattern},
		{`[{},{"x":0},{"x":1}]`, `{"uniqueItems":true}`, ErrInputTooLarge},
		{`1e99999999`, `{}`, ErrInvalidJSON},
		{`1e-99999999`, `{}`, ErrInvalidJSON},
		{`null null`, `{}`, ErrInvalidJSON},
		{`0`, ``, ErrNoSchema},
		{`0`, `{}` + strings.Repeat(" ", 512), ErrInputTooLarge},
		{`0` + strings.Repeat(" ", 256), `{}`, ErrInputTooLarge},
		{`0`, `{"$schema":"https://json-schema.org/draft/2020-12/schema"}`, ErrUnsupportedDraft},
	} {
		t.Run(tc.document+" "+tc.schema, func(t *testing.T) {
			_, err := v.ValidateJSON([]byte(tc.document), []byte(tc.schema))
			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v, want %v", err, tc.want)
			}
		})
	}
	regex := requireValidation(t, v, `"123456789"`, `{"format":"regex"}`, false)
	if regex.Errors()[0].Constraint.Name != string(ConstraintFormatRegex) {
		t.Fatal(regex.Errors())
	}
	for _, pattern := range []string{"a", "b", "c"} {
		if _, err := v.patternWithin(pattern, compiledPatternBudget); err != nil {
			t.Fatal(err)
		}
	}
	if len(v.regex.entries) != 2 || v.regex.entries["a"] != nil {
		t.Fatal("regex cache did not evict")
	}
	cyclic := map[string]any{}
	cyclic["self"] = cyclic
	if _, err := v.Validate(cyclic, true); !errors.Is(err, ErrMaxDepthExceeded) {
		t.Fatalf("cyclic Go value: %v", err)
	}
	_, err := NewValidator(WithLimits(Limits{})).Validate(nil, true)
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("configuration error: %v", err)
	}
}

func TestExactNumbers(t *testing.T) {
	v := NewValidator()
	for _, tc := range []struct {
		data, schema string
		want         bool
	}{
		{`9007199254740993`, `{"minimum":9007199254740992,"maximum":9007199254740992}`, false},
		{`9007199254740993`, `{"enum":[9007199254740992]}`, false},
		{`0.3`, `{"multipleOf":0.1}`, true},
		{`0.30000000000000001`, `{"multipleOf":0.1}`, false},
		{`1e10000`, `{"multipleOf":1e9999}`, true},
		{`[9007199254740992,9007199254740993]`, `{"uniqueItems":true}`, true},
		{`[{"n":1}, {"n":1.0}]`, `{"uniqueItems":true}`, false},
	} {
		requireValidation(t, v, tc.data, tc.schema, tc.want)
	}
}

func TestConcurrentValidationAndRegistration(t *testing.T) {
	store := NewSchemaStorage()
	if err := store.AddSchemaJSON("https://example.test/number", []byte(`{"type":"integer","default":42}`)); err != nil {
		t.Fatal(err)
	}
	v := NewValidator(WithStorage(store), WithCheckMode(CheckModeApplyDefaults))
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			for range 15 {
				raw := fmt.Sprintf(`{"$id":"https://example.test/shared","properties":{"port":{"$ref":"https://example.test/number"},"label":{"pattern":"^%d$"}}}`, i)
				r, err := v.ValidateJSON([]byte(fmt.Sprintf(`{"label":"%d"}`, i)), []byte(raw))
				if err != nil || !r.Valid() || r.Value().(map[string]any)["port"] != json.Number("42") {
					t.Errorf("worker %d failed: %v, %v", i, r, err)
				}
				if err := store.AddSchema(fmt.Sprintf("https://example.test/stored/%d", i), true); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}

func TestRegexUnicodeAndContent(t *testing.T) {
	v := NewValidator()
	requireValidation(t, v, `"Élan\u00a01!"`, `{"pattern":"^\\p{Letter}+\\s\\d\\W$"}`, true)
	requireValidation(t, v, `"Élan\u00851!"`, `{"pattern":"^\\p{Letter}+\\s\\d\\W$"}`, false)
	requireValidation(t, v, `"๑"`, `{"pattern":"^\\p{digit}$"}`, true)
	requireValidation(t, v, `"๑"`, `{"pattern":"^\\d$"}`, false)
	requireValidation(t, v, `"ế𝄞"`, `{"minLength":2,"maxLength":2}`, true)
	requireValidation(t, v, `"cafe\u0301.test"`, `{"format":"idn-hostname"}`, true)
	requireValidation(t, v, `"بي\u200cبي.test"`, `{"format":"idn-hostname"}`, true)
	requireValidation(t, v, `"بز\u200cبي.test"`, `{"format":"idn-hostname"}`, false)
	const content = `"contentMediaType":"application/json","contentEncoding":"base64"`
	requireValidation(t, v, `"ezp9"`, `{"$schema":"http://json-schema.org/draft-07/schema",`+content+`}`, false)
	requireValidation(t, v, `"ezp9"`, `{"$schema":"https://json-schema.org/draft/2019-09/schema",`+content+`}`, true)
}

func TestEmbeddedMetaSchemaCannotBeShadowed(t *testing.T) {
	for _, schema := range []string{
		`{"$schema":"http://json-schema.org/draft-07/schema#","$id":"http://json-schema.org/draft-07/schema#","required":"not-an-array"}`,
		`{"id":"https://json-schema.org/draft-04/schema#","required":"not-an-array"}`,
	} {
		result := requireValidation(t, NewValidator(), `null`, schema, false, CheckModeValidateSchema)
		if result.ErrorMask() != ErrorSchemaValidation {
			t.Fatalf("expected meta-schema rejection: %v", result.Errors())
		}
	}
}

func TestMetaValidationOfReferencedResources(t *testing.T) {
	const uri = "https://example.test/registered"
	const invalid = `{"required":"not-an-array","definitions":{"valid":{"type":"integer"}},"extension":{"valid":{"type":"integer"}}}`
	schema, err := DecodeJSON([]byte(invalid))
	if err != nil {
		t.Fatal(err)
	}
	for name, opt := range map[string]Option{
		"registered": WithPredefinedSchemas(map[string]any{uri: schema}),
		"retrieved":  WithRetriever(NewPredefinedStringRetriever(map[string]string{uri: invalid})),
	} {
		t.Run(name, func(t *testing.T) {
			v := NewValidator(opt)
			for _, target := range []string{uri, uri + "#/definitions/valid", uri + "#/extension/valid"} {
				ref := fmt.Sprintf(`{"$ref":%q}`, target)
				requireValidation(t, v, `42`, ref, true)
				result := requireValidation(t, v, `42`, ref, false, CheckModeValidateSchema)
				if result.ErrorMask() != ErrorSchemaValidation {
					t.Fatalf("expected meta-schema rejection: %v", result.Errors())
				}
			}
		})
	}
}

func TestExceptionsStopsAtFirstCommittedViolation(t *testing.T) {
	laterCalled := false
	v := NewValidator(WithCustomFormat("later", func(string) bool {
		laterCalled = true
		return false
	}))
	schema := `{"allOf":[{"type":"integer"},{"format":"later"}]}`
	result, err := v.ValidateJSON([]byte(`"word"`), []byte(schema), CheckModeExceptions)
	var failure *ValidationFailureError
	if !errors.As(err, &failure) || failure.Violation.Constraint.Name != string(ConstraintType) ||
		result.NumErrors(ErrorAll) != 1 || laterCalled {
		t.Fatalf("result=%v, error=%v, later constraint called=%t", result, err, laterCalled)
	}
	requireValidation(t, v, `"word"`, `{"anyOf":[{"type":"integer"},{"type":"string"}]}`, true, CheckModeExceptions)
}

func TestDiagnosticByteBudget(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxErrors = 8
	v := NewValidator(WithLimits(limits))
	key := strings.Repeat("~/", 1024)
	var document any = []any{false, false, false}
	for range 24 {
		document = map[string]any{key: document}
	}
	schema := map[string]any{
		"additionalProperties": map[string]any{"$ref": "#"},
		"items":                map[string]any{"type": "integer"},
	}
	result, err := v.Validate(document, schema)
	if err != nil || result.Valid() || result.ErrorMask() != ErrorDocumentValidation {
		t.Fatalf("result=%v, error=%v", result, err)
	}
	encoded, err := json.Marshal(result.Errors())
	if err != nil || len(encoded) > 4096 {
		t.Fatalf("diagnostics used %d bytes: %v", len(encoded), err)
	}
	shorter := strings.Repeat("x", 100)
	data := map[string]any{shorter: []any{false, false, false, false, false, false, false, false}}
	result, err = v.Validate(data, schema)
	if err != nil || result.Valid() || result.NumErrors(ErrorAll) >= limits.MaxErrors {
		t.Fatalf("expected the byte budget to cap diagnostics before the count limit: %v, %v", result, err)
	}
}

func TestPatternPropertiesCompileBudget(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxRegexCacheEntries = 2
	v := NewValidator(WithLimits(limits))
	_, err := v.ValidateJSON([]byte(`{"a":1}`), []byte(`{"patternProperties":{"a":{},"b":{},"c":{}}}`))
	if !errors.Is(err, ErrInvalidSchema) || !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("expected schema resource limit, got %v", err)
	}
	if v.regex.entries["c"] != nil {
		t.Fatal("compiled a pattern after exhausting the cap")
	}

	limits.MaxRegexCacheEntries = 100
	v = NewValidator(WithLimits(limits))
	patterns := make(map[string]any)
	for i := range 12 {
		patterns[fmt.Sprintf("a{1000}b{1000}c{1000}d{1000}e{1000}f{1000}g{1000}h{1000}i{1000}j{1000}k{1000}l{1000}%02d", i)] = true
	}
	_, err = v.Validate(nil, map[string]any{"patternProperties": patterns})
	if !errors.Is(err, ErrInvalidSchema) || !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("expected aggregate compiled pattern limit, got %v", err)
	}
}

func TestGeneratedDefaultsBudget(t *testing.T) {
	v := NewValidator()
	_, err := v.ValidateJSON([]byte(`[]`), []byte(`{"minItems":1000000,"items":{"default":null}}`), CheckModeApplyDefaults)
	if !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("expected limit on generated array defaults, got %v", err)
	}

	limits := DefaultLimits()
	limits.MaxDocumentBytes = 64
	v = NewValidator(WithLimits(limits))
	_, err = v.ValidateJSON([]byte(`{}`), []byte(`{"properties":{"a":{"default":"abcdefghijklmnopqrstuvwxyz"},"b":{"default":"abcdefghijklmnopqrstuvwxyz"}}}`), CheckModeApplyDefaults)
	if !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("expected cumulative limit on generated property defaults, got %v", err)
	}
}

func TestCustomFormatsLeaveBuiltInConstraintsIntact(t *testing.T) {
	v := NewValidator(WithCustomFormat("integer", func(string) bool { return true }))
	requireValidation(t, v, `"word"`, `{"format":"integer"}`, true)
	result := requireValidation(t, v, `"word"`, `{"format":"integer","type":"integer"}`, false)
	if result.Errors()[0].Constraint.Name != string(ConstraintType) {
		t.Fatal(result.Errors())
	}
}

func TestHomeExampleCoercionAndDefaults(t *testing.T) {
	result := requireValidation(t, NewValidator(), `{"quantity":"2"}`,
		`{"properties":{"quantity":{"type":"integer","minimum":1},"active":{"type":"boolean","default":true}}}`,
		true, CheckModeCoerceTypes|CheckModeApplyDefaults)
	value := result.Value().(map[string]any)
	if value["quantity"] != int64(2) || value["active"] != true {
		t.Fatal(value)
	}
}

func TestRefIntoIgnoredExtensionMetaValidated(t *testing.T) {
	v := NewValidator()
	schema := []byte(`{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"x-hidden": {
			"bad": { "type": "object", "required": "not-an-array" }
		},
		"$ref": "#/x-hidden/bad"
	}`)
	res, err := v.ValidateJSON([]byte(`{}`), schema, CheckModeStrict|CheckModeValidateSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Valid() || res.ErrorMask()&ErrorSchemaValidation == 0 {
		t.Fatalf("expected schema validation failure for ref into extension keyword, got valid=%v errors=%+v", res.Valid(), res.Errors())
	}
}

func TestPatternPropertiesWorkExhaustionStaysDocumentError(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxDocumentBytes = 64
	limits.MaxSchemaBytes = 4096
	v := NewValidator(WithLimits(limits))
	schema := map[string]any{
		"patternProperties": map[string]any{
			"^a": map[string]any{"type": "integer"},
		},
	}
	doc := make(map[string]any, 40)
	for i := range 40 {
		doc[fmt.Sprintf("a%02d", i)] = 1
	}
	_, err := v.Validate(doc, schema)
	if err != nil && errors.Is(err, ErrInvalidSchema) {
		t.Fatalf("document-driven work exhaustion must not be classified as ErrInvalidSchema: %v", err)
	}
}
