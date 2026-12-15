package jsonschema

import (
	_ "embed"
	"slices"
	"sort"
	"strconv"
	"strings"
)

//go:embed idna-data.txt
var unicodeIDNAData string

type unicodeRange struct {
	first, last rune
	value       string
	mapping     string
}

type idnaTables struct {
	mapping, bidi, joining []unicodeRange
	combining              map[rune]int
	decompose              map[rune][]rune
	compose                map[[2]rune]rune
}

var idnaData = parseIDNAData(unicodeIDNAData)

func parseIDNAData(data string) idnaTables {
	tables := idnaTables{
		combining: make(map[rune]int), decompose: make(map[rune][]rune),
		compose: make(map[[2]rune]rune),
	}
	codepoint := func(hex string) rune {
		n, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			panic("invalid embedded Unicode data")
		}
		return rune(n)
	}
	for line := range strings.SplitSeq(data, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Fields(line)
		first := codepoint(fields[1])
		switch fields[0] {
		case "m", "b", "j":
			row := unicodeRange{first: first, last: codepoint(fields[2]), value: fields[3]}
			if len(fields) > 4 {
				var mapping strings.Builder
				for _, field := range fields[4:] {
					mapping.WriteRune(codepoint(field))
				}
				row.mapping = mapping.String()
			}
			switch fields[0] {
			case "m":
				tables.mapping = append(tables.mapping, row)
			case "b":
				tables.bidi = append(tables.bidi, row)
			case "j":
				tables.joining = append(tables.joining, row)
			}
		case "k":
			combining, err := strconv.Atoi(fields[2])
			if err != nil {
				panic("invalid embedded Unicode combining class")
			}
			tables.combining[first] = combining
		case "d":
			for _, field := range fields[2:] {
				tables.decompose[first] = append(tables.decompose[first], codepoint(field))
			}
		case "c":
			tables.compose[[2]rune{first, codepoint(fields[2])}] = codepoint(fields[3])
		default:
			panic("invalid embedded Unicode data record")
		}
	}
	return tables
}

func unicodeEntry(ranges []unicodeRange, r rune) unicodeRange {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].last >= r })
	if i < len(ranges) && ranges[i].first <= r {
		return ranges[i]
	}
	return unicodeRange{}
}

const (
	hangulBase    = 0xAC00
	leadingBase   = 0x1100
	vowelBase     = 0x1161
	trailingBase  = 0x11A7
	leadingCount  = 19
	vowelCount    = 21
	trailingCount = 28
	hangulBlock   = vowelCount * trailingCount
	hangulCount   = leadingCount * hangulBlock
)

func decomposeRune(dst []rune, r rune) []rune {
	if index := r - hangulBase; index >= 0 && index < hangulCount {
		dst = append(dst, leadingBase+index/hangulBlock, vowelBase+index%hangulBlock/trailingCount)
		if trailing := index % trailingCount; trailing != 0 {
			dst = append(dst, trailingBase+trailing)
		}
		return dst
	}
	if children := idnaData.decompose[r]; len(children) != 0 {
		for _, child := range children {
			dst = decomposeRune(dst, child)
		}
		return dst
	}
	return append(dst, r)
}

func composeRunes(a, b rune) rune {
	if a >= leadingBase && a < leadingBase+leadingCount && b >= vowelBase && b < vowelBase+vowelCount {
		return hangulBase + ((a-leadingBase)*vowelCount+(b-vowelBase))*trailingCount
	}
	if a >= hangulBase && a < hangulBase+hangulCount && (a-hangulBase)%trailingCount == 0 &&
		b > trailingBase && b < trailingBase+trailingCount {
		return a + b - trailingBase
	}
	return idnaData.compose[[2]rune{a, b}]
}

func normalizeIDN(input string) []rune {
	decomposed := make([]rune, 0, len(input))
	for _, r := range input {
		decomposed = decomposeRune(decomposed, r)
	}
	// Canonical ordering applies only within consecutive nonstarter runs.
	for start := 0; start < len(decomposed); {
		if idnaData.combining[decomposed[start]] == 0 {
			start++
			continue
		}
		end := start + 1
		for end < len(decomposed) && idnaData.combining[decomposed[end]] != 0 {
			end++
		}
		slices.SortStableFunc(decomposed[start:end], func(a, b rune) int {
			return idnaData.combining[a] - idnaData.combining[b]
		})
		start = end
	}
	out := decomposed[:0]
	starter, previousClass := -1, 0
	for _, r := range decomposed {
		class := idnaData.combining[r]
		if starter >= 0 && (previousClass == 0 || previousClass < class) {
			if combined := composeRunes(out[starter], r); combined != 0 {
				out[starter] = combined
				continue
			}
		}
		if class == 0 {
			starter = len(out)
		}
		out = append(out, r)
		previousClass = class
	}
	return out
}
