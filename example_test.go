package jsonschema_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	validator := jsonschema.NewValidator()
	schema := []byte(`{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type": "object",
		"required": ["name", "age"],
		"properties": {
			"name": { "type": "string", "minLength": 1 },
			"age": { "type": "integer", "minimum": 0 }
		}
	}`)
	document := []byte(`{"name": "Ada", "age": -1}`)

	result, err := validator.ValidateJSON(document, schema, jsonschema.CheckModeStrict)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Valid())
	for _, violation := range result.Errors() {
		fmt.Printf("%s (%s): %s\n", violation.Pointer, violation.Constraint.Name, violation.Message)
	}
	// Output:
	// false
	// /age (minimum): Must have a minimum value greater than or equal to 0
}

func ExampleValidator_ValidateJSON() {
	validator := jsonschema.NewValidator()
	document := []byte(`{"quantity":"2"}`)
	schema := []byte(`{"properties":{"quantity":{"type":"integer","minimum":1}}}`)
	result, err := validator.ValidateJSON(document, schema, jsonschema.CheckModeCoerceTypes)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Valid())
	fmt.Println(result.Value().(map[string]any)["quantity"])
	// Output:
	// true
	// 2
}
