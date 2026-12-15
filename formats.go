package jsonschema

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func (e *evaluation) string(value string, n *schemaNode, path *instancePath) {
	schema := n.object()
	if schema["minLength"] != nil || schema["maxLength"] != nil {
		if !e.spend(len(value)) {
			return
		}
		e.checkCount(utf8.RuneCountInString(value), schema, path, ConstraintMinLength, ConstraintMaxLength, false)
	}
	if raw, exists := schema["pattern"]; exists {
		pattern, ok := raw.(string)
		if !ok {
			e.fatal = ErrInvalidSchema
			return
		}
		if !e.spend(len(value)) {
			return
		}
		re, err := e.pattern(pattern, true)
		if err != nil {
			if e.fatal == nil {
				e.fatal = schemaInputError(err)
			}
			return
		}
		if !e.matchPattern(re, value) && e.fatal == nil {
			e.fail(path, ConstraintPattern, "pattern", pattern)
		}
	}
	if format, ok := schema["format"].(string); ok && e.mode&CheckModeDisableFormat == 0 {
		if !e.spend(len(value)) {
			return
		}
		name, valid, err := e.checkFormat(format, value, n.policy)
		if err != nil {
			e.fatal = err
			return
		}
		if !valid {
			switch name {
			case ConstraintFormatDate:
				e.fail(path, name, "date", value, "format", format)
			case ConstraintFormatDateTime, ConstraintFormatTime:
				var detail any = value
				if n.policy.legacy {
					detail = quotedDiagnostic(value)
				}
				key := "time"
				if name == ConstraintFormatDateTime {
					key = "dateTime"
				}
				e.fail(path, name, key, detail, "format", format)
			case ConstraintFormatDateUTC, ConstraintFormatDuration, ConstraintFormatRegex:
				e.fail(path, name, "value", value, "format", format)
			default:
				e.fail(path, name, "format", format)
			}
		}
	}
	if n.policy.Draft == Draft7 || n.policy.legacy {
		e.content(value, schema, path)
	}
}

func (e *evaluation) content(value string, schema map[string]any, path *instancePath) {
	encoding, _ := schema["contentEncoding"].(string)
	mediaType, _ := schema["contentMediaType"].(string)
	if encoding == "base64" {
		if !e.spend(len(value)) {
			return
		}
		decoded, err := base64.StdEncoding.Strict().DecodeString(value)
		if err != nil || strings.ContainsAny(value, "\r\n") {
			e.fail(path, ConstraintContentEncoding, "contentEncoding", encoding)
			return
		}
		value = string(decoded)
	}
	if mediaType == "application/json" {
		if !e.spend(len(value)) {
			return
		}
		if !utf8.ValidString(value) || !json.Valid([]byte(value)) {
			e.fail(path, ConstraintContentMediaType, "contentMediaType", mediaType)
		}
	}
}

var (
	localTimePattern        = regexp.MustCompile(`^[0-9]{2}:[0-9]{2}:[0-9]{2}$`)
	fullTimePattern         = regexp.MustCompile(`^[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?([Zz]|[+-][0-9]{2}:[0-9]{2})$`)
	durationPattern         = regexp.MustCompile(`^P([0-9]+W|([0-9]+Y([0-9]+M([0-9]+D)?)?|[0-9]+M([0-9]+D)?|[0-9]+D)(T([0-9]+H([0-9]+M([0-9]+S)?)?|[0-9]+M([0-9]+S)?|[0-9]+S))?|T([0-9]+H([0-9]+M([0-9]+S)?)?|[0-9]+M([0-9]+S)?|[0-9]+S))$`)
	colorPattern            = regexp.MustCompile(`(?i)^#([a-f0-9]{3}|[a-f0-9]{6})$`)
	stylePattern            = regexp.MustCompile(`(?i)^\s*[-a-z]+\s*:\s*.+$`)
	phonePattern            = regexp.MustCompile(`^\+?(\([0-9]{3}\)|[0-9]{3}) [0-9]{3} [0-9]{4}$`)
	uuidPattern             = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	relativePointerPattern  = regexp.MustCompile(`^(0|[1-9][0-9]*)(#|/.*)?$`)
	templateVariablePattern = regexp.MustCompile(`^([a-zA-Z0-9_]|%[a-fA-F0-9]{2})+(\.([a-zA-Z0-9_]|%[a-fA-F0-9]{2})+)*(\*|:[1-9][0-9]{0,3})?$`)
)

func (e *evaluation) checkFormat(format, value string, policy dialect) (ConstraintName, bool, error) {
	if custom := e.v.formats[format]; custom != nil && e.context != ErrorSchemaValidation {
		return ConstraintFormatURL, custom(value), nil
	}
	var name ConstraintName
	var valid bool
	switch format {
	case "date":
		_, err := time.Parse(time.DateOnly, value)
		name, valid = ConstraintFormatDate, err == nil
	case "time":
		name = ConstraintFormatTime
		if policy.Draft == Draft7 || policy.Draft == Draft201909 {
			valid = validFullTime(value)
		} else {
			valid = localTimePattern.MatchString(value) && regularClock(value)
		}
	case "date-time":
		name = ConstraintFormatDateTime
		if len(value) >= 19 && (value[10] == 'T' || value[10] == 't') {
			date, err := time.Parse(time.DateOnly, value[:10])
			valid = err == nil && validFullTime(value[11:])
			if valid && value[17:19] == "60" {
				utcDate := date.Add(time.Duration(clockMinutes(value[11:])-timeOffset(value[11:])) * time.Minute)
				valid = (utcDate.Month() == time.June && utcDate.Day() == 30) || (utcDate.Month() == time.December && utcDate.Day() == 31)
			}
		}
	case "utc-millisec":
		_, err := strconv.ParseInt(value, 10, 64)
		name, valid = ConstraintFormatDateUTC, err == nil
	case "duration":
		name, valid = ConstraintFormatDuration, durationPattern.MatchString(value)
	case "regex":
		_, err := e.pattern(value, e.context == ErrorSchemaValidation)
		if err != nil && err != ErrInvalidPattern && err != ErrPatternTooLong {
			return ConstraintFormatRegex, false, err
		}
		name, valid = ConstraintFormatRegex, err == nil
	case "color":
		const colors = "|aqua|black|blue|fuchsia|gray|green|lime|maroon|navy|olive|orange|purple|red|silver|teal|white|yellow|"
		name, valid = ConstraintFormatColor, colorPattern.MatchString(value) ||
			(len(value) > 0 && !strings.Contains(value, "|") && strings.Contains(colors, "|"+strings.ToLower(value)+"|"))
	case "style":
		name, valid = ConstraintFormatStyle, true
		for declaration := range strings.SplitSeq(strings.TrimRight(value, ";"), ";") {
			if !stylePattern.MatchString(declaration) {
				valid = false
				break
			}
		}
	case "phone":
		name, valid = ConstraintFormatPhone, phonePattern.MatchString(value)
	case "uri", "iri":
		u, err := parseURI(value, format == "iri")
		name, valid = ConstraintFormatURL, err == nil && u.IsAbs()
	case "uriref", "uri-reference", "iri-reference":
		_, err := parseURI(value, format == "iri-reference")
		name, valid = ConstraintFormatURLRef, err == nil
	case "uri-template":
		name, valid = ConstraintFormatURITemplate, validURITemplate(value)
	case "email", "idn-email":
		name, valid = ConstraintFormatEmail, validEmail(value, format == "idn-email")
	case "ip-address", "ipv4", "ipv6":
		ip, err := netip.ParseAddr(value)
		name, valid = ConstraintFormatIP, err == nil && ip.Zone() == "" &&
			((format == "ipv6" && ip.Is6()) || (format != "ipv6" && ip.Is4()))
	case "host-name", "hostname", "idn-hostname":
		name = ConstraintFormatHostname
		if format == "idn-hostname" {
			valid = validIDN(value, true)
		} else if ascii(value) {
			if policy.Draft == Draft7 || policy.Draft == Draft201909 {
				valid = validIDN(value, false)
			} else {
				valid = validASCIIHostname(value)
			}
		}
	case "json-pointer":
		name, valid = ConstraintFormatJSONPointer, validPointer(value)
	case "relative-json-pointer":
		name = ConstraintFormatRelativeJSONPointer
		if strings.HasSuffix(value, "#") {
			valid = relativePointerPattern.MatchString(value) && !strings.Contains(value, "/")
		} else if i := strings.IndexByte(value, '/'); i >= 0 {
			valid = validArrayIndex(value[:i]) && validPointer(value[i:])
		} else {
			valid = validArrayIndex(value)
		}
	case "uuid":
		name, valid = ConstraintFormatUUID, uuidPattern.MatchString(value)
	default:
		return "", true, nil
	}
	return name, valid, nil
}

func validArrayIndex(value string) bool {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return false
	}
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func validPointer(value string) bool {
	if value == "" {
		return true
	}
	if value[0] != '/' {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] == '~' && (i+1 == len(value) || (value[i+1] != '0' && value[i+1] != '1')) {
			return false
		}
	}
	return true
}

func regularClock(value string) bool {
	return value[:2] < "24" && value[3:5] < "60" && value[6:8] < "60"
}

func validFullTime(value string) bool {
	if !fullTimePattern.MatchString(value) || value[:2] >= "24" || value[3:5] >= "60" || value[6:8] > "60" {
		return false
	}
	last := value[len(value)-1]
	if last != 'z' && last != 'Z' {
		zone := value[len(value)-6:]
		if zone[1:3] >= "24" || zone[4:] >= "60" {
			return false
		}
	}
	return value[6:8] < "60" || (clockMinutes(value)-timeOffset(value)+1440)%1440 == 1439
}

func clockMinutes(value string) int {
	hours, _ := strconv.Atoi(value[:2])
	minutes, _ := strconv.Atoi(value[3:5])
	return hours*60 + minutes
}

func timeOffset(value string) int {
	if strings.HasSuffix(strings.ToUpper(value), "Z") {
		return 0
	}
	zone := value[len(value)-6:]
	offset := clockMinutes(zone[1:] + ":00")
	if zone[0] == '-' {
		return -offset
	}
	return offset
}

func validURITemplate(value string) bool {
	for len(value) > 0 {
		index := strings.IndexByte(value, '{')
		literal := value
		if index >= 0 {
			literal = value[:index]
		}
		if _, err := url.PathUnescape(literal); err != nil {
			return false
		}
		for _, c := range literal {
			if c <= 32 || (c >= 127 && c <= 159) || strings.ContainsRune(`"<>\^`+"`"+`|}`, c) {
				return false
			}
		}
		if index < 0 {
			return true
		}
		value = value[index+1:]
		expression, rest, ok := strings.Cut(value, "}")
		if !ok || expression == "" {
			return false
		}
		if strings.ContainsRune("+#./;?&", rune(expression[0])) {
			expression = expression[1:]
		}
		for variable := range strings.SplitSeq(expression, ",") {
			if !templateVariablePattern.MatchString(variable) {
				return false
			}
		}
		value = rest
	}
	return true
}

func validEmail(value string, international bool) bool {
	if len(value) > 1024 || (!international && !ascii(value)) {
		return false
	}
	at := strings.LastIndexByte(value, '@')
	if at <= 0 || at == len(value)-1 {
		return false
	}
	local, host := value[:at], value[at+1:]
	if local[0] == '"' {
		if len(local) < 2 || local[len(local)-1] != '"' {
			return false
		}
		escaped := false
		for _, c := range local[1 : len(local)-1] {
			if c < 32 || c == 127 || (c == '"' && !escaped) {
				return false
			}
			escaped = c == '\\' && !escaped
		}
		if escaped {
			return false
		}
	} else {
		for part := range strings.SplitSeq(local, ".") {
			if part == "" {
				return false
			}
			for _, c := range part {
				if c > 127 && international {
					continue
				}
				if !asciiAlnum(c) && !strings.ContainsRune("!#$%&'*+-/=?^_`{|}~", c) {
					return false
				}
			}
		}
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		literal := host[1 : len(host)-1]
		if len(literal) >= 5 && strings.EqualFold(literal[:5], "IPv6:") {
			ip, err := netip.ParseAddr(literal[5:])
			return err == nil && ip.Is6() && ip.Zone() == ""
		}
		ip, err := netip.ParseAddr(literal)
		return err == nil && ip.Is4()
	}
	if international {
		return validIDN(host, true)
	}
	return validASCIIHostname(host)
}

func ascii(value string) bool {
	for i := range len(value) {
		if value[i] >= 128 {
			return false
		}
	}
	return true
}

func asciiAlnum(c rune) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func validASCIIHostname(value string) bool {
	if len(value) > 253 {
		return false
	}
	for label := range strings.SplitSeq(value, ".") {
		if !validLDH(label) {
			return false
		}
	}
	return true
}

func validLDH(label string) bool {
	if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if !asciiAlnum(c) && c != '-' {
			return false
		}
	}
	return true
}
