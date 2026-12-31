package organization

import (
	"cmp"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// discoveryAuthors are a page's, a block's or a comment's maker and last
// editor, each said apart: custodianUserIds names a block's maker alone and both of a page's
// together, so words someone else wrote over a block read as its maker's.
type discoveryAuthors struct {
	CreatedBy         string `json:"createdBy,omitempty"`
	CreatedByName     string `json:"createdByName,omitempty"`
	CreatedThrough    string `json:"createdThrough,omitempty"`
	LastEditedBy      string `json:"lastEditedBy,omitempty"`
	LastEditedByName  string `json:"lastEditedByName,omitempty"`
	LastEditedAt      string `json:"lastEditedAt,omitempty"`
	LastEditedThrough string `json:"lastEditedThrough,omitempty"`
}

func discoveryAuthorsOf(authors leafen.ItemAuthors, editedAt string) discoveryAuthors {
	said := discoveryAuthors{CreatedBy: authors.MadeBy}
	if authors.EditedBy != "" {
		said.LastEditedBy, said.LastEditedAt, said.LastEditedThrough = authors.EditedBy, editedAt, authors.EditedThrough
	}
	return said
}

// nameDiscoveryAuthors names the people a window's items name.
func nameDiscoveryAuthors(app core.App, items []discoveryItem) error {
	ids := []string{}
	for _, item := range items {
		ids = append(ids, discoveryCustodians(item.CreatedBy, item.LastEditedBy, item.DeletedBy, item.ReplacedBy)...)
		for _, reaction := range item.reactions() {
			ids = append(ids, reaction.UserID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	names, err := leafen.PeopleNames(app, ids)
	for index := range items {
		item := &items[index]
		// One an import brought is named by it already, where no ID is known.
		if item.CreatedBy != "" {
			item.CreatedByName = cmp.Or(names[item.CreatedBy], item.CreatedByName)
		}
		item.LastEditedByName, item.DeletedByName, item.ReplacedByName = names[item.LastEditedBy], names[item.DeletedBy], names[item.ReplacedBy]
		for at := range item.reactions() {
			item.reactions()[at].UserName = names[item.reactions()[at].UserID]
		}
	}
	return err
}
