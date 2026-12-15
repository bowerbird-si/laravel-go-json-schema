package jsonschema

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// URIResolver resolves RFC 3986 references. PHP equivalent: JsonSchema\Uri\UriResolver.
type URIResolver struct{}

// Resolve resolves ref relative to base, for example "a" against "https://example.test/b". PHP equivalent: JsonSchema\Uri\UriResolver::resolve.
func (URIResolver) Resolve(ref, base string) (string, error) {
	r, err := parseURI(ref, false)
	if err != nil {
		return "", err
	}
	b, err := parseURI(base, false)
	if err != nil {
		return "", err
	}
	var result *url.URL
	switch {
	case b.Opaque != "" && (ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "?")):
		copied := *b
		copied.Fragment, copied.RawFragment = r.Fragment, r.RawFragment
		if r.ForceQuery || r.RawQuery != "" {
			copied.RawQuery, copied.ForceQuery = r.RawQuery, r.ForceQuery
		}
		result = &copied
	case b.Opaque != "" && r.Scheme == "" && r.Host == "":
		return "", fmt.Errorf("%w: relative path against an opaque URI", ErrUnresolvableRef)
	default:
		result = b.ResolveReference(r)
	}
	result.Scheme = strings.ToLower(result.Scheme)
	result.Host = strings.ToLower(result.Host)
	resolved := result.String()
	if strings.HasSuffix(ref, "#") {
		resolved += "#"
	}
	return resolved, nil
}

// URIComponents holds the five RFC 3986 URI components returned by
// [URIResolver.Parse]. PHP equivalent: JsonSchema\Uri\UriResolver::parse array.
type URIComponents struct {
	Scheme    string
	Authority string
	Path      string
	Query     string
	Fragment  string
}

// Parse splits text into its five RFC 3986 URI components.
// PHP equivalent: JsonSchema\Uri\UriResolver::parse.
func (URIResolver) Parse(text string) (URIComponents, error) {
	u, err := parseURI(text, false)
	if err != nil {
		return URIComponents{}, err
	}
	authority := u.Host
	if u.User != nil {
		authority = u.User.String() + "@" + authority
	}
	path := u.EscapedPath()
	if u.Opaque != "" {
		path = u.Opaque
	}
	return URIComponents{
		Scheme:    u.Scheme,
		Authority: authority,
		Path:      path,
		Query:     u.RawQuery,
		Fragment:  u.Fragment,
	}, nil
}

// Generate rebuilds a URI string from its components.
// PHP equivalent: JsonSchema\Uri\UriResolver::generate.
func (URIResolver) Generate(components URIComponents) string {
	var b strings.Builder
	if components.Scheme != "" {
		b.WriteString(components.Scheme)
		b.WriteString("://")
	}
	b.WriteString(components.Authority)
	b.WriteString(components.Path)
	if components.Query != "" {
		b.WriteByte('?')
		b.WriteString(components.Query)
	}
	if components.Fragment != "" {
		b.WriteByte('#')
		b.WriteString(components.Fragment)
	}
	return b.String()
}

// IsValid reports whether text is a syntactically valid URI reference. PHP equivalent: JsonSchema\Uri\UriResolver::isValid.
func (URIResolver) IsValid(text string) bool { _, err := parseURI(text, false); return err == nil }

func parseURI(text string, iri bool) (*url.URL, error) {
	invalid := fmt.Errorf("%w: invalid URI", ErrUnresolvableRef)
	if !utf8.ValidString(text) || strings.Count(text, "#") > 1 {
		return nil, invalid
	}
	inQuery, inFragment := false, false
	for _, c := range text {
		if c == '#' {
			inFragment, inQuery = true, false
		}
		if c == '?' && !inFragment {
			inQuery = true
		}
		if c > 127 && iri {
			if c <= 0x9f || c&0xffff >= 0xfffe || c >= 0xfdd0 && c <= 0xfdef ||
				unicode.Is(unicode.Co, c) && !inQuery {
				return nil, invalid
			}
			continue
		}
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
			strings.ContainsRune("-._~:/?#[]@!$&'()*+,;=%", c)) {
			return nil, invalid
		}
	}
	if _, err := url.PathUnescape(text); err != nil {
		return nil, invalid
	}
	u, err := url.Parse(text)
	if err != nil {
		return nil, invalid
	}
	path := text
	if u.Scheme != "" {
		path = path[len(u.Scheme)+1:]
	}
	if strings.HasPrefix(path, "//") {
		authority := path[2:]
		if i := strings.IndexAny(authority, "/?#"); i >= 0 {
			authority = authority[:i]
		}
		if strings.Count(authority, "@") > 1 {
			return nil, invalid
		}
		if _, host, ok := strings.Cut(authority, "@"); ok {
			authority = host
		}
		if strings.HasPrefix(authority, "[") {
			host := u.Hostname()
			if !ipvFuture.MatchString(host) {
				ip, err := netip.ParseAddr(host)
				if err != nil || !ip.Is6() || ip.Zone() != "" {
					return nil, invalid
				}
			}
		} else if strings.Count(authority, ":") > 1 || strings.ContainsAny(authority, "[]") {
			return nil, invalid
		}
	}
	if strings.ContainsAny(u.EscapedPath()+u.RawQuery+u.EscapedFragment()+u.Opaque, "[]") {
		return nil, invalid
	}
	return u, nil
}

var ipvFuture = regexp.MustCompile(`^[vV][0-9a-fA-F]+\.[a-zA-Z0-9._~!$&'()*+,;=:-]+$`)
