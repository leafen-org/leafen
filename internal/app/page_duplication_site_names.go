package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A published site's copy takes what its site shows a visitor
// (page_duplication_site_reader.go): a page its visitor reads without a name
// — named only by the name its linked database was made with, the database
// it shows closed to them (public_content_made_names.go) — is copied
// without one, its database's block without that name, so the copy carries
// nothing of the database's name into the visitor's workspace.

// siteCopyUnnamed is, of the pages, those a site's visitor reads without a
// name; none for a copy that isn't a site's. A site no longer shown closes
// every database to its visitor.
func siteCopyUnnamed(app core.App, publicLinkID string, pageIDs []string) (map[string]bool, error) {
	if publicLinkID == "" || len(pageIDs) == 0 {
		return nil, nil
	}
	closer, err := siteCopyCloser(app, publicLinkID)
	if err != nil {
		return nil, err
	}
	return madeNameUnreadPages(app, closer, pageIDs), nil
}

// siteCopyCloser tells what a site's visitor opens.
func siteCopyCloser(app core.App, publicLinkID string) (func() searchMentionCloser, error) {
	authorities, err := loadPublicSiteAuthorities(app, `[[link]].[[id]] = {:link}`, dbx.Params{"link": publicLinkID})
	if err != nil {
		return nil, err
	}
	authorization := publicVisibilityAuthorization{}
	if len(authorities) > 0 {
		if authorization, err = authorizePublicVisibilityPages(app, authorities[0], nil); err != nil &&
			!errors.Is(err, errPublicVisibilityNotFound) {
			return nil, err
		}
	}
	return publicVisitorCloser(app, authorization, time.Now().UTC()), nil
}

// pageDuplicationSourceTitle is the title a page's copy takes: the copy's
// own at its top (pageDuplicationTopTitle), else the page's, or none where a
// site's visitor reads it without one.
func pageDuplicationSourceTitle(app core.App, job storedPageDuplicationJob, item storedPageDuplicationItem, source *core.Record) (string, error) {
	if item.SourcePageID == job.SourceRootPageID {
		return job.Title, nil
	}
	unnamed, err := siteCopyUnnamed(app, job.SourcePublicLinkID, []string{source.Id})
	if err != nil || unnamed[source.Id] {
		return "", err
	}
	return source.GetString("title"), nil
}

// unnamedPageDuplicationBlocks takes the name a page was made with from a
// site copy's database blocks of a page its visitor reads without a name.
func unnamedPageDuplicationBlocks(content map[string]any, unnamed bool) bool {
	if _, made := content["generatedPageTitle"]; !unnamed || !made {
		return false
	}
	delete(content, "generatedPageTitle")
	return true
}
