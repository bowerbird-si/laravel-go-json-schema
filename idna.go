package jsonschema

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func validIDN(host string, mapInternational bool) bool {
	// A maximal DNS name contains at most 253 ASCII characters. Limit work
	// before mapping or decoding even if the caller supplies ignored characters.
	if len(host) > 4096 {
		return false
	}
	if mapInternational {
		var mapped strings.Builder
		for _, r := range host {
			entry := unicodeEntry(idnaData.mapping, r)
			switch entry.value {
			case "v":
				mapped.WriteRune(r)
			case "m":
				mapped.WriteString(entry.mapping)
			case "i":
			default:
				return false
			}
		}
		host = mapped.String()
	}
	var labels [][]rune
	total := 0
	bidi := false
	for label := range strings.SplitSeq(host, ".") {
		if label == "" {
			return false
		}
		lower := strings.ToLower(label)
		var runes []rune
		var length int
		if ascii(label) {
			if !validLDH(label) {
				return false
			}
			length = len(label)
			if strings.HasPrefix(lower, "xn--") {
				var ok bool
				runes, ok = decodePunycode(lower[4:])
				if !ok || !validIDNLabel(runes) || !slices.Equal(runes, normalizeIDN(string(runes))) || encodePunycode(runes) != lower[4:] {
					return false
				}
			} else {
				if len(label) >= 4 && label[2:4] == "--" {
					return false
				}
				runes = []rune(lower)
			}
		} else {
			if !mapInternational {
				return false
			}
			runes = normalizeIDN(label)
			if !validIDNLabel(runes) {
				return false
			}
			length = 4 + len(encodePunycode(runes))
			if length > 63 {
				return false
			}
		}
		for _, r := range runes {
			if class := bidiClass(r); class == "R" || class == "AL" || class == "AN" {
				bidi = true
				break
			}
		}
		total += length
		if len(labels) != 0 {
			total++
		}
		if total > 253 {
			return false
		}
		labels = append(labels, runes)
	}
	if bidi {
		for _, label := range labels {
			if !validBidiLabel(label) {
				return false
			}
		}
	}
	return len(labels) > 0
}

func validIDNLabel(label []rune) bool {
	if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' ||
		unicode.IsMark(label[0]) || (len(label) >= 4 && label[2] == '-' && label[3] == '-') {
		return false
	}
	japanese := false
	for _, r := range label {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) {
			japanese = true
		}
	}
	var arabicDigits, extendedDigits bool
	for i, r := range label {
		switch {
		case r == 0x00b7:
			if i == 0 || i+1 == len(label) || label[i-1] != 'l' || label[i+1] != 'l' {
				return false
			}
		case r == 0x0375:
			if i+1 == len(label) || !unicode.Is(unicode.Greek, label[i+1]) {
				return false
			}
		case r == 0x05f3 || r == 0x05f4:
			if i == 0 || !unicode.Is(unicode.Hebrew, label[i-1]) {
				return false
			}
		case r == 0x30fb:
			if !japanese {
				return false
			}
		case r == 0x200d:
			if i == 0 || !isVirama(label[i-1]) {
				return false
			}
		case r == 0x200c:
			if i == 0 || (!isVirama(label[i-1]) && !joiningContext(label, i)) {
				return false
			}
		case r >= 0x0660 && r <= 0x0669:
			arabicDigits = true
		case r >= 0x06f0 && r <= 0x06f9:
			extendedDigits = true
		default:
			if unicodeEntry(idnaData.mapping, r).value != "v" {
				return false
			}
		}
	}
	return !(arabicDigits && extendedDigits)
}

func isVirama(r rune) bool { return idnaData.combining[r] == 9 }

func joiningContext(label []rune, i int) bool {
	left, right := "", ""
	for j := i - 1; j >= 0; j-- {
		left = unicodeEntry(idnaData.joining, label[j]).value
		if left != "T" {
			break
		}
	}
	for j := i + 1; j < len(label); j++ {
		right = unicodeEntry(idnaData.joining, label[j]).value
		if right != "T" {
			break
		}
	}
	return (left == "L" || left == "D") && (right == "R" || right == "D")
}

func bidiClass(r rune) string {
	if class := unicodeEntry(idnaData.bidi, r).value; class != "" {
		return class
	}
	return "L"
}

func validBidiLabel(label []rune) bool {
	first := bidiClass(label[0])
	rtl := first == "R" || first == "AL"
	if !rtl && first != "L" {
		return false
	}
	arabic, european := false, false
	last := first
	for _, r := range label {
		class := bidiClass(r)
		switch class {
		case "ES", "CS", "ET", "ON", "BN", "NSM": // Neutral classes are allowed in either direction.
		case "R", "AL", "AN":
			if !rtl {
				return false
			}
			arabic = arabic || class == "AN"
		case "EN":
			european = true
		case "L":
			if rtl {
				return false
			}
		default:
			return false
		}
		if class != "NSM" {
			last = class
		}
	}
	if rtl {
		return !(arabic && european) && (last == "R" || last == "AL" || last == "EN" || last == "AN")
	}
	return last == "L" || last == "EN"
}

// RFC 3492 Bootstring parameters for Unicode domain labels.
const punyBase = 36

func punyThreshold(k, bias int64) int64 { return min(max(k-bias, 1), 26) }

func punyAdapt(delta, points int64, first bool) int64 {
	if first {
		delta /= 700
	} else {
		delta /= 2
	}
	delta += delta / points
	var k int64
	for delta > 455 {
		delta /= 35
		k += 36
	}
	return k + 36*delta/(delta+38)
}

func punyDigit(c byte) int64 {
	if c >= 'a' && c <= 'z' {
		return int64(c - 'a')
	}
	if c >= '0' && c <= '9' {
		return int64(c-'0') + 26
	}
	return -1
}

func decodePunycode(text string) ([]rune, bool) {
	var out []rune
	if dash := strings.LastIndexByte(text, '-'); dash >= 0 {
		out, text = []rune(text[:dash]), text[dash+1:]
	}
	var n, i, bias int64 = 128, 0, 72
	nonASCII := false
	for len(text) > 0 {
		old, weight := i, int64(1)
		for k := int64(punyBase); ; k += punyBase {
			if len(text) == 0 || weight > 1<<32 {
				return nil, false
			}
			digit := punyDigit(text[0])
			if digit < 0 {
				return nil, false
			}
			text = text[1:]
			i += digit * weight
			t := punyThreshold(k, bias)
			if digit < t {
				break
			}
			weight *= punyBase - t
		}
		points := int64(len(out) + 1)
		bias = punyAdapt(i-old, points, !nonASCII)
		n += i / points
		i %= points
		if n > utf8.MaxRune || !utf8.ValidRune(rune(n)) {
			return nil, false
		}
		out = slices.Insert(out, int(i), rune(n))
		i++
		nonASCII = true
	}
	return out, nonASCII
}

func encodePunycode(label []rune) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	var out strings.Builder
	basic := 0
	for _, r := range label {
		if r < 128 {
			out.WriteRune(r)
			basic++
		}
	}
	if basic > 0 {
		out.WriteByte('-')
	}
	var n, delta, bias int64 = 128, 0, 72
	for handled := basic; handled < len(label); {
		next := int64(utf8.MaxRune)
		for _, r := range label {
			if c := int64(r); c >= n && c < next {
				next = c
			}
		}
		delta += (next - n) * int64(handled+1)
		n = next
		for _, r := range label {
			c := int64(r)
			if c < n {
				delta++
			}
			if c != n {
				continue
			}
			q := delta
			for k := int64(punyBase); ; k += punyBase {
				t := punyThreshold(k, bias)
				if q < t {
					break
				}
				out.WriteByte(alphabet[t+(q-t)%(punyBase-t)])
				q = (q - t) / (punyBase - t)
			}
			out.WriteByte(alphabet[q])
			bias = punyAdapt(delta, int64(handled+1), handled == basic)
			delta = 0
			handled++
		}
		delta++
		n++
	}
	return out.String()
}
