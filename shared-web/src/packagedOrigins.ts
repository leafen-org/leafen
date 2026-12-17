// The origins of Leafen's packaged client's own page (Wails' asset server):
// a custom scheme on macOS and iOS, a reserved local host name on Windows and
// Android. The phone app draws the pages there, and a service's screen this
// server serves in a frame of such a page talks to it across the two origins.
// The same list as the server's (internal/app/packaged_client.go) and the
// pages' (web/src/lib/packagedOrigins.ts).
export const PACKAGED_ORIGINS = ["wails://localhost", "http://wails.localhost", "https://wails.localhost"];
