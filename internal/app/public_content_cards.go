package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A board's or a gallery's card "페이지 콘텐츠" on a published page draws from
// its row's page as a member's does (databaseRowPageCardReads), read for the
// visitor by the link or site they are at: a screen's cards at once, each
// row's page only as far as opening it there shows it (the snapshot's reach
// and projections). A page it doesn't show is left out of the answer, as if
// it had not been asked for. Drawing a card opens no page, so none is counted
// as viewed; the read log has its row as listed, as the read of its database
// does (read_log_sources.go).

// publicContentCardsRefusal is why a cards request isn't one, or nil.
func publicContentCardsRefusal(input publicContentCardsRequest) error {
	switch {
	case input.Action != publicContentActionCards:
		return refuse(errPublicContentInvalid, "action is %s, not %q", publicContentActionCards, input.Action)
	case input.SourceKind != publicContentSourceShare && input.SourceKind != publicContentSourceSite:
		return refuse(errPublicContentInvalid, "sourceKind is %s or %s, not %q: a view link opens none of its rows' pages",
			publicContentSourceShare, publicContentSourceSite, input.SourceKind)
	case len(input.PageIDs) == 0:
		return refuse(errPublicContentInvalid, "pageIds is empty")
	case len(input.PageIDs) > maxPublicContentCards:
		return refuse(errPublicContentInvalid, "pageIds is at most %d, not %d", maxPublicContentCards, len(input.PageIDs))
	case databaseRowPageCardReads[input.Body] == nil:
		return refuse(errPublicContentInvalid, "body is first or preview, not %q", input.Body)
	}
	for _, id := range input.PageIDs {
		if id == "" || len(id) > maxGraphIdentifierLength {
			return refuse(errPublicContentInvalid, "pageIds holds page ids of 1 to %d characters", maxGraphIdentifierLength)
		}
	}
	return nil
}

func readPublicContentCards(app core.App, input publicContentCardsRequest) (publicContentCardsResponse, error) {
	input.Action, input.SourceKind = strings.TrimSpace(input.Action), strings.TrimSpace(input.SourceKind)
	if err := publicContentCardsRefusal(input); err != nil {
		return publicContentCardsResponse{}, err
	}
	response := publicContentCardsResponse{}
	var shownBy publicVisibilityAuthorization
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		// A snapshot tried again starts over.
		response = publicContentCardsResponse{Cards: []publicContentCard{}}
		now := time.Now().UTC()
		source := publicContentSnapshotRequest{
			Action: publicContentActionSnapshot, SourceKind: input.SourceKind, Token: input.Token, SiteSlug: input.SiteSlug,
		}
		// The link or site itself first: one no longer shown says so, rather
		// than showing no card.
		var err error
		if shownBy, _, _, err = authorizePublicContentPage(txApp, &source, "", now); err != nil {
			return err
		}
		read := map[string]bool{}
		for _, id := range input.PageIDs {
			if read[id] {
				continue
			}
			read[id] = true
			page := source
			page.PageID = id
			blocks, err := readPublicContentCard(txApp, page, input.Body, now)
			if errors.Is(err, errPublicContentNotFound) || errors.Is(err, errPublicVisibilityNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			response.Cards = append(response.Cards, publicContentCard{PageID: id, Blocks: blocks})
		}
		// The pictures other sites keep that they draw (public_content_pictures.go).
		response.Pictures, err = publicPictureSignatures(txApp, response.Cards)
		return err
	})
	if err != nil {
		return publicContentCardsResponse{}, err
	}
	reads := make([]contentRead, 0, len(response.Cards))
	for _, card := range response.Cards {
		reads = append(reads, contentRead{Kind: "row", ID: card.PageID, How: contentReadList})
	}
	recordContentReads(app, shownBy.WorkspaceID,
		contentReader{Via: contentReadViaShare, Client: input.SourceKind + ":" + shownBy.AuthorityID}, reads)
	return response, nil
}

// readPublicContentCard is what one row's card draws from, as its page reads
// to the visitor; not found for a page they can't open, and for one that is
// no database's row.
func readPublicContentCard(app core.App, input publicContentSnapshotRequest, body string, now time.Time) ([]databaseRowPageBodyBlockWire, error) {
	authorization, _, page, err := authorizePublicContentPage(app, &input, "", now)
	if err != nil {
		return nil, err
	}
	if page.GetString("data_source_id") == "" || authorization.databasesAlone(page.Id) != nil {
		return nil, errPublicContentNotFound
	}
	stored, err := databaseRowPageCardReads[body](app, page.Id)
	if err != nil {
		return nil, err
	}
	items := make([]graphReadItem, 0, len(stored))
	parents := map[string]*string{}
	for _, block := range stored {
		content := map[string]any{}
		if err := json.Unmarshal([]byte(block.Content), &content); err != nil {
			return nil, fmt.Errorf("invalid row page block content: %s", block.ID)
		}
		if block.ParentID != "" {
			parents[block.ID] = &block.ParentID
		}
		items = append(items, graphReadItem{Kind: graphReadKindBlock, Value: map[string]any{
			"id": block.ID, "position": block.Position, "type": block.Type, "content": content,
		}})
	}
	if items, err = projectPublicBlockText(app, page.Id, graphItemsAsTheyStand(items)); err != nil {
		return nil, err
	}
	if items, err = projectPublicPageLinks(app, authorization, page.Id, items, now); err != nil {
		return nil, err
	}
	if items, err = projectPublicMentions(app, authorization, page.Id, items, now); err != nil {
		return nil, err
	}
	if items, err = projectPublicCustomEmoji(app, input.SourceKind, authorization, items, now); err != nil {
		return nil, err
	}
	publicGraphNamesAsRead(items, publicVisitorCloser(app, authorization, now, page.Id))
	if err := heldItemsAsPublic(app, page.GetString("workspace"), items); err != nil {
		return nil, err
	}
	blocks := make([]databaseRowPageBodyBlockWire, 0, len(items))
	for _, item := range items {
		block := databaseRowPageBodyBlockWire{}
		block.ID, _ = item.Value["id"].(string)
		block.Position, _ = item.Value["position"].(string)
		block.Type, _ = item.Value["type"].(string)
		block.ParentID = parents[block.ID]
		if block.Content, err = json.Marshal(item.Value["content"]); err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}
