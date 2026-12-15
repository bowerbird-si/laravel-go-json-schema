package jsonschema

import (
	"container/list"
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"
)

type regexCache struct {
	mu      sync.Mutex
	order   list.List
	entries map[string]*list.Element
	cost    int
}
type cachedPattern struct {
	key string
	re  *compiledPattern
}

type compiledPattern struct {
	*regexp.Regexp
	cost int
}

func (e *evaluation) matchPattern(pattern *compiledPattern, value string) bool {
	weight := max(1, pattern.cost/4)
	if len(value) > e.work/weight {
		e.fatal = ErrInputTooLarge
		return false
	}
	return e.spend(len(value)*weight) && pattern.MatchString(value)
}

const compiledPatternBudget = 131072

type evaluationPatterns struct {
	entries map[string]*compiledPattern
	cost    int
}

func (e *evaluation) pattern(pattern string, schema bool) (*compiledPattern, error) {
	if len(pattern) > e.v.limits.MaxPatternLength {
		return nil, ErrPatternTooLong
	}
	if !e.spend(len(pattern) + 1) {
		return nil, e.fatal
	}
	cache := &e.documentPatterns
	if schema {
		cache = &e.schemaPatterns
	}
	if re := cache.entries[pattern]; re != nil {
		return re, nil
	}
	if len(cache.entries) >= e.v.limits.MaxRegexCacheEntries {
		return nil, ErrInputTooLarge
	}
	schemaBudget := compiledPatternBudget - cache.cost
	re, err := e.v.patternWithin(pattern, min(schemaBudget, e.work))
	if err != nil {
		if errors.Is(err, ErrInputTooLarge) && e.work < schemaBudget {
			e.fatal = ErrInputTooLarge
		}
		return nil, err
	}
	e.spend(re.cost)
	if cache.entries == nil {
		cache.entries = make(map[string]*compiledPattern)
	}
	cache.entries[pattern] = re
	cache.cost += re.cost
	return re, nil
}

func (v *Validator) patternWithin(pattern string, budget int) (*compiledPattern, error) {
	if len(pattern) > v.limits.MaxPatternLength {
		return nil, ErrPatternTooLong
	}
	cache := &v.regex
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if entry := cache.entries[pattern]; entry != nil {
		re := entry.Value.(cachedPattern).re
		if re.cost > budget {
			return nil, ErrInputTooLarge
		}
		cache.order.MoveToFront(entry)
		return re, nil
	}
	if budget <= 0 {
		return nil, ErrInputTooLarge
	}
	converted, err := ecmaPattern(pattern)
	if err != nil {
		return nil, err
	}
	tree, err := syntax.Parse(converted, syntax.Perl)
	if err != nil {
		return nil, ErrInvalidPattern
	}
	const maxCost = 16384
	remaining := regexCost(tree, maxCost)
	if remaining < 0 {
		return nil, ErrInvalidPattern
	}
	cost := maxCost - remaining
	if cost > budget {
		return nil, ErrInputTooLarge
	}
	re, err := regexp.Compile(converted)
	if err != nil {
		return nil, ErrInvalidPattern
	}
	if cache.entries == nil {
		cache.entries = make(map[string]*list.Element)
	}
	compiled := &compiledPattern{Regexp: re, cost: cost}
	for len(cache.entries) >= v.limits.MaxRegexCacheEntries || cache.cost+compiled.cost > compiledPatternBudget {
		last := cache.order.Back()
		evicted := last.Value.(cachedPattern)
		delete(cache.entries, evicted.key)
		cache.cost -= evicted.re.cost
		cache.order.Remove(last)
	}
	cache.cost += compiled.cost
	cache.entries[pattern] = cache.order.PushFront(cachedPattern{pattern, compiled})
	return compiled, nil
}

func regexCost(tree *syntax.Regexp, budget int) int {
	budget -= max(1, len(tree.Rune))
	if budget < 0 {
		return -1
	}
	for _, sub := range tree.Sub {
		remaining := regexCost(sub, budget)
		if remaining < 0 {
			return -1
		}
		cost := budget - remaining
		if tree.Op == syntax.OpRepeat {
			repeats := max(tree.Min+1, tree.Max)
			if cost > budget/repeats {
				return -1
			}
			cost *= repeats
		}
		budget -= cost
	}
	return budget
}

const ecmaSpace = `\t-\r \x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}`
const ecmaNonSpace = `\x{0}-\x{8}\x{E}-\x{1F}\x{21}-\x{9F}\x{A1}-\x{167F}\x{1681}-\x{1FFF}\x{200B}-\x{2027}\x{202A}-\x{202E}\x{2030}-\x{205E}\x{2060}-\x{2FFF}\x{3001}-\x{FEFE}\x{FF00}-\x{10FFFF}`

func ecmaPattern(pattern string) (string, error) {
	var out strings.Builder
	inClass := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '[':
			if !inClass {
				if strings.HasPrefix(pattern[i:], "[]") {
					out.WriteString(`[^\x{0}-\x{10FFFF}]`)
					i++
					continue
				}
				if strings.HasPrefix(pattern[i:], "[^]") {
					out.WriteString(`[\x{0}-\x{10FFFF}]`)
					i += 2
					continue
				}
				inClass = true
			} else {
				out.WriteByte('\\')
			}
		case ']':
			inClass = false
		case '.':
			if !inClass {
				out.WriteString(`[^\r\n\x{2028}\x{2029}]`)
				continue
			}
		case '(':
			if !inClass && strings.HasPrefix(pattern[i:], "(?") && !strings.HasPrefix(pattern[i:], "(?:") &&
				!strings.HasPrefix(pattern[i:], "(?<") {
				return "", ErrInvalidPattern
			}
		case '\\':
			if i+1 == len(pattern) {
				return "", ErrInvalidPattern
			}
			i++
			c = pattern[i]
			switch c {
			case 's', 'S':
				if !inClass {
					out.WriteByte('[')
				}
				if c == 's' {
					out.WriteString(ecmaSpace)
				} else {
					out.WriteString(ecmaNonSpace)
				}
				if !inClass {
					out.WriteByte(']')
				}
				continue
			case 'p', 'P':
				if i+1 < len(pattern) && pattern[i+1] == '{' {
					end := strings.IndexByte(pattern[i+2:], '}')
					if end < 0 {
						return "", ErrInvalidPattern
					}
					name := pattern[i+2 : i+2+end]
					switch name {
					case "Letter":
						name = "L"
					case "digit", "Decimal_Number", "Decimal_Digit_Number":
						name = "Nd"
					case "Number":
						name = "N"
					case "Mark":
						name = "M"
					case "Uppercase_Letter":
						name = "Lu"
					case "Lowercase_Letter":
						name = "Ll"
					}
					name = strings.TrimPrefix(strings.TrimPrefix(name, "Script="), "General_Category=")
					out.WriteByte('\\')
					out.WriteByte(c)
					out.WriteString("{" + name + "}")
					i += end + 2
					continue
				}
			case 'u':
				if i+1 < len(pattern) && pattern[i+1] == '{' {
					out.WriteString(`\x`)
					continue
				}
				if i+4 >= len(pattern) {
					return "", ErrInvalidPattern
				}
				out.WriteString(`\x{` + pattern[i+1:i+5] + "}")
				i += 4
				continue
			case 'b':
				if inClass {
					out.WriteString(`\x08`)
					continue
				}
			case 'c':
				if i+1 >= len(pattern) || !((pattern[i+1] >= 'a' && pattern[i+1] <= 'z') || (pattern[i+1] >= 'A' && pattern[i+1] <= 'Z')) {
					return "", ErrInvalidPattern
				}
				i++
				fmt.Fprintf(&out, `\x%02X`, pattern[i]&31)
				continue
			case 'a', 'A', 'C', 'Q', 'E', 'z', 'Z':
				return "", ErrInvalidPattern
			case 'v':
				out.WriteString(`\x0B`)
				continue
			case '0':
				if i+1 < len(pattern) && pattern[i+1] >= '0' && pattern[i+1] <= '9' {
					return "", ErrInvalidPattern
				}
				out.WriteString(`\x00`)
				continue
			case '/':
				out.WriteByte('/')
				continue
			case '1', '2', '3', '4', '5', '6', '7', '8', '9':
				return "", ErrInvalidPattern
			}
			out.WriteByte('\\')
		}
		out.WriteByte(c)
	}
	return out.String(), nil
}

func (e *evaluation) checkPatterns(doc *schemaDocument) {
	for _, path := range sortedKeys(doc.nodes) {
		node := doc.nodes[path]
		schema := node.object()
		if _, ref := schema["$ref"]; ref && node.policy.Draft != Draft201909 {
			continue
		}
		if raw, exists := schema["pattern"]; exists {
			pattern, ok := raw.(string)
			if !ok {
				e.fatal = ErrInvalidSchema
				return
			}
			if _, err := e.pattern(pattern, true); err != nil {
				e.fatal = schemaInputError(err)
				return
			}
		}
		if patterns, ok := schema["patternProperties"].(map[string]any); ok {
			for _, pattern := range sortedKeys(patterns) {
				if _, err := e.pattern(pattern, true); err != nil {
					e.fatal = schemaInputError(err)
					return
				}
			}
		}
	}
}
