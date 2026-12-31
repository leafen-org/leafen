package bringin

import "context"

// What came in and is put in another service here, a page's file saved to the
// drive, is still from outside there. The server says so in the context of the
// request it makes inside itself; no request from anywhere else can.

type carriedKey struct{}

// Carrying is a context whose request puts somewhere what came by a bringing
// in, "" for one not kept.
func Carrying(ctx context.Context, of string) context.Context {
	return context.WithValue(ctx, carriedKey{}, of)
}

// Carried is the bringing in what a request puts came by, false for what is
// from here.
func Carried(ctx context.Context) (string, bool) {
	of, carried := ctx.Value(carriedKey{}).(string)
	return of, carried
}
