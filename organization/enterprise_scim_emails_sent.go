package organization

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
)

// The addresses a directory sends of a person, and what of them is whose. The
// primary is the one their account logs in with; each other on the
// connection's verified domains is their account's as well. Beside that, the
// first other one is what a directory calls their other address — a private
// one, mostly, on a domain that is no one's here —: it is kept with the
// person, for their profile, and logs no one in.

// scimEmail is an address with what the directory calls it: work, home or
// other, "" for nothing. Unsaid is one the account holds that the directory
// isn't known to have sent; it is never taken for the other address it did.
type scimEmail struct {
	Email    string
	Primary  bool
	Verified bool
	Type     string
	Unsaid   bool
}

// account is the address as an account holds it.
func (each scimEmail) account() leafen.AccountEmailAddress {
	return leafen.AccountEmailAddress{Email: each.Email, Primary: each.Primary, Verified: each.Verified}
}

// called is what a directory finds the address by: what it calls it or, of one
// it isn't known to have sent, what it is answered as (scimUserResource).
func (each scimEmail) called() string {
	if each.Unsaid {
		return "work"
	}
	return each.Type
}

// scimSentEmails is what is kept of the addresses beside the account's own.
type scimSentEmails struct {
	// EmailType is what the directory calls the address they log in with.
	EmailType          string `db:"email_type"`
	AlternateEmail     string `db:"alternate_email"`
	AlternateEmailType string `db:"alternate_email_type"`
}

// typeOf is what the directory calls one of a person's addresses, "" for one
// it isn't known to have sent.
func (said scimSentEmails) typeOf(email string, primary bool) string {
	if primary {
		return cmp.Or(said.EmailType, "work")
	}
	if email == said.AlternateEmail {
		return cmp.Or(said.AlternateEmailType, "other")
	}
	return ""
}

// keepEmails has a person's profile say what the emails sent with it do, or
// what it said, where none were sent.
func (contact *scimContact) keepEmails(said scimSentEmails, plan *scimEmailPlan) {
	contact.scimSentEmails = said
	if plan != nil {
		contact.scimSentEmails = plan.Said
	}
}

type scimEmailPlan struct {
	Addresses []leafen.AccountEmailAddress
	Said      scimSentEmails
	Revision  string
}

func parseSCIMEmails(value any) ([]scimEmail, error) {
	values, ok := value.([]interface{})
	if !ok || len(values) > leafen.AccountSecondaryEmailLimit+1 {
		return nil, scimRefusal(scimErrors.ScimErrorInvalidValue, fmt.Sprintf("emails must be a list of at most %d addresses.", leafen.AccountSecondaryEmailLimit+1))
	}
	addresses := []scimEmail{}
	seen := map[string]bool{}
	primary := false
	for _, raw := range values {
		entry, ok := raw.(map[string]interface{})
		if !ok {
			return nil, scimRefusal(scimErrors.ScimErrorInvalidValue, "Each entry of emails must be an object.")
		}
		address, ok := entry["value"].(string)
		if !ok {
			return nil, scimRefusal(scimErrors.ScimErrorInvalidValue, "Each entry of emails needs value: an email address.")
		}
		email, valid := leafen.NormalizeEmailIdentity(address)
		if !valid || seen[email] {
			return nil, scimRefusal(scimErrors.ScimErrorInvalidValue, "Each entry of emails needs a valid email address, each once.")
		}
		isPrimary, _ := entry["primary"].(bool)
		if isPrimary && primary {
			return nil, scimRefusal(scimErrors.ScimErrorInvalidValue, "Only one entry of emails can be primary.")
		}
		kind := ""
		if err := putSCIMText(&kind, "emails.type", entry["type"]); err != nil {
			return nil, err
		}
		primary = primary || isPrimary
		seen[email] = true
		addresses = append(addresses, newSCIMEmail(email, kind, isPrimary))
	}
	return addresses, nil
}

func newSCIMEmail(email, kind string, primary bool) scimEmail {
	return scimEmail{Email: email, Primary: primary, Verified: true, Type: kind}
}

// takenEmails parts the addresses sent of a person whose account logs in with
// primary into those their account takes and what is kept of the rest. named
// is the address the user's userName is, "" where it isn't one: a list that
// leaves it out, and calls none primary, takes it from no one.
func (handler *enterpriseSCIMUserHandler) takenEmails(primary, named string, sent []scimEmail) ([]leafen.AccountEmailAddress, scimSentEmails, error) {
	flagged := slices.ContainsFunc(sent, func(each scimEmail) bool { return each.Primary })
	taken, said, held := []leafen.AccountEmailAddress{}, scimSentEmails{}, false
	for _, each := range sent {
		if each.Primary || !flagged && each.Email == primary {
			taken, held = append(taken, each.account()), true
			said.EmailType = each.Type
			continue
		}
		if said.AlternateEmail == "" && !each.Unsaid {
			said.AlternateEmail, said.AlternateEmailType = each.Email, each.Type
		}
		switch err := requireConnectionDomain(handler.app, handler.connectionID, each.Email); {
		case err == nil:
			taken = append(taken, each.account())
		case !errors.Is(err, errConnectionDomainNotVerified):
			return nil, said, err
		}
	}
	if !held && named != "" {
		taken = append(taken, leafen.AccountEmailAddress{Email: named, Verified: true})
	}
	return taken, said, nil
}

// emailPlan is what a whole user's emails, sent of a person there is, come to.
func (handler *enterpriseSCIMUserHandler) emailPlan(user *core.Record, userName, value any) (*scimEmailPlan, error) {
	sent, err := parseSCIMEmails(value)
	if err != nil {
		return nil, err
	}
	state, err := leafen.AccountEmailSnapshot(handler.app, user)
	if err != nil {
		return nil, err
	}
	primary, named := leafen.NormalizePageShareEmail(user.Email()), ""
	if text, _ := userName.(string); strings.EqualFold(strings.TrimSpace(text), primary) {
		named = primary
	}
	plan := &scimEmailPlan{Revision: state.Revision}
	plan.Addresses, plan.Said, err = handler.takenEmails(primary, named, sent)
	return plan, err
}

// keptEmails are the addresses a patch changes: the account's own on the
// connection's verified domains, and the other one the directory sent.
func (handler *enterpriseSCIMUserHandler) keptEmails(held []leafen.AccountEmailAddress, said scimSentEmails) []scimEmail {
	kept := []scimEmail{}
	for _, address := range held {
		if requireConnectionDomain(handler.app, handler.connectionID, address.Email) == nil {
			kind := said.typeOf(address.Email, address.Primary)
			kept = append(kept, scimEmail{Email: address.Email, Primary: address.Primary, Verified: address.Verified, Type: kind, Unsaid: kind == ""})
		}
	}
	if said.AlternateEmail != "" && !slices.ContainsFunc(kept, func(each scimEmail) bool { return each.Email == said.AlternateEmail }) {
		kept = append(kept, newSCIMEmail(said.AlternateEmail, said.typeOf(said.AlternateEmail, false), false))
	}
	return kept
}

// patchTypedEmail applies an operation that names an address by what the
// directory calls it, or by its being primary, rather than by the address
// itself — emails[type eq "work"].value —, false for one that doesn't.
func patchTypedEmail(addresses []scimEmail, operation scim.PatchOperation) (bool, []scimEmail, error) {
	called, _ := scimFilterValue(operation.Path.ValueExpression, "type")
	kind, typed := called.(string)
	first, _ := scimFilterValue(operation.Path.ValueExpression, "primary")
	primary := scimTrue(first)
	if part := operation.Path.SubAttributeName(); !typed && !primary || part != "" && !strings.EqualFold(part, "value") {
		return false, addresses, nil
	}
	at := slices.IndexFunc(addresses, func(each scimEmail) bool { return each.Primary })
	theirs := "work"
	if at >= 0 {
		theirs = addresses[at].Type
	}
	// One said not to be the primary isn't, whatever it is called.
	primary = primary || first == nil && strings.EqualFold(kind, theirs)
	if operation.Op == scim.PatchOperationRemove {
		return true, slices.DeleteFunc(slices.Clone(addresses), func(each scimEmail) bool {
			return primary && each.Primary || typed && strings.EqualFold(each.called(), kind) && (first == nil || !each.Primary)
		}), nil
	}
	text, ok := scimEntryValue(operation.Value).(string)
	email, valid := leafen.NormalizeEmailIdentity(text)
	if !ok || !valid {
		return true, nil, scimRefusal(scimErrors.ScimErrorInvalidValue, "The value of an email must be an email address.")
	}
	if primary {
		return true, withPrimaryEmail(addresses, email, cmp.Or(kind, theirs)), nil
	}
	return true, withOtherEmail(addresses, email, kind), nil
}

// scimTrue says whether a value sent is true, as Microsoft Entra ID writes it too ("True").
func scimTrue(value any) bool {
	text, _ := value.(string)
	return value == true || strings.EqualFold(text, "true")
}

// withPrimaryEmail is a person's addresses with the one given as primary: in
// the primary's place when they don't hold it yet, for a directory that keeps
// one address sends the new one over the old. Where they do, the one it was
// is another of theirs, after those that are.
func withPrimaryEmail(addresses []scimEmail, email, kind string) []scimEmail {
	next, was := []scimEmail{newSCIMEmail(email, kind, true)}, []scimEmail{}
	held := slices.ContainsFunc(addresses, func(each scimEmail) bool { return each.Email == email })
	for _, each := range addresses {
		switch {
		case each.Email == email:
		case !each.Primary:
			next = append(next, each)
		case held:
			each.Primary = false
			was = append(was, each)
		}
	}
	return append(next, was...)
}

// withOtherEmail is a person's addresses with the one a directory calls by a
// type, not the primary's, set to another: in the place of the one it called
// so. The address they log in with, sent again as another of theirs, is none.
func withOtherEmail(addresses []scimEmail, email, kind string) []scimEmail {
	next, at := []scimEmail{}, -1
	for _, each := range addresses {
		if each.Email == email && each.Primary {
			at = len(addresses)
		} else if each.Email == email || !each.Primary && strings.EqualFold(each.called(), kind) {
			if at < 0 {
				at = len(next)
			}
			continue
		}
		next = append(next, each)
	}
	if at == len(addresses) {
		return next
	}
	if at < 0 {
		at = len(next)
	}
	return slices.Insert(next, at, newSCIMEmail(email, kind, false))
}
