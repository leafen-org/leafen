package v3

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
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
		asking.title("opens", item.Name)
		if to := values.Get("addParents"); to != "" {
			if folder, _, err := asking.api.find(ctx, q, asking.person, to, "reader"); err == nil {
				asking.title("movesOpen", item.Name)
				asking.more("movesTo", folder.Name)
			}
		}
		for _, perm := range opened {
			name, _, err := asking.who(ctx, perm)
			if err != nil {
				return err
			}
			asking.more("comesToBe", name, asking.role(perm.role))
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
		asking.title("publishes", item.Name)
		if now.outside {
			asking.more("publishedOutside")
		} else {
			asking.more("publishedInside")
		}
		return nil
	})
}

func (asking *asking) deletes(request *http.Request) error {
	item, err := asking.api.deletable(request.Context(), asking.person, request.PathValue("fileId"))
	if err != nil {
		return err
	}
	asking.title("deletes", item.Name)
	asking.question.Final = true
	if item.isFolder() {
		asking.more("deletesInside")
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
		asking.title("emptiesTrash", row.name)
	} else {
		asking.title("emptiesTrash", "")
	}
	asking.more("emptiesTrashMore")
	asking.question.Final = true
	return nil
}

func (asking *asking) deletesVersion(request *http.Request) error {
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	asking.title("deletesVersion", item.Name)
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
			asking.title("givesAway", item.Name)
		} else {
			asking.title("shares", item.Name)
		}
		asking.more("as", name, asking.role(perm.role))
		if outside {
			asking.more("outside")
		}
		if values.Get("sendNotificationEmail") != "false" && (perm.kind == "user" || perm.kind == "group") {
			asking.more("told")
			if message := values.Get("emailMessage"); message != "" {
				asking.more("message", message)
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
		word := "changesShare"
		if after.role == "owner" {
			word = "givesAway"
		}
		asking.title(word, item.Name)
		asking.more("fromTo", name, asking.role(before.role), asking.role(after.role))
		if outside {
			asking.more("outside")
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
		if err := asking.api.revokeOn(ctx, q, asking.person, item.ID, request.PathValue("permissionId")); err != nil {
			return err
		}
		name, _, err := asking.who(ctx, before)
		if err != nil {
			return err
		}
		asking.title("endsShare", item.Name)
		asking.more("as", name, asking.role(before.role))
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
			asking.title("refusesAccess", item.Name)
			asking.more("person", who)
			return nil
		}
		role := asked.role
		if len(wanted.Role) > 0 {
			role = wanted.Role[0]
		}
		asking.title("shares", item.Name)
		asking.more("as", who, asking.role(role))
		return nil
	})
}

func (asking *asking) answersApproval(request *http.Request) error {
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	_, method, _ := strings.Cut(request.PathValue("approvalId"), ":")
	word := "approval." + method
	if asking.words[word] == "" {
		word = "approval"
	}
	asking.title(word, item.Name)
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
	asking.title("writes", item.Name)
	for _, to := range wanted.To {
		name := to
		if !strings.Contains(to, "@") {
			if name, _, err = asking.who(request.Context(), permission{kind: "user", userID: to}); err != nil {
				return err
			}
		}
		asking.more("to", name)
	}
	for _, group := range wanted.GroupID {
		name, _, err := asking.who(request.Context(), permission{kind: "group", groupID: group})
		if err != nil {
			return err
		}
		asking.more("to", name)
	}
	if wanted.Subject != "" {
		asking.more("subject", wanted.Subject)
	}
	if wanted.Message != "" {
		asking.more("message", wanted.Message)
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
	asking.title("asksToSign", item.Name)
	for _, to := range wanted.Emails {
		name := to
		if !strings.Contains(to, "@") {
			if name, _, err = asking.who(request.Context(), permission{kind: "user", userID: to}); err != nil {
				return err
			}
		}
		asking.more("signer", name)
	}
	if wanted.Message != "" {
		asking.more("message", wanted.Message)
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
	asking.title("changesDrive", row.name)
	if wanted.Name != nil {
		asking.more("drive.name", *wanted.Name)
	}
	if wanted.ThemeID != nil || wanted.ColorRgb != nil || wanted.BackgroundImageFile != nil {
		asking.more("drive.theme")
	}
	said := func(word string, value *bool) {
		if value != nil {
			state := "off"
			if *value {
				state = "on"
			}
			asking.more("drive.is", asking.words[word], asking.words[state])
		}
	}
	if rules := wanted.Restrictions; rules != nil {
		said("drive.domainOnly", rules.DomainUsersOnly)
		said("drive.membersOnly", rules.DriveMembersOnly)
		said("drive.foldersManagers", rules.SharingFoldersRequiresOrganizerPermission)
		said("drive.readersDontCopy", rules.CopyRequiresWriterPermission)
		if download := rules.DownloadRestriction; download != nil {
			said("drive.readersDontCopy", download.RestrictedForReaders)
			said("drive.writersDontCopy", download.RestrictedForWriters)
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
	asking.title("deletesDrive", row.name)
	asking.more("deletesDriveMore")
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
	asking.title("rewinds", "")
	asking.more("rewindsMore", strings.Replace(at[:min(16, len(at))], "T", " ", 1)+" UTC")
	return nil
}

// refusedAs is what the person doesn't find, as a refusal the handler says.
func refusedAs(err error) error {
	if errors.Is(err, errNotFound) {
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Not found."}
	}
	return err
}
