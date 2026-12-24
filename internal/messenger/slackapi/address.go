package slackapi

import (
	"context"
	"net/http"
)

// Who a call comes from, by address, as the server decided it for the
// request (its proxies read as the server trusts them): what an app's
// tokens may be kept to. A call the server makes itself — of an app's code
// it runs — comes from no address.

type addressKey struct{}

// addressed is a call's context that says the address it came from.
func (api *API) addressed(request *http.Request) context.Context {
	ctx := request.Context()
	if api.Address == nil {
		return ctx
	}
	return context.WithValue(ctx, addressKey{}, api.Address(request))
}

// AddressOf is the address a call came from, "" where none is known.
func AddressOf(ctx context.Context) string {
	address, _ := ctx.Value(addressKey{}).(string)
	return address
}
