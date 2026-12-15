package jsonschema

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// JSONPointer represents an RFC 6901 pointer and optional URI. PHP equivalent: JsonSchema\Entity\JsonPointer.
type JSONPointer struct {
	filename    string
	paths       []string
	fromDefault bool
}

// ParseJSONPointer parses a plain pointer such as "/a~1b" or a URI fragment such as "#/a%20b". PHP equivalent: JsonSchema\Entity\JsonPointer::__construct.
func ParseJSONPointer(text string) (JSONPointer, error) {
	var p JSONPointer
	if file, frag, found := strings.Cut(text, "#"); found {
		p.filename = file
		decoded, err := url.PathUnescape(frag)
		if err != nil {
			return p, fmt.Errorf("%w: malformed pointer fragment", ErrUnresolvableRef)
		}
		text = decoded
	} else if text != "" && !strings.HasPrefix(text, "/") {
		p.filename = text
		return p, nil
	}
	if text == "" {
		return p, nil
	}
	if !strings.HasPrefix(text, "/") || !utf8.ValidString(text) {
		return p, fmt.Errorf("%w: malformed JSON pointer", ErrUnresolvableRef)
	}
	for part := range strings.SplitSeq(text[1:], "/") {
		for i := 0; i < len(part); i++ {
			if part[i] == '~' && (i+1 == len(part) || (part[i+1] != '0' && part[i+1] != '1')) {
				return p, fmt.Errorf("%w: malformed JSON pointer escape", ErrUnresolvableRef)
			}
		}
		p.paths = append(p.paths, unescapePointer.Replace(part))
	}
	return p, nil
}

var escapePointer = strings.NewReplacer("~", "~0", "/", "~1")
var unescapePointer = strings.NewReplacer("~1", "/", "~0", "~")

// Filename returns the URI before the fragment. PHP equivalent: JsonSchema\Entity\JsonPointer::getFilename.
func (p JSONPointer) Filename() string { return p.filename }

// PropertyPaths returns a copy of the decoded path segments. PHP equivalent: JsonSchema\Entity\JsonPointer::getPropertyPaths.
func (p JSONPointer) PropertyPaths() []string { return slices.Clone(p.paths) }

// WithPropertyPaths replaces the pointer's segments in a copy. PHP equivalent: JsonSchema\Entity\JsonPointer::withPropertyPaths.
func (p JSONPointer) WithPropertyPaths(paths []string) JSONPointer {
	p.paths = slices.Clone(paths)
	return p
}

// WithAppendedPath returns a pointer with one more segment. PHP equivalent: JsonSchema\Entity\JsonPointer::withAppendedPath.
func (p JSONPointer) WithAppendedPath(segment any) JSONPointer {
	if segment != nil {
		p.paths = append(slices.Clone(p.paths), fmt.Sprint(segment))
	}
	return p
}

// Pointer returns the RFC 6901 encoding without a fragment marker. PHP equivalent: JsonSchema\Entity\JsonPointer::getPropertyPathAsString without the hash.
func (p JSONPointer) Pointer() string {
	var b strings.Builder
	for _, path := range p.paths {
		b.WriteByte('/')
		b.WriteString(escapePointer.Replace(path))
	}
	return b.String()
}

// PropertyPathString returns the URI fragment, such as "#/a%20b". PHP equivalent: JsonSchema\Entity\JsonPointer::getPropertyPathAsString.
func (p JSONPointer) PropertyPathString() string {
	return "#" + strings.ReplaceAll((&url.URL{Fragment: p.Pointer()}).EscapedFragment(), "?", "%3F")
}

// ToPropertyPath returns the dot/bracket path, such as "a[0]". PHP equivalent: JsonSchema\Constraints\BaseConstraint::convertJsonPointerIntoPropertyPath.
func (p JSONPointer) ToPropertyPath() string {
	var b strings.Builder
	for i, path := range p.paths {
		if index, err := strconv.ParseUint(path, 10, 64); err == nil {
			fmt.Fprintf(&b, "[%d]", index)
		} else {
			if i != 0 {
				b.WriteByte('.')
			}
			b.WriteString(path)
		}
	}
	return b.String()
}

// String returns the URI and encoded fragment. PHP equivalent: JsonSchema\Entity\JsonPointer::__toString.
func (p JSONPointer) String() string { return p.filename + p.PropertyPathString() }
