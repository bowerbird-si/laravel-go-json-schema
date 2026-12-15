package jsonschema

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Retriever retrieves an explicitly authorized schema. Implementations must be
// safe for concurrent calls. PHP equivalent: JsonSchema\UriRetrieverInterface.
type Retriever interface {
	// Retrieve returns the raw schema bytes for the given URI.
	Retrieve(uri string) ([]byte, error)
}

// PredefinedRetriever serves an in-memory allowlist. PHP equivalent: JsonSchema\Uri\Retrievers\PredefinedArray.
type PredefinedRetriever struct{ entries map[string][]byte }

// NewPredefinedRetriever snapshots a URI-to-JSON map. PHP equivalent: JsonSchema\Uri\Retrievers\PredefinedArray::__construct.
func NewPredefinedRetriever(entries map[string][]byte) *PredefinedRetriever {
	r := &PredefinedRetriever{entries: make(map[string][]byte, len(entries))}
	for uri, raw := range entries {
		r.entries[uri] = append([]byte(nil), raw...)
	}
	return r
}

// NewPredefinedStringRetriever snapshots a URI-to-JSON string map. PHP equivalent: JsonSchema\Uri\Retrievers\PredefinedArray::__construct.
func NewPredefinedStringRetriever(entries map[string]string) *PredefinedRetriever {
	r := &PredefinedRetriever{entries: make(map[string][]byte, len(entries))}
	for uri, raw := range entries {
		r.entries[uri] = []byte(raw)
	}
	return r
}

// Retrieve returns a copy of the exact registered URI's bytes. PHP equivalent: JsonSchema\Uri\Retrievers\PredefinedArray::retrieve.
func (r *PredefinedRetriever) Retrieve(uri string) ([]byte, error) {
	if r == nil {
		return nil, ErrRemoteRefDisabled
	}
	raw, ok := r.entries[uri]
	if !ok {
		return nil, ErrUnresolvableRef
	}
	return append([]byte(nil), raw...), nil
}

var anchorName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._:-]*$`)

const anonymousURI = "jsonschema-internal:///schema"

// StorageOption configures SchemaStorage. PHP equivalent: constructor options for JsonSchema\SchemaStorage.
type StorageOption interface{ configureStorage(*SchemaStorage) }

// SchemaStorage registers schemas for offline reference resolution. PHP equivalent: JsonSchema\SchemaStorage.
type SchemaStorage struct {
	mu        sync.RWMutex
	index     map[string]*schemaNode
	retriever Retriever
	limits    Limits
	policy    dialect
	configErr error
}

// NewSchemaStorage creates a registry with external retrieval disabled by default. PHP equivalent: JsonSchema\SchemaStorage::__construct.
func NewSchemaStorage(opts ...StorageOption) *SchemaStorage {
	s := &SchemaStorage{index: make(map[string]*schemaNode), limits: DefaultLimits(), policy: dialect{Draft4, true}}
	for _, opt := range opts {
		if opt == nil {
			s.configErr = ErrInvalidConfig
			continue
		}
		opt.configureStorage(s)
	}
	if !s.limits.valid() {
		s.configErr = ErrInvalidConfig
	}
	return s
}

// AddSchema snapshots and registers a schema at id. PHP equivalent: JsonSchema\SchemaStorage::addSchema.
func (s *SchemaStorage) AddSchema(id string, schema any) error {
	_, err := s.add(id, schema, s.policy)
	return err
}

func (s *SchemaStorage) add(id string, schema any, policy dialect) (*schemaNode, error) {
	if s.configErr != nil {
		return nil, s.configErr
	}
	if id == "" {
		id = anonymousURI
	}
	base, err := (URIResolver{}).Resolve(id, anonymousURI)
	if err != nil {
		return nil, err
	}
	base = strings.TrimSuffix(base, "#")
	schema, err = copyJSONValue(schema, s.limits.MaxDepth, s.limits.MaxSchemaBytes)
	if err != nil {
		return nil, schemaInputError(err)
	}
	doc := newSchemaDocument(s.limits.MaxSchemaBytes)
	root, err := doc.scan(schema, base, "", policy, nil)
	if err != nil {
		return nil, schemaInputError(err)
	}
	if base == anonymousURI {
		doc.index[base] = root
	} else if err := doc.register(base, root); err != nil {
		return nil, schemaInputError(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index == nil {
		s.index = make(map[string]*schemaNode)
	}
	if previous := s.index[base]; previous != nil && previous.doc.retrieval == base {
		for key, node := range previous.doc.index {
			if s.index[key] == node {
				delete(s.index, key)
			}
		}
	}
	doc.retrieval = base
	maps.Copy(s.index, doc.index)
	return root, nil
}

// AddSchemaJSON decodes and registers an encoded schema. PHP equivalent: JsonSchema\SchemaStorage::addSchema.
func (s *SchemaStorage) AddSchemaJSON(id string, raw []byte) error {
	if s.configErr != nil {
		return s.configErr
	}
	schema, err := DecodeJSONWithLimits(raw, s.limits.MaxSchemaBytes, s.limits.MaxDepth)
	if err != nil {
		return schemaInputError(err)
	}
	return s.AddSchema(id, schema)
}

// GetSchema returns a copy of the registered schema or fragment. PHP equivalent: JsonSchema\SchemaStorage::getSchema.
func (s *SchemaStorage) GetSchema(id string) (any, error) {
	r := newResolution(s.Clone())
	node, err := r.resolve(id, anonymousURI, s.policy)
	if err != nil {
		return nil, err
	}
	return copyJSONValue(node.raw, s.limits.MaxDepth, s.limits.MaxSchemaBytes)
}

// ResolveRef follows the leading reference chain and returns a copy of the target. PHP equivalent: JsonSchema\SchemaStorage::resolveRef.
func (s *SchemaStorage) ResolveRef(ref string) (any, error) {
	r := newResolution(s.Clone())
	node, err := r.follow(ref, anonymousURI, s.policy)
	if err != nil {
		return nil, err
	}
	return copyJSONValue(node.raw, s.limits.MaxDepth, s.limits.MaxSchemaBytes)
}

// ResolveRefSchema resolves a schema's leading $ref, using its registered or local scope. PHP equivalent: JsonSchema\SchemaStorage::resolveRefSchema.
func (s *SchemaStorage) ResolveRefSchema(schema any) (any, error) {
	r := newResolution(s.Clone())
	node, err := r.store.add(anonymousURI, schema, s.policy)
	if err != nil {
		return nil, err
	}
	if ref, ok := node.object()["$ref"].(string); ok {
		node, err = r.follow(ref, node.base, node.policy)
		if err != nil {
			return nil, err
		}
	}
	return copyJSONValue(node.raw, s.limits.MaxDepth, s.limits.MaxSchemaBytes)
}

// Clone snapshots the registry for independent registration and resolution. PHP equivalent: cloning JsonSchema\SchemaStorage.
func (s *SchemaStorage) Clone() *SchemaStorage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return &SchemaStorage{
		index: maps.Clone(s.index), limits: s.limits, policy: s.policy,
		retriever: s.retriever, configErr: s.configErr,
	}
}

type dialect struct {
	Draft
	legacy bool
}

type schemaDocument struct {
	retrieval         string
	remaining         int
	identifierBytes   int
	nodes             map[string]*schemaNode
	index             map[string]*schemaNode
	enclosingResource *schemaNode
}

func newSchemaDocument(maxBytes int) *schemaDocument {
	return &schemaDocument{
		nodes: make(map[string]*schemaNode), index: make(map[string]*schemaNode),
		remaining:       min(maxBytes, int(^uint(0)>>1)/8) * 8,
		identifierBytes: maxBytes,
	}
}

type schemaNode struct {
	doc        *schemaDocument
	resource   *schemaNode
	base, path string
	raw        any
	policy     dialect
}

func (n *schemaNode) object() map[string]any {
	object, _ := n.raw.(map[string]any)
	return object
}

func (n *schemaNode) child(segments ...string) *schemaNode {
	return n.doc.nodes[childPath(n.path, segments...)]
}

func childPath(path string, segments ...string) string {
	for _, segment := range segments {
		path += "/" + escapePointer.Replace(segment)
	}
	return path
}

func sortedKeys[V any](object map[string]V) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (d *schemaDocument) register(uri string, node *schemaNode) error {
	if previous := d.index[uri]; previous == node {
		return nil
	}
	if len(uri) > d.identifierBytes {
		return ErrInputTooLarge
	}
	d.identifierBytes -= len(uri)
	d.index[uri] = node
	return nil
}

func (d *schemaDocument) scan(raw any, base, path string, policy dialect, resource *schemaNode) (*schemaNode, error) {
	if len(path) >= d.remaining {
		return nil, ErrInputTooLarge
	}
	d.remaining -= len(path) + 1
	n := &schemaNode{doc: d, base: base, path: path, raw: raw, policy: policy, resource: resource}
	if resource == nil {
		n.resource = n
	}
	d.nodes[path] = n
	object := n.object()
	if object == nil {
		if _, ok := raw.(bool); ok {
			return n, nil
		}
		return nil, ErrInvalidSchema
	}
	if declared, exists := object["$schema"]; exists {
		uri, ok := declared.(string)
		if !ok {
			return nil, ErrInvalidSchema
		}
		draft, err := ParseDraft(uri)
		if err == nil {
			if draft == Draft202012 {
				return nil, ErrUnsupportedDraft
			}
			n.policy = dialect{Draft: draft}
			n.resource = n
		} else {
			return nil, err
		}
	}
	policy = n.policy
	_, refers := object["$ref"]
	if !refers || policy.Draft == Draft201909 {
		key := "id"
		if policy.modern() {
			key = "$id"
		}
		id, _ := object[key].(string)
		if id == "" && policy.legacy {
			id, _ = object["$id"].(string)
		}
		if id != "" {
			if len(base)+len(id)+2 > d.identifierBytes {
				return nil, ErrInputTooLarge
			}
			uri, err := (URIResolver{}).Resolve(id, base)
			if err != nil {
				return nil, err
			}
			uri = strings.TrimSuffix(uri, "#")
			if err := d.register(uri, n); err != nil {
				return nil, err
			}
			if !strings.HasPrefix(id, "#") {
				n.base = uri
				n.resource = n
			}
		}
	}
	if raw, exists := object["$anchor"]; exists && policy.Draft == Draft201909 {
		anchor, ok := raw.(string)
		if !ok || !anchorName.MatchString(anchor) {
			return nil, ErrInvalidSchema
		}
		if len(n.base)+len(anchor)+2 > d.identifierBytes {
			return nil, ErrInputTooLarge
		}
		uri, err := (URIResolver{}).Resolve("#"+anchor, n.base)
		if err != nil {
			return nil, err
		}
		if err := d.register(uri, n); err != nil {
			return nil, err
		}
	}
	scanChild := func(value any, segments ...string) error {
		switch value.(type) {
		case bool, map[string]any:
			_, err := d.scan(value, n.base, childPath(path, segments...), policy, n.resource)
			return err
		}
		return nil
	}
	for _, key := range sortedKeys(object) {
		value := object[key]
		switch key {
		case "properties", "definitions", "$defs", "patternProperties", "dependencies", "dependentSchemas":
			if children, ok := value.(map[string]any); ok {
				for _, name := range sortedKeys(children) {
					if err := scanChild(children[name], key, name); err != nil {
						return nil, err
					}
				}
			}
		case "items", "allOf", "anyOf", "oneOf", "extends", "type", "disallow":
			if children, ok := value.([]any); ok {
				for i, child := range children {
					if err := scanChild(child, key, strconv.Itoa(i)); err != nil {
						return nil, err
					}
				}
			} else if err := scanChild(value, key); err != nil {
				return nil, err
			}
		case "additionalProperties", "additionalItems", "contains", "propertyNames", "not",
			"if", "then", "else", "unevaluatedItems", "unevaluatedProperties", "contentSchema":
			if err := scanChild(value, key); err != nil {
				return nil, err
			}
		}
	}
	return n, nil
}

type resolution struct {
	store           *SchemaStorage
	steps           int
	late            map[lateLocation]*schemaNode
	remainingBytes  int
	lateIndexBudget int
	lateIDBudget    int
}

type lateLocation struct {
	resource *schemaNode
	pointer  string
}

func newResolution(store *SchemaStorage) *resolution {
	budget := store.limits.MaxSchemaBytes
	return &resolution{
		store:           store,
		remainingBytes:  budget,
		lateIndexBudget: budget,
		lateIDBudget:    budget,
		late:            make(map[lateLocation]*schemaNode),
	}
}

func (r *resolution) hop() error {
	r.steps++
	if r.steps > r.store.limits.MaxRefSteps {
		return ErrMaxRefStepsExceeded
	}
	return nil
}

func (r *resolution) follow(ref, base string, policy dialect) (*schemaNode, error) {
	seen := make(map[*schemaNode]bool)
	for {
		if err := r.hop(); err != nil {
			return nil, err
		}
		node, err := r.resolve(ref, base, policy)
		if err != nil {
			return nil, err
		}
		if seen[node] {
			return nil, ErrCyclicRef
		}
		if len(seen) >= r.store.limits.MaxDepth {
			return nil, ErrMaxDepthExceeded
		}
		seen[node] = true
		next, ok := node.object()["$ref"]
		if !ok {
			return node, nil
		}
		ref, ok = next.(string)
		if !ok {
			return nil, ErrInvalidSchema
		}
		base, policy = node.base, node.policy
	}
}

func (r *resolution) resolve(ref, base string, policy dialect) (*schemaNode, error) {
	if r.store.configErr != nil {
		return nil, r.store.configErr
	}
	resolved, err := (URIResolver{}).Resolve(ref, base)
	if err != nil {
		return nil, err
	}
	resolved = strings.TrimSuffix(resolved, "#")
	file, frag, _ := strings.Cut(resolved, "#")
	embedded, err := embeddedMetaSchema(file)
	if err != nil {
		return nil, err
	}
	root := embedded
	if root == nil {
		if node := r.store.index[resolved]; node != nil {
			return node, nil
		}
		if decoded, err := url.PathUnescape(frag); err == nil && decoded != frag && !strings.HasPrefix(decoded, "/") {
			if node := r.store.index[file+"#"+decoded]; node != nil {
				return node, nil
			}
		}
		root = r.store.index[file]
	}
	if root == nil {
		root, err = r.load(file, policy)
		if err != nil {
			return nil, err
		}
		if node := r.store.index[resolved]; node != nil {
			return node, nil
		}
	}
	if frag == "" {
		return root, nil
	}
	pointer, err := ParseJSONPointer("#" + frag)
	if err != nil {
		return nil, err
	}
	if len(pointer.paths) > r.store.limits.MaxDepth {
		return nil, schemaInputError(ErrMaxDepthExceeded)
	}
	location := lateLocation{root, pointer.Pointer()}
	if node := r.late[location]; node != nil {
		return node, nil
	}
	path := childPath(root.path, pointer.paths...)
	if node := root.doc.nodes[path]; node != nil {
		return node, nil
	}
	value := root.raw
	scope := root
	path = root.path
	for _, part := range pointer.paths {
		path = childPath(path, part)
		switch container := value.(type) {
		case map[string]any:
			var ok bool
			value, ok = container[part]
			if !ok {
				return nil, ErrUnresolvableRef
			}
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(container) || strconv.Itoa(i) != part {
				return nil, ErrUnresolvableRef
			}
			value = container[i]
		default:
			return nil, ErrUnresolvableRef
		}
		if node := root.doc.nodes[path]; node != nil {
			scope = node
		}
	}
	doc := newSchemaDocument(r.lateIndexBudget)
	doc.identifierBytes = r.lateIDBudget
	doc.enclosingResource = scope.resource
	node, err := doc.scan(value, scope.base, path, scope.policy, nil)
	r.lateIndexBudget = doc.remaining
	r.lateIDBudget = doc.identifierBytes
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnresolvableRef, schemaInputError(err))
	}
	r.late[location] = node
	// A pointer into an extension or literal can be a schema, but its identifiers
	// cannot register new global names until that location is actually referenced.
	if embedded == nil {
		maps.Copy(r.store.index, doc.index)
	}
	return node, nil
}

func (r *resolution) load(file string, policy dialect) (*schemaNode, error) {
	if r.store.retriever == nil {
		return nil, ErrRemoteRefDisabled
	}
	raw, err := r.store.retriever.Retrieve(file)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnresolvableRef, err)
	}
	schema, err := DecodeJSONWithLimits(raw, r.remainingBytes, r.store.limits.MaxDepth)
	if err != nil {
		return nil, schemaInputError(err)
	}
	r.remainingBytes -= len(raw)
	return r.store.add(file, schema, policy)
}

// The embedded registry is built with package limits and is never exposed to
// user registration or retrieval. Both URI schemes resolve to the same nodes.
var embeddedRegistry = sync.OnceValues(func() (map[Draft]*schemaNode, error) {
	registry := make(map[Draft]*schemaNode)
	store := NewSchemaStorage()
	for _, draft := range []Draft{Draft3, Draft4, Draft6, Draft7, Draft201909} {
		raw, err := draft.metaJSON()
		if err != nil {
			return nil, err
		}
		schema, err := DecodeJSON(raw)
		if err != nil {
			return nil, err
		}
		if draft == Draft3 || draft == Draft4 {
			properties, _ := schema.(map[string]any)["properties"].(map[string]any)
			for _, key := range []string{"id", "$ref"} {
				if property, ok := properties[key].(map[string]any); ok {
					property["format"] = "uri-reference"
				}
			}
		}
		root, err := store.add(draft.WithoutFragment(), schema, dialect{Draft: draft})
		if err != nil {
			return nil, err
		}
		registry[draft] = root
	}
	return registry, nil
})

func embeddedMetaSchema(uri string) (*schemaNode, error) {
	if !strings.HasPrefix(uri, "http://json-schema.org/") && !strings.HasPrefix(uri, "https://json-schema.org/") {
		return nil, nil
	}
	draft, err := ParseDraft(uri)
	if err != nil || draft == Draft202012 {
		return nil, nil
	}
	registry, err := embeddedRegistry()
	return registry[draft], err
}
