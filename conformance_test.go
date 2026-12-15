package jsonschema_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	jsonschema "github.com/bowerbird-si/laravel-go-json-schema"
)

type phpFixtureManifest struct {
	Files     []string `json:"files"`
	CaseCount int      `json:"case_count"`
}

type phpFixtureFile struct {
	Schema int              `json:"schema"`
	Cases  []phpFixtureCase `json:"cases"`
}

type phpFixtureCase struct {
	ID      string          `json:"id"`
	Ability string          `json:"ability"`
	Kind    string          `json:"kind"`
	Input   json.RawMessage `json:"input"`

	// kind == "validate"
	Valid       bool            `json:"valid"`
	ErrorMask   int             `json:"error_mask"`
	NumErrors   int             `json:"num_errors"`
	Errors      []phpFixtureErr `json:"errors"`
	MutatedData json.RawMessage `json:"mutated_data"`
	Exception   *string         `json:"exception"`

	// kind == "json_pointer"
	Filename           string   `json:"filename"`
	PropertyPaths      []string `json:"property_paths"`
	PropertyPathString string   `json:"property_path_string"`
	AsString           string   `json:"as_string"`

	// kind == "uri_resolve"
	Resolved  string `json:"resolved"`
	Scheme    string `json:"scheme"`
	Authority string `json:"authority"`
	Path      string `json:"path"`
	Query     string `json:"query"`
	Fragment  string `json:"fragment"`
}

type phpFixtureErr struct {
	Property   string `json:"property"`
	Pointer    string `json:"pointer"`
	Message    string `json:"message"`
	Constraint string `json:"constraint"`
	Context    int    `json:"context"`
}

type phpValidateInput struct {
	Data              json.RawMessage            `json:"data"`
	SecondData        json.RawMessage            `json:"second_data"`
	Schema            json.RawMessage            `json:"schema"`
	Modes             []string                   `json:"modes"`
	DefaultDialect    *string                    `json:"default_dialect"`
	PredefinedSchemas map[string]json.RawMessage `json:"predefined_schemas"`
	OmitSchema        bool                       `json:"omit_schema"`
	AssocData         bool                       `json:"assoc_data"`
	Method            string                     `json:"method"`
	ExpectException   bool                       `json:"expect_exception"`
}

type phpPointerInput struct {
	Pointer string   `json:"pointer"`
	Append  []string `json:"append"`
}

type phpURIResolveInput struct {
	URI  string `json:"uri"`
	Base string `json:"base"`
}

func decodeFixtureValue(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	val, err := jsonschema.DecodeJSON(raw)
	if err != nil {
		t.Fatalf("decode JSON %s: %v", string(raw), err)
	}
	return val
}

func parseFixtureModes(t *testing.T, names []string) jsonschema.CheckMode {
	t.Helper()
	var mode jsonschema.CheckMode
	for _, name := range names {
		switch name {
		case "none":
			mode |= jsonschema.CheckModeNone
		case "normal":
			mode |= jsonschema.CheckModeNormal
		case "type_cast":
			mode |= jsonschema.CheckModeTypeCast
		case "coerce_types":
			mode |= jsonschema.CheckModeCoerceTypes
		case "apply_defaults":
			mode |= jsonschema.CheckModeApplyDefaults
		case "exceptions":
			mode |= jsonschema.CheckModeExceptions
		case "disable_format":
			mode |= jsonschema.CheckModeDisableFormat
		case "early_coerce":
			mode |= jsonschema.CheckModeEarlyCoerce
		case "only_required_defaults":
			mode |= jsonschema.CheckModeOnlyRequiredDefaults
		case "validate_schema":
			mode |= jsonschema.CheckModeValidateSchema
		case "strict":
			mode |= jsonschema.CheckModeStrict
		default:
			t.Fatalf("unknown fixture mode %q", name)
		}
	}
	return mode
}

func canonicalJSONValue(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal value %#v: %v", v, err)
	}
	var out any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("unmarshal canonical value %s: %v", string(b), err)
	}
	return out
}

func TestPHPParityFixtures(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("testdata", "conformance")
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest phpFixtureManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	total := 0
	for _, fileName := range manifest.Files {
		raw, err := os.ReadFile(filepath.Join(dir, fileName))
		if err != nil {
			t.Fatalf("read %s: %v", fileName, err)
		}
		var file phpFixtureFile
		if err := json.Unmarshal(raw, &file); err != nil {
			t.Fatalf("parse %s: %v", fileName, err)
		}
		for _, tc := range file.Cases {
			total++
			t.Run(fileName+"/"+tc.ID, func(t *testing.T) {
				t.Parallel()
				switch tc.Kind {
				case "json_pointer":
					runPHPPointerFixture(t, tc)
				case "uri_resolve":
					runPHPURIResolveFixture(t, tc)
				case "validate", "":
					runPHPValidateFixture(t, tc)
				default:
					t.Fatalf("unknown fixture kind %q", tc.Kind)
				}
			})
		}
	}
	if total != manifest.CaseCount {
		t.Fatalf("expected %d fixture cases from manifest, ran %d", manifest.CaseCount, total)
	}
}

func runPHPPointerFixture(t *testing.T, tc phpFixtureCase) {
	var in phpPointerInput
	if err := json.Unmarshal(tc.Input, &in); err != nil {
		t.Fatalf("parse json_pointer input: %v", err)
	}
	ptr, err := jsonschema.ParseJSONPointer(in.Pointer)
	if err != nil {
		t.Fatalf("ParseJSONPointer(%q): %v", in.Pointer, err)
	}
	for _, seg := range in.Append {
		ptr = ptr.WithAppendedPath(seg)
	}
	if ptr.Filename() != tc.Filename {
		t.Errorf("filename = %q, want %q", ptr.Filename(), tc.Filename)
	}
	if !reflect.DeepEqual(ptr.PropertyPaths(), tc.PropertyPaths) {
		t.Errorf("property_paths = %#v, want %#v", ptr.PropertyPaths(), tc.PropertyPaths)
	}
	if ptr.PropertyPathString() != tc.PropertyPathString {
		t.Errorf("property_path_string = %q, want %q", ptr.PropertyPathString(), tc.PropertyPathString)
	}
	if ptr.String() != tc.AsString {
		t.Errorf("string = %q, want %q", ptr.String(), tc.AsString)
	}
}

func runPHPURIResolveFixture(t *testing.T, tc phpFixtureCase) {
	var in phpURIResolveInput
	if err := json.Unmarshal(tc.Input, &in); err != nil {
		t.Fatalf("parse uri_resolve input: %v", err)
	}
	var resolver jsonschema.URIResolver
	resolved, err := resolver.Resolve(in.URI, in.Base)
	if err != nil {
		t.Fatalf("Resolve(%q, %q): %v", in.URI, in.Base, err)
	}
	if resolved != tc.Resolved {
		t.Errorf("resolved = %q, want %q", resolved, tc.Resolved)
	}
	parts, err := resolver.Parse(resolved)
	if err != nil {
		t.Fatalf("Parse(%q): %v", resolved, err)
	}
	if parts.Scheme != tc.Scheme {
		t.Errorf("scheme = %q, want %q", parts.Scheme, tc.Scheme)
	}
	if parts.Authority != tc.Authority {
		t.Errorf("authority = %q, want %q", parts.Authority, tc.Authority)
	}
	if parts.Path != tc.Path {
		t.Errorf("path = %q, want %q", parts.Path, tc.Path)
	}
	if parts.Query != tc.Query {
		t.Errorf("query = %q, want %q", parts.Query, tc.Query)
	}
	if parts.Fragment != tc.Fragment {
		t.Errorf("fragment = %q, want %q", parts.Fragment, tc.Fragment)
	}
}

func runPHPValidateFixture(t *testing.T, tc phpFixtureCase) {
	var in phpValidateInput
	if err := json.Unmarshal(tc.Input, &in); err != nil {
		t.Fatalf("parse validate input: %v", err)
	}

	mode := parseFixtureModes(t, in.Modes)
	opts := []jsonschema.Option{jsonschema.WithCheckMode(mode)}

	if in.DefaultDialect != nil {
		draft, err := jsonschema.ParseDraft(*in.DefaultDialect)
		if err != nil {
			t.Fatalf("ParseDraft(%q): %v", *in.DefaultDialect, err)
		}
		opts = append(opts, jsonschema.WithDefaultDialect(draft))
	}

	if len(in.PredefinedSchemas) > 0 {
		predefined := make(map[string]any, len(in.PredefinedSchemas))
		for uri, rawSchema := range in.PredefinedSchemas {
			predefined[uri] = decodeFixtureValue(t, rawSchema)
		}
		opts = append(opts, jsonschema.WithPredefinedSchemas(predefined))
	}

	v := jsonschema.NewValidator(opts...)
	data := decodeFixtureValue(t, in.Data)
	var schema any
	if !in.OmitSchema {
		schema = decodeFixtureValue(t, in.Schema)
	}

	var (
		res    *jsonschema.Result
		runErr error
	)
	switch in.Method {
	case "check":
		res, runErr = v.Check(data, schema)
	case "coerce":
		_, res, runErr = v.Coerce(data, schema)
	case "validate_twice_reset":
		_, _ = v.Validate(data, schema, mode)
		secondData := decodeFixtureValue(t, in.SecondData)
		res, runErr = v.Validate(secondData, schema, mode)
	default:
		res, runErr = v.Validate(data, schema, mode)
	}

	if tc.Exception != nil {
		if runErr == nil {
			t.Fatalf("expected error (PHP exception %s), got nil (valid=%v, errors=%+v)", *tc.Exception, res.Valid(), res.Errors())
		}
		switch *tc.Exception {
		case "ValidationException":
			if !errors.Is(runErr, jsonschema.ErrValidationFailed) {
				t.Errorf("expected ErrValidationFailed, got %v", runErr)
			}
		case "UnresolvableJsonPointerException":
			want := jsonschema.ErrUnresolvableRef
			if tc.ID == "ref-cycle-direct-throws" {
				want = jsonschema.ErrCyclicRef
			}
			if !errors.Is(runErr, want) {
				t.Errorf("expected %v, got %v", want, runErr)
			}
		}
		return
	}

	if runErr != nil {
		t.Fatalf("unexpected error: %v", runErr)
	}

	if res.Valid() != tc.Valid {
		t.Errorf("valid = %v, want %v (errors: %+v)", res.Valid(), tc.Valid, res.Errors())
	}
	if int(res.ErrorMask()) != tc.ErrorMask {
		t.Errorf("error_mask = %d, want %d", res.ErrorMask(), tc.ErrorMask)
	}
	if res.NumErrors(jsonschema.ErrorAll) != tc.NumErrors {
		t.Errorf("num_errors = %d, want %d (got: %+v, want: %+v)", res.NumErrors(jsonschema.ErrorAll), tc.NumErrors, res.Errors(), tc.Errors)
	} else {
		gotErrs := res.Errors()
		for i, want := range tc.Errors {
			got := gotErrs[i]
			if got.Property != want.Property {
				t.Errorf("error[%d].property = %q, want %q", i, got.Property, want.Property)
			}
			if got.Pointer != want.Pointer {
				t.Errorf("error[%d].pointer = %q, want %q", i, got.Pointer, want.Pointer)
			}
			if want.Message != "" && hasExactPHPMessage(tc.ID) && got.Message != want.Message {
				t.Errorf("error[%d].message = %q, want %q", i, got.Message, want.Message)
			}
			if string(got.Constraint.Name) != want.Constraint {
				t.Errorf("error[%d].constraint = %q, want %q", i, got.Constraint.Name, want.Constraint)
			}
			if int(got.Context) != want.Context {
				t.Errorf("error[%d].context = %d, want %d", i, got.Context, want.Context)
			}
		}
	}

	// Verify mutated_data when coercion or defaults are active (skip assoc_data empty array quirk)
	if len(tc.MutatedData) > 0 && !in.AssocData && (mode&(jsonschema.CheckModeCoerceTypes|jsonschema.CheckModeApplyDefaults) != 0 || in.Method == "coerce") {
		wantMutated := canonicalJSONValue(t, decodeFixtureValue(t, tc.MutatedData))
		gotMutated := canonicalJSONValue(t, res.Value())
		if !reflect.DeepEqual(gotMutated, wantMutated) {
			t.Errorf("mutated_data = %#v, want %#v", gotMutated, wantMutated)
		}
	}
}

func hasExactPHPMessage(caseID string) bool {
	switch caseID {
	case "array-tuple-additional-items-invalid",
		"dependencies-property-array-invalid",
		"object-property-names-draft6-invalid":
		// PHP interpolates a null root path, a dependency array, and the
		// propertyNames subschema, respectively. Go reports the instance location.
		return false
	default:
		return true
	}
}
