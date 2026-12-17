// Package media carries a huddle's sound and pictures with LiveKit: its
// server runs inside this one, at addresses of this computer alone but for
// its one port for media, started with the first huddle and stopped a while
// after the last. People's browsers speak to it through the messenger's own
// address: what they arrange over a websocket it hands on, and the media
// itself by whichever way opens first — straight to the port, where nothing
// stands between, or by TURN through the door the pages come by
// (internal/mediadoor), so nobody sets up a port, a name or a certificate.
// Where neither opens, the huddle's own websockets carry it (package huddle).
// Every build has LiveKit in it (media.go).
package media

// Place is where a person's browser meets LiveKit: the address, its word
// for who they are, and the ways there when none is straight.
type Place struct {
	Token string `json:"token"`
	// Ways are ICE servers as a browser takes them.
	Ways []Way `json:"ways"`
}

// Way is one ICE server.
type Way struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
}
