package appframe

// PackagedOrigins are the origins of Leafen's packaged client's own page
// (Wails' asset server): a custom scheme on macOS and iOS, a reserved local
// host name on Windows and Android. The phone app draws the pages there, so
// what a page frames — an app's place in it, an app's own screen inside
// that — is served to these pages beside the server's own: every page
// around a frame is held to its frame-ancestors, and the server's addresses
// never match a wails:// one. The browser's side has the same list
// (shared-web/src/packagedOrigins.ts, web/src/lib/packagedOrigins.ts).
var PackagedOrigins = []string{"wails://localhost", "http://wails.localhost", "https://wails.localhost"}
