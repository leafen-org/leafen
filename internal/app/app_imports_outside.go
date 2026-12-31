package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app writes past a page's own change is held where it is read, to
// what the app may write in a page itself (app_pictures_outside.go).
//
// An import is read as it is asked for, and a job writes what was read: its
// items are held as they are read (holdAppImportItems), so what the app sent
// is read once, by the one reading that makes the blocks — a second reading,
// made to find the pictures, let through whatever the two read apart
// (2026-12-30: a bracket in a picture's name). A packed file is read by its
// job, which knows only its person, and may name anything, so it is brought
// for an app that may go anywhere alone. A comment and a row template are held
// by their requests' JSON.

var (
	appImportPacked  = regexp.MustCompile(`^/workspaces/[^/]+/imports/(?:archive|batches)(?:/.*)?$`)
	appCommentPaths  = regexp.MustCompile(`^/(?:pages|database-rows)/[^/]+/(?:comments|suggestions)(?:/([^/]+))?$`)
	appTemplatePaths = regexp.MustCompile(`^/pages/([^/]+)/databases/[^/]+/toolbar-config/mutations$`)
)

// holdAppBrought holds what an app asks for past a page's own change, nil for
// any other request. Its body is read as the route reads it, once the key may
// do so there.
func holdAppBrought(event *core.RequestEvent, path string) error {
	hold, calls := newAppHold(event.Request.Context(), event.App, "", "")
	if !calls || event.Request.Method == http.MethodGet || event.Request.Method == http.MethodDelete {
		return nil
	}
	if at := appCommentPaths.FindStringSubmatch(path); at != nil {
		return hold.comment(event, at[1])
	}
	if at := appTemplatePaths.FindStringSubmatch(path); at != nil {
		return hold.templates(event, at[1])
	}
	if !appImportPacked.MatchString(path) {
		return nil
	}
	why, err := hold.caller.no(hold.ctx, hold.app, appOutsideNeed{})
	if err != nil || why == "" {
		return err
	}
	return refusedFor(http.StatusForbidden, errorCodeUserKeyClosed, why+
		" A packed file may name pictures anywhere: bring its text in as Markdown.")
}

// comment takes a link's own picture out of what an app says beside a page; the
// link stays, and a picture the comment has already.
func (hold *appHold) comment(event *core.RequestEvent, commentID string) error {
	body, err := readUserKeyBody(event.Request)
	if err != nil {
		return err
	}
	needs, err := needsOf(body)
	if err != nil || len(needs) == 0 {
		return err
	}
	if commentID != "" {
		had := ""
		if _, err := queryRow(hold.app.DB().NewQuery(`SELECT [[body_json]] FROM {{leafen_comments}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": commentID}).WithContext(hold.ctx), &had); err != nil {
			return err
		}
		if hold.had, err = needsOf([]byte(had)); err != nil {
			return err
		}
	}
	kept, err := hold.keepBut(needs)
	if err != nil || len(kept.needs) == 0 {
		return err
	}
	read := any(nil)
	if err := json.Unmarshal(body, &read); err != nil {
		return kept.refusal()
	}
	left := partWithout(read, kept)
	raw, err := json.Marshal(left)
	if err != nil {
		return err
	}
	if still, err := needsOf(raw); err != nil || kept.has(still) {
		return kept.refusal()
	}
	event.Request.Body, event.Request.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
	hold.sayLeftOut()
	return nil
}

// templates refuses a row template with what the app may not write in a page,
// but for what the template has.
func (hold *appHold) templates(event *core.RequestEvent, pageID string) error {
	body, err := readUserKeyBody(event.Request)
	if err != nil {
		return err
	}
	read := any(nil)
	if json.Unmarshal(body, &read) != nil {
		// The route says what is wrong with it.
		return nil
	}
	if _, err := queryRow(hold.app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).WithContext(hold.ctx), &hold.workspaceID); err != nil {
		return err
	}
	asked, _ := read.(map[string]any)
	operations, _ := asked["operations"].([]any)
	for _, each := range operations {
		needs, err := needsOf(each)
		if err != nil {
			return err
		}
		operation, _ := each.(map[string]any)
		templateID, _ := operation["templateId"].(string)
		of, _ := newAppHold(hold.ctx, hold.app, hold.workspaceID, templateID)
		if kept, err := of.keep(needs); err != nil {
			return err
		} else if err := kept.refusal(); err != nil {
			return err
		}
	}
	return nil
}

// holdAppImportItems is what an import brings with what its app may not have
// go outside written another way, as in a page's own change: a picture a line
// with a link to it, a link without its picture, a page without its icon or
// cover. What can't be is refused with why. done says in the answer what was
// left out, once the items are read. pageID is the page they go to, "" for a
// new one.
func holdAppImportItems(app core.App, workspaceID, pageID string, source workspaceImportItemSource) (held workspaceImportItemSource, done func()) {
	hold, calls := newAppHold(transactionCall(app), app, workspaceID, pageID)
	if !calls {
		return source, func() {}
	}
	return func(emit func(workspaceImportStagedItem) error) error {
		return source(func(item workspaceImportStagedItem) error {
			item, err := hold.importItem(item)
			if err != nil {
				return err
			}
			return emit(item)
		})
	}, hold.sayLeftOut
}

func (hold *appHold) importItem(item workspaceImportStagedItem) (workspaceImportStagedItem, error) {
	needs, err := needsOf(item)
	if err != nil || len(needs) == 0 {
		return item, err
	}
	kept, err := hold.keep(needs)
	if err != nil || len(kept.needs) == 0 {
		return item, err
	}
	if item.Head != nil {
		head := *item.Head
		if kept.has([]appOutsideNeed{{address: shownAddress(graphBlockTypeImage, head.Icon)}, {address: outsideAddress(head.Icon)}}) {
			head.Icon, head.IconType = "", ""
		}
		if kept.has([]appOutsideNeed{{address: coverAddress(head.Cover)}}) {
			head.Cover = ""
		}
		item.Head = &head
	}
	if item.Operation != nil {
		of, err := needsOf(item.Operation)
		if err != nil {
			return item, err
		}
		if kept.has(of) {
			written, line, told, err := operationWithoutOutside(*item.Operation, of, kept)
			if err != nil {
				return item, err
			}
			if !told || line != nil {
				return item, kept.refusal()
			}
			item.Operation = &written
		}
	}
	item.Spans = spansWithoutOutside(item.Spans, kept)
	if item.Type != "" && len(item.Content) > 0 {
		block, line, told, err := blockWithoutOutside(graphBlock{ID: item.ID, Type: item.Type, Content: item.Content}, needs, kept)
		if err != nil {
			return item, err
		}
		if !told {
			return item, kept.refusal()
		}
		item.Type, item.Content = block.Type, block.Content
		if line != nil {
			item.Text, item.Spans, item.TextDelta = line.Text, []graphTextSpan{*line}, nil
		}
	}
	// Whatever part of it names it still, none of the above having taken it out.
	if still, err := needsOf(item); err != nil {
		return item, err
	} else if kept.has(still) {
		return item, kept.refusal()
	}
	return item, nil
}
