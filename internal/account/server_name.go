package account

import "errors"

var (
	// ErrNotServerAdministrator refuses what only the server's administrator
	// does: renaming it (Checks.RenameServer), reading how it lets people in
	// (Checks.SignInPosture).
	ErrNotServerAdministrator = errors.New("only the server's administrator does this")
	// ErrServerNameInvalid refuses a server name of more than one line or
	// more than 40 letters (Checks.RenameServer).
	ErrServerNameInvalid = errors.New("a server's name is one line of at most 40 letters")
)
