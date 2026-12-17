package organization

import leafen "leafen.org/leafen/internal/app"

// managedUserDeletionBlocked refuses a deletion what its preview names keeps
// from going ahead, saying which as an administrator reads it of someone
// else (2026-12-13: every one read as an organization holding other people's
// workspaces, a legal hold too).
type managedUserDeletionBlocked struct{ blocker string }

func (blocked managedUserDeletionBlocked) Error() string { return errorCodeManagedUserDeletionBlocked }

func (blocked managedUserDeletionBlocked) Is(target error) bool {
	return target == errManagedUserDeletionBlocked
}

func (blocked managedUserDeletionBlocked) message() string {
	switch blocked.blocker {
	case leafen.AccountDeletionBlockerLastAdministrator:
		return "This person is the server's only administrator; someone else is made an administrator before their account goes."
	case leafen.AccountDeletionBlockerServerOwner:
		return "This person is the server's owner; they hand the server's ownership to another administrator before their account goes."
	case leafen.AccountDeletionBlockerLegalHold:
		return "A legal hold keeps one of this person's workspaces; their organization releases it before their account goes."
	case leafen.AccountDeletionBlockerLegalHoldCustodian:
		return "A legal hold names this person; their organization releases it before their account goes."
	case leafen.AccountDeletionBlockerServiceOwnership, leafen.AccountDeletionBlockerServiceLegalHold:
		return "A service beside the pages keeps this account; " + managedUsersPath + "/{userId}/deletion names it and why."
	}
	return "This person owns an organization with other people's workspaces; a server administrator deletes the account."
}
