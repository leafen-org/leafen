package v3

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// What is said of each kind of request a person is asked about (apps_ask.go).

// opens asks of a change of an item that lets others do more with it than
// now (opensNoMore): any other change of one is the app's to make.
func (asking *asking) opens(request *http.Request) error {
	ctx, values := request.Context(), request.URL.Query()
	wanted, err := body[metadata](request)
	if err != nil {
		return err
	}
	// Its picture opens nothing to anyone.
	wanted.ContentHints = nil
	return asking.tried(ctx, func(q querier) error {
		item, role, err := asking.api.find(ctx, q, asking.person, request.PathValue("fileId"), "reader")
		if err != nil {
			return err
		}
		opened, err := asking.api.openedBy(ctx, q, asking.person, item, func() error {
			return asking.api.writeUpdate(ctx, q, asking.person, item, role, wanted, values.Get("addParents"), values.Get("removeParents"), nil)
		})
		if err != nil {
			return err
		}
		if len(opened) == 0 {
			return account.ErrAppUnasked
		}
		asking.title(meant.DriveOpens, item.Name)
		if to := values.Get("addParents"); to != "" {
			if folder, _, err := asking.api.find(ctx, q, asking.person, to, "reader"); err == nil {
				asking.title(meant.DriveMovesOpen, item.Name)
				asking.more(meant.DriveMovesTo(meant.Name(folder.Name)))
			}
		}
		for _, perm := range opened {
			name, _, err := asking.who(ctx, perm)
			if err != nil {
				return err
			}
			asking.more(meant.DriveComesToBe(askRole(perm.role), name))
		}
		return nil
	})
}

// publishes asks of a version published to the web, or opened further than it
// was: keeping it, its name and publishing it no more ask nothing.
func (asking *asking) publishes(request *http.Request) error {
	ctx := request.Context()
	wanted, err := body[revisionChangeWire](request)
	if err != nil {
		return err
	}
	if !wanted.given() {
		return account.ErrAppUnasked
	}
	return asking.tried(ctx, func(q querier) error {
		item, role, err := asking.api.find(ctx, q, asking.person, request.PathValue("fileId"), "writer")
		if err != nil {
			return err
		}
		was, err := publicationOf(ctx, q, item.ID)
		if err != nil {
			return err
		}
		if err := asking.api.publishFile(ctx, q, asking.person, item, role, item.HeadRevision.String, wanted); err != nil {
			return err
		}
		now, err := publicationOf(ctx, q, item.ID)
		if err != nil {
			return err
		}
		if now == nil || !now.live || was != nil && was.live && (was.outside || !now.outside) && was.holdsSheets(now) {
			return account.ErrAppUnasked
		}
		asking.title(meant.DrivePublishes, item.Name)
		if now.outside {
			asking.more(meant.DrivePublishedOutside)
		} else {
			asking.more(meant.DrivePublishedInside)
		}
		return nil
	})
}

func (asking *asking) deletes(request *http.Request) error {
	item, err := asking.api.deletable(request.Context(), asking.person, request.PathValue("fileId"))
	if err != nil {
		return err
	}
	asking.title(meant.DriveDeletes, item.Name)
	asking.question.Final = true
	if item.isFolder() {
		asking.more(meant.DriveDeletesInside)
	}
	return nil
}

func (asking *asking) emptiesTrash(request *http.Request) error {
	if drive := request.URL.Query().Get("driveId"); drive != "" {
		if err := asking.api.emptiable(request.Context(), asking.person, drive); err != nil {
			return err
		}
		row, err := asking.api.loadDrive(request.Context(), asking.api.store.DB(), asking.person, drive)
		if err != nil {
			return err
		}
		asking.title(meant.DriveEmptiesTrash, row.name)
	} else {
		asking.title(meant.DriveEmptiesTrash, "")
	}
	asking.more(meant.DriveEmptiesTrashMore)
	asking.question.Final = true
	return nil
}

func (asking *asking) deletesVersion(request *http.Request) error {
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	asking.title(meant.DriveDeletesVersion, item.Name)
	asking.question.Final = true
	return nil
}

func (asking *asking) shares(request *http.Request) error {
	ctx, values := request.Context(), request.URL.Query()
	wanted, err := body[permissionInput](request)
	if err != nil {
		return err
	}
	return asking.tried(ctx, func(q querier) error {
		item, _, err := asking.api.find(ctx, q, asking.person, request.PathValue("fileId"), "reader")
		if err != nil {
			return err
		}
		perm, err := asking.api.grantOn(ctx, q, asking.person, item.ID, wanted, values.Get("transferOwnership") == "true", values.Get("moveToNewOwnersRoot") == "true")
		if err != nil {
			return err
		}
		name, outside, err := asking.who(ctx, perm)
		if err != nil {
			return err
		}
		if wanted.Role == "owner" {
			asking.title(meant.DriveGivesAway, item.Name)
		} else {
			asking.title(meant.DriveShares, item.Name)
		}
		asking.more(meant.Is(name, askRole(perm.role)))
		if outside {
			asking.more(meant.DriveOutside)
		}
		if values.Get("sendNotificationEmail") != "false" && (perm.kind == "user" || perm.kind == "group") {
			asking.more(meant.DriveTold)
			if message := values.Get("emailMessage"); message != "" {
				asking.more(meant.Field(meant.DriveLabelMessage, meant.Name(message)))
			}
		}
		return nil
	})
}

// had is the permission a request names, as the item has it now.
func (asking *asking) had(ctx context.Context, q querier, item *file, id string) (permission, error) {
	all, err := asking.api.permissionsOf(ctx, q, item)
	if err != nil {
		return permission{}, err
	}
	if at := slices.IndexFunc(all, func(perm permission) bool { return perm.id == id }); at >= 0 {
		return all[at], nil
	}
	return permission{}, errNotFound
}

func (asking *asking) changesShare(request *http.Request) error {
	ctx, values := request.Context(), request.URL.Query()
	wanted, err := body[permissionInput](request)
	if err != nil {
		return err
	}
	return asking.tried(ctx, func(q querier) error {
		item, _, err := asking.api.find(ctx, q, asking.person, request.PathValue("fileId"), "reader")
		if err != nil {
			return err
		}
		before, err := asking.had(ctx, q, item, request.PathValue("permissionId"))
		if err != nil {
			return refusedAs(err)
		}
		after, err := asking.api.changeOn(ctx, q, asking.person, item.ID, request.PathValue("permissionId"), wanted, values)
		if err != nil {
			return err
		}
		name, outside, err := asking.who(ctx, before)
		if err != nil {
			return err
		}
		does := meant.DriveChangesShare
		if after.role == "owner" {
			does = meant.DriveGivesAway
		}
		asking.title(does, item.Name)
		asking.more(meant.Turns(name, askRole(before.role), askRole(after.role)))
		if outside {
			asking.more(meant.DriveOutside)
		}
		return nil
	})
}

func (asking *asking) endsShare(request *http.Request) error {
	ctx := request.Context()
	return asking.tried(ctx, func(q querier) error {
		item, _, err := asking.api.find(ctx, q, asking.person, request.PathValue("fileId"), "reader")
		if err != nil {
			return err
		}
		before, err := asking.had(ctx, q, item, request.PathValue("permissionId"))
		if err != nil {
			return refusedAs(err)
		}
		var within []permission
		if item.isDriveTop() {
			if within, _, err = sharedWithin(ctx, q, item, before); err != nil {
				return err
			}
		}
		if _, err := asking.api.revokeOn(ctx, q, asking.person, item.ID, request.PathValue("permissionId")); err != nil {
			return err
		}
		left, err := asking.api.stillHas(ctx, q, asking.person, item.ID, before.id)
		if err != nil {
			return err
		}
		name, _, err := asking.who(ctx, before)
		if err != nil {
			return err
		}
		asking.title(meant.DriveEndsShare, item.Name)
		asking.more(meant.Is(name, askRole(before.role)))
		if len(within) > 0 {
			asking.more(meant.DriveEndsWithin(meant.Count(len(within))))
		}
		if len(left) > 0 {
			asking.more(meant.DriveStaysFromAbove(askRole(left[0].role)))
		}
		if item.isDriveTop() {
			has, err := asking.api.leftAfter(ctx, q, item, before)
			if err != nil {
				return err
			}
			if has.group != nil {
				asking.more(meant.DriveStaysByGroup(askRole(has.group.role)))
			}
			if has.items {
				asking.more(meant.DriveStaysOnItems)
			}
		}
		return nil
	})
}

func (asking *asking) answersAccess(request *http.Request) error {
	ctx := request.Context()
	wanted, err := body[resolveAccessProposalRequestWire](request)
	if err != nil {
		return err
	}
	return asking.tried(ctx, func(q querier) error {
		item, _, err := asking.api.find(ctx, q, asking.person, request.PathValue("fileId"), "reader")
		if err != nil {
			return err
		}
		id, _, _ := strings.Cut(request.PathValue("proposalId"), ":")
		if err := asking.api.resolveOn(ctx, q, asking.person, item.ID, id, wanted); err != nil {
			return err
		}
		asked, err := asking.api.loadProposal(ctx, q, id)
		if err != nil {
			return err
		}
		who := asked.forWhom()
		if who == "" {
			who = asked.requesterName
		}
		if wanted.Action != "ACCEPT" {
			asking.title(meant.DriveRefusesAccess, item.Name)
			asking.more(meant.Only(meant.Name(who)))
			return nil
		}
		role := asked.role
		if len(wanted.Role) > 0 {
			role = wanted.Role[0]
		}
		asking.title(meant.DriveShares, item.Name)
		asking.more(meant.Is(meant.Name(who), askRole(role)))
		return nil
	})
}

var askApprovals = map[string]meant.Line{"approve": meant.DriveApprovalApprove, "decline": meant.DriveApprovalDecline, "cancel": meant.DriveApprovalCancel,
	"comment": meant.DriveApprovalComment, "reassign": meant.DriveApprovalReassign}

func (asking *asking) answersApproval(request *http.Request) error {
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	_, method, _ := strings.Cut(request.PathValue("approvalId"), ":")
	does, known := askApprovals[method]
	if !known {
		does = meant.DriveApprovalAnswer
	}
	asking.title(does, item.Name)
	return nil
}

func (asking *asking) writes(request *http.Request) error {
	wanted, err := body[letterWire](request)
	if err != nil {
		return err
	}
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	asking.title(meant.DriveWrites, item.Name)
	for _, to := range wanted.To {
		name := meant.Name(to)
		if !strings.Contains(to, "@") {
			if name, _, err = asking.who(request.Context(), permission{kind: "user", userID: to}); err != nil {
				return err
			}
		}
		asking.more(meant.Field(meant.DriveLabelTo, name))
	}
	for _, group := range wanted.GroupID {
		name, _, err := asking.who(request.Context(), permission{kind: "group", groupID: group})
		if err != nil {
			return err
		}
		asking.more(meant.Field(meant.DriveLabelTo, name))
	}
	if wanted.Subject != "" {
		asking.more(meant.Field(meant.DriveLabelSubject, meant.Name(wanted.Subject)))
	}
	if wanted.Message != "" {
		asking.more(meant.Field(meant.DriveLabelMessage, meant.Name(wanted.Message)))
	}
	return nil
}

func (asking *asking) asksToSign(request *http.Request) error {
	wanted, err := body[signatureAskWire](request)
	if err != nil {
		return err
	}
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	if allowed, err := asking.api.signaturesAllowed(request.Context(), asking.person.UserID); err != nil {
		return err
	} else if !allowed {
		return account.ErrAppUnasked
	}
	if err := asking.tried(request.Context(), func(q querier) error {
		return asking.api.tryToAsk(request.Context(), q, asking.person, item.ID, wanted.Emails)
	}); err != nil {
		return err
	}
	asking.title(meant.DriveAsksToSign, item.Name)
	for _, to := range wanted.Emails {
		name := meant.Name(to)
		if !strings.Contains(to, "@") {
			if name, _, err = asking.who(request.Context(), permission{kind: "user", userID: to}); err != nil {
				return err
			}
		}
		asking.more(meant.Field(meant.DriveLabelSigner, name))
	}
	if wanted.Message != "" {
		asking.more(meant.Field(meant.DriveLabelMessage, meant.Name(wanted.Message)))
	}
	return nil
}

func (asking *asking) changesDrive(request *http.Request) error {
	wanted, err := body[driveChangeWire](request)
	if err != nil {
		return err
	}
	row, err := asking.drive(request)
	if err != nil {
		return err
	}
	// A name or a theme opens it to no one: an agent is asked about what
	// people may do there alone.
	if wanted.Restrictions == nil && asking.person.App.ID == "" {
		return account.ErrAppUnasked
	}
	asking.title(meant.DriveChangesDrive, row.name)
	if wanted.Name != nil {
		asking.more(meant.Field(meant.DriveLabelNewName, meant.Quoted(meant.Name(*wanted.Name))))
	}
	if wanted.ThemeID != nil || wanted.ColorRgb != nil || wanted.BackgroundImageFile != nil {
		asking.more(meant.DriveTheme)
	}
	said := func(rule meant.Line, value *bool) {
		if value != nil {
			state := meant.DriveOff
			if *value {
				state = meant.DriveOn
			}
			asking.more(meant.Field(rule, meant.Said(state)))
		}
	}
	if rules := wanted.Restrictions; rules != nil {
		said(meant.DriveRuleDomainOnly, rules.DomainUsersOnly)
		said(meant.DriveRuleMembersOnly, rules.DriveMembersOnly)
		said(meant.DriveRuleFoldersManagers, rules.SharingFoldersRequiresOrganizerPermission)
		said(meant.DriveRuleReadersDontCopy, rules.CopyRequiresWriterPermission)
		if download := rules.DownloadRestriction; download != nil {
			said(meant.DriveRuleReadersDontCopy, download.RestrictedForReaders)
			said(meant.DriveRuleWritersDontCopy, download.RestrictedForWriters)
		}
	}
	return nil
}

func (asking *asking) deletesDrive(request *http.Request) error {
	if err := asking.api.driveDeletable(request.Context(), asking.person, drivePathID(request), false); err != nil {
		return err
	}
	row, err := asking.drive(request)
	if err != nil {
		return err
	}
	asking.title(meant.DriveDeletesDrive, row.name)
	asking.more(meant.DriveDeletesDriveMore)
	return nil
}

// drive is the shared drive a request is about, where the person is in it.
func (asking *asking) drive(request *http.Request) (*driveRow, error) {
	row, err := asking.api.loadDrive(request.Context(), asking.api.store.DB(), asking.person, drivePathID(request))
	if err != nil || row.role == "" {
		return nil, refusedAs(errNotFound)
	}
	return row, nil
}

func (asking *asking) rewinds(request *http.Request) error {
	wanted, err := body[struct {
		Time string `json:"time"`
	}](request)
	if err != nil {
		return err
	}
	at, err := rewindTime(wanted.Time, time.Time{})
	if err != nil {
		return err
	}
	asking.title(meant.DriveRewinds, "")
	if moment, err := time.Parse(time.RFC3339Nano, at); err == nil {
		asking.more(meant.DriveRewindsMore(meant.At(moment)))
	} else {
		asking.more(meant.DriveRewindsMore(meant.Name(at)))
	}
	asking.more(meant.DriveRewindsOthers)
	return nil
}

// refusedAs is what the person doesn't find, as a refusal the handler says.
func refusedAs(err error) error {
	if errors.Is(err, errNotFound) {
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Not found."}
	}
	return err
}
