package messenger

import (
	"encoding/json"
	"slices"
	"unicode/utf8"
)

// A person's own sections of files in the Files tab, beside Starred, as
// Slack's: kept whole in their preference file_sections as a JSON list, so
// every device of theirs has them. A file is in one of them at most.

// mostFileSections is how many sections one may make.
const mostFileSections = 100

type fileSection struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Emoji string   `json:"emoji"`
	Files []string `json:"files"`
}

// fileSectionsOK says whether a value is sections the screens can read: ""
// for none.
func fileSectionsOK(value string) bool {
	if value == "" {
		return true
	}
	var sections []fileSection
	if len(value) > mostListed || json.Unmarshal([]byte(value), &sections) != nil || len(sections) > mostFileSections {
		return false
	}
	made, files := map[string]bool{}, map[string]bool{}
	for _, one := range sections {
		if one.ID == "" || len(one.ID) > 32 || made[one.ID] || one.Name == "" || utf8.RuneCountInString(one.Name) > 80 || one.Emoji != "" && !emojiRule.MatchString(one.Emoji) {
			return false
		}
		made[one.ID] = true
		if slices.ContainsFunc(one.Files, func(file string) bool { return !fileIDRule.MatchString(file) || files[file] }) {
			return false
		}
		for _, file := range one.Files {
			files[file] = true
		}
	}
	return true
}
