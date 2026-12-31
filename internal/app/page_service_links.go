package app

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// The pages' links in other services (internal/servicelinks): a page's or a
// database's address — /p/<ID> or /pages/<ID>, by any ID its page link route
// reads (page_links.go) — put into the messenger shows each person what a
// link to it in a page shows them (page_link_targets.go): its title and icon
// as they read them and whether it is in the trash where they can open it,
// that they can't where they can't, nothing more; who of some people can't
// open it is read for them together (page_service_link_reach.go). Someone
// with full access to it shares it from there as from its share window, by
// its sharing rules (page_service_link_shares.go). An installed app acting as
// its person reads a link only to the pages of the workspaces it reaches, as
// its own requests to the pages do (personAppWorkspaces).

// pageLinkKindPage and pageLinkKindDatabase are what a page's address names.
const (
	pageLinkKindPage     = "page"
	pageLinkKindDatabase = "database"
)

// pagesServiceLinks is the pages' provider.
func pagesServiceLinks() servicelinks.Provider {
	return servicelinks.Provider{
		Service: account.AppPages,
		Claims:  func(path string) bool { return pageLinkAddressID(path) != "" },
		Cards: func(ctx context.Context, viewer account.Identity, paths []string) ([]servicelinks.Card, error) {
			app, err := serviceLinksServing()
			if err != nil {
				return nil, err
			}
			reaches, err := pageLinkReaches(ctx, app, viewer)
			if err != nil {
				return nil, err
			}
			cards := make([]servicelinks.Card, 0, len(paths))
			for _, path := range paths {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				thing, err := pageLinkThingAt(app, path)
				if err != nil {
					return nil, err
				}
				card := servicelinks.Card{}
				if reaches(thing.workspaceID) {
					if card, err = pageLinkCard(app, viewer.UserID, thing); err != nil {
						return nil, err
					}
				}
				cards = append(cards, card)
			}
			return cards, nil
		},
		Reach: func(ctx context.Context, asker account.Identity, path string, people []string) ([]string, error) {
			app, thing, err := pageLinkAsked(ctx, asker, path)
			if err != nil {
				return nil, err
			}
			return pageLinkReach(ctx, app, thing, people)
		},
		Guests: func(ctx context.Context, asker account.Identity, path string, people []string) ([]string, error) {
			app, thing, err := pageLinkAsked(ctx, asker, path)
			if err != nil {
				return nil, err
			}
			return pageLinkGuests(ctx, app, asker.UserID, thing, people)
		},
		Share: func(ctx context.Context, share servicelinks.Share) (servicelinks.Shared, error) {
			app, err := serviceLinksServing()
			if err != nil {
				return servicelinks.Shared{}, err
			}
			return sharePageLink(ctx, app, share)
		},
		Decide: decidePageLinkRequest,
	}
}

// pageLinkAsked is what a path names, for someone who asks who opens it: a
// refusal where the pages of its workspace aren't theirs to ask about.
func pageLinkAsked(ctx context.Context, asker account.Identity, path string) (core.App, pageLinkThing, error) {
	app, err := serviceLinksServing()
	if err != nil {
		return nil, pageLinkThing{}, err
	}
	thing, err := pageLinkThingAt(app, path)
	if err != nil {
		return nil, thing, err
	}
	reaches, err := pageLinkReaches(ctx, app, asker)
	if err != nil {
		return nil, thing, err
	}
	if thing.id != "" && !reaches(thing.workspaceID) {
		return nil, thing, servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: errorCodeUserKeyScope,
			Message: "The person hasn't let this app read the pages of this workspace."}
	}
	return app, thing, nil
}

// pageLinkReaches says which workspaces' pages a link's viewer, or the one
// who asks who can't open it, reaches through it: every one for a person and
// an agent's key, whom the pages judge as their own requests, an app those
// its person let it read the pages of (personAppWorkspaces).
func pageLinkReaches(ctx context.Context, app core.App, identity account.Identity) (func(workspaceID string) bool, error) {
	if identity.App.ID == "" {
		return func(string) bool { return true }, nil
	}
	reached, err := personAppWorkspaces(ctx, app, identity.App.ID, identity.UserID)
	if err != nil {
		return nil, err
	}
	return func(workspaceID string) bool {
		return slices.ContainsFunc(reached, func(workspace account.AppWorkspace) bool { return workspace.ID == workspaceID })
	}, nil
}

// errServiceLinksNotServing is a link read before the server serves.
var errServiceLinksNotServing = errors.New("leafen: the server isn't serving")

// serviceLinksServing is the server the pages' links are read in.
func serviceLinksServing() (core.App, error) {
	serving := serviceLinksServer.Load()
	if serving == nil {
		return nil, errServiceLinksNotServing
	}
	return serving.app, nil
}

// pageLinkAddressID is the ID a page's address names — after /p/, or after
// /pages/ where no word of the pages follows (pagesPageAt) — unescaped, its
// query and anchor aside; "" for an address naming none.
func pageLinkAddressID(path string) string {
	if end := strings.IndexAny(path, "?#"); end >= 0 {
		path = path[:end]
	}
	part, named := pagesPageAt(path)
	if !named || part == "" || strings.Contains(part, "/") {
		return ""
	}
	id, err := url.PathUnescape(part)
	if err != nil || len(id) > maxGraphIdentifierLength {
		return ""
	}
	return strings.TrimSpace(id)
}

// pageLinkThing is what a page's address names, whoever reads it: a page
// (a database's page too), or a database by its own ID, with the page
// holding it — a full-page one's own — and that page's workspace.
type pageLinkThing struct {
	kind, id, pageID, workspaceID string
	// fullPage says a database is its page: its page's role and shares are its.
	fullPage bool
}

// pageLinkThingAt is what a page's address names, by the IDs its page link
// route reads (readPageLink): a page by any ID it answers to, after a title
// as its address names it too; a database by its block's, its own or its
// public ID, or by its full-page page's or the page a full-page one left as
// it turned inline; a block's page by the block. None for an address naming
// nothing here.
func pageLinkThingAt(app core.App, path string) (pageLinkThing, error) {
	id := pageLinkAddressID(path)
	if id == "" {
		return pageLinkThing{}, nil
	}
	if titled := pageAddressTitleForm.FindStringSubmatch(id); titled != nil && !pageAddressNamesOwnID(app, id) {
		id = titled[2]
	}
	thing, err := pageLinkThingNamed(app, id)
	if err != nil || thing.id != "" {
		return thing, err
	}
	// A page's API url names it after its title (notion_page_url.go).
	if slugged := notionSlugAddressID(id); slugged != "" && slugged != id {
		return pageLinkThingNamed(app, slugged)
	}
	return pageLinkThing{}, nil
}

// pageLinkThingNamed is what one ID names (pageLinkThingAt).
func pageLinkThingNamed(app core.App, id string) (pageLinkThing, error) {
	if pageID, err := resolveNotionPageRecordID(app, id); err == nil {
		place, signpost, err := loadDatabasePagePlace(app, pageID)
		if err != nil {
			return pageLinkThing{}, err
		}
		if signpost {
			return pageLinkDatabaseNamed(app, place.BlockID)
		}
		workspaceID, err := pageLinkWorkspace(app, pageID)
		if err != nil || workspaceID == "" {
			return pageLinkThing{}, err
		}
		blockID, err := loadFullPageDatabaseBlock(app, pageID)
		if err != nil {
			return pageLinkThing{}, err
		}
		if blockID != "" {
			return pageLinkThing{kind: pageLinkKindDatabase, id: blockID, pageID: pageID, workspaceID: workspaceID, fullPage: true}, nil
		}
		return pageLinkThing{kind: pageLinkKindPage, id: pageID, pageID: pageID, workspaceID: workspaceID}, nil
	}
	thing, err := pageLinkDatabaseNamed(app, id)
	if err != nil || thing.id != "" {
		return thing, err
	}
	// A block's own address opens its page at it (page_link_blocks.go).
	if block, found := mcpBlockNamed(app, id); found {
		workspaceID, err := pageLinkWorkspace(app, block.PageID)
		if err != nil || workspaceID == "" {
			return pageLinkThing{}, err
		}
		return pageLinkThing{kind: pageLinkKindPage, id: block.PageID, pageID: block.PageID, workspaceID: workspaceID}, nil
	}
	return pageLinkThing{}, nil
}

// pageLinkDatabaseNamed is the database an ID names, as its address names it
// (databaseAddressRecord), with the page holding it.
func pageLinkDatabaseNamed(app core.App, id string) (pageLinkThing, error) {
	found, err := databaseAddressRecord(app, id)
	if err != nil || found.PageID == "" {
		return pageLinkThing{}, err
	}
	workspaceID, err := pageLinkWorkspace(app, found.PageID)
	if err != nil || workspaceID == "" {
		return pageLinkThing{}, err
	}
	fullPage, err := loadFullPageDatabaseBlock(app, found.PageID)
	if err != nil {
		return pageLinkThing{}, err
	}
	return pageLinkThing{kind: pageLinkKindDatabase, id: found.ID, pageID: found.PageID, workspaceID: workspaceID,
		fullPage: fullPage == found.ID}, nil
}

// pageLinkWorkspace is the workspace of a page, a database's page among
// them, "" for none.
func pageLinkWorkspace(app core.App, pageID string) (string, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err == nil {
		return page.GetString("workspace"), nil
	}
	if storageFailure(err) {
		return "", err
	}
	row, err := loadDatabaseRowPageAuthority(app, pageID)
	if err != nil {
		return "", refusedUnlessStorage(nil, err)
	}
	return row.WorkspaceID, nil
}

// pageLinkCard is what a link to a thing shows a person: what a link block
// to it shows them (resolvePageLinkPage, resolvePageLinkDatabase) — a
// database shared with them on its own too —, their role on it, and whether
// they may share it.
func pageLinkCard(app core.App, viewerID string, thing pageLinkThing) (servicelinks.Card, error) {
	if thing.id == "" || viewerID == "" {
		return servicelinks.Card{}, nil
	}
	app = withAccessMemo(app)
	current := pageAuthorization{Workspace: workspaceAuthorization{WorkspaceID: thing.workspaceID}}
	var target pageLinkTarget
	var err error
	if thing.kind == pageLinkKindDatabase {
		target, err = resolvePageLinkDatabase(app, viewerID, current, thing.id)
	} else {
		target, err = resolvePageLinkPage(app, viewerID, current, thing.id)
	}
	if err != nil {
		return servicelinks.Card{}, err
	}
	role, err := pageLinkRole(app, viewerID, thing)
	if err != nil {
		return servicelinks.Card{}, err
	}
	if !target.Available && thing.kind == pageLinkKindDatabase && !thing.fullPage {
		// Shared with them on its own, it opens alone (database_share_access.go),
		// named as they read it (database_container_name.go).
		alone, err := pageLinkDatabaseAlone(app, viewerID, thing)
		if err != nil || !alone {
			return servicelinks.Card{}, err
		}
		titles, _, err := databaseContainerNamesAsRead(app, readerCloser(app, viewerID), []string{thing.id})
		if err != nil {
			return servicelinks.Card{}, err
		}
		target = pageLinkTarget{Available: true, Title: titles[thing.id]}
	}
	if !target.Available {
		return servicelinks.Card{}, nil
	}
	// The messenger draws a title as words alone: a mention in it closed to
	// the person says so in them.
	language, err := serverTextLanguage(app, viewerID, nil)
	if err != nil {
		return servicelinks.Card{}, err
	}
	// A row its link opens that the page's share menu reads no role on
	// reads it, as the link shows it.
	role = max(role, pageAccessRoleView)
	return servicelinks.Card{
		Kind: thing.kind, ID: thing.id, CanOpen: true, Role: pageLinkRoleName(role),
		// Only full access shares, and a page in the trash shares as it is
		// until it is restored (refusePublicMutationInTrashFor).
		CanShare: role >= pageAccessRoleFullAccess && !target.InTrash,
		Gone:     target.InTrash,
		Title:    closedMentionsInTitle(target.Title, language), Icon: pageLinkCardIcon(target.Icon, target.IconType),
	}, nil
}

// pageLinkDatabaseAlone says whether a database in a page that is closed to
// a person opens to them alone, shared with them on its own
// (authorizeDatabaseAlone), and isn't in the trash.
func pageLinkDatabaseAlone(app core.App, userID string, thing pageLinkThing) (bool, error) {
	_, err := pageAccessDespiteHold(authorizeDatabaseAlone(app, userID, thing.pageID, thing.id, pageAccessRoleView))
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	trashed := false
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} WHERE [[container_id]] = {:id})`).
		Bind(dbx.Params{"id": thing.id}).Row(&trashed)
	return !trashed, err
}

// pageLinkRole is a person's widest role on what a link names: on the page,
// as its share menu reads it (pageAccessRoleOf), and on a database in a page
// its own shares' too (authorizeInlineDatabase).
func pageLinkRole(app core.App, userID string, thing pageLinkThing) (pageAccessRole, error) {
	if thing.kind != pageLinkKindDatabase || thing.fullPage {
		role, err := pageAccessRoleOf(app, userID, thing.pageID)
		if err != nil || role != pageAccessRoleComment || !thing.fullPage {
			return role, err
		}
		// Content edit of a full-page database (page_content_edit.go).
		if _, err := pageAccessDespiteHold(authorizeInlineDatabase(app, userID, thing.pageID, thing.id, pageAccessRoleEdit)); err == nil {
			return pageAccessRoleEdit, nil
		} else if !isPermissionDenied(err) {
			return pageAccessRoleNone, err
		}
		return role, nil
	}
	for _, role := range []pageAccessRole{pageAccessRoleFullAccess, pageAccessRoleEdit, pageAccessRoleComment, pageAccessRoleView} {
		_, err := pageAccessDespiteHold(authorizeInlineDatabase(app, userID, thing.pageID, thing.id, role))
		if err == nil {
			return role, nil
		}
		if !isPermissionDenied(err) {
			return pageAccessRoleNone, err
		}
	}
	return pageAccessRoleOf(app, userID, thing.pageID)
}

// pageLinkRoleName is a page role in the words every service's links share:
// full access and edit change it.
func pageLinkRoleName(role pageAccessRole) servicelinks.Role {
	switch {
	case role >= pageAccessRoleEdit:
		return servicelinks.Writer
	case role >= pageAccessRoleComment:
		return servicelinks.Commenter
	case role >= pageAccessRoleView:
		return servicelinks.Reader
	}
	return ""
}

// pageLinkCardIcon is a page's or a database's icon on a card: an emoji, or
// an address of this server's that the person's own sign-in opens; none for
// an outside picture, which the card's screen doesn't fetch.
func pageLinkCardIcon(icon, iconType string) string {
	icon = strings.TrimSpace(icon)
	if iconType == "emoji" || iconType == "" && icon != "" && !strings.Contains(icon, "/") {
		return icon
	}
	if strings.HasPrefix(icon, "/") && !strings.HasPrefix(icon, "//") {
		return icon
	}
	return ""
}
