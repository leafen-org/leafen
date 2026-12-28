package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// tellServerSet tells the services that an administrator, by, set something of
// the server's own that what they keep may wait for: a service turned on, the
// mail server, whether apps connect to the outside. Told once it is saved,
// apart from the request, which never waits on it.
func tellServerSet(app core.App, by string) {
	for _, service := range servicesOn() {
		if service.ServerSet == nil {
			continue
		}
		go runGuarded(app, service.Name+" told of the server's settings", func() {
			ctx, done := context.WithTimeout(context.Background(), time.Minute)
			defer done()
			service.ServerSet(ctx, by)
		})
	}
}
