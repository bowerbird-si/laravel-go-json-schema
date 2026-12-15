package jsonschema

import (
	"strings"
	"testing"
)

func FuzzValidateJSON(f *testing.F) {
	limits := DefaultLimits()
	limits.MaxDepth, limits.MaxRefSteps, limits.MaxErrors = 24, 32, 32
	limits.MaxSchemaBytes, limits.MaxDocumentBytes = 32<<10, 64<<10
	limits.MaxUniqueItemsComparisons = 1000
	drafts := []Draft{Draft3, Draft4, Draft6, Draft7, Draft201909}
	validators := make([]*Validator, len(drafts))
	for i, draft := range drafts {
		validators[i] = NewValidator(WithLimits(limits), WithDefaultDialect(draft))
	}
	f.Fuzz(func(t *testing.T, schema, document []byte, modeBits uint32) {
		v := validators[(modeBits>>10)%uint32(len(validators))]
		result, err := v.ValidateJSON(document, schema, CheckMode(modeBits)&(CheckModeStrict<<1-1))
		if err == nil && (result == nil || result.Valid() != (result.ErrorMask() == ErrorNone)) {
			t.Fatalf("inconsistent validation result: %v", result)
		}
		if result != nil && result.NumErrors(ErrorAll) > limits.MaxErrors {
			t.Fatalf("recorded %d errors, limit %d", result.NumErrors(ErrorAll), limits.MaxErrors)
		}
	})
}

func FuzzJSONPointer(f *testing.F) {
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 8192 {
			return
		}
		p, err := ParseJSONPointer(input)
		if err != nil {
			return
		}
		q, err := ParseJSONPointer(p.PropertyPathString())
		if err != nil || q.Pointer() != p.Pointer() {
			t.Fatalf("round-trip for %q: %v, %v", input, q, err)
		}
		_ = p.WithAppendedPath("").ToPropertyPath()
	})
}

func FuzzURIResolve(f *testing.F) {
	f.Fuzz(func(t *testing.T, ref, base string) {
		if len(ref)+len(base) > 8192 {
			return
		}
		resolver := URIResolver{}
		resolved, err := resolver.Resolve(ref, base)
		if err == nil && !resolver.IsValid(resolved) {
			t.Fatalf("invalid resolved URI %q from %q against %q", resolved, ref, base)
		}
	})
}

func FuzzFormats(f *testing.F) {
	v := NewValidator()
	f.Fuzz(func(t *testing.T, format, input string) {
		if len(format)+len(input) > 8192 {
			return
		}
		for _, draft := range []Draft{Draft3, Draft4, Draft6, Draft7, Draft201909} {
			_, _, _ = (&evaluation{v: v, work: 1 << 20}).checkFormat(format, input, dialect{Draft: draft})
		}
	})
}

func FuzzEcmaPattern(f *testing.F) {
	limits := DefaultLimits()
	limits.MaxPatternLength, limits.MaxRegexCacheEntries = 1024, 16
	v := NewValidator(WithLimits(limits))
	f.Fuzz(func(t *testing.T, pattern, input string) {
		if len(input) > 8192 {
			return
		}
		if re, err := v.patternWithin(pattern, compiledPatternBudget); err == nil {
			_ = re.MatchString(strings.ToValidUTF8(input, ""))
		}
	})
}
