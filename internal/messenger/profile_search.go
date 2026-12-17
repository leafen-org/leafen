package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/store"
)

// Fields an organization's administrators show in search (관리 › 프로필 ›
// 편집 › 검색에 표시, as Slack's "Show up in Search") find people by what
// their profiles say there, as their names do: the people the screens list
// carry those values (users.list's profile.fields), so the directory, the
// suggestions as a mention is written and the quick search find them, and
// an agent's search of people (users.list's query) asks them too. A field
// turned off, or of a section turned off (settings' profile_hidden), finds
// no one.

// searchedFields are, for each person of the caller's organization, what
// their profile says in the fields shown in search, by field; none where
// they couldn't be read, the people listed as ever.
func (w *web) searchedFields(ctx context.Context, me caller) map[int64]map[string]store.ProfileValue {
	values, err := me.data.SearchableValues(ctx, me.workspace.Org)
	if err != nil || len(values) == 0 {
		return nil
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil
	}
	fields := map[int64]map[string]store.ProfileValue{}
	for user, said := range values {
		for _, one := range said {
			if slices.Contains(set.ProfileHidden, one.Section) {
				continue
			}
			if fields[user] == nil {
				fields[user] = map[string]store.ProfileValue{}
			}
			fields[user][one.Field] = one.ProfileValue
		}
	}
	return fields
}

// searchedWords are what a person's fields shown in search say.
func searchedWords(fields map[string]store.ProfileValue) []string {
	words := []string{}
	for _, one := range fields {
		words = append(words, one.Value, one.Alt)
	}
	return words
}

// withSearched has a person as the screens list them carry what their
// fields shown in search say ({} for nothing), as a profile's fields are.
func withSearched(member map[string]any, said map[string]store.ProfileValue) map[string]any {
	if said == nil {
		said = map[string]store.ProfileValue{}
	}
	member["profile"].(map[string]any)["fields"] = said
	return member
}
