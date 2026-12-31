package platform

import "context"

// Websites in an endpoint's pages: a shop's television shows a website among
// its films. An endpoint with pages that says "frames": true may hold any
// https page in an <iframe>, once the administrator opened it — which one the
// shop picks, so the manifest can't say. A page held there is in the endpoint
// page's sandbox: no origin, cookies, storage or login, and no way to move the
// page around it. It is asked for by the browser of whoever looks, never by
// the server, from where they are.
//
// What the endpoint's page knows it could so carry out in an address. It
// answers anyone, so that is what anyone may see; but what its callers log in
// to the app for is theirs, so such an endpoint is told no Authorization
// (serveEndpoint) and has no login of its own.

// checkFrames says why an endpoint can't have the frames it asks for.
func (endpoint endpointPart) checkFrames() string {
	if endpoint.Frames && !endpoint.Pages {
		return "shows websites only in pages of its own (pages)"
	}
	return ""
}

// framesOutside says an endpoint's pages may hold websites just now: not while
// every app's ways out are shut, or go through the server alone, as an app's
// screen then reaches none directly (throughServer).
func (service *Service) framesOutside(ctx context.Context, endpoint endpointPart) bool {
	return endpoint.Frames && !service.throughServer(ctx)
}
