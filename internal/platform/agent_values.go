package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
)

// What a person's agent gives an app where the app takes a person or a file:
// a place in an action's input whose schema says "format": "leafen-person"
// takes a name or an email address as well as an ID, and its worker is always
// given the ID (personNamed); one that says "leafen-file" takes a file the
// agent has, and its worker is given one of the app's own. A screen gives its
// app IDs already, so nothing it sends is read this way, nor anything of an
// action whose schema names neither.
const (
	personFormat = "leafen-person"
	fileFormat   = "leafen-file"
)

// valueShape is what is read of a JSON Schema to find those places.
type valueShape struct {
	Format     string                `json:"format"`
	Properties map[string]valueShape `json:"properties"`
	Items      *valueShape           `json:"items"`
	AnyOf      []valueShape          `json:"anyOf"`
	OneOf      []valueShape          `json:"oneOf"`
	Enum       []any                 `json:"enum"`
	Const      any                   `json:"const"`
}

// shapes are the shapes one value may take, where a shape gives several.
func (shape valueShape) shapes() []valueShape { return slices.Concat(shape.AnyOf, shape.OneOf) }

// names says whether anything in a shape is given by name.
func (shape valueShape) names() bool { return shape.takes(personFormat) || shape.takes(fileFormat) }

// takes says whether anything in a shape is of a format.
func (shape valueShape) takes(format string) bool {
	if shape.Format == format || shape.Items != nil && shape.Items.takes(format) {
		return true
	}
	for _, each := range shape.Properties {
		if each.takes(format) {
			return true
		}
	}
	return slices.ContainsFunc(shape.shapes(), func(each valueShape) bool { return each.takes(format) })
}

// agentInput is an action's input as its worker is given it, from what an
// agent sent: an error is unmeant's for what names nothing here, or several.
func (service *Service) agentInput(ctx context.Context, by giving, given agentAction, input json.RawMessage) (json.RawMessage, error) {
	shape := valueShape{}
	if len(given.Input) == 0 || json.Unmarshal(given.Input, &shape) != nil || !shape.names() {
		return input, nil
	}
	reads := json.NewDecoder(bytes.NewReader(input))
	// A number stays as it was written.
	reads.UseNumber()
	sent := any(nil)
	if err := reads.Decode(&sent); err != nil {
		return nil, errInputInvalid
	}
	read, err := service.agentValue(ctx, by, shape, sent)
	if err != nil {
		return nil, err
	}
	return json.Marshal(read)
}

func (service *Service) agentValue(ctx context.Context, by giving, shape valueShape, value any) (any, error) {
	var err error
	switch held := value.(type) {
	case string:
		switch shape.Format {
		case personFormat:
			return service.personNamed(ctx, by.identity, held)
		case fileFormat:
			return service.fileGiven(ctx, by, held)
		}
	case []any:
		if shape.Items != nil {
			for index := range held {
				if held[index], err = service.agentValue(ctx, by, *shape.Items, held[index]); err != nil {
					return nil, err
				}
			}
		}
	case map[string]any:
		for name, each := range shape.Properties {
			if inside, there := held[name]; there {
				if held[name], err = service.agentValue(ctx, by, each, inside); err != nil {
					return nil, err
				}
			}
		}
	}
	// One of several shapes: a value one of them spells out is that value, and
	// else the first that takes a name reads it.
	among := shape.shapes()
	if slices.ContainsFunc(among, func(each valueShape) bool {
		return slices.ContainsFunc(each.Enum, func(one any) bool { return reflect.DeepEqual(one, value) }) || each.Const != nil && reflect.DeepEqual(each.Const, value)
	}) {
		return value, nil
	}
	if at := slices.IndexFunc(among, valueShape.names); at >= 0 {
		return service.agentValue(ctx, by, among[at], value)
	}
	return value, nil
}
