package slackapi

import (
	"bytes"
	"context"
	"encoding/json"
)

// After puts after behind a method already handled: what it answers for an
// answer the method gave, the call answers in its place.
func (api *API) After(name string, after func(ctx context.Context, call *Call, result Result) (Result, error)) {
	method, ok := api.methods[name]
	if !ok {
		panic("slackapi: " + name + " isn't handled")
	}
	run := method.Run
	method.Run = func(ctx context.Context, call *Call) (Result, error) {
		result, err := run(ctx, call)
		if err != nil {
			return result, err
		}
		return after(ctx, call, result)
	}
	api.methods[name] = method
}

// Plain is a value as its JSON says it — objects as maps, arrays as slices,
// numbers as they are written —, an answer's lists none of them missing, as
// the answer writes them.
func Plain(value any) (any, error) {
	if result, ok := value.(Result); ok {
		value = map[string]any(result)
	}
	shown, _ := listed(value)
	encoded, err := json.Marshal(shown)
	if err != nil {
		return nil, err
	}
	var plain any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	return plain, decoder.Decode(&plain)
}
