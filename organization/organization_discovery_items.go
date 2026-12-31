package organization

import (
	"bytes"
	"encoding/json"

	leafen "leafen.org/leafen/internal/app"
)

// evidenceItem is an item of an evidence file as its document reads it back.
type evidenceItem struct {
	Type             string   `json:"type"`
	ID               string   `json:"id"`
	Matched          bool     `json:"matched"`
	WorkspaceID      string   `json:"workspaceId"`
	WorkspaceName    string   `json:"workspaceName"`
	PageID           string   `json:"pageId"`
	CustodianUserIDs []string `json:"custodianUserIds"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
	discoveryAuthors
	discoveryCommentEnd
	Content evidenceContent `json:"content"`
	// Whom its properties name.
	valued []discoveryPropertyPart
}

type evidenceContent struct {
	Title       string                     `json:"title"`
	InTrash     bool                       `json:"inTrash"`
	DeletedAt   string                     `json:"permanentlyDeletedAt"`
	DeletedBy   string                     `json:"permanentlyDeletedBy"`
	DeletedName string                     `json:"permanentlyDeletedByName"`
	RemovedAt   string                     `json:"removedForGoodAt"`
	Properties  map[string]json.RawMessage `json:"properties"`
	PlainText   string                     `json:"plainText"`
	Links       []leafen.EvidenceLink      `json:"links"`
	TextUnread  bool                       `json:"textUnread"`
	BlockType   string                     `json:"blockType"`
	ParentBlock string                     `json:"parentBlockId"`
	Position    string                     `json:"position"`
	ParentID    string                     `json:"parentId"`
	PageTitle   string                     `json:"pageTitle"`
	Text        string                     `json:"text"`
	Name        string                     `json:"name"`
	Size        int64                      `json:"size"`
	Attachments []struct {
		Name string `json:"name"`
	} `json:"attachments"`
	Reactions         []leafen.EvidenceReaction `json:"reactions"`
	PropertiesLeftOut int                       `json:"propertiesLeftOut"`
	LinesLeftOut      int                       `json:"linesLeftOut"`
}

func (item evidenceItem) people() []string {
	ids := append([]string{item.CreatedBy, item.LastEditedBy, item.DeletedBy, item.ReplacedBy, item.Content.DeletedBy}, item.CustodianUserIDs...)
	for _, reaction := range item.Content.Reactions {
		ids = append(ids, reaction.UserID)
	}
	for _, person := range item.valued {
		ids = append(ids, person.userID())
	}
	return ids
}

// named are the names the file gives its people, as they were when it was made.
func (item evidenceItem) named() map[string]string {
	names := map[string]string{
		item.CreatedBy: item.CreatedByName, item.LastEditedBy: item.LastEditedByName, item.DeletedBy: item.DeletedByName,
		item.ReplacedBy: item.ReplacedByName, item.Content.DeletedBy: item.Content.DeletedName,
	}
	for _, reaction := range item.Content.Reactions {
		names[reaction.UserID] = reaction.UserName
	}
	for _, person := range item.valued {
		names[person.userID()] = person.Name
	}
	return names
}

// evidenceItems reads a stored file's items back, whichever form it is in, and
// how many blocks' words it hasn't. Its notes — when it was of and what was
// searched for, at its start, and that number, at its end — are none of its
// items: of the first the document takes when, "" in a file made before one
// was read at one moment, and says the rest from the search itself.
func evidenceItems(file []byte, format string) (items []evidenceItem, asOf string, unreadBlocks int, err error) {
	items = []evidenceItem{}
	decoder := json.NewDecoder(bytes.NewReader(file))
	if format == leafen.OrganizationDiscoveryExportFormatJSON {
		if _, err := decoder.Token(); err != nil {
			return nil, "", 0, errOrganizationDiscoveryUnavailable
		}
	}
	for decoder.More() {
		item := struct {
			evidenceItem
			UnreadBlocks int    `json:"unreadBlocks"`
			AsOf         string `json:"asOf"`
		}{}
		if err := decoder.Decode(&item); err != nil {
			return nil, "", 0, errOrganizationDiscoveryUnavailable
		}
		switch item.Type {
		case "search":
			asOf = item.AsOf
		case "unread_blocks":
			unreadBlocks = item.UnreadBlocks
		default:
			for _, property := range item.Content.Properties {
				item.valued = append(item.valued, valuePeople(discoveryValue(property))...)
			}
			items = append(items, item.evidenceItem)
		}
	}
	return items, asOf, unreadBlocks, nil
}
