package account

import "errors"

var (
	// ErrNotServerAdministrator refuses to rename the server for anyone but
	// its administrator (Checks.RenameServer).
	ErrNotServerAdministrator = errors.New("only the server's administrator renames the server")
	// ErrServerNameInvalid refuses a server name of more than one line or
	// more than 40 letters (Checks.RenameServer).
	ErrServerNameInvalid = errors.New("a server's name is one line of at most 40 letters")
)
