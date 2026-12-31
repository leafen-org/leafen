package organization

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/csvcell"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An evidence file as a person receives it: one archive of a document anyone
// opens in a browser (organization_discovery_document.go), a table of the
// people in it by name, email and ID, and the file itself as it was captured
// and digested, for a program or an expert to read. The file alone was one
// long line of JSON after another, the people in it by ID and its times in
// UTC, which whoever needs evidence couldn't read.
//
// It is made from the stored file as it is asked for, in the reader's
// language and time zone (?timeZone=Asia/Seoul), so one captured by an
// earlier version has it as well.

func downloadOrganizationDiscoveryBundle(event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationDiscovery(event)
	if !ok {
		return nil
	}
	row, err := organizationDiscoveryExportToServe(event, authorization)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-bundle-read")
	}
	language, err := leafen.ServerTextLanguage(event.App, authorization.PrincipalID, event.Request)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-bundle-language")
	}
	bundle, err := newOrganizationDiscoveryBundle(event.App, row, language, event.Request.URL.Query().Get("timeZone"))
	if err != nil {
		return organizationDiscoveryError(event, err, "export-bundle-make")
	}
	archive, err := bundle.archive()
	if err != nil {
		return organizationDiscoveryError(event, err, "export-bundle-archive")
	}
	digest := sha256.Sum256(archive)
	name := bundle.name()
	header := event.Response.Header()
	header.Set("Content-Type", "application/zip")
	header.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="evidence-%s.zip"; filename*=UTF-8''%s`, row.ID, url.PathEscape(name)))
	header.Set("Content-Length", strconv.Itoa(len(archive)))
	header.Set("ETag", fmt.Sprintf("\"sha256:%s\"", hex.EncodeToString(digest[:])))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	event.Response.WriteHeader(http.StatusOK)
	if _, err := event.Response.Write(archive); err != nil {
		return err
	}
	return recordOrganizationDiscoveryServed(event.App, authorization.PrincipalID, row, name)
}

// organizationDiscoveryBundle is what an archive is made of.
type organizationDiscoveryBundle struct {
	row    storedOrganizationDiscoveryExport
	filter leafen.OrganizationDiscoveryFilter
	words  evidenceWords
	zone   *time.Location
	file   []byte
	items  []evidenceItem
	asOf   string
	unread int
	people map[string]leafen.AccountNamed
	// named are the names the file has its people by, and titled the titles of
	// the pages that are items of it.
	named, titled map[string]string
	titles        map[string]string
	scope         legalHoldTargets
	hold          string
}

func newOrganizationDiscoveryBundle(
	app core.App, row storedOrganizationDiscoveryExport, language, timeZone string,
) (*organizationDiscoveryBundle, error) {
	bundle := &organizationDiscoveryBundle{row: row, words: evidenceWordsIn(language), zone: time.UTC}
	if zone, err := time.LoadLocation(timeZone); err == nil && timeZone != "" && !strings.EqualFold(timeZone, "local") {
		bundle.zone = zone
	}
	if err := json.Unmarshal([]byte(row.FilterJSON), &bundle.filter); err != nil {
		return nil, errOrganizationDiscoveryUnavailable
	}
	file := bytes.Buffer{}
	if err := streamOrganizationDiscoveryArtifact(&file, app, row); err != nil {
		return nil, err
	}
	bundle.file = file.Bytes()
	var err error
	if bundle.items, bundle.asOf, bundle.unread, err = evidenceItems(bundle.file, row.Format); err != nil {
		return nil, err
	}
	ids, pages := slices.Clone(bundle.filter.UserIDs), []string{}
	ids = append(ids, row.OwnerID)
	bundle.named, bundle.titled = map[string]string{}, map[string]string{}
	for _, item := range bundle.items {
		ids = append(ids, item.people()...)
		pages = append(pages, item.PageID)
		if item.Type == "page" {
			bundle.titled[item.ID] = item.Content.Title
		}
		for id, name := range item.named() {
			bundle.named[id] = cmp.Or(bundle.named[id], name)
		}
	}
	if bundle.people, err = leafen.AccountsNamed(app, ids); err != nil {
		return nil, err
	}
	bundle.scope, err = legalHoldTargetsOf(app, leafen.LegalHoldScopeResponse{WorkspaceIDs: bundle.filter.WorkspaceIDs}, len(bundle.filter.WorkspaceIDs))
	if err != nil {
		return nil, err
	}
	if bundle.filter.LegalHoldID != "" {
		hold, err := loadLegalHold(app, row.OrganizationID, bundle.filter.LegalHoldID)
		if err != nil {
			return nil, err
		}
		bundle.hold = hold.Name
	}
	slices.Sort(pages)
	bundle.titles, err = evidencePageTitles(app, slices.Compact(pages))
	return bundle, err
}

// evidencePageTitles are the names of the pages the items are on, for those
// whose page itself isn't among them.
func evidencePageTitles(app core.App, ids []string) (map[string]string, error) {
	pages, err := legalHoldTargetsOf(app, leafen.LegalHoldScopeResponse{PageIDs: ids}, len(ids))
	titles := make(map[string]string, len(pages.Pages))
	for _, page := range pages.Pages {
		titles[page.ID] = page.Name
	}
	return titles, err
}

// name is the archive's: what it is, the hold it is of, and when it was made.
func (bundle *organizationDiscoveryBundle) name() string {
	parts := []string{bundle.words.Title}
	if bundle.hold != "" {
		parts = append(parts, strings.Map(func(letter rune) rune {
			if letter < ' ' || strings.ContainsRune(`/\:*?"<>|`, letter) {
				return ' '
			}
			return letter
		}, firstRunes(bundle.hold, 60)))
	}
	parts = append(parts, time.UnixMilli(bundle.row.CompletedAt).In(bundle.zone).Format("2006-01-02 1504"))
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ") + ".zip"
}

func (bundle *organizationDiscoveryBundle) archive() ([]byte, error) {
	document, err := bundle.document()
	if err != nil {
		return nil, err
	}
	people, err := bundle.peopleTable()
	if err != nil {
		return nil, err
	}
	archive := bytes.Buffer{}
	writer := zip.NewWriter(&archive)
	for _, entry := range []struct {
		name    string
		content []byte
	}{
		{bundle.words.DocumentFile, document}, {bundle.words.PeopleFile, people},
		{bundle.words.ItemsFile + "." + bundle.row.Format, bundle.file},
	} {
		part, err := writer.CreateHeader(&zip.FileHeader{
			Name: entry.name, Method: zip.Deflate, Modified: time.UnixMilli(bundle.row.CompletedAt).In(bundle.zone),
		})
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(entry.content); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}

// peopleTable is each person the items name, by the ID the file has them by.
func (bundle *organizationDiscoveryBundle) peopleTable() ([]byte, error) {
	made, edited, ids := map[string]int{}, map[string]int{}, []string{}
	for _, item := range bundle.items {
		made[item.CreatedBy]++
		if item.LastEditedBy != "" {
			edited[item.LastEditedBy]++
		}
		ids = append(ids, item.people()...)
	}
	slices.SortFunc(ids, func(one, other string) int {
		return cmp.Or(cmp.Compare(bundle.people[one].Name, bundle.people[other].Name), cmp.Compare(one, other))
	})
	// A byte order mark, so a spreadsheet reads the names as UTF-8.
	table := bytes.NewBuffer([]byte{0xef, 0xbb, 0xbf})
	writer := csv.NewWriter(table)
	rows := [][]string{{bundle.words.Name, bundle.words.Email, bundle.words.UserID, bundle.words.ItemsMade, bundle.words.ItemsEdited}}
	for _, id := range slices.Compact(ids) {
		if id == "" {
			continue
		}
		rows = append(rows, []string{
			csvcell.Text(bundle.person(id, "")), csvcell.Text(bundle.people[id].Email), id,
			strconv.Itoa(made[id]), strconv.Itoa(edited[id]),
		})
	}
	err := writer.WriteAll(rows)
	return table.Bytes(), err
}

// person names someone as the file does where it says so, then or elsewhere in
// it, else by the account they have now, and one no account here names as the
// app does. The same file read again after they took another name says the same.
func (bundle *organizationDiscoveryBundle) person(id, then string) string {
	return cmp.Or(then, bundle.named[id], bundle.people[id].Name, leafen.PersonWithoutName(id, bundle.words.Language))
}
