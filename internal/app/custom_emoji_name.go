package app

import (
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A custom emoji is written in text as its name between two colons, so its
// name takes only what reads back from there: letters that aren't capitals,
// digits, "-" and "_". A name is held to that as the emoji is given it
// (refuseNewCustomEmojiName). One kept from before then — with a space, a period or
// a capital in it — stays as it is until someone renames it, comes and goes
// with its workspace's archive (normalizeCustomEmojiName), and is written as
// another name that fits and names it alone (customEmojiMarkdownName).

// customEmojiNameFits reports whether a name is what an emoji may be given.
// A letter may be of a script that has no capitals, and carries the marks and
// the lengthening signs its script writes with: "신난-잎사귀", "สวัสดี", "スター".
func customEmojiNameFits(name string) bool {
	for _, character := range name {
		if !customEmojiNameTakes(character) {
			return false
		}
	}
	return name != ""
}

func customEmojiNameTakes(character rune) bool {
	return character == '_' || character == '-' ||
		unicode.In(character, unicode.Ll, unicode.Lo, unicode.Lm, unicode.M, unicode.Nd)
}

// customEmojiNameMade makes of a name one an emoji may be given: in lower
// case, a "-" for each run of what a name doesn't take, "" when none is left.
func customEmojiNameMade(name string) string {
	return strings.Trim(strings.Join(strings.FieldsFunc(strings.ToLower(name), func(character rune) bool {
		return character == '-' || !customEmojiNameTakes(character)
	}), "-"), "-")
}

// refuseNewCustomEmojiName says why a name can't be given to an emoji now, with
// one near it that can.
func refuseNewCustomEmojiName(name string) error {
	if customEmojiNameFits(name) {
		return nil
	}
	if made := customEmojiNameMade(name); made != "" {
		return customEmojiRefused(`name takes letters that aren't capitals, digits, "-" and "_", with no spaces, as in %q for %q`, made, name)
	}
	return customEmojiRefused(`name takes letters that aren't capitals, digits, "-" and "_", with no spaces; %q has none of them`, name)
}

// customEmojiMarkdownIDLength is how much of its ID an emoji's written name
// ends with where its own name doesn't fit.
const customEmojiMarkdownIDLength = 8

// customEmojiMarkdownName is the word an emoji is written as between colons
// in Markdown: its name, in lower case. A name that reads back as none is
// written as one made of it and the start of the emoji's ID, so the line it is
// in is read whole, and written back it is that emoji and no other whose name
// is near (customEmojiNamed).
func customEmojiMarkdownName(emojiID, name string) string {
	if lowered := strings.ToLower(name); notionMarkdownEmojiName(lowered) {
		return lowered
	}
	// No longer with the ID's start than a name may be.
	made := []rune(customEmojiNameMade(name))
	made = made[:min(len(made), customEmojiMaximumNameRunes-customEmojiMarkdownIDLength-1)]
	if len(made) == 0 {
		made = []rune("emoji")
	}
	return string(made) + "-" + emojiID[:min(len(emojiID), customEmojiMarkdownIDLength)]
}

// customEmojiNamed finds the emoji a word between colons names in a
// workspace, by its name in any case or as customEmojiMarkdownName writes it,
// with the name it goes by; none is "".
func customEmojiNamed(app core.App, workspaceID, word string) (emojiID, name string, err error) {
	emojis := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	_, key, err := normalizeCustomEmojiName(word)
	if err != nil {
		// Too long a word, or none, is no emoji's name.
		return "", "", nil
	}
	if err := app.DB().NewQuery(`SELECT [[id]], [[name]] FROM {{leafen_custom_emojis}}
		WHERE [[workspace_id]]={:workspaceId} AND [[name_key]]={:key} AND [[workspace_import_job_id]]='' LIMIT 1`).
		Bind(dbx.Params{"workspaceId": workspaceID, "key": key}).All(&emojis); err != nil {
		return "", "", err
	}
	if len(emojis) > 0 {
		return emojis[0].ID, emojis[0].Name, nil
	}
	dash := strings.LastIndexByte(word, '-')
	if dash < 0 || len(word)-dash-1 != customEmojiMarkdownIDLength || strings.Trim(word[dash+1:], "0123456789abcdef") != "" {
		return "", "", nil
	}
	if err := app.DB().NewQuery(`SELECT [[id]], [[name]] FROM {{leafen_custom_emojis}}
		WHERE [[workspace_id]]={:workspaceId} AND [[id]]>={:start} AND [[id]]<{:end} AND [[workspace_import_job_id]]=''`).
		Bind(dbx.Params{"workspaceId": workspaceID, "start": word[dash+1:], "end": word[dash+1:] + "g"}).All(&emojis); err != nil {
		return "", "", err
	}
	for _, emoji := range emojis {
		if customEmojiMarkdownName(emoji.ID, emoji.Name) == word {
			return emoji.ID, emoji.Name, nil
		}
	}
	return "", "", nil
}
