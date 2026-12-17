package slackapi

import (
	"reflect"
	"strings"
)

// Answer is a method's answer from a record of its fields, as a contract
// writes one (contracts/messenger-*-wire.json): each field under its JSON
// name, one marked omitempty or omitzero left out at nothing, as
// encoding/json leaves it out of the record itself. The values stay as they
// are — another record inside is written as JSON writes it.
func Answer(fields any) Result {
	value := reflect.ValueOf(fields)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		panic("slackapi: an answer is a record of its fields")
	}
	result := Result{}
	for at := range value.NumField() {
		field := value.Type().Field(at)
		tag, written := field.Tag.Lookup("json")
		name, options, _ := strings.Cut(tag, ",")
		if !field.IsExported() || name == "-" && options == "" {
			continue
		}
		if !written || name == "" {
			name = field.Name
		}
		one := value.Field(at)
		if left(one, ","+options+",") {
			continue
		}
		result[name] = one.Interface()
	}
	return result
}

// left says whether a field its options leave out at nothing holds nothing:
// omitzero at Go's zero; omitempty at false, 0, nil or an empty string, list
// or map, never a record.
func left(value reflect.Value, options string) bool {
	if strings.Contains(options, ",omitzero,") && value.IsZero() {
		return true
	}
	if !strings.Contains(options, ",omitempty,") {
		return false
	}
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Struct:
		return false
	}
	return value.IsZero()
}
