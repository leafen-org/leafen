package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionPageMaking is a page a request of the Notion-compatible API just
// made outside a database, and what is left of it to write.
type notionPageMaking struct {
	PageID, ParentID string
	Input            notionPageCreateRequest
	Title            string
	// Body is its Markdown when it makes sub-pages or databases, checked as
	// the page was made (checkDeferred) and written once it is there.
	Body string
	// Source is the template it is given, Templated.
	Source    notionPageTemplateSource
	Templated bool
}

// finishNotionCreatedPage writes what is left of a page just made — its
// body, its template — taking the page back when that can't be, and answers
// with the page (notion_kept_write.go).
func finishNotionCreatedPage(
	event *core.RequestEvent, ygo *pocketBaseYgoPersistence, identity notionOAuthBearerIdentity, making notionPageMaking,
) error {
	if making.PageID == "" {
		return notionRequestNotCompleted(event, errInvalidNotionPageIdentity)
	}
	var err error
	if making.Body != "" {
		err = writeNotionCreatedPageMarkdown(event, ygo, identity, making.PageID, making.Body, making.Input.MarkdownVersion)
	}
	if err == nil && making.Templated && !making.Source.Database {
		err = applyNotionPageTemplate(event, identity, making.Source, making.PageID)
	}
	if err != nil {
		takeBackNotionCreatedPage(event, ygo, identity, making.PageID)
		return notionPageNotMade(event, err)
	}
	// Made whole, a page made under a page of a wiki is the wiki's
	// (notion_page_written.go).
	followNotionWrite(event, "wiki", func() error {
		return settleNotionPageInWiki(event, ygo, identity, making.PageID)
	})
	written := notionWrittenPageFacts{
		Made: true, Parent: making.parent(), Sent: making.Input.Properties, Title: making.Title,
		Icon: making.Input.Icon, Cover: making.Input.Cover, Locked: making.Input.IsLocked != nil && *making.Input.IsLocked,
	}
	if !making.Templated || !making.Source.Database {
		return answerNotionWrittenPage(event, identity, making.PageID, "", written)
	}
	// A database named as the template makes the page a copy of it, which
	// the answer, read before, names (notion_page_template_database.go).
	response, readErr := readNotionWrittenPage(event, identity, making.PageID, "", true)
	databaseID, err := copyNotionPageTemplateDatabase(event, ygo, identity, making.Source, making.PageID, making.Input.Icon)
	if err != nil {
		takeBackNotionCreatedPage(event, ygo, identity, making.PageID)
		return notionPageNotMade(event, err)
	}
	origin, _ := outwardServerOrigin(event.Request)
	named := func(object map[string]any) map[string]any {
		object["id"], object["url"] = databaseID, notionDatabasePublicURL(origin, databaseID)
		return object
	}
	return answerKeptNotionWrite(event, func() map[string]any {
		return named(notionWrittenPage(event, identity, written))
	}, func() error {
		if readErr != nil {
			return notionDatabaseRowPageReadError(event, readErr)
		}
		event.Response.Header().Set("Cache-Control", "no-store")
		return event.JSON(http.StatusOK, named(response))
	})
}

// parent is the new page's parent as its request named it.
func (making notionPageMaking) parent() map[string]any {
	if making.ParentID == "" {
		return map[string]any{"type": "workspace", "workspace": true}
	}
	return map[string]any{"type": "page_id", "page_id": notionDashedUUID(making.Input.Parent.PageID)}
}

// notionPageNotMade answers a page that wasn't made, or was taken back.
func notionPageNotMade(event *core.RequestEvent, err error) error {
	if errors.Is(err, errDatabaseRowPageConflict) {
		return notionPageTemplateConflict(event)
	}
	requestError := &graphRequestError{}
	if errors.As(err, &requestError) && (requestError.status == http.StatusBadRequest || requestError.precondition) {
		return notionPageValidationError(event, notionPageCreateRefusal(requestError.message))
	}
	return notionPageCreateContentError(event, err)
}
