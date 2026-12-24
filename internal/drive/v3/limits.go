package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// What is said beside an item that Google's API leaves to its screens:
// whether someone outside can reach it, whom its link opens it to, and why a
// person can't do some things with it. They are read for one item at a time, when the fields asked for
// name them.

// limit is what a person can't do with an item, and who set it so.
type limit struct {
	// source is "owner", its owner's own setting; "drive", its shared drive
	// managers'; or "organization", the administrator's.
	source string
	// what are the things they can't: "share" only with some, "copy",
	// "download", "print", "email".
	what []string
}

func (l limit) resource() sharingLimitWire {
	return sharingLimitWire{Source: l.source, Limits: l.what}
}

var taking = []string{"copy", "download", "print", "email"}

// limitsOf are the limits on an item for a person, as their role meets them:
// who may take its content goes by mayTakeContent, and whom they may share
// it with by the settings a share is asked of (driveAllows, sharingAllows).
func (api *API) limitsOf(ctx context.Context, q querier, person member, item *file, role string) ([]sharingLimitWire, error) {
	own, drive, organization := limit{source: "owner"}, limit{source: "drive"}, limit{source: "organization"}
	if item.Rules.has(ruleMembersOnly|ruleDomainOnly) && mayShare(item, role) {
		drive.what = append(drive.what, "share")
	}
	protected := *item
	protected.Rules &= ruleProtectedFromReaders | ruleProtectedFromWriters
	protected.CopyNeedsWriter, protected.WritersRestricted = false, false
	if !mayTakeContent(&protected, role) {
		organization.what = append(organization.what, taking...)
	} else if !mayTakeContent(item, role) {
		// In a shared drive its managers set an item's own limits too.
		if item.Drive.Valid {
			drive.what = append(drive.what, taking...)
		} else {
			own.what = append(own.what, taking...)
		}
	}
	if mayShare(item, role) {
		values, err := api.itemSetting(ctx, q, person, item, externalSharing)
		if err != nil {
			return nil, err
		}
		_, trusting, err := api.trustRules(ctx)
		if err != nil {
			return nil, err
		}
		if trusting || values.Word("externalSharingMode") != "ALLOWED" || item.Rules.has(ruleProtectedInside|ruleProtectedBySharing) {
			organization.what = append([]string{"share"}, organization.what...)
		}
	}
	list := []sharingLimitWire{}
	for _, each := range []limit{own, drive, organization} {
		if len(each.what) > 0 {
			list = append(list, each.resource())
		}
	}
	return list, nil
}

// generalAccess says whom an item's link opens it to, and with what role:
// what anyone who opens the item may know of its sharing.
func (api *API) generalAccess(ctx context.Context, q querier, item *file) (*generalAccessWire, error) {
	perms, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return nil, err
	}
	for _, kind := range []string{"anyone", "domain"} {
		for _, perm := range perms {
			if perm.kind == kind && !perm.gone {
				general := &generalAccessWire{Type: kind, Role: &perm.role, Domain: &perm.domain, DisplayName: &perm.name}
				if kind == "domain" {
					general.AllowFileDiscovery = &perm.discoverable
				}
				return general, nil
			}
		}
	}
	return &generalAccessWire{Type: "restricted"}, nil
}

// beside adds to an item's resource what its fields ask for of these.
func (api *API) beside(ctx context.Context, q querier, person member, item *file, role, fields string, resource *fileWire) error {
	selection, err := ParseFields(fields)
	if err != nil {
		return nil
	}
	_, all := selection["*"]
	// Whether the editors offer to publish it to the web (publish.go).
	if _, asked := selection["capabilities"]; asked || all {
		may := &resource.Capabilities
		if may.LeafenCanPublish, may.LeafenCanPublishOutside, err = api.mayPublishFile(ctx, q, person, item, role); err != nil {
			return err
		}
	}
	if _, asked := selection["leafenLimits"]; asked || all {
		if resource.LeafenLimits, err = api.limitsOf(ctx, q, person, item, role); err != nil {
			return err
		}
	}
	if _, asked := selection["leafenGeneral"]; asked || all {
		general, err := api.generalAccess(ctx, q, item)
		if err != nil {
			return err
		}
		if mayShare(item, role) {
			// What it may be changed to.
			may, err := api.scopesOf(ctx, q, person, item)
			if err != nil {
				return err
			}
			general.Scopes, general.TargetAudiences, general.CheckerOffers = may.allowed, may.audiences, may.checked
		}
		resource.LeafenGeneral = general
	}
	if _, asked := selection["leafenOutside"]; asked || all {
		outside, err := api.sharedOutside(ctx, q, item)
		if err != nil {
			return err
		}
		resource.LeafenOutside = &outside
	}
	if _, asked := selection["leafenCreator"]; (asked || all) && item.Drive.Valid {
		if resource.LeafenCreator, err = madeBy(ctx, q, person, item.ID); err != nil {
			return err
		}
	}
	return nil
}

// madeBy is who made an item, by its history, nil where that doesn't say.
func madeBy(ctx context.Context, q querier, person member, id string) (*driveUserWire, error) {
	var maker, name, email string
	err := q.QueryRowContext(ctx, `SELECT m.user_id, m.display_name, COALESCE(m.email_address, '') FROM activities a JOIN members m ON m.user_id = a.actor_id
		WHERE a.file_id = ? AND a.action = 'create' ORDER BY a.time LIMIT 1`, id).Scan(&maker, &name, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return userOf(maker, name, email, person), nil
}

// listWithoutAccess answers, of the people an item's editor names by
// emailAddress, those who can't open it yet, as the access checker asks
// before someone is called to it. One with no account here can't.
func (api *API) listWithoutAccess(response http.ResponseWriter, request *http.Request, person member) {
	ctx, db, id := request.Context(), api.store.DB(), request.PathValue("fileId")
	item, role, err := api.find(ctx, db, person, id, "reader")
	if err == nil && !mayShare(item, role) {
		err = errInsufficient
	}
	if !api.answerFind(response, id, err) {
		return
	}
	named := request.URL.Query()["emailAddress"]
	if len(named) > mostNamed {
		writeInvalid(response, "emailAddress is given up to 100 times.")
		return
	}
	without := []string{}
	for _, address := range named {
		found, err := api.seenAs(ctx, person, address)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		held := ""
		if found != "" {
			if held, err = api.role(ctx, db, member{Identity: account.Identity{UserID: found}, organizationID: person.organizationID}, item); err != nil {
				writeBackendError(response, err)
				return
			}
		}
		if held == "" {
			without = append(without, address)
		}
	}
	writeJSON(response, http.StatusOK, written(withoutAccessWire{EmailAddresses: without}))
}

// mostNamed is how many people one such question names.
const mostNamed = 100
