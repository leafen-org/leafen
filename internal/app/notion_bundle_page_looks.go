package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A bundle moved into a workspace that has pages brings how its pages and
// databases look, as one put whole into an empty workspace does: the font,
// small text and full width, what each shows of its headings, comments and
// links, where its cover stands, when it was archived, and whether a
// database hides its description and what it was made as. The engine reads
// the bundle as Notion's API gives a page, which says none of it. A lock it
// does say, which the engine brings (notion_import_row_cover.go).

// notionBundleLookKey is what the last run left of a page's look, by the page
// it is here; notionBundleDatabaseLookKey a database's, by its source's key.
const (
	notionBundleLookKey         = "page-look:"
	notionBundleArchivedKey     = "page-archived:"
	notionBundleDatabaseLookKey = "database-look:"
)

// notionBundlePageLook is a page's look as it reads: what is left empty, for
// its default, is that default.
type notionBundlePageLook struct {
	Font           string `db:"font" json:"font"`
	SmallText      bool   `db:"small_text" json:"smallText"`
	FullWidth      bool   `db:"full_width" json:"fullWidth"`
	Outline        string `db:"outline" json:"outline"`
	InlineComments string `db:"inline_comments" json:"inlineComments"`
	Backlinks      string `db:"backlinks" json:"backlinks"`
	PageComments   string `db:"page_comments" json:"pageComments"`
	CoverPosition  int    `db:"cover_position" json:"coverPosition"`
}

var notionBundlePageLookPlain = notionBundlePageLook{
	Font: pageFontDefault, Outline: pageTableOfContentsDisplayDefault, InlineComments: pageInlineCommentsDisplayDefault,
	Backlinks: pageBacklinksDisplayDefault, PageComments: pageCommentsDisplayDefault, CoverPosition: pageCoverMiddle,
}

// notionBundlePageLookSQL reads the look of the page aliased. How a database's
// pages and templates show their links and comments is their database's
// layout's to say.
func notionBundlePageLookSQL(alias string) string {
	or := func(column, plain string) string {
		return `COALESCE(NULLIF(` + alias + `.[[` + column + `]], ''), '` + plain + `')`
	}
	own := func(column, plain string) string {
		return `CASE WHEN ` + alias + `.[[data_source_id]] = '' AND NOT ` + alias + `.[[database_template]] THEN ` + or(column, plain) + ` ELSE '` + plain + `' END`
	}
	return or("font", pageFontDefault) + ` AS [[font]], ` + alias + `.[[small_text]], ` + alias + `.[[full_width]],
		` + or("table_of_contents_display", pageTableOfContentsDisplayDefault) + ` AS [[outline]],
		` + or("inline_comments_display", pageInlineCommentsDisplayDefault) + ` AS [[inline_comments]],
		` + own("backlinks_display", pageBacklinksDisplayDefault) + ` AS [[backlinks]],
		` + own("page_comments_display", pageCommentsDisplayDefault) + ` AS [[page_comments]],
		CASE WHEN ` + alias + `.[[cover]] != '' THEN ` + alias + `.[[cover_position]] ELSE {:middle} END AS [[cover_position]]`
}

func (look notionBundlePageLook) hash() string {
	encoded, _ := json.Marshal(look)
	return notionBundleSettingHash(string(encoded))
}

// looks brings the looks of the moved pages, templates and databases.
func (mover *notionBundleMover) looks() error {
	names := mover.names
	stored := []struct {
		ID         string `db:"id"`
		RowSource  string `db:"row_source"`
		Template   bool   `db:"template"`
		ArchivedAt string `db:"archived_at"`
		notionBundlePageLook
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[page]].[[id]], [[page]].[[data_source_id]] AS [[row_source]], [[page]].[[database_template]] AS [[template]], [[page]].[[archived_at]],
				` + notionBundlePageLookSQL("[[page]]") + `
			FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = FALSE
		) WHERE [[font]] != {:font} OR [[small_text]] OR [[full_width]] OR [[outline]] != {:outline} OR [[inline_comments]] != {:inline}
			OR [[backlinks]] != {:backlinks} OR [[page_comments]] != {:comments} OR [[cover_position]] != {:middle} OR [[archived_at]] != ''
		ORDER BY [[id]]
	`).Bind(dbx.Params{
		"workspace": names.ids.stagingID, "font": notionBundlePageLookPlain.Font, "outline": notionBundlePageLookPlain.Outline,
		"inline": notionBundlePageLookPlain.InlineComments, "backlinks": notionBundlePageLookPlain.Backlinks,
		"comments": notionBundlePageLookPlain.PageComments, "middle": pageCoverMiddle,
	}).All(&stored); err != nil {
		return err
	}
	brought := map[string]bool{}
	for _, held := range stored {
		native, err := "", error(nil)
		switch {
		case held.Template:
			native, err = names.template(held.ID)
		case held.RowSource != "":
			native, _, err = names.became("row", held.ID, held.RowSource)
		default:
			native, err = names.page(held.ID)
		}
		if err != nil {
			return err
		}
		if native == "" {
			continue
		}
		brought[native] = true
		if err := mover.keepPageLook(native, held.notionBundlePageLook); err != nil {
			return err
		}
		if err := mover.keepArchivedTime(native, held.ArchivedAt); err != nil {
			return err
		}
	}
	// Those the bundle has plain again.
	last, err := mover.settingsKept(notionBundleLookKey)
	if err != nil {
		return err
	}
	for _, native := range last {
		if !brought[native] {
			if err := mover.keepPageLook(native, notionBundlePageLookPlain); err != nil {
				return err
			}
		}
	}
	return mover.databaseLooks()
}

// settingsKept are the subjects of the settings of a kind an earlier run kept.
func (mover *notionBundleMover) settingsKept(key string) ([]string, error) {
	subjects := []string{}
	err := mover.names.app.DB().NewQuery(`
		SELECT substr([[object_id]], length({:key}) + 1) FROM {{leafen_bundle_import_versions}}
		WHERE [[connection_id]] = {:connection} AND [[object_id]] >= {:key} AND [[object_id]] < {:after} ORDER BY [[object_id]]
	`).Bind(dbx.Params{
		"connection": mover.names.ids.connectionID, "key": key, "after": strings.TrimSuffix(key, ":") + ";",
	}).Column(&subjects)
	return subjects, err
}

// keepPageLook gives a moved page the look the bundle's has: the first time
// while it is plain here, and again as the bundle's changes, while it looks as
// the last run left it.
func (mover *notionBundleMover) keepPageLook(pageID string, look notionBundlePageLook) error {
	app := mover.names.app
	read := func() (here notionBundlePageLook, err error) {
		err = app.DB().NewQuery(`SELECT ` + notionBundlePageLookSQL("[[page]]") + ` FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[id]] = {:id}`).
			Bind(dbx.Params{"id": pageID, "middle": pageCoverMiddle}).One(&here)
		return here, err
	}
	here, err := read()
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	version := notionBundleSettingVersion{ids: mover.names.ids, key: notionBundleLookKey + pageID}
	last, err := version.last()
	if err != nil {
		return err
	}
	if last == "" && here != notionBundlePageLookPlain || last != "" && last != here.hash() || here == look {
		return nil
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET [[font]] = {:font}, [[small_text]] = {:small}, [[full_width]] = {:wide},
			[[table_of_contents_display]] = {:outline}, [[inline_comments_display]] = {:inline},
			[[backlinks_display]] = CASE WHEN [[data_source_id]] = '' AND NOT [[database_template]] THEN {:backlinks} ELSE [[backlinks_display]] END,
			[[page_comments_display]] = CASE WHEN [[data_source_id]] = '' AND NOT [[database_template]] THEN {:comments} ELSE [[page_comments_display]] END,
			[[cover_position]] = CASE WHEN [[cover]] != '' THEN {:position} ELSE [[cover_position]] END
		WHERE [[id]] = {:id}
	`).Bind(dbx.Params{
		"id": pageID, "font": look.Font, "small": look.SmallText, "wide": look.FullWidth, "outline": look.Outline, "inline": look.InlineComments,
		"backlinks": look.Backlinks, "comments": look.PageComments, "position": look.CoverPosition,
	}).Execute(); err != nil {
		return err
	}
	if here, err = read(); err != nil {
		return err
	}
	return version.keep(here.hash(), mover.now)
}

// keepArchivedTime has a page that came archived say when it was, as a run
// first brings it: the engine archives it as it arrives.
func (mover *notionBundleMover) keepArchivedTime(pageID, archivedAt string) error {
	version := notionBundleSettingVersion{ids: mover.names.ids, key: notionBundleArchivedKey + pageID}
	if last, err := version.last(); err != nil || last != "" || archivedAt == "" {
		return err
	}
	if _, err := mover.names.app.DB().NewQuery(`UPDATE {{leafen_pages}} SET [[archived_at]] = {:at} WHERE [[id]] = {:id} AND [[archived_at]] != ''`).
		Bind(dbx.Params{"id": pageID, "at": archivedAt}).Execute(); err != nil {
		return err
	}
	return version.keep(archivedAt, mover.now)
}

// notionBundleDatabaseLook is what a database shows of its head.
type notionBundleDatabaseLook struct {
	DescriptionHidden bool `db:"description_hidden" json:"descriptionHidden"`
	CoverPosition     int  `db:"cover_position" json:"coverPosition"`
}

const notionBundleDatabaseLookSQL = `[[source]].[[description_hidden]],
	CASE WHEN [[source]].[[cover]] != '' THEN [[source]].[[cover_position]] ELSE {:middle} END AS [[cover_position]],
	[[source]].[[starter_template]], [[source]].[[database_type]], [[source]].[[untitled_name]]`

// databaseLooks brings whether each moved database hides its description,
// where its cover stands and what it was made as. One the plan joins to
// another goes by that one's.
func (mover *notionBundleMover) databaseLooks() error {
	names := mover.names
	type database struct {
		ID string `db:"id"`
		notionBundleDatabaseLook
		StarterTemplate string `db:"starter_template"`
		DatabaseType    string `db:"database_type"`
		UntitledName    string `db:"untitled_name"`
	}
	stored := []database{}
	if err := names.app.DB().NewQuery(`SELECT [[source]].[[id]], ` + notionBundleDatabaseLookSQL + `
		FROM {{leafen_data_sources}} AS [[source]] WHERE [[source]].[[workspace_id]] = {:workspace} ORDER BY [[source]].[[id]]`).
		Bind(dbx.Params{"workspace": names.ids.stagingID, "middle": pageCoverMiddle}).All(&stored); err != nil {
		return err
	}
	plain := notionBundleDatabaseLook{CoverPosition: pageCoverMiddle}
	hash := func(look notionBundleDatabaseLook) string {
		encoded, _ := json.Marshal(look)
		return notionBundleSettingHash(string(encoded))
	}
	for _, held := range stored {
		source, err := names.source(held.ID)
		if err != nil {
			return err
		}
		if _, joined := mover.run.mergeTarget(source.Database); source.Native == "" || joined {
			continue
		}
		here := database{}
		if err := names.app.DB().NewQuery(`SELECT [[source]].[[id]], ` + notionBundleDatabaseLookSQL + ` FROM {{leafen_data_sources}} AS [[source]] WHERE [[source]].[[id]] = {:id}`).
			Bind(dbx.Params{"id": source.Native, "middle": pageCoverMiddle}).One(&here); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		made := importedDataSourceStarterIdentity(&archiveDataSourceStarterIdentity{
			StarterTemplate: held.StarterTemplate, DatabaseType: held.DatabaseType, UntitledName: held.UntitledName,
		})
		if made != nil && here.StarterTemplate == "" && here.DatabaseType == "" && here.UntitledName == "" {
			if err := recordDataSourceStarterIdentity(names.app, source.Native, *made); err != nil {
				return err
			}
		}
		version := notionBundleSettingVersion{ids: names.ids, key: notionBundleDatabaseLookKey + source.Key}
		last, err := version.last()
		if err != nil {
			return err
		}
		look := held.notionBundleDatabaseLook
		if last == "" && here.notionBundleDatabaseLook != plain || last != "" && last != hash(here.notionBundleDatabaseLook) || here.notionBundleDatabaseLook == look {
			continue
		}
		pageID, err := notionMigrationDataSourcePage(names.app, source.Native)
		if err != nil {
			return err
		}
		if err := names.moved.apply(pageID, []graphOperation{{Kind: graphOperationKindUpsertDataSource, DataSource: &graphDataSource{
			ID: source.Native, TitleOmitted: true, DescriptionHidden: &look.DescriptionHidden, CoverPosition: &look.CoverPosition,
		}}}); err != nil {
			return err
		}
		if err := version.keep(hash(look), mover.now); err != nil {
			return err
		}
	}
	return names.save()
}
