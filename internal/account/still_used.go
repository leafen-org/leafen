package account

// StillUsed is what the server says of an account to whoever just took it
// out of one service (Checks.StillUsed): which others are open to it still.
type StillUsed struct {
	// Services are those the account uses and may open now, the documents
	// first and the others as the server mounts them.
	Services []UsedService
	// Administers says whoever asks administers the server, whose
	// administrators alone shut an account out of all of it at once.
	Administers bool
	// Account is the place on the server's page where whoever asks
	// deactivates the account for the whole server, a path; "" where they
	// can't: for anyone but its administrator, and of the server's owner.
	Account string
}

// UsedService is one of the server's services, by nothing but its name:
// what the account has in it, and how much, is the service's own to keep.
type UsedService struct {
	// Name is the server's name for it ("pages" for the documents), Called
	// what whoever asks calls it, in the language they read Leafen in.
	Name, Called string
}
