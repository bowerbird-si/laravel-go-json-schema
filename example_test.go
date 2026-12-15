package jsonschema_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-json-schema"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(jsonschema.Version != "")
	// Output: true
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
