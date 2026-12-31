package account

import (
	"encoding/base64"
	"strings"
	"time"
)

// Account is one of the server's accounts, a person's, as Checks.Accounts
// reads it.
type Account struct {
	// UserID is the account's ID, the one ID every service names a person by.
	UserID string
	// Name and Email are as the account has them now; Email is "" for one
	// without an address.
	Name, Email string
	// Proven is whether the server has proven Email theirs, as
	// Checks.AccountByEmail asks of an address before it names anyone by it.
	// An account may hold one it only claimed — a server that sends no mail
	// takes a sign-up's address as typed: show it, but never take its holder
	// for whoever the address is another's word for.
	Proven bool
	// Addresses are the other addresses the server has proven theirs.
	Addresses []string
	// Vouched are those of all their addresses whose domain says where they
	// are from: the ones proven theirs, and those another's word gave them —
	// an administrator's, or that of the invitation one of the company sent to
	// it. One they typed as they signed up, or added since, isn't among them
	// until it is proven: ask these, never Email, of what a domain lets in.
	Vouched []string
	// Photo is the path their picture answers at, a photo or the icon they
	// picked, "" for one shown by the first letter of their name. Anyone who
	// has the path may load it.
	Photo string
	// Suspended is one that may not act now (Checks.MayAct): the server's
	// administrator turned it off or an organization suspended it.
	Suspended bool
	// Administrator is the server's administrator.
	Administrator bool
	// Guest is someone from outside the company the server belongs to, here
	// for what was shared with them: a page's guest, a messenger channel's,
	// a drive item's visitor. No one of the company made them a member
	// anywhere on the server — of a workspace of the documents, nor of a
	// service that has members (Standings) —, and that another guest did
	// makes them none; they aren't its administrator, and no address
	// proven theirs is on its verified domains. Someone whose invitation
	// made their account stays a guest though they start a workspace of
	// their own, and once what was shared with them is taken back, until
	// one of the company makes them a member. An account that is in nothing yet and was
	// invited to nothing isn't one. AccountsVersion changes with it.
	Guest bool
	// Created is when it was made.
	Created time.Time
	// Place is the person's place in the company, empty for one no
	// directory sends.
	Place Place
}

// Place is a person's place in the company and how they are reached there, as
// its directory sends it over SCIM: RFC 7643's title, userType, phoneNumbers
// and enterprise extension.
type Place struct {
	Title, Department, Division, Organization, CostCenter, EmployeeNumber string
	// Manager is the account of the person they answer to, "" for none the
	// server knows.
	Manager string
	// UserType is what kind of employee they are.
	UserType string
	// WorkPhone and MobilePhone are the numbers as they are dialed.
	WorkPhone, MobilePhone string
	// AlternateEmail is another address of theirs. The server has not proven
	// it theirs, and it says nothing of who they are or may see.
	AlternateEmail string
}

// AccountsWanted is which accounts Checks.Accounts reads: all of them by
// default, or only those narrowed to.
type AccountsWanted struct {
	// After is where to go on from: the After of the last account read, ""
	// for the first page.
	After string
	// Most is how many at most, up to MostAccounts.
	Most int
	// IDs, when there are some, are the only accounts wanted.
	IDs []string
	// Groups, when there are some, are the company's groups one of which
	// the people wanted are in (CompanyGroup.ID).
	Groups []string
	// Find, when set, keeps to people a word of whose name, or one of whose
	// addresses, starts with it, whatever its case. In a request an installed
	// app makes as someone (Identity.App), which is told no one's address,
	// only that person is found by theirs.
	Find string
	// Address, when set, keeps to the person whose address it is, whole and
	// whatever its case.
	Address string
	// Named, when set, keeps to people whose whole name it is, whatever its
	// case.
	Named string
	// Off keeps to those who may not act now (Account.Suspended).
	Off bool
}

// MostAccounts is the most one page of Checks.Accounts holds.
const MostAccounts = 500

// After is where a page that goes on from this account starts
// (AccountsWanted.After).
func (account Account) After() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.ToLower(account.Email) + "\x00" + account.UserID))
}

// AfterAccount reads an After: the address and ID of the account to go on
// from; false for what isn't one.
func AfterAccount(after string) (email, userID string, ok bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(after)
	if err != nil {
		return "", "", false
	}
	email, userID, ok = strings.Cut(string(decoded), "\x00")
	return email, userID, ok && userID != ""
}
