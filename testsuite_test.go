package jsonschema

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type suiteFile struct{ Tests []suiteGroup }
type suiteGroup struct {
	Description, Compatibility string
	Tags                       []string
	Schema                     json.RawMessage
	ExternalSchemas            map[string]json.RawMessage
	Tests                      []struct {
		Description string
		Data        json.RawMessage
		Valid       bool
	}
}

func suiteCompatible(rule string, version int) (bool, error) {
	if rule == "" {
		return true, nil
	}
	var matches bool
	for part := range strings.SplitSeq(rule, ",") {
		op := ""
		switch {
		case strings.HasPrefix(part, "<="):
			op, part = "<=", part[2:]
		case strings.HasPrefix(part, "="):
			op, part = "=", part[1:]
		}
		bound, err := strconv.Atoi(part)
		if err != nil {
			return false, err
		}
		switch op {
		case "<=":
			matches = version <= bound
		case "=":
			matches = version == bound
		default:
			matches = version >= bound
		}
		if version <= bound {
			break
		}
	}
	return matches, nil
}

func suiteSkip(path string, group suiteGroup, draft Draft) string {
	switch filepath.Base(path) {
	case "recursiveRef.json":
		return "Draft 2019-09 recursive references are outside the upstream port's scope"
	case "vocabulary.json":
		return "custom vocabulary dispatch is outside the upstream port's scope"
	}
	switch filepath.Base(path) {
	case "cross-draft.json":
		if group.Description == "refs to future drafts are processed as future drafts (2020)" {
			return "Draft 2020-12 is outside the port's scope"
		}
	}
	if draft == Draft201909 {
		switch group.Description {
		case "unevaluatedItems with $recursiveRef", "unevaluatedProperties with $recursiveRef":
			return "Draft 2019-09 recursive references are outside the upstream port's scope"
		}
	}
	return ""
}

func TestOfficialSuite(t *testing.T) {
	root := "testdata/json-schema-test-suite/tests"
	required, err := filepath.Glob(filepath.Join(root, "*.json"))
	if err != nil || len(required) == 0 {
		t.Fatalf("find required suite: %v", err)
	}
	optional, err := filepath.Glob(filepath.Join(root, "optional", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dialect := range []struct {
		draft   Draft
		release int
	}{
		{Draft3, 3}, {Draft4, 4}, {Draft6, 6}, {Draft7, 7}, {Draft201909, 2019},
	} {
		t.Run(dialect.draft.ConstraintName(), func(t *testing.T) {
			passed, optionalPassed, failed, skipped, incompatible, optionalSkipped := 0, 0, 0, 0, 0, 0
			for _, path := range append(required, optional...) {
				isOptional := filepath.Base(filepath.Dir(path)) == "optional"
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var file suiteFile
				if err := json.Unmarshal(raw, &file); err != nil {
					t.Fatalf("%s: %v", path, err)
				}
				for _, group := range file.Tests {
					compatible, err := suiteCompatible(group.Compatibility, dialect.release)
					if err != nil {
						t.Fatalf("%s/%s: %v", path, group.Description, err)
					}
					if !compatible {
						incompatible += len(group.Tests)
						continue
					}
					if reason := suiteSkip(path, group, dialect.draft); reason != "" {
						if isOptional {
							optionalSkipped += len(group.Tests)
						} else {
							skipped += len(group.Tests)
						}
						t.Logf("skip %s/%s (%d): %s", filepath.Base(path), group.Description, len(group.Tests), reason)
						continue
					}
					external := make(map[string]any)
					for uri, raw := range group.ExternalSchemas {
						external[uri], err = DecodeJSON(raw)
						if err != nil {
							t.Fatalf("%s: %v", uri, err)
						}
					}
					mode := CheckModeStrict
					for _, tag := range group.Tags {
						switch tag {
						case "format-annotation":
							mode |= CheckModeDisableFormat
						case "format-assertion":
						default:
							t.Fatalf("unexpected suite tag %q", tag)
						}
					}
					v := NewValidator(WithDefaultDialect(dialect.draft), WithPredefinedSchemas(external))
					for _, example := range group.Tests {
						if filepath.Base(path) == "format-regex.json" &&
							(string(example.Data) == `"(?<n>a)\\k<n>"` || string(example.Data) == `"(?<=a+)b"`) {
							optionalSkipped++
							t.Logf("skip %s: RE2 cannot execute this ECMA-262 construct", example.Description)
							continue
						}
						result, err := v.ValidateJSON(example.Data, group.Schema, mode)
						if err != nil || result.Valid() != example.Valid {
							failed++
							detail := fmt.Sprint(err)
							if result != nil {
								detail = fmt.Sprint(result.Errors())
							}
							t.Errorf("%s / %s / %s: want valid=%v, got %s", filepath.Base(path), group.Description, example.Description, example.Valid, detail)
						} else if isOptional {
							optionalPassed++
						} else {
							passed++
						}
					}
				}
			}
			t.Logf("required passed=%d skipped=%d; optional passed=%d skipped=%d; failed=%d incompatible=%d", passed, skipped, optionalPassed, optionalSkipped, failed, incompatible)
		})
	}
}
