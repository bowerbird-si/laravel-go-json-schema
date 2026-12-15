package jsonschema

// ConstraintName identifies a failed assertion. PHP equivalent: JsonSchema\ConstraintError.
type ConstraintName string

const (
	// ConstraintAdditionalItems identifies additionalItems failures. PHP equivalent: JsonSchema\ConstraintError::ADDITIONAL_ITEMS.
	ConstraintAdditionalItems ConstraintName = "additionalItems"
	// ConstraintAdditionalProperties identifies additionalProp failures. PHP equivalent: JsonSchema\ConstraintError::ADDITIONAL_PROPERTIES.
	ConstraintAdditionalProperties ConstraintName = "additionalProp"
	// ConstraintAllOf identifies allOf failures. PHP equivalent: JsonSchema\ConstraintError::ALL_OF.
	ConstraintAllOf ConstraintName = "allOf"
	// ConstraintAnyOf identifies anyOf failures. PHP equivalent: JsonSchema\ConstraintError::ANY_OF.
	ConstraintAnyOf ConstraintName = "anyOf"
	// ConstraintDependencies identifies dependencies failures. PHP equivalent: JsonSchema\ConstraintError::DEPENDENCIES.
	ConstraintDependencies ConstraintName = "dependencies"
	// ConstraintDisallow identifies disallow failures. PHP equivalent: JsonSchema\ConstraintError::DISALLOW.
	ConstraintDisallow ConstraintName = "disallow"
	// ConstraintDivisibleBy identifies divisibleBy failures. PHP equivalent: JsonSchema\ConstraintError::DIVISIBLE_BY.
	ConstraintDivisibleBy ConstraintName = "divisibleBy"
	// ConstraintEnum identifies enum failures. PHP equivalent: JsonSchema\ConstraintError::ENUM.
	ConstraintEnum ConstraintName = "enum"
	// ConstraintConst identifies const failures. PHP equivalent: JsonSchema\ConstraintError::CONSTANT.
	ConstraintConst ConstraintName = "const"
	// ConstraintContains identifies contains failures. PHP equivalent: JsonSchema\ConstraintError::CONTAINS.
	ConstraintContains ConstraintName = "contains"
	// ConstraintExclusiveMinimum identifies exclusiveMinimum failures. PHP equivalent: JsonSchema\ConstraintError::EXCLUSIVE_MINIMUM.
	ConstraintExclusiveMinimum ConstraintName = "exclusiveMinimum"
	// ConstraintExclusiveMaximum identifies exclusiveMaximum failures. PHP equivalent: JsonSchema\ConstraintError::EXCLUSIVE_MAXIMUM.
	ConstraintExclusiveMaximum ConstraintName = "exclusiveMaximum"
	// ConstraintFalse identifies false failures. PHP equivalent: JsonSchema\ConstraintError::FALSE.
	ConstraintFalse ConstraintName = "false"
	// ConstraintFormatColor identifies colorFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_COLOR.
	ConstraintFormatColor ConstraintName = "colorFormat"
	// ConstraintFormatDate identifies dateFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_DATE.
	ConstraintFormatDate ConstraintName = "dateFormat"
	// ConstraintFormatDateTime identifies dateTimeFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_DATE_TIME.
	ConstraintFormatDateTime ConstraintName = "dateTimeFormat"
	// ConstraintFormatDateUTC identifies dateUtcFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_DATE_UTC.
	ConstraintFormatDateUTC ConstraintName = "dateUtcFormat"
	// ConstraintFormatDuration identifies durationFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_DURATION.
	ConstraintFormatDuration ConstraintName = "durationFormat"
	// ConstraintFormatEmail identifies emailFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_EMAIL.
	ConstraintFormatEmail ConstraintName = "emailFormat"
	// ConstraintFormatHostname identifies styleHostName failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_HOSTNAME.
	ConstraintFormatHostname ConstraintName = "styleHostName"
	// ConstraintFormatIP identifies ipFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_IP.
	ConstraintFormatIP ConstraintName = "ipFormat"
	// ConstraintFormatJSONPointer identifies jsonPointerFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_JSON_POINTER.
	ConstraintFormatJSONPointer ConstraintName = "jsonPointerFormat"
	// ConstraintFormatPhone identifies phoneFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_PHONE.
	ConstraintFormatPhone ConstraintName = "phoneFormat"
	// ConstraintFormatRegex identifies regexFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_REGEX.
	ConstraintFormatRegex ConstraintName = "regexFormat"
	// ConstraintFormatRelativeJSONPointer identifies relativeJsonPointerFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_RELATIVE_JSON_POINTER.
	ConstraintFormatRelativeJSONPointer ConstraintName = "relativeJsonPointerFormat"
	// ConstraintFormatStyle identifies styleFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_STYLE.
	ConstraintFormatStyle ConstraintName = "styleFormat"
	// ConstraintFormatTime identifies timeFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_TIME.
	ConstraintFormatTime ConstraintName = "timeFormat"
	// ConstraintFormatURITemplate identifies uriTemplateFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_URI_TEMPLATE.
	ConstraintFormatURITemplate ConstraintName = "uriTemplateFormat"
	// ConstraintFormatURL identifies urlFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_URL.
	ConstraintFormatURL ConstraintName = "urlFormat"
	// ConstraintFormatURLRef identifies urlRefFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_URL_REF.
	ConstraintFormatURLRef ConstraintName = "urlRefFormat"
	// ConstraintFormatUUID identifies uuidFormat failures. PHP equivalent: JsonSchema\ConstraintError::FORMAT_UUID.
	ConstraintFormatUUID ConstraintName = "uuidFormat"
	// ConstraintInvalidSchema identifies invalidSchema failures. PHP equivalent: JsonSchema\ConstraintError::INVALID_SCHEMA.
	ConstraintInvalidSchema ConstraintName = "invalidSchema"
	// ConstraintMaxLength identifies maxLength failures. PHP equivalent: JsonSchema\ConstraintError::LENGTH_MAX.
	ConstraintMaxLength ConstraintName = "maxLength"
	// ConstraintMinLength identifies minLength failures. PHP equivalent: JsonSchema\ConstraintError::LENGTH_MIN.
	ConstraintMinLength ConstraintName = "minLength"
	// ConstraintMaxContains identifies maxContains failures. PHP equivalent: JsonSchema\ConstraintError::MAX_CONTAINS.
	ConstraintMaxContains ConstraintName = "maxContains"
	// ConstraintMaximum identifies maximum failures. PHP equivalent: JsonSchema\ConstraintError::MAXIMUM.
	ConstraintMaximum ConstraintName = "maximum"
	// ConstraintMinContains identifies minContains failures. PHP equivalent: JsonSchema\ConstraintError::MIN_CONTAINS.
	ConstraintMinContains ConstraintName = "minContains"
	// ConstraintMinItems identifies minItems failures. PHP equivalent: JsonSchema\ConstraintError::MIN_ITEMS.
	ConstraintMinItems ConstraintName = "minItems"
	// ConstraintMinimum identifies minimum failures. PHP equivalent: JsonSchema\ConstraintError::MINIMUM.
	ConstraintMinimum ConstraintName = "minimum"
	// ConstraintMissingError identifies missingError failures. PHP equivalent: JsonSchema\ConstraintError::MISSING_ERROR.
	ConstraintMissingError ConstraintName = "missingError"
	// ConstraintMissingMaximum identifies missingMaximum failures. PHP equivalent: JsonSchema\ConstraintError::MISSING_MAXIMUM.
	ConstraintMissingMaximum ConstraintName = "missingMaximum"
	// ConstraintMissingMinimum identifies missingMinimum failures. PHP equivalent: JsonSchema\ConstraintError::MISSING_MINIMUM.
	ConstraintMissingMinimum ConstraintName = "missingMinimum"
	// ConstraintMaxItems identifies maxItems failures. PHP equivalent: JsonSchema\ConstraintError::MAX_ITEMS.
	ConstraintMaxItems ConstraintName = "maxItems"
	// ConstraintMultipleOf identifies multipleOf failures. PHP equivalent: JsonSchema\ConstraintError::MULTIPLE_OF.
	ConstraintMultipleOf ConstraintName = "multipleOf"
	// ConstraintNot identifies not failures. PHP equivalent: JsonSchema\ConstraintError::NOT.
	ConstraintNot ConstraintName = "not"
	// ConstraintOneOf identifies oneOf failures. PHP equivalent: JsonSchema\ConstraintError::ONE_OF.
	ConstraintOneOf ConstraintName = "oneOf"
	// ConstraintRequired identifies required failures. PHP equivalent: JsonSchema\ConstraintError::REQUIRED.
	ConstraintRequired ConstraintName = "required"
	// ConstraintRequires identifies requires failures. PHP equivalent: JsonSchema\ConstraintError::REQUIRES.
	ConstraintRequires ConstraintName = "requires"
	// ConstraintPattern identifies pattern failures. PHP equivalent: JsonSchema\ConstraintError::PATTERN.
	ConstraintPattern ConstraintName = "pattern"
	// ConstraintPregrex identifies pregrex failures. PHP equivalent: JsonSchema\ConstraintError::PREGEX_INVALID.
	ConstraintPregrex ConstraintName = "pregrex"
	// ConstraintMinProperties identifies minProperties failures. PHP equivalent: JsonSchema\ConstraintError::PROPERTIES_MIN.
	ConstraintMinProperties ConstraintName = "minProperties"
	// ConstraintMaxProperties identifies maxProperties failures. PHP equivalent: JsonSchema\ConstraintError::PROPERTIES_MAX.
	ConstraintMaxProperties ConstraintName = "maxProperties"
	// ConstraintPropertyNames identifies propertyNames failures. PHP equivalent: JsonSchema\ConstraintError::PROPERTY_NAMES.
	ConstraintPropertyNames ConstraintName = "propertyNames"
	// ConstraintType identifies type failures. PHP equivalent: JsonSchema\ConstraintError::TYPE.
	ConstraintType ConstraintName = "type"
	// ConstraintUniqueItems identifies uniqueItems failures. PHP equivalent: JsonSchema\ConstraintError::UNIQUE_ITEMS.
	ConstraintUniqueItems ConstraintName = "uniqueItems"
	// ConstraintUnevaluatedItems identifies unevaluatedItems failures. PHP equivalent: JsonSchema\ConstraintError::UNEVALUATED_ITEMS.
	ConstraintUnevaluatedItems ConstraintName = "unevaluatedItems"
	// ConstraintUnevaluatedProperties identifies unevaluatedProperties failures. PHP equivalent: JsonSchema\ConstraintError::UNEVALUATED_PROPERTIES.
	ConstraintUnevaluatedProperties ConstraintName = "unevaluatedProperties"
	// ConstraintContentMediaType identifies contentMediaType failures. PHP equivalent: JsonSchema\ConstraintError::CONTENT_MEDIA_TYPE.
	ConstraintContentMediaType ConstraintName = "contentMediaType"
	// ConstraintContentEncoding identifies contentEncoding failures. PHP equivalent: JsonSchema\ConstraintError::CONTENT_ENCODING.
	ConstraintContentEncoding ConstraintName = "contentEncoding"
)

var constraintMessages = map[ConstraintName]string{
	ConstraintAdditionalItems:           "The item %s[%s] is not defined and the definition does not allow additional items",
	ConstraintAdditionalProperties:      "The property %s is not defined and the definition does not allow additional properties",
	ConstraintAllOf:                     "Failed to match all schemas",
	ConstraintAnyOf:                     "Failed to match at least one schema",
	ConstraintDependencies:              "%s depends on %s, which is missing",
	ConstraintDisallow:                  "Disallowed value was matched",
	ConstraintDivisibleBy:               "Is not divisible by %s",
	ConstraintEnum:                      "Does not have a value in the enumeration %s",
	ConstraintConst:                     "Does not have a value equal to %s",
	ConstraintContains:                  "Does not have a value valid to contains schema",
	ConstraintExclusiveMinimum:          "Must have a minimum value greater than %s",
	ConstraintExclusiveMaximum:          "Must have a maximum value less than %s",
	ConstraintFalse:                     "Boolean schema false",
	ConstraintFormatColor:               "Invalid color",
	ConstraintFormatDate:                "Invalid date %s, expected format YYYY-MM-DD",
	ConstraintFormatDateTime:            "Invalid date-time %s, expected format YYYY-MM-DDThh:mm:ssZ or YYYY-MM-DDThh:mm:ss+hh:mm",
	ConstraintFormatDateUTC:             "Invalid time %s, expected integer of milliseconds since Epoch",
	ConstraintFormatDuration:            "Invalid duration %s, expected ISO 8601 duration such as P1DT12H",
	ConstraintFormatEmail:               "Invalid email",
	ConstraintFormatHostname:            "Invalid hostname",
	ConstraintFormatIP:                  "Invalid IP address",
	ConstraintFormatJSONPointer:         "Invalid JSON pointer",
	ConstraintFormatPhone:               "Invalid phone number",
	ConstraintFormatRegex:               "Invalid regex format %s",
	ConstraintFormatRelativeJSONPointer: "Invalid relative JSON pointer",
	ConstraintFormatStyle:               "Invalid style",
	ConstraintFormatTime:                "Invalid time %s, expected format hh:mm:ss",
	ConstraintFormatURITemplate:         "Invalid URI template format",
	ConstraintFormatURL:                 "Invalid URL format",
	ConstraintFormatURLRef:              "Invalid URL reference format",
	ConstraintFormatUUID:                "Invalid UUID format",
	ConstraintMaxLength:                 "Must be at most %d characters long",
	ConstraintInvalidSchema:             "Schema is not valid",
	ConstraintMinLength:                 "Must be at least %d characters long",
	ConstraintMaxContains:               "There must be a maximum of %d valid items in the array, %d found",
	ConstraintMaxItems:                  "There must be a maximum of %d items in the array, %d found",
	ConstraintMaximum:                   "Must have a maximum value less than or equal to %s",
	ConstraintMinContains:               "There must be a minimum of %d valid items in the array, %d found",
	ConstraintMinItems:                  "There must be a minimum of %d items in the array, %d found",
	ConstraintMinimum:                   "Must have a minimum value greater than or equal to %s",
	ConstraintMissingMaximum:            "Use of exclusiveMaximum requires presence of maximum",
	ConstraintMissingMinimum:            "Use of exclusiveMinimum requires presence of minimum",
	ConstraintMultipleOf:                "Must be a multiple of %s",
	ConstraintNot:                       "Matched a schema which it should not",
	ConstraintOneOf:                     "Failed to match exactly one schema",
	ConstraintRequired:                  "The property %s is required",
	ConstraintRequires:                  "The presence of the property %s requires that %s also be present",
	ConstraintPattern:                   "Does not match the regex pattern %s",
	ConstraintPregrex:                   "The pattern %s is invalid",
	ConstraintMinProperties:             "Must contain a minimum of %d properties",
	ConstraintMaxProperties:             "Must contain no more than %d properties",
	ConstraintPropertyNames:             "Property name %s is invalid",
	ConstraintType:                      "%s value found, but %s is required",
	ConstraintUniqueItems:               "There are no duplicates allowed in the array",
	ConstraintUnevaluatedItems:          "The item at index %d is not evaluated and the definition does not allow unevaluated items",
	ConstraintUnevaluatedProperties:     "The property %s is not evaluated and the definition does not allow unevaluated properties",
	ConstraintContentMediaType:          "Value is not valid with content media type",
	ConstraintContentEncoding:           "Value is not valid with content encoding",
}
