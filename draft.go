package jsonschema

import (
	"embed"
	"fmt"
	"strings"
)

// Draft identifies the schema dialect. PHP equivalent: JsonSchema\DraftIdentifiers.
type Draft string

const (
	// Draft3 selects draft-03. PHP equivalent: JsonSchema\DraftIdentifiers::DRAFT_3.
	Draft3 Draft = "http://json-schema.org/draft-03/schema#"
	// Draft4 selects draft-04. PHP equivalent: JsonSchema\DraftIdentifiers::DRAFT_4.
	Draft4 Draft = "http://json-schema.org/draft-04/schema#"
	// Draft6 selects draft-06. PHP equivalent: JsonSchema\DraftIdentifiers::DRAFT_6.
	Draft6 Draft = "http://json-schema.org/draft-06/schema#"
	// Draft7 selects draft-07. PHP equivalent: JsonSchema\DraftIdentifiers::DRAFT_7.
	Draft7 Draft = "http://json-schema.org/draft-07/schema#"
	// Draft201909 selects draft 2019-09. PHP equivalent: JsonSchema\DraftIdentifiers::DRAFT_2019_09.
	Draft201909 Draft = "https://json-schema.org/draft/2019-09/schema"
	// Draft202012 identifies the unsupported 2020-12 dialect. PHP equivalent: JsonSchema\DraftIdentifiers::DRAFT_2020_12.
	Draft202012 Draft = "https://json-schema.org/draft/2020-12/schema"
)

//go:embed schemas/*.json
var metaSchemas embed.FS

var draftNames = map[Draft]string{
	Draft3: "draft03", Draft4: "draft04", Draft6: "draft06", Draft7: "draft07",
	Draft201909: "draft2019-09", Draft202012: "draft2020-12",
}

// ParseDraft accepts a URI or a short name such as "draft7". PHP equivalent: JsonSchema\DraftIdentifiers::fromConstraintName.
func ParseDraft(text string) (Draft, error) {
	text = strings.TrimSuffix(text, "#")
	for draft, name := range draftNames {
		_, path, _ := strings.Cut(draft.WithoutFragment(), "://")
		if text == "http://"+path || text == "https://"+path || text == name ||
			(len(name) == 7 && text == "draft"+name[6:]) {
			return draft, nil
		}
	}
	return "", ErrUnsupportedDraft
}

// WithoutFragment returns the dialect URI without a trailing hash. PHP equivalent: JsonSchema\DraftIdentifiers::withoutFragment.
func (d Draft) WithoutFragment() string { return strings.TrimSuffix(string(d), "#") }

// ConstraintName returns the short name, such as "draft07". PHP equivalent: JsonSchema\DraftIdentifiers::toConstraintName.
func (d Draft) ConstraintName() string { return draftNames[d] }

func (d Draft) modern() bool { return d == Draft6 || d == Draft7 || d == Draft201909 }

func (d Draft) metaJSON() ([]byte, error) {
	names := map[Draft]string{Draft3: "03", Draft4: "04", Draft6: "06", Draft7: "07", Draft201909: "2019-09"}
	name, ok := names[d]
	if !ok {
		return nil, ErrUnsupportedDraft
	}
	return metaSchemas.ReadFile(fmt.Sprintf("schemas/json-schema-draft-%s.json", name))
}
