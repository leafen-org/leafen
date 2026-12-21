package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A write of the Notion-compatible API that was kept is answered as kept.
// Steps follow its commit — noting the connection that made it, giving a wiki
// its page, reading the object back for the answer — and one that failed
// answered the whole request 500: the client, an automation that sends a
// failed request again, made the same page twice. A step that fails now is
// logged (logKeptWriteStep) and the rest go on; an answer that can't be read
// back is made from what was written (notionWrittenPage and the others), as
// much of the object as the request and its write tell, its object and id at
// the least.
//
// A body written after its page — one that makes sub-pages or databases, a
// template's — is part of what was asked: one that can't be written takes the
// page back (takeBackNotionCreatedPage), so the failure answered leaves
// nothing that asking again would double.

const (
	notionKeptWriteKey = "leafen.notionKeptWrite"
	// notionTakenBackKey marks a request whose page was taken back: none of
	// what it asked is left, as if nothing had been saved.
	notionTakenBackKey = "leafen.notionTakenBack"
)

// answerKeptNotionWrite answers a request whose write was kept: by answer,
// or, when answer fails whatever way, by written.
func answerKeptNotionWrite(event *core.RequestEvent, written func() map[string]any, answer func() error) error {
	outer := event.Get(notionKeptWriteKey)
	event.Set(notionKeptWriteKey, written)
	defer event.Set(notionKeptWriteKey, outer)
	err := answer()
	if err == nil {
		return nil
	}
	if answered, kept := answeredNotionKeptWrite(event, "", err, diagnosticSourcePosition(1)); kept {
		return answered
	}
	return err
}

// answeredNotionKeptWrite answers, in place of a failure met on the way to a
// kept write's answer, what was written; false for a request whose write
// isn't kept, or not whole yet.
func answeredNotionKeptWrite(event *core.RequestEvent, code string, cause error, position string) (error, bool) {
	written, _ := event.Get(notionKeptWriteKey).(func() map[string]any)
	if written == nil {
		return nil, false
	}
	event.Set(notionKeptWriteKey, nil)
	if cause == nil {
		cause = errNotionAnswerUnread
	}
	logKeptWriteStep(event.App, "answer", cause, position, "code", safeDiagnosticToken(code), "answerPath", diagnosticAnswerPath())
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, written()), true
}

var errNotionAnswerUnread = errors.New("LEAFEN_NOTION_ANSWER_UNREAD")

// followNotionWrite runs a step that follows a kept write: failing on the
// database, it runs once more, unless it waited out a busy one; failing
// still, it is logged and the request goes on. It is whether the step was done.
func followNotionWrite(event *core.RequestEvent, step string, run func() error) bool {
	err := run()
	if storageFailure(err) && !isSQLiteBusyError(err) {
		err = run()
	}
	logKeptWriteStep(event.App, step, err, diagnosticSourcePosition(1))
	return err == nil
}

// takeBackNotionCreatedPage sends a page a request just made to the trash,
// its body or its template not written whole.
func takeBackNotionCreatedPage(
	event *core.RequestEvent, ygo *pocketBaseYgoPersistence, identity notionOAuthBearerIdentity, pageID string,
) {
	back := followNotionWrite(event, "take-back", func() error {
		page, err := event.App.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		if page.GetString("data_source_id") != "" {
			return trashNotionDatabaseRowPageLast(event, ygo, notionDatabaseRowPageAuthorization{
				Identity: identity, Authority: databaseRowPageAuthority{RowID: pageID},
			})
		}
		return event.App.RunInTransaction(func(txApp core.App) error {
			defer namePageHistoryConnection(txApp, event.Request.Context())()
			metadata := pageMetadataInput{
				Title: page.GetString("title"), ParentID: page.GetString("parent_id"), InTrash: true,
				MutationID: "notion-public-create-back:" + newDiagnosticReference(), BaseCursor: page.GetInt("cursor"),
			}
			_, status, err := applyPageMetadataTransaction(
				txApp, identity.PrincipalID, pageID, metadata, pageMetadataRequestHash(pageID, metadata),
			)
			if err == nil && status != pageMetadataApplied {
				err = graphConflictError(errorCodeGraphPageCursorConflict, "The page changed before it could go to the trash.")
			}
			return err
		})
	})
	event.Set(notionTakenBackKey, back)
}

// notionWrittenPublicID is the public ID an object just written answers
// with: as stored, or, when it can't be read, as it is worked out from the
// object's own.
func notionWrittenPublicID(app core.App, kind, workspaceID, internalID string) string {
	if id, err := ensureNotionObjectIdentity(app, kind, workspaceID, internalID); err == nil {
		return id
	}
	own, ok := "", false
	switch kind {
	case notionObjectIdentityRowPage:
		own, ok = rowPageOwnPublicID(internalID)
	case notionObjectIdentityView:
		own, ok = viewOwnPublicID(internalID)
	case notionObjectIdentityComment:
		own, ok = commentOwnPublicID(internalID)
	case notionObjectIdentityDatabase:
		own, ok = normalizeNotionUUIDRequest(internalID)
	}
	if !ok {
		own, _ = notionCompatibleObjectID(kind, workspaceID, internalID)
	}
	return own
}

// notionWrittenPageFacts is what a write tells of its page without reading
// it back.
type notionWrittenPageFacts struct {
	ID          string // its public ID
	Made        bool   // made by this request, so all it holds is what was sent
	Parent      map[string]any
	Sent        notionRequestProperties
	Title       string // its title line, when no property gives it
	Icon, Cover json.RawMessage
	InTrash     bool
	Locked      bool
}

// notionWrittenPage is a page as its write tells it: one just made whole but
// for what the server works out, one changed by what was changed.
func notionWrittenPage(event *core.RequestEvent, identity notionOAuthBearerIdentity, facts notionWrittenPageFacts) map[string]any {
	now := notionMinuteTimestamp(time.Now())
	properties, title := notionWrittenProperties(facts.Sent)
	if title == nil && facts.Title != "" {
		title = []map[string]any{notionWrittenText(map[string]any{"text": map[string]any{"content": facts.Title}})}
		properties["title"] = map[string]any{"id": "title", "type": "title", "title": title}
	}
	object := map[string]any{
		"object": "page", "id": facts.ID, "last_edited_time": now, "last_edited_by": notionWrittenAuthor(identity),
		"in_trash": facts.InTrash, "properties": properties,
	}
	if origin, err := outwardServerOrigin(event.Request); err == nil {
		object["url"] = notionPageObjectURL(origin, facts.ID, title)
	}
	if facts.Parent != nil {
		object["parent"] = facts.Parent
	}
	if facts.Made {
		object["created_time"], object["created_by"] = now, notionWrittenAuthor(identity)
		object["icon"], object["cover"] = notionWrittenLook(facts.Icon), notionWrittenLook(facts.Cover)
		object["is_archived"], object["is_locked"], object["public_url"] = false, facts.Locked, nil
	}
	return object
}

// notionWrittenAuthor is whom a connection's write names: its bot, or the
// person of a token of their own.
func notionWrittenAuthor(identity notionOAuthBearerIdentity) map[string]any {
	if grant := notionConnectionGrant(identity); grant != "" {
		return map[string]any{"object": "user", "id": notionOAuthBotID(grant)}
	}
	id, err := notionPublicPersonID(identity.PrincipalID)
	if err != nil {
		return nil
	}
	return map[string]any{"object": "user", "id": id}
}

// notionWrittenLook is an icon or a cover as it was sent; none for an upload,
// whose file's address only the stored page knows.
func notionWrittenLook(raw json.RawMessage) any {
	look := map[string]any{}
	if json.Unmarshal(raw, &look) != nil || look["file_upload"] != nil {
		return nil
	}
	return look
}

// notionWrittenProperties are the properties a request sent in the form an
// answer gives them, each under its type, and the title's text among them.
func notionWrittenProperties(sent notionRequestProperties) (map[string]any, []map[string]any) {
	properties, title := map[string]any{}, []map[string]any(nil)
	for _, key := range sent.keys {
		var value any
		if json.Unmarshal(sent.values[key], &value) != nil || value == nil {
			continue
		}
		fields, isObject := value.(map[string]any)
		if !isObject {
			fields = map[string]any{key: value}
		}
		kind, _ := fields["type"].(string)
		for field := range fields {
			if kind == "" && field != "id" && field != "name" {
				kind = field
			}
		}
		held, named := fields[kind]
		if !named {
			continue
		}
		if items, isList := held.([]any); isList && (kind == "title" || kind == "rich_text") {
			texts := make([]map[string]any, 0, len(items))
			for _, item := range items {
				if text, ok := item.(map[string]any); ok {
					texts = append(texts, notionWrittenText(text))
				}
			}
			if held = texts; kind == "title" {
				title = texts
			}
		}
		property := map[string]any{"type": kind, kind: held}
		if id, ok := fields["id"].(string); ok {
			property["id"] = id
		} else if kind == "title" {
			property["id"] = "title"
		}
		properties[key] = property
	}
	return properties, title
}

// notionWrittenText is a piece of rich text as sent with what an answer's
// holds besides: its type, its plain text, its link and its formatting.
func notionWrittenText(sent map[string]any) map[string]any {
	text := map[string]any{"type": "text", "href": nil, "plain_text": ""}
	annotations := map[string]any{
		"bold": false, "italic": false, "strikethrough": false, "underline": false, "code": false, "color": "default",
	}
	for field, value := range sent {
		text[field] = value
	}
	if given, ok := sent["annotations"].(map[string]any); ok {
		for field, value := range given {
			annotations[field] = value
		}
	}
	text["annotations"] = annotations
	if content, ok := sent["text"].(map[string]any); ok {
		said, _ := content["content"].(string)
		text["plain_text"] = said
		link, _ := content["link"].(map[string]any)
		text["text"] = map[string]any{"content": said, "link": content["link"]}
		if link != nil {
			text["href"] = link["url"]
		}
	}
	return text
}

// notionWrittenTitle is a title sent as rich text, in an answer's form.
func notionWrittenTitle(raw json.RawMessage) []map[string]any {
	_, title := notionWrittenProperties(notionRequestProperties{
		keys: []string{"title"}, values: map[string]json.RawMessage{"title": raw},
	})
	if title == nil {
		title = []map[string]any{}
	}
	return title
}

// notionWrittenDataSourceParent is the parent of a data source's page as the
// request named it, its database beside it when that can be read.
func notionWrittenDataSourceParent(app core.App, container notionDataSourceParentAuthority) map[string]any {
	parent := map[string]any{
		"type":           "data_source_id",
		"data_source_id": notionWrittenPublicID(app, notionObjectIdentityDataSource, container.WorkspaceID, container.DataSource),
	}
	if strings.TrimSpace(container.ContainerID) != "" {
		parent["database_id"] = notionWrittenPublicID(app, notionObjectIdentityDatabase, container.WorkspaceID, container.ContainerID)
	}
	return parent
}
