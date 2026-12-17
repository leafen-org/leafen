package slackapi

import (
	"encoding/json"
	"reflect"
	"strings"
)

var marshaler = reflect.TypeFor[json.Marshaler]()

// Fields is a record of a contract (contracts/messenger-*-wire.json) as the
// fields of a JSON object, the way what is passed on inside the server — a
// message on the live line, in an event for the apps, in another answer —
// carries it: each field under its JSON name, left out where encoding/json
// leaves it out, a record inside as its fields in turn, a list of records
// as a list of theirs, a pointer as what it points at. Everything else is
// the value itself. Written as JSON, it is what the record is written as.
func Fields(record any) map[string]any {
	value := reflect.ValueOf(record)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		panic("slackapi: fields are of a record")
	}
	return fieldsOf(value)
}

func fieldsOf(value reflect.Value) map[string]any {
	fields := map[string]any{}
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
		fields[name] = plainOf(one)
	}
	return fields
}

// plainOf is a field's value as Fields carries it.
func plainOf(value reflect.Value) any {
	if value.Kind() != reflect.Interface && value.Type().Implements(marshaler) {
		return value.Interface()
	}
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return nil
		}
		return plainOf(value.Elem())
	case reflect.Struct:
		return fieldsOf(value)
	case reflect.Slice:
		if !holdsRecords(value.Type().Elem()) {
			return value.Interface()
		}
		if value.IsNil() {
			return []map[string]any(nil)
		}
		list := make([]map[string]any, value.Len())
		for at := range value.Len() {
			list[at], _ = plainOf(value.Index(at)).(map[string]any)
		}
		return list
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String || !holdsRecords(value.Type().Elem()) || value.IsNil() {
			return value.Interface()
		}
		each := make(map[string]any, value.Len())
		for keys := value.MapRange(); keys.Next(); {
			each[keys.Key().String()] = plainOf(keys.Value())
		}
		return each
	}
	return value.Interface()
}

// holdsRecords says whether a list's or a map's values are records (or
// pointers to them), which Fields carries as their fields.
func holdsRecords(kind reflect.Type) bool {
	if kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	return kind.Kind() == reflect.Struct && !kind.Implements(marshaler) && !reflect.PointerTo(kind).Implements(marshaler)
}
