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
	requireValidation(t, v, `1.0`, `{"$schema":"http://json-schema.org/draft-07/schema","type":"integer"}`, true)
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
	if len(got) != 2 || got[0].Pointer != "/a~1b~0/0" || got[0].Property != "a/b~[0]" ||
		got[0].Message != "Boolean value found, but an object is required" ||
		result.ErrorMask() != ErrorDocumentValidation || result.NumErrors(ErrorDocumentValidation) != 2 ||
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
		{`"123456789"`, `{"format":"regex"}`, ErrPatternTooLong},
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
	for _, pattern := range []string{"a", "b", "c"} {
		if _, err := v.pattern(pattern); err != nil {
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
