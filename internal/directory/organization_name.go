package directory

import (
	"context"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// The organization's name is the server's (account.Checks.ServerName): the
// family's services call it what the documents' start screen and Server
// admin call the server, and the admin console's place for the
// organization's name renames the server (RenameOrganization) — one name,
// kept in one place, so no screen calls the server one thing and the next
// screen another. A name the console gave the organization before the two
// were one stays shown while the server has none its administrator gave,
// until the organization is renamed.

// OrganizationName is what the organization is called, as the person
// userID reads it ("" for no one in particular): the name the server's
// administrator gave the server, else the console's name of before, else
// the server's alias in the person's language.
func (directory *Directory) OrganizationName(ctx context.Context, userID string) (string, error) {
	organization, err := directory.Organization(ctx)
	if err != nil {
		return "", err
	}
	checks := directory.server()
	if checks.ServerName == nil {
		return organization.Name, nil
	}
	language := ""
	if userID != "" && checks.Language != nil {
		// dropped read: the name in English for one whose language can't be read.
		language, _ = checks.Language(ctx, userID)
	}
	name, given, err := checks.ServerName(ctx, language)
	if err != nil {
		return "", err
	}
	if given || organization.Name == "" {
		return name, nil
	}
	return organization.Name, nil
}

// renameServer names the organization by renaming the server, for the
// person the request is, and lets go of the console's name of before;
// false where the server takes no such rename, and the directory keeps the
// name itself.
func (directory *Directory) renameServer(ctx context.Context, name string) (bool, error) {
	checks := directory.server()
	if checks.RenameServer == nil {
		return false, nil
	}
	person, _ := account.FromContext(ctx)
	before, err := directory.OrganizationName(ctx, person.UserID)
	if err != nil || name == before {
		// The name the console showed, kept as it was: the server stays as it is, its alias unnamed.
		return true, err
	}
	// One only tried changes nothing (Trying): the server's name is not the directory's to try.
	if ctx.Value(trying{}) == nil {
		if err := checks.RenameServer(ctx, name); err != nil {
			return true, err
		}
	}
	return true, directory.change(ctx, func(current *held) error {
		ctx := telling(ctx, Did(domainSettings, "CHANGE_ORGANIZATION_NAME", "OLD_VALUE", before, "NEW_VALUE", name))
		return directory.write(ctx, func(data *store.Store) error { return data.Rename(ctx, current.organization.ID, "") })
	})
}
