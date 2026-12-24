package messenger

import (
	"context"
	"strings"
)

// A search kept to a section of the searcher's own sidebar.

// sectionAsked is the section a modifier names (in:<!section^ID>), as the
// screens write one: Starred by its kind until the person changes it.
func sectionAsked(value string) (string, bool) {
	id, ok := strings.CutPrefix(value, "<!section^")
	id, _, _ = strings.Cut(strings.TrimSuffix(id, ">"), "|")
	return id, ok && id != ""
}

// searchedSection is the conversations in a section of the caller's own
// sidebar, as they are now: someone else's holds none for them.
func (w *web) searchedSection(ctx context.Context, me caller, id string) ([]int64, error) {
	sections, err := me.data.Sections(ctx, me.user.PK, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	inside := []int64{}
	for _, section := range sections {
		if section.ID != id && (section.Kind != "stars" || id != "stars") {
			continue
		}
		for _, conversation := range section.Conversations {
			pk, err := me.data.ConversationPK(ctx, conversation)
			if err != nil {
				return nil, err
			}
			inside = append(inside, pk)
		}
	}
	return inside, nil
}
