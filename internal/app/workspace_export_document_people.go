package app

// personName is how a readable export names a person a value or a comment
// names: their name now (loadPeople), or the words the app shows for one it
// has no name of (personWithoutName).
func (document *workspaceExportDocument) personName(id string) string {
	if name := document.People[id]; name != "" {
		return name
	}
	return personWithoutName(id, document.Language)
}

// authorWithoutAccount says a page's author is no account's: whoever answered a
// form with none, or one that keeps no names, or Leafen itself.
func authorWithoutAccount(id string) bool {
	return id == leafenSystemAuthorID || id == leafenAnonymousAuthorID
}

// personWithoutName is what the app calls someone no account here names
// (peopleDirectory.ts knownName, personLabel), in a reader's language: who
// answered a form with no account, or one that keeps no names, is "익명"; what
// Leafen made on its own is by "Leafen"; anyone else — gone from the
// workspace, or another's connection an archive brought along — is one it
// doesn't know. Never their internal ID, which says nothing to a reader.
func personWithoutName(id, language string) string {
	words := databaseFormulaLocaleFor(language)
	switch id {
	case leafenSystemAuthorID:
		return "Leafen"
	case leafenAnonymousAuthorID:
		return words.anonymousPerson
	}
	return words.unknownPerson
}
