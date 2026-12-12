package app

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
)

// An Admin API request body is read whole before it is refused: every value
// of the wrong kind, at any depth, every key the request doesn't take where
// it takes no others, and then every value its own checks refuse are told in
// one refusal, so a caller fixes them all at once (2026-12-10: a legal hold
// took three calls, each refusal naming the next field).

// notionAdminBodyTaker is a value an Admin API body reads its own way, and
// the JSON kinds it takes: 's' string, 'n' number, 'b' boolean, 'a' array,
// 'o' object, 'z' null.
type notionAdminBodyTaker interface{ NotionAdminBodyTakes() string }

var notionAdminBodyTakerType = reflect.TypeOf((*notionAdminBodyTaker)(nil)).Elem()

// notionAdminBody is what was refused in a request body read by
// readNotionAdminBody: each reason in the body's order, and the top-level
// keys whose values didn't go in.
type notionAdminBody struct {
	reasons []string
	wrong   map[string]bool
}

// readNotionAdminBody reads raw, one JSON object, into target (a pointer to
// a struct): each value that fits goes in, and each that doesn't is a
// reason, as is each key target doesn't take when strict. A body that isn't
// one JSON object is refused at once, with sentinel and why.
func readNotionAdminBody(raw []byte, target any, sentinel error, strict bool) (*notionAdminBody, error) {
	value, err := parseNotionValue(raw)
	switch {
	case len(strings.TrimSpace(string(raw))) == 0:
		return nil, notionAdminInvalid(sentinel, "The body is empty or cut short.")
	case errors.Is(err, errNotionValueNotJSON):
		return nil, notionAdminInvalid(sentinel, "The body holds more than one JSON value.")
	case errors.Is(err, io.ErrUnexpectedEOF):
		return nil, notionAdminInvalid(sentinel, "The body is empty or cut short.")
	case err != nil:
		return nil, notionAdminInvalid(sentinel, "The body isn't valid JSON.")
	case value.kind != 'o':
		return nil, notionAdminInvalid(sentinel, "The body takes a JSON object, not `"+notionShownValue(value)+"`.")
	}
	body := &notionAdminBody{wrong: map[string]bool{}}
	fields := map[string]notionGoField{}
	notionGoStructFields(reflect.TypeOf(target).Elem(), fields)
	members := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, notionAdminInvalid(sentinel, "The body isn't valid JSON.")
	}
	for _, key := range value.keys {
		field, found := notionAdminBodyField(fields, key)
		if !found {
			if strict {
				body.wrong[key] = true
				body.Refuse(notionFaultLine("body."+key, []string{"not present"}, notionShownValue(value.fields[key])))
			}
			continue
		}
		if faults := notionAdminValueFaults(field.field.Type, value.fields[key], "body."+key, strict); len(faults) > 0 {
			body.wrong[key] = true
			body.reasons = append(body.reasons, faults...)
			continue
		}
		// Each key on its own, so one a value's own reading refuses leaves
		// the others read.
		single, err := json.Marshal(map[string]json.RawMessage{key: members[key]})
		if err == nil {
			err = json.Unmarshal(single, target)
		}
		if err != nil {
			// A value read its own way says what it takes ("takes …").
			reason := notionAdminValidationReason(err)
			if strings.HasPrefix(reason, "takes ") {
				reason = "body." + key + " " + reason + ", not `" + notionShownValue(value.fields[key]) + "`."
			}
			body.wrong[key] = true
			body.Refuse(reason)
		}
	}
	return body, nil
}

// notionAdminBodyField is the field a body's key goes in, matched in any
// case as encoding/json matches it.
func notionAdminBodyField(fields map[string]notionGoField, key string) (notionGoField, bool) {
	if field, found := fields[key]; found {
		return field, true
	}
	for name, field := range fields {
		if strings.EqualFold(name, key) {
			return field, true
		}
	}
	return notionGoField{}, false
}

// notionAdminValueFaults is every place in value, at path, of a kind target
// doesn't take; a null fits wherever a value may be left out, as reading
// it leaves the field empty for the request's own checks.
func notionAdminValueFaults(target reflect.Type, value *notionValue, path string, strict bool) []string {
	for target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	if target.Implements(notionAdminBodyTakerType) || reflect.PointerTo(target).Implements(notionAdminBodyTakerType) {
		takes := reflect.New(target).Interface().(notionAdminBodyTaker).NotionAdminBodyTakes()
		if strings.IndexByte(takes, value.kind) >= 0 {
			return nil
		}
		return []string{notionFaultLine(path, notionAdminKindWords(takes), notionShownValue(value))}
	}
	if value.kind == 'z' || target == notionRawMessageType || target.Kind() == reflect.Interface ||
		reflect.PointerTo(target).Implements(notionUnmarshalerType) {
		return nil
	}
	takes := ""
	switch target.Kind() {
	case reflect.Struct, reflect.Map:
		takes = "o"
	case reflect.Slice, reflect.Array:
		takes = "a"
	case reflect.String:
		takes = "s"
	case reflect.Bool:
		takes = "b"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		takes = "n"
	default:
		return nil
	}
	if takes[0] != value.kind {
		return []string{notionFaultLine(path, notionAdminKindWords(takes), notionShownValue(value))}
	}
	faults := []string{}
	switch target.Kind() {
	case reflect.Struct:
		fields := map[string]notionGoField{}
		notionGoStructFields(target, fields)
		for _, key := range value.keys {
			field, found := notionAdminBodyField(fields, key)
			if !found {
				if strict {
					faults = append(faults, notionFaultLine(path+"."+key, []string{"not present"}, notionShownValue(value.fields[key])))
				}
				continue
			}
			faults = append(faults, notionAdminValueFaults(field.field.Type, value.fields[key], path+"."+key, strict)...)
		}
	case reflect.Map:
		for _, key := range value.keys {
			faults = append(faults, notionAdminValueFaults(target.Elem(), value.fields[key], path+"."+key, strict)...)
		}
	case reflect.Slice, reflect.Array:
		for index, item := range value.items {
			faults = append(faults, notionAdminValueFaults(target.Elem(), item, path+"["+strconv.Itoa(index)+"]", strict)...)
		}
	}
	return faults
}

func notionAdminKindWords(takes string) []string {
	words := make([]string, 0, len(takes))
	for _, kind := range takes {
		switch kind {
		case 's':
			words = append(words, "a string")
		case 'n':
			words = append(words, "a number")
		case 'b':
			words = append(words, "a boolean")
		case 'a':
			words = append(words, "an array")
		case 'o':
			words = append(words, "an object")
		case 'z':
			words = append(words, "null")
		}
	}
	return words
}

// WrongKey is whether the body's key had a value that didn't go in: its
// request's own checks leave it, already refused.
func (body *notionAdminBody) WrongKey(key string) bool { return body.wrong[key] }

// Refuse adds why the request is refused.
func (body *notionAdminBody) Refuse(reason string) {
	body.reasons = append(body.reasons, reason)
}

// RefuseField adds why the request is refused for the body's key, unless
// its value didn't go in and is refused for that already.
func (body *notionAdminBody) RefuseField(key, reason string) {
	if !body.wrong[key] {
		body.Refuse(reason)
	}
}

// Refusal is the request's refusal with sentinel naming every reason, or
// nil when there is none.
func (body *notionAdminBody) Refusal(sentinel error) error {
	switch len(body.reasons) {
	case 0:
		return nil
	case 1:
		return notionAdminInvalid(sentinel, body.reasons[0])
	}
	return notionAdminInvalid(sentinel, "Fix each of these:\n"+strings.Join(body.reasons, "\n"))
}
