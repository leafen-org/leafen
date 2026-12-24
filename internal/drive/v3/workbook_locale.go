package v3

import (
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
)

// A workbook's locale: what language and region its numbers and days are
// written in, and its formulas read words in. An Excel file has no place for
// one, so the drive keeps it beside the file, among its app properties
// (office-web sheetFileLocale.ts), and with each version, whose values were
// worked out in it: a version restored, copied or published has the locale it
// had. A file that has none is given none here, whoever writes it: content
// that comes with nothing said of a locale — an upload over the file, a synced
// folder's, an agent's, another editor's — takes the one the file has.

const (
	localeProperty = "leafenLocale"
	// localeHeader is where the office's editor says the locale of the
	// workbook it saves, localeNone where it has none.
	localeHeader = "X-Leafen-Locale"
	localeNone   = "none"
	// localeOfFile is a file's locale, for a statement given its ID.
	localeOfFile = `COALESCE((SELECT json_extract(app_properties, '$.` + localeProperty + `') FROM files WHERE id = ? AND json_valid(app_properties)), '')`
)

var localeTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,3}$`)

// localeSaid is the locale an editor's save of a workbook says it has, ""
// for none; nil where the save, or another kind of file's, says nothing.
func localeSaid(header http.Header, mimeType string) *string {
	said := header.Get(localeHeader)
	if mimeType != officeTypes[".xlsx"] {
		return nil
	}
	if said == localeNone {
		return new("")
	}
	if !localeTag.MatchString(said) {
		return nil
	}
	return &said
}

// localeKept is the locale among a file's app properties, "" for none.
func localeKept(appProperties sql.NullString) string {
	kept := map[string]string{}
	if appProperties.Valid {
		_ = json.Unmarshal([]byte(appProperties.String), &kept)
	}
	return kept[localeProperty]
}

// localeWith is the locale a file with these app properties has once it takes
// this content: the content's own, where it says one.
func (body *content) localeWith(appProperties sql.NullString) string {
	if body != nil && body.locale != nil {
		return *body.locale
	}
	return localeKept(appProperties)
}

// localeAmong adds to the changes of a file's app properties what the content
// put in it says of its locale; a locale the change itself names goes before.
func (body *content) localeAmong(changes map[string]*string, kept sql.NullString) map[string]*string {
	if _, named := changes[localeProperty]; named || body.localeWith(kept) == localeKept(kept) {
		return changes
	}
	changes = maps.Clone(changes)
	if changes == nil {
		changes = map[string]*string{}
	}
	changes[localeProperty] = nil
	if *body.locale != "" {
		changes[localeProperty] = body.locale
	}
	return changes
}
