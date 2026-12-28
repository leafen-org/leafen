package app

// serverTunnelStatus is what the administrator's screen shows.
type serverTunnelStatus struct {
	Mode     string `json:"mode"`
	Address  string `json:"address"`
	HasToken bool   `json:"hasToken"`
	State    string `json:"state"`
	URL      string `json:"url,omitempty"`
	Failure  string `json:"failure,omitempty"`
	// What kind the failure, or the hold, is, said in the screen's words (server_tunnel_failure.go).
	FailureKind string `json:"failureKind,omitempty"`
	Since       int64  `json:"since,omitzero"`
	// What it is waiting for now (server_tunnel_stage.go).
	Stage string `json:"stage"`
	// The address the start settings give (LEAFEN_PUBLIC_URL), and whether
	// it is the server's address still: it is until a way out is chosen here
	// (server_tunnel_start_address.go).
	Configured      string `json:"configured,omitempty"`
	ConfiguredInUse bool   `json:"configuredInUse,omitzero"`
	// ConfiguredUnreached: that address no longer reaches the server, so the
	// links made with it lead nowhere (server_address_reaches_here.go).
	ConfiguredUnreached bool `json:"configuredUnreached,omitzero"`
	// PlainAddress: the address the server is at, where it is plain http on
	// the open internet, which keeps the messenger from other
	// organizations' servers (server_address_in_the_clear.go).
	PlainAddress string `json:"plainAddress,omitempty"`
	// The packaged app's own server, which takes only agents through the
	// tunnel (local_owner_tunnel.go).
	LocalOnly bool `json:"localOnly,omitzero"`
	// A certificate for the server's address it didn't get
	// (server_address_ct.go).
	CertificateAlert *addressCertificateAlert `json:"certificateAlert,omitempty"`
	// When the certificate logs were last read for the address, and last
	// couldn't be (server_address_ct_watch.go).
	CertificateWatch *addressCTWatchStatus `json:"certificateWatch,omitempty"`
	// The tunnels' door, which a tunnel of the administrator's own names as
	// its service, and whether one still reaches the server's own port
	// (server_tunnel_door.go).
	Door       string `json:"door,omitempty"`
	DoorMissed bool   `json:"doorMissed,omitzero"`
	// Tailscale: the public address it gave last, where the administrator
	// signs in or allows the public address while the server waits, and the
	// device name asked for when Tailscale gave another (an old device of
	// the same name is still there).
	TailscaleAddress string `json:"tailscaleAddress,omitempty"`
	TailscaleLogin   string `json:"tailscaleLogin,omitempty"`
	TailscaleAllow   string `json:"tailscaleAllow,omitempty"`
	TailscaleRenamed string `json:"tailscaleRenamed,omitempty"`
	// Tailscale's address is open but its name isn't in the public DNS yet
	// (server_tunnel_tailscale_published.go).
	TailscalePublishing bool `json:"tailscalePublishing,omitzero"`
	// The administrator's own address: the port the server takes HTTPS on
	// with its own certificate (0 behind their proxy), and what it found
	// there (server_address_tls.go).
	AddressTLSPort int                 `json:"addressTlsPort,omitzero"`
	AddressCheck   *serverAddressCheck `json:"addressCheck,omitempty"`
	// How live connections go at the server's address (server_address_live.go).
	LiveConnections *serverLiveConnections `json:"liveConnections,omitempty"`
	// How its certificate comes: "automatic" (the server gets it itself,
	// from AddressIssuer), "own" (the administrator's files) or none (their
	// proxy); the port of this computer outside port 443 is sent to for it —
	// for the certificate the server would get itself where none is chosen
	// yet; and a port it needed that another program holds
	// (server_address_acme.go, server_address_port_holder.go).
	AddressCertificate string           `json:"addressCertificate,omitempty"`
	AddressIssuer      string           `json:"addressIssuer,omitempty"`
	AddressForwardPort int              `json:"addressForwardPort,omitzero"`
	AddressPortHeld    *addressPortHeld `json:"addressPortHeld,omitempty"`
	// Earlier addresses forwarding to the current one, until when.
	Forwards []addressForward `json:"forwards,omitempty"`
	// While Leafen's own remote access is off, the outside addresses the
	// server was opened at all the same (server_reached_outside.go).
	ReachedFrom []serverReachedFrom `json:"reachedFrom,omitempty"`
	// The hosting platform the server knows it runs on, which serves it from
	// outside while Leafen's own way is off (setup_hosting_platform.go).
	Platform string `json:"platform,omitempty"`
}
