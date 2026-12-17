package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The workspace's People database (schema_baseline.json): a full-page
// database the server makes and keeps, private to the server itself — Leafen's
// own author, leafenSystemAuthorID, which the app names "Leafen" with its
// mark — so it is in no one's
// sidebar or export, and what made its pages; search finds it and its rows,
// to whoever its own access lets read them, which is people_database_access.go's. Its five own properties are
// Name, Email, About, Membership Type and Person (named in English in both
// languages) — and its
// views its two, "Directory View" and "Card View". Each person People lists
// — its owner, members, guests and the deactivated — has a row, made by the
// server when they first show there and kept when they leave, whose Name,
// About, Membership Type and Person follow theirs; its Email is read from
// their account where People is shown (the address stays the reader's to
// see, peopleEmailShown), never kept. The properties its owner adds are
// the database's own, of any kind a database takes.

const (
	peopleDatabaseTitle   = "People"
	peopleSyncTimeout     = time.Minute
	peopleRowPositionSize = 8
)

type peopleDatabase struct {
	WorkspaceID          string `db:"workspace_id"`
	PageID               string `db:"page_id"`
	DataSourceID         string `db:"data_source_id"`
	NamePropertyID       string `db:"name_property_id"`
	EmailPropertyID      string `db:"email_property_id"`
	AboutPropertyID      string `db:"about_property_id"`
	MembershipPropertyID string `db:"membership_property_id"`
	PersonPropertyID     string `db:"person_property_id"`
}

// peopleMemberships are Membership Type's options.
var peopleMemberships = []struct{ ID, Name, Color string }{
	{"owner", "Workspace owner", "red"}, {"member", "Member", "blue"}, {"restricted", "Restricted member", "yellow"},
	{"guest", "Guest", "yellow"}, {"deactivated", "Deactivated", "default"},
}

func loadPeopleDatabase(app core.App, workspaceID string) (peopleDatabase, bool, error) {
	return loadPeopleDatabaseBy(app, "workspace_id", workspaceID)
}

// newPeopleDatabase is the IDs a workspace's People database takes, the
// same each time, so a making that stopped half way is finished by the next.
func newPeopleDatabase(workspaceID string) peopleDatabase {
	id := func(part string) string { return derivedPageID("people-database", workspaceID, part) }
	return peopleDatabase{
		WorkspaceID: workspaceID, PageID: id("page"), DataSourceID: id("source"),
		NamePropertyID: id("name"), EmailPropertyID: id("email"), AboutPropertyID: id("about"),
		MembershipPropertyID: id("membership"), PersonPropertyID: id("person"),
	}
}

// peopleRowID is a person's row in a workspace's People.
func peopleRowID(workspaceID, userID string) string {
	return derivedPageID("people-row", workspaceID, userID)
}

// ensurePeopleDatabase makes the workspace's People database when it has none.
func ensurePeopleDatabase(app core.App, workspaceID string) (peopleDatabase, error) {
	if found, has, err := loadPeopleDatabase(app, workspaceID); err != nil || has {
		return found, err
	}
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok {
		return peopleDatabase{}, errors.New("people database: no page store")
	}
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return peopleDatabase{}, err
	}
	database := newPeopleDatabase(workspaceID)
	move, _, err := loadPeopleDatabaseMove(app, workspaceID)
	if err != nil {
		return peopleDatabase{}, err
	}
	operations, err := peopleDatabaseOperations(database, move)
	if err != nil {
		return peopleDatabase{}, err
	}
	if err := savePeopleDatabasePage(app, workspace, database.PageID); err != nil {
		return peopleDatabase{}, err
	}
	kind := pageKindDatabase
	ctx, cancel := context.WithTimeout(context.Background(), peopleSyncTimeout)
	defer cancel()
	_, err = persistence.applyContentGraphMutationContext(ctx, workspacePermissionOwnerID(workspace), database.PageID,
		graphMutationInput{MutationID: "people-database:" + workspaceID, PageKind: &kind},
		contentGraphMutationHooks{
			// The server makes it; nobody made or named anything in it.
			SuppressNotifications: true, SuppressAutomationEvents: true, LeafenOwn: true,
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return peopleDigest("people-database", workspaceID), nil
			},
			Prepare: func(core.App, pageAuthorization, *crdt.Doc) (contentGraphMutationPreparation, error) {
				return contentGraphMutationPreparation{Operations: operations}, nil
			},
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				_, err := txApp.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_workspace_people_databases}}
					([[workspace_id]], [[page_id]], [[data_source_id]], [[name_property_id]], [[email_property_id]],
						[[about_property_id]], [[membership_property_id]], [[person_property_id]], [[created_at]])
					VALUES ({:workspaceId}, {:pageId}, {:sourceId}, {:name}, {:email}, {:about}, {:membership}, {:person}, {:now})`).
					Bind(dbx.Params{"workspaceId": workspaceID, "pageId": database.PageID, "sourceId": database.DataSourceID,
						"name": database.NamePropertyID, "email": database.EmailPropertyID, "about": database.AboutPropertyID,
						"membership": database.MembershipPropertyID, "person": database.PersonPropertyID,
						"now": time.Now().UTC().UnixMilli()}).Execute()
				return err
			},
		})
	if err != nil {
		return peopleDatabase{}, err
	}
	// Made under its owner's authority, it is still no one's edit: its last
	// editor and its first version are Leafen's, as its people's pages are,
	// so it is not in its owner's Home "최근 편집".
	if err := markLeafenSystemEdited(app, database.PageID, workspacePermissionOwnerID(workspace)); err != nil {
		return peopleDatabase{}, err
	}
	return database, nil
}

// savePeopleDatabasePage keeps the page People's database is: the
// workspace's, at its top, private to the server, made by it.
func savePeopleDatabasePage(app core.App, workspace *core.Record, pageID string) error {
	if _, err := app.FindRecordById(pagesCollection, pageID); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	pages, err := app.FindCollectionByNameOrId(pagesCollection)
	if err != nil {
		return err
	}
	cursor, err := nextWorkspaceUserStateCursor(app, workspace.GetString("owner"))
	if err != nil {
		return err
	}
	page := core.NewRecord(pages)
	page.Id = pageID
	page.Set("owner", workspace.GetString("owner"))
	page.Set("workspace", workspace.Id)
	page.Set("teamspace_id", "")
	page.Set("title", peopleDatabaseTitle)
	page.Set("content", "")
	page.Set("revision", 0)
	page.Set("cursor", cursor)
	page.Set("parent_id", "")
	page.Set("kind", pageKindDatabase)
	page.Set(privatePageOwnerField, leafenSystemAuthorID)
	applyPageTrashState(page, false, "")
	initializePageStyleMetadata(page)
	initializePageCustomizationMetadata(page)
	setNewPageCustodianProvenance(page, leafenSystemAuthorID)
	// One another write made meanwhile — People's read, as the work after
	// the workspace's request makes it — is the one it goes on with.
	if err := app.Save(page); err != nil {
		if _, findErr := app.FindRecordById(pagesCollection, pageID); findErr != nil { // dropped read: unread, the save's own failure is answered
			return err
		}
	}
	return nil
}

// peopleDatabaseOperations make the database: its block, its data source,
// its five own properties, and its two views — or the views People kept
// before, with the properties its owner added (people_database_moves.go).
func peopleDatabaseOperations(database peopleDatabase, move peopleDatabaseMove) ([]graphOperation, error) {
	blockID, directoryID, cardsID := derivedPageID("people-database", database.WorkspaceID, "block"),
		derivedPageID("people-database", database.WorkspaceID, "directory"), derivedPageID("people-database", database.WorkspaceID, "cards")
	moved, firstView, err := peopleMovedOperations(database, move)
	if err != nil {
		return nil, err
	}
	shownFirst := directoryID
	if firstView != "" {
		shownFirst = firstView
	}
	content, _ := json.Marshal(map[string]string{"dataSourceId": database.DataSourceID, "viewId": shownFirst})
	options := make([]map[string]string, 0, len(peopleMemberships))
	for _, option := range peopleMemberships {
		options = append(options, map[string]string{"id": option.ID, "name": option.Name, "color": option.Color})
	}
	membershipConfig, _ := json.Marshal(map[string]any{"options": options})
	property := func(id, kind, name, position string, config json.RawMessage) graphOperation {
		if config == nil {
			config = json.RawMessage(`{}`)
		}
		return graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: id, DataSourceID: database.DataSourceID, Type: kind, Name: name, Position: position, Config: config,
		}}
	}
	order := []string{database.NamePropertyID, database.EmailPropertyID, database.AboutPropertyID, database.MembershipPropertyID, database.PersonPropertyID}
	// Its views list the workspace's owner and members by name, guests and the
	// deactivated left out until their filter is changed, its Person hidden.
	query := map[string]any{
		"sorts":        []map[string]string{{"propertyId": database.NamePropertyID, "direction": "asc"}},
		"quickFilters": []map[string]any{{"propertyId": database.MembershipPropertyID, "operator": "does_not_equal", "value": []string{"guest", "deactivated"}}},
		"rowOrder":     []string{},
	}
	view := func(id, kind, name, position string, extra map[string]any) graphOperation {
		config := map[string]any{}
		for key, value := range query {
			config[key] = value
		}
		for key, value := range extra {
			config[key] = value
		}
		encoded, _ := json.Marshal(config)
		return graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: id, DataSourceID: database.DataSourceID, Type: kind, Name: name, Position: position, Config: encoded,
		}}
	}
	operations := []graphOperation{
		{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{ID: blockID, Position: "a0", Type: "inline_database", Content: content}},
		{Kind: graphOperationKindUpsertDataSource, DataSource: &graphDataSourceWrite{ID: database.DataSourceID, PageID: database.PageID, Title: peopleDatabaseTitle}},
		property(database.NamePropertyID, graphValueTypeTitle, "Name", "a0", nil),
		property(database.EmailPropertyID, graphValueTypeEmail, "Email", "a1", nil),
		property(database.AboutPropertyID, graphValueTypeRichText, "About", "a2", nil),
		property(database.MembershipPropertyID, graphValueTypeSelect, "Membership Type", "a3", membershipConfig),
		property(database.PersonPropertyID, graphValueTypePerson, "Person", "a4", nil),
	}
	if firstView == "" {
		operations = append(operations, view(directoryID, "table", "Directory View", "a0", map[string]any{
			"icon": "user-circle:gray", "propertyOrder": order, "hiddenProperties": []string{database.PersonPropertyID},
		}), view(cardsID, "gallery", "Card View", "a1", map[string]any{
			"icon": "target:gray", "coverProperty": "__none", "visibleProperties": []string{database.MembershipPropertyID},
		}))
	}
	return append(operations, moved...), nil
}

// peoplePerson is a person as People's row shows them.
type peoplePerson struct {
	UserID      string `db:"user_id"`
	DisplayName string `db:"display_name"`
	Avatar      string `db:"avatar"`
	Email       string `db:"email"`
	About       string `db:"about"`
	Membership  string `db:"membership"`
}

// bringPeopleDatabase makes the workspace's People database when it has
// none, a row for each person People lists who has none, and sets each
// row's Name, About, Membership Type and Person to the person's — as the
// server, keeping each row's last edit (an About's own edit is stamped
// where it is written, savePersonAbout) — and sets off its automations with
// what it wrote, as the change of whoever made it
// (admitPeopleRowAutomationEvents); a database it just made is People as it
// was, no one's change. Its rows are written a turn at a time
// (people_database_rows.go), until ctx ends. A run that fails leaves who made
// the changes, and the rows it hadn't written, to the run after it.
func bringPeopleDatabase(ctx context.Context, app core.App, workspaceID string) (database peopleDatabase, err error) {
	actors := takePeopleChangeActors(workspaceID)
	defer func() { keepPeopleChangeActorsIf(err != nil, workspaceID, actors) }()
	_, existed, err := loadPeopleDatabase(app, workspaceID)
	if err != nil {
		return peopleDatabase{}, err
	}
	database, err = ensurePeopleDatabase(app, workspaceID)
	if err != nil {
		return database, err
	}
	people, err := loadPeopleForRows(app, workspaceID, nil)
	if err != nil {
		return database, err
	}
	joined := map[string]int64{}
	stamps := []struct {
		UserID   string `db:"user_id"`
		JoinedAt int64  `db:"joined_at"`
	}{}
	if err := app.DB().NewQuery(peopleJoinedSQL()).Bind(dbx.Params{"workspaceId": workspaceID}).All(&stamps); err != nil {
		return database, err
	}
	for _, stamp := range stamps {
		joined[stamp.UserID] = stamp.JoinedAt
	}
	kept, err := loadPeopleRowValues(app, database, nil)
	if err != nil {
		return database, err
	}
	move, moving, err := loadPeopleDatabaseMove(app, workspaceID)
	if err != nil {
		return database, err
	}
	owned := map[string]bool{}
	for _, raw := range move.Properties {
		if id, _ := peopleMovedPropertyID(raw); id != "" {
			owned[id] = true
		}
	}
	madeAt := map[string]peopleRowMade{}
	for _, person := range people {
		made := peopleRowMade{Created: joined[person.UserID]}
		if row, has := move.Rows[person.UserID]; has {
			if row.JoinedAt > 0 {
				made.Created = row.JoinedAt
			}
			made.Edited, made.EditedBy = row.EditedAt, row.EditedBy
		}
		joined[person.UserID], madeAt[person.UserID] = made.Created, made
	}
	// The people who have no row yet come in the order they joined, as an ID
	// numbers them.
	sort.SliceStable(people, func(i, j int) bool {
		left, right := joined[people[i].UserID], joined[people[j].UserID]
		if (left == 0) != (right == 0) {
			return right == 0
		}
		return left < right
	})
	rows := peopleRows{database: database, move: move, owned: owned, madeAt: madeAt, actors: actors, quiet: !existed}
	if err := rows.bring(ctx, app, rows.writes(people, kept)); err != nil {
		return database, err
	}
	if moving {
		return database, finishPeopleDatabaseMove(app, workspaceID)
	}
	return database, nil
}

// peopleRowMade is when a person's row was made — when they joined — and
// last edited, and by whom (none: the server, when it was made).
type peopleRowMade struct {
	Created, Edited int64
	EditedBy        string
}

// peopleRowValues are the values a person's row holds of them.
func peopleRowValues(database peopleDatabase, person peoplePerson) map[string]graphRowValue {
	encode := func(value any) json.RawMessage {
		raw, _ := json.Marshal(value)
		return raw
	}
	return map[string]graphRowValue{
		database.NamePropertyID:       {Type: graphValueTypeTitle, Value: encode(person.DisplayName)},
		database.AboutPropertyID:      {Type: graphValueTypeRichText, Value: encode(person.About)},
		database.MembershipPropertyID: {Type: graphValueTypeSelect, Value: encode(person.Membership)},
		database.PersonPropertyID:     {Type: graphValueTypePerson, Value: encode([]string{person.UserID})},
	}
}

// peopleRowPosition places a row by when the person joined.
func peopleRowPosition(joinedAt int64, userID string) string {
	if joinedAt <= 0 {
		return "z" + userID
	}
	return fmt.Sprintf("a%0*d", peopleRowPositionSize*2, joinedAt)
}

func peopleWorkspaceOwner(app core.App, workspaceID string) string {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil { // dropped read: names only; unread, the owner goes unnamed
		return ""
	}
	return workspacePermissionOwnerID(workspace)
}

func peopleDigest(parts ...string) string {
	digest := sha256.Sum256([]byte("leafen:" + strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:])
}
