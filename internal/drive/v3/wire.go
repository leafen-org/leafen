package v3

import (
	"encoding"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
)

// The drive answers with the records its contracts write
// (contracts/drive-*-wire.json), and a request's fields parameter keeps some
// of a record's fields, at any depth. written turns the records in an answer
// into the objects the fields are kept from: each field under its JSON name,
// one marked omitempty or omitzero left out at nothing, as encoding/json
// leaves it out of the record itself, a record inside one written so too.
// What isn't a record stays as it is, and the answer writes as the record
// would.

var (
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

func written(value any) any {
	if value == nil {
		return nil
	}
	switch value := value.(type) {
	case map[string]any:
		if value == nil {
			return value
		}
		kept := make(map[string]any, len(value))
		for name, inner := range value {
			kept[name] = written(inner)
		}
		return kept
	case []any:
		if value == nil {
			return value
		}
		kept := make([]any, len(value))
		for at, inner := range value {
			kept[at] = written(inner)
		}
		return kept
	case string, bool, int, int64, float64:
		return value
	}
	return writtenValue(reflect.ValueOf(value))
}

func writtenValue(value reflect.Value) any {
	if !value.IsValid() {
		return nil
	}
	kind := value.Kind()
	if kind == reflect.Interface || kind == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		if kind == reflect.Pointer && marshals(value.Type()) {
			return value.Interface()
		}
		return writtenValue(value.Elem())
	}
	if marshals(value.Type()) {
		return value.Interface()
	}
	switch kind {
	case reflect.Struct:
		return writtenRecord(value)
	case reflect.Slice:
		if value.IsNil() || value.Type().Elem().Kind() == reflect.Uint8 {
			return value.Interface()
		}
		fallthrough
	case reflect.Array:
		kept := make([]any, value.Len())
		for at := range value.Len() {
			kept[at] = writtenValue(value.Index(at))
		}
		return kept
	case reflect.Map:
		if value.IsNil() || value.Type().Key().Kind() != reflect.String {
			return value.Interface()
		}
		kept := make(map[string]any, value.Len())
		for each := value.MapRange(); each.Next(); {
			kept[each.Key().String()] = writtenValue(each.Value())
		}
		return kept
	}
	return value.Interface()
}

// marshals says whether a type writes itself, which written leaves to it.
func marshals(of reflect.Type) bool {
	if known, ok := marshalling.Load(of); ok {
		return known.(bool)
	}
	itself := of.Implements(jsonMarshaler) || of.Implements(textMarshaler) ||
		of.Kind() != reflect.Pointer && (reflect.PointerTo(of).Implements(jsonMarshaler) || reflect.PointerTo(of).Implements(textMarshaler))
	marshalling.Store(of, itself)
	return itself
}

// writtenRecord is a record's fields by their JSON names. A struct that
// takes in another (an embedded field) or writes a field as a string
// (,string) is left whole to encoding/json.
func writtenRecord(value reflect.Value) any {
	layout := recordLayoutOf(value.Type())
	if layout.whole {
		return value.Interface()
	}
	kept := make(map[string]any, len(layout.fields))
	for _, field := range layout.fields {
		one := value.Field(field.at)
		if leftOut(one, field.omitzero, field.omitempty) {
			continue
		}
		kept[field.name] = writtenValue(one)
	}
	return kept
}

// recordLayout is how a type's fields are written, read once for each type:
// each written field's place, JSON name and what leaves it out, or whole for
// a struct left to encoding/json.
type recordLayout struct {
	whole  bool
	fields []recordField
}

type recordField struct {
	at                  int
	name                string
	omitzero, omitempty bool
}

var (
	layouts     sync.Map // reflect.Type → *recordLayout
	marshalling sync.Map // reflect.Type → bool
)

func recordLayoutOf(of reflect.Type) *recordLayout {
	if known, ok := layouts.Load(of); ok {
		return known.(*recordLayout)
	}
	layout := &recordLayout{}
	for at := range of.NumField() {
		field := of.Field(at)
		tag, tagged := field.Tag.Lookup("json")
		name, options, _ := strings.Cut(tag, ",")
		options = "," + options + ","
		if field.Anonymous || strings.Contains(options, ",string,") {
			layout = &recordLayout{whole: true}
			break
		}
		if !field.IsExported() || name == "-" && options == ",," {
			continue
		}
		if !tagged || name == "" {
			name = field.Name
		}
		layout.fields = append(layout.fields, recordField{at: at, name: name,
			omitzero: strings.Contains(options, ",omitzero,"), omitempty: strings.Contains(options, ",omitempty,")})
	}
	known, _ := layouts.LoadOrStore(of, layout)
	return known.(*recordLayout)
}

// leftOut says whether a field its options leave out at nothing holds
// nothing: omitzero at Go's zero; omitempty at false, 0, nil or an empty
// string, list or map, never a record.
func leftOut(value reflect.Value, omitzero, omitempty bool) bool {
	if omitzero && value.IsZero() {
		return true
	}
	if !omitempty {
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
