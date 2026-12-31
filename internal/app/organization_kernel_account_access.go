package app

// EndAccountAccess is the one way an account's every way in ends when
// someone else blocks it (account_access_end.go): an organization suspends
// it, deprovisions it or puts it up for deletion.
var EndAccountAccess = endAccountAccess

// EndAccountsAccess ends many accounts' every way in at once, as
// EndAccountAccess ends one's: a rule an organization turns on that holds
// its members to its single sign-on.
var EndAccountsAccess = endAccountsAccess

// AccountStandingChanged tells the open lists of people that an organization
// stopped an account or let it in again (account_standing_told.go).
var AccountStandingChanged = accountStandingChanged
