package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// shutdownServices is the services' part of the server's stop
// (leafenProductShutdown): each service that registered a Shutdown is
// stopped once — a service that answers under several prefixes registers
// the same stop with each — all at once, until ctx ends. A stop that fails
// says which service's it was.
func shutdownServices(ctx context.Context) error {
	seen := map[string]bool{}
	type stop struct {
		name     string
		shutdown func(context.Context) error
	}
	stops := []stop{}
	for _, service := range servicesOn() {
		if service.Shutdown == nil || seen[service.Name] {
			continue
		}
		seen[service.Name] = true
		stops = append(stops, stop{name: service.Name, shutdown: service.Shutdown})
	}
	results := make([]error, len(stops))
	var wait sync.WaitGroup
	for index, each := range stops {
		wait.Add(1)
		go func() {
			defer wait.Done()
			// A defect in a service's stop fails the stop (panic_guard.go).
			if err := guardedError(nil, "service stop", func() error { return each.shutdown(ctx) }); err != nil {
				results[index] = fmt.Errorf("leafen service %q: %w", each.name, err)
			}
		}()
	}
	wait.Wait()
	return errors.Join(results...)
}
