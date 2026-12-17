package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"golang.org/x/text/unicode/norm"
	"leafen.org/leafen/internal/handover"
)

// The WebDAV drive app's files, as the documents hand them to the service
// that takes its place (service_handover.go). Its "Files" folder held each
// person's own folder (its data "mine", a private page of theirs in the
// app's workspace) and the organization's shared one ("shared"): a folder
// was a page, a file a file block on it. Each comes named as the app showed
// it to a WebDAV client — a title made a name, two alike in a folder told
// apart as " (2)" — so the paths a person's programs knew stay the same.

const webdavAppID = "app.leafen.webdav"

// webdavFileBlockTypes are the blocks that held the app's files.
const webdavFileBlockTypes = `('file', 'image', 'pdf', 'video', 'audio')`

// webdavNames are the app's top folders' names in a place's language.
type webdavNames struct{ files, mine, shared, untitled string }

var (
	webdavKorean  = webdavNames{files: "파일", mine: "내 파일", shared: "공유 파일", untitled: "제목 없음"}
	webdavEnglish = webdavNames{files: "Files", mine: "My files", shared: "Shared files", untitled: "Untitled"}
)

func webdavHandoverSource(app core.App) handover.Source {
	return handover.Source{
		Places: func(context.Context) ([]handover.Place, error) { return webdavPlaces(app) },
		Items:  func(_ context.Context, place handover.Place) ([]handover.Item, error) { return webdavItems(app, place) },
		Open:   func(_ context.Context, fileID string) (io.ReadCloser, error) { return openHandoverFile(app, fileID) },
	}
}

// webdavPlace is a place's top page as the documents keep it.
type webdavPlace struct {
	ID        string `db:"id"`
	Title     string `db:"title"`
	Workspace string `db:"workspace"`
	Created   string `db:"created"`
	Updated   string `db:"updated"`
	CreatedBy string `db:"created_by"`
}

// webdavPlaces are the places of every install of the app not taken down:
// each organization's shared folder, then each person's own.
func webdavPlaces(app core.App) ([]handover.Place, error) {
	installs, err := loadAppInstalls(app, "[[app_id]] = {:app} AND [[removed_at]] = 0", dbx.Params{"app": webdavAppID})
	if err != nil {
		return nil, err
	}
	places := []handover.Place{}
	for _, install := range installs {
		workspaces, err := loadAppWorkspaces(app, install.ID)
		if err != nil {
			return nil, err
		}
		for _, workspace := range workspaces {
			rows := []struct {
				UserID string `db:"user_id"`
				PageID string `db:"page_id"`
			}{}
			if err := app.DB().NewQuery(`SELECT '' AS [[user_id]], [[page_id]] FROM {{leafen_app_data}}
					WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy} AND [[data_key]] = 'shared' AND [[page_id]] != ''
				UNION ALL SELECT [[user_id]], [[page_id]] FROM {{leafen_app_person_data}}
					WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy} AND [[data_key]] = 'mine' AND [[page_id]] != ''
				ORDER BY 1, 2`).Bind(dbx.Params{"install": install.ID, "tenancy": workspace.TenancyKey}).All(&rows); err != nil {
				return nil, err
			}
			for _, row := range rows {
				top := webdavPlace{}
				found, err := queryOne(app.DB().NewQuery(`SELECT [[id]], [[title]], [[workspace]], [[created]], [[updated]], [[created_by]]
					FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace} AND [[deletion_job_id]] = ''`).
					Bind(dbx.Params{"page": row.PageID, "workspace": workspace.WorkspaceID}), &top)
				if err != nil {
					return nil, err
				}
				if !found {
					continue
				}
				names := webdavNamesOf(top.Title)
				place := handover.Place{Install: install.ID, PageID: top.ID, Title: top.Title, Maker: top.CreatedBy,
					Made: handoverPageTime(top.Created), Changed: handoverPageTime(top.Updated)}
				if row.UserID == "" {
					place.Key, place.Path = "shared", names.files+"/"+names.shared
					if place.Members, err = webdavTenancyPeople(app, workspace); err != nil {
						return nil, err
					}
				} else {
					person, known, err := handoverPerson(app, row.UserID)
					if err != nil {
						return nil, err
					}
					if !known {
						continue
					}
					place.Key, place.Path, place.Owner = "mine", names.files+"/"+names.mine, &person
				}
				places = append(places, place)
			}
		}
	}
	return places, nil
}

// webdavNamesOf is the language a place was made in, read from its top's
// title: the app named it in its person's, or its organization's, language.
func webdavNamesOf(title string) webdavNames {
	if title == webdavKorean.mine || title == webdavKorean.shared {
		return webdavKorean
	}
	return webdavEnglish
}

// handoverPerson is an account as a place names it.
func handoverPerson(app core.App, userID string) (handover.Person, bool, error) {
	row := struct {
		Name  string `db:"name"`
		Email string `db:"email"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[name]], [[email]] FROM {{users}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": userID}), &row)
	return handover.Person{UserID: userID, Name: row.Name, Email: visibleAccountEmail(row.Email)}, found, err
}

// webdavTenancyPeople are the people of the organization a shared folder was
// for, who could all open it: its active members who are people and no
// guests, those managing it first; for workspaces made before
// organizations, the people of the app's workspace.
func webdavTenancyPeople(app core.App, workspace storedAppWorkspace) ([]handover.Person, error) {
	rows := []struct {
		UserID string `db:"user_id"`
		Name   string `db:"name"`
		Email  string `db:"email"`
		Role   string `db:"role"`
	}{}
	query := `SELECT [[member]].[[user]] AS [[user_id]], [[person]].[[name]], [[person]].[[email]], [[member]].[[role]]
		FROM {{leafen_organization_memberships}} [[member]] JOIN {{users}} [[person]] ON [[person]].[[id]] = [[member]].[[user]]
		WHERE [[member]].[[organization]] = {:organization} AND [[member]].[[status]] = {:active} AND [[member]].[[role]] != {:guest}
			AND ` + accountMayActSQL("[[member]].[[user]]") + `
			AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]] = [[member]].[[user]])
		ORDER BY [[member]].[[role]] NOT IN ({:owner}, {:admin}), [[member]].[[created]], [[member]].[[user]]`
	organizationID := appTenancyOrganization(workspace.TenancyKey)
	if organizationID == "" {
		query = `SELECT [[member]].[[user_id]], [[person]].[[name]], [[person]].[[email]], '' AS [[role]]
			FROM {{leafen_workspace_memberships}} [[member]] JOIN {{users}} [[person]] ON [[person]].[[id]] = [[member]].[[user_id]]
			WHERE [[member]].[[workspace_id]] = {:workspace} AND [[member]].[[user_id]] != {:account}
				AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]] = [[member]].[[user_id]])
			ORDER BY [[member]].[[created]], [[member]].[[user_id]]`
	}
	if err := app.DB().NewQuery(query).Bind(dbx.Params{"organization": organizationID, "active": organizationMemberStatusActive,
		"guest": organizationRoleGuest, "owner": organizationRoleOwner, "admin": organizationRoleAdmin,
		"workspace": workspace.WorkspaceID, "account": workspace.AccountID}).All(&rows); err != nil {
		return nil, err
	}
	people := make([]handover.Person, 0, len(rows))
	for _, row := range rows {
		people = append(people, handover.Person{UserID: row.UserID, Name: row.Name, Email: visibleAccountEmail(row.Email),
			Manages: row.Role == organizationRoleOwner || row.Role == organizationRoleAdmin})
	}
	return people, nil
}

// webdavItems are a place's folders and files, as the app's "Files" listed
// them: under each folder its pages, then the files on it, in the page's
// order; pages in the trash and others' private pages stay out, as they did.
func webdavItems(app core.App, place handover.Place) ([]handover.Item, error) {
	var workspace string
	if err := app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:page}`).
		Bind(dbx.Params{"page": place.PageID}).Row(&workspace); err != nil {
		return nil, err
	}
	names := webdavNamesOf(place.Title)
	privateTo := ""
	if place.Owner != nil {
		privateTo = place.Owner.UserID
	}
	items := []handover.Item{}
	type folder struct{ id, path string }
	queue := []folder{{id: place.PageID, path: place.Path}}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		children, err := webdavFolderItems(app, workspace, at.id, privateTo, names)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			child.Parent, child.Path = at.id, at.path+"/"+child.Name
			items = append(items, child)
			if child.Folder {
				queue = append(queue, folder{id: child.ID, path: child.Path})
			}
		}
	}
	return items, nil
}

// webdavFolderItems are one folder's pages and files, named as the app named them.
func webdavFolderItems(app core.App, workspace, pageID, privateTo string, names webdavNames) ([]handover.Item, error) {
	pages := []webdavPlace{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[title]], [[workspace]], [[created]], [[updated]], [[created_by]] FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspace} AND [[parent_id]] = {:parent} AND [[in_trash]] = FALSE AND [[archived_at]] = ''
			AND [[notion_import_staging]] = FALSE AND [[deletion_job_id]] = '' AND [[private_owner_id]] IN ('', {:private})
		ORDER BY [[position]], [[id]]`).Bind(dbx.Params{"workspace": workspace, "parent": pageID, "private": privateTo}).All(&pages); err != nil {
		return nil, err
	}
	var page webdavPlace
	if _, err := queryOne(app.DB().NewQuery(`SELECT [[created]], [[updated]] FROM {{leafen_pages}} WHERE [[id]] = {:page}`).
		Bind(dbx.Params{"page": pageID}), &page); err != nil {
		return nil, err
	}
	// Each file block with its stored file's record, in the one statement.
	blocks := []struct {
		ID          string  `db:"id"`
		Content     string  `db:"content"`
		Created     int64   `db:"created"`
		Updated     int64   `db:"updated"`
		Maker       string  `db:"created_by"`
		Stored      bool    `db:"stored"`
		Modified    int64   `db:"modified"`
		Size        float64 `db:"size"`
		SHA256      string  `db:"sha256"`
		ContentType string  `db:"content_type"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[block]].[[id]], [[block]].[[content]], [[block]].[[created]], [[block]].[[updated]],
			[[block]].[[created_by]], [[file]].[[id]] IS NOT NULL AS [[stored]], COALESCE([[file]].[[client_modified]], 0) AS [[modified]],
			COALESCE([[file]].[[size]], 0) AS [[size]], COALESCE([[file]].[[sha256]], '') AS [[sha256]],
			COALESCE([[file]].[[content_type]], '') AS [[content_type]]
		FROM {{leafen_blocks}} [[block]]
		LEFT JOIN {{leafen_files}} [[file]] ON [[file]].[[id]] = json_extract([[block]].[[content]], '$.fileId')
		WHERE [[block]].[[workspace_id]] = {:workspace} AND [[block]].[[page_id]] = {:page} AND [[block]].[[type]] IN ` + webdavFileBlockTypes + `
		ORDER BY [[block]].[[parent_id]], [[block]].[[position]], [[block]].[[id]]`).
		Bind(dbx.Params{"workspace": workspace, "page": pageID}).All(&blocks); err != nil {
		return nil, err
	}
	items := []handover.Item{}
	for _, child := range pages {
		items = append(items, handover.Item{ID: child.ID, Name: webdavCleanName(child.Title, names.untitled), Folder: true,
			Made: handoverPageTime(child.Created), Changed: handoverPageTime(child.Updated), Maker: child.CreatedBy})
	}
	for _, block := range blocks {
		content := struct {
			FileID string `json:"fileId"`
			Name   string `json:"name"`
		}{}
		if json.Unmarshal([]byte(block.Content), &content) != nil || content.FileID == "" {
			continue
		}
		if !block.Stored {
			return nil, fmt.Errorf("the file %s of block %s isn't there", content.FileID, block.ID)
		}
		// A file's times are its block's, its sender's own time for it
		// first; a block too old to say keeps its page's, as the app showed.
		made, changed := handoverMilliTime(block.Created), handoverMilliTime(block.Updated)
		if block.Updated == 0 {
			made, changed = handoverPageTime(page.Created), handoverPageTime(page.Updated)
		}
		if block.Modified > 0 {
			changed = handoverMilliTime(block.Modified)
		}
		items = append(items, handover.Item{ID: block.ID, Name: webdavCleanName(content.Name, "file"), Made: made, Changed: changed,
			Maker: block.Maker, FileID: content.FileID, Size: int64(block.Size), SHA256: block.SHA256, ContentType: block.ContentType})
	}
	// Two alike get numbers, in the order the folder lists them: each name is
	// counted by its folded form, not held against every name before it.
	alike := map[string]int{}
	for index := range items {
		folded := webdavFolded(norm.NFC.String(items[index].Name))
		alike[folded]++
		items[index].Name = webdavNumbered(items[index].Name, alike[folded], !items[index].Folder)
	}
	return items, nil
}

// webdavFolded is a name with each letter as the least of those it matches
// regardless of case, so two names are alike (strings.EqualFold) exactly
// when their folded forms are the same.
func webdavFolded(name string) string {
	folded := strings.Builder{}
	folded.Grow(len(name))
	for _, letter := range name {
		least := letter
		for other := unicode.SimpleFold(letter); other != letter; other = unicode.SimpleFold(other) {
			least = min(least, other)
		}
		folded.WriteRune(least)
	}
	return folded.String()
}

// webdavCleanName is a title as the app made it a file name: one line, no slash.
func webdavCleanName(title, untitled string) string {
	name := strings.Join(strings.Fields(norm.NFC.String(title)), " ")
	name = strings.NewReplacer("/", "／", "\\", "＼").Replace(name)
	if name == "" || name == "." || name == ".." {
		return untitled
	}
	return name
}

// webdavNumbered gives the second and later of a name " (2)", " (3)", before
// a file's extension.
func webdavNumbered(name string, index int, file bool) string {
	if index < 2 {
		return name
	}
	stem, extension := name, ""
	if file {
		if dot := strings.LastIndex(name, "."); dot > 0 {
			stem, extension = name[:dot], name[dot:]
		}
	}
	return fmt.Sprintf("%s (%d)%s", stem, index, extension)
}

// handoverPageTime reads a page's time as the documents keep it.
func handoverPageTime(value string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05Z", time.RFC3339Nano} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func handoverMilliTime(milli int64) time.Time {
	if milli <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(milli).UTC()
}

// openHandoverFile opens a stored file's bytes, once they are checked to be
// the ones recorded.
func openHandoverFile(app core.App, fileID string) (io.ReadCloser, error) {
	record, err := app.FindRecordById(filesCollection, fileID)
	if err != nil {
		return nil, err
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	if err := verifyProductFileStorageIdentity(app, fsys, record); err != nil {
		fsys.Close()
		return nil, err
	}
	reader, err := fsys.GetReader(productFileStorageKey(record))
	if err != nil {
		fsys.Close()
		return nil, err
	}
	return handoverReader{ReadCloser: reader, fsys: fsys}, nil
}

type handoverReader struct {
	io.ReadCloser
	fsys *filesystem.System
}

func (reader handoverReader) Close() error {
	err := reader.ReadCloser.Close()
	reader.fsys.Close()
	return err
}
