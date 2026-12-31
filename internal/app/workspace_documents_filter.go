package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the list of a workspace's files a person can read (workspace_documents.go)
// is asked for: the documents' kinds by default, as the library's "문서"
// lists them, or the pictures, films, sounds and other files too — every
// kind at once with kind=all —, those on one page and the pages under it, or
// only some of them by their block, as an app that keeps its own marks on
// files reads them back without reading the whole workspace each time.

// workspaceDocumentKindsAll asks for every kind of file at once.
const workspaceDocumentKindsAll = "all"

// workspaceDocumentsBlocksMost is how many blocks one read names at most.
const workspaceDocumentsBlocksMost = 100

// workspaceDocumentsBlockBytes is the longest block a read names: a files
// property's names its page, its property and the file's place in it.
const workspaceDocumentsBlockBytes = 512

// workspaceDocumentKindSQL names a file's kind of document by its type, else
// by its name's extension; other files have none.
const workspaceDocumentKindSQL = `CASE
	WHEN [[ct]] = 'application/vnd.openxmlformats-officedocument.wordprocessingml.document' OR [[nm]] LIKE '%.docx' THEN 'docx'
	WHEN [[ct]] = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' OR [[nm]] LIKE '%.xlsx' THEN 'xlsx'
	WHEN [[ct]] = 'application/vnd.openxmlformats-officedocument.presentationml.presentation' OR [[nm]] LIKE '%.pptx' THEN 'pptx'
	WHEN [[ct]] LIKE 'application/pdf%' OR [[nm]] LIKE '%.pdf' THEN 'pdf'
	WHEN [[ct]] IN ('application/hwp+zip', 'application/vnd.hancom.hwpx', 'application/haansofthwpx') OR [[nm]] LIKE '%.hwpx' THEN 'hwpx'
	WHEN [[ct]] IN ('application/x-hwp', 'application/haansofthwp', 'application/vnd.hancom.hwp') OR [[nm]] LIKE '%.hwp' THEN 'hwp'
END`

// workspaceDocumentHolders are where a document is listed from: a file
// block, a PDF block, an embed — a Word or PowerPoint file dropped on a page
// shows there, and any file given to an embed — and a files property. A
// picture, film or sound block holds no document, whatever its file — so
// each file has one kind, and the documents' kinds read the same alone as
// among every kind. The documents' index keeps these blocks, in this order
// (workspace_document_holders_schema.go).
var workspaceDocumentHolders = []string{graphBlockTypeFile, graphBlockTypePDF, graphBlockTypeEmbed}

// workspaceDocumentHoldersSQL names those blocks for a read, as search
// reads the words of their documents (file_text_extraction.go).
var workspaceDocumentHoldersSQL = "('" + strings.Join(workspaceDocumentHolders, "', '") + "')"

// workspaceMediaEndings are the name endings of a picture, film and sound
// stored without its type.
var workspaceMediaEndings = [][2]string{
	{workspaceDocumentImage, "png jpg jpeg jfif gif webp svg heic heif avif bmp tif tiff ico"},
	{workspaceDocumentVideo, "mp4 m4v mov webm mkv avi ogv wmv mpeg mpg 3gp"},
	{workspaceDocumentAudio, "mp3 wav m4a aac ogg oga opus flac weba"},
}

// workspaceFileKindSQL names a file's kind: a document's where its holder
// lists documents, else a picture's, film's or sound's by its type, the
// block it is in or its name's ending, else "other".
var workspaceFileKindSQL = func() string {
	media := []string{}
	for _, kind := range []string{workspaceDocumentImage, workspaceDocumentVideo, workspaceDocumentAudio} {
		media = append(media, "WHEN [[ct]] LIKE '"+kind+"/%' THEN '"+kind+"'")
	}
	media = append(media, "WHEN [[holder]] IN ('image', 'video', 'audio') THEN [[holder]]")
	for _, endings := range workspaceMediaEndings {
		likes := []string{}
		for _, ending := range strings.Fields(endings[1]) {
			likes = append(likes, "[[nm]] LIKE '%."+ending+"'")
		}
		media = append(media, "WHEN "+strings.Join(likes, " OR ")+" THEN '"+endings[0]+"'")
	}
	return "COALESCE(CASE WHEN [[holder]] IN ('" + strings.Join(workspaceDocumentHolders, "', '") + "', 'files') THEN " +
		workspaceDocumentKindSQL + " END, CASE " + strings.Join(media, " ") + " ELSE '" + workspaceDocumentOther + "' END)"
}()

// workspaceDocumentKindsListed are the kinds a read names, documents' first.
var workspaceDocumentKindsListed = []string{workspaceDocumentWord, workspaceDocumentSheet, workspaceDocumentSlides,
	workspaceDocumentPDF, workspaceDocumentHWP, workspaceDocumentHWPX,
	workspaceDocumentImage, workspaceDocumentVideo, workspaceDocumentAudio, workspaceDocumentOther}

// workspaceDocumentKindsOfDocuments are the kinds read when none is asked:
// the documents'.
var workspaceDocumentKindsOfDocuments = workspaceDocumentKindsListed[:6]

type workspaceDocumentsFilter struct {
	Query string
	// The kinds asked for, in order; none is every document's kind.
	Kinds []string
	// Every kind of file, kind=all.
	Every bool
	Sort  string
	// The page whose files and those of the pages under it are read, "" for
	// the whole workspace.
	PageID string
	// The blocks read, in order and once each; none is every block.
	BlockIDs []string
}

func (filter workspaceDocumentsFilter) key() string {
	parts := []string{filter.Sort, strings.Join(filter.Kinds, ","), filter.Query}
	// A read the earlier ones didn't name keeps the key it had.
	if filter.Every || filter.PageID != "" || len(filter.BlockIDs) > 0 {
		parts = append(parts, strconv.FormatBool(filter.Every), filter.PageID, strings.Join(filter.BlockIDs, ","))
	}
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:8])
}

// readWorkspaceDocumentsFilter reads what a list is asked for, or why it
// can't be read.
func readWorkspaceDocumentsFilter(values url.Values) (workspaceDocumentsFilter, string) {
	filter := workspaceDocumentsFilter{
		Query: strings.ToLower(strings.TrimSpace(values.Get("q"))), Sort: strings.TrimSpace(values.Get("sort")),
		PageID: strings.TrimSpace(values.Get("page")),
	}
	if filter.Sort == "" {
		filter.Sort = workspaceDocumentSortRecent
	}
	asked := values["kind"]
	filter.Every = slices.Contains(asked, workspaceDocumentKindsAll)
	// Each kind once, in the order kinds come in, so one choice has one key.
	for _, kind := range workspaceDocumentKindsListed {
		if slices.Contains(asked, kind) {
			filter.Kinds = append(filter.Kinds, kind)
		}
	}
	for _, block := range values["block"] {
		if block = strings.TrimSpace(block); block == "" || len(block) > workspaceDocumentsBlockBytes {
			return filter, fmt.Sprintf("block is a block's ID of at most %d bytes, not %.80q", workspaceDocumentsBlockBytes, block)
		}
		if !slices.Contains(filter.BlockIDs, block) {
			filter.BlockIDs = append(filter.BlockIDs, block)
		}
	}
	slices.Sort(filter.BlockIDs)
	switch {
	case filter.Every && len(asked) != 1:
		return filter, fmt.Sprintf("kind=%s is every kind, given alone and once, not with %.80q", workspaceDocumentKindsAll, strings.Join(asked, ", "))
	case !filter.Every && len(filter.Kinds) != len(asked):
		return filter, fmt.Sprintf("kind is one of %s, or %s alone, each given once, not %.80q",
			strings.Join(workspaceDocumentKindsListed, ", "), workspaceDocumentKindsAll, strings.Join(asked, ", "))
	case utf8.RuneCountInString(filter.Query) > workspaceDocumentsQueryRunes:
		return filter, fmt.Sprintf("q has at most %d characters", workspaceDocumentsQueryRunes)
	case filter.Sort != workspaceDocumentSortRecent && filter.Sort != workspaceDocumentSortName:
		return filter, queryChoiceProblem("sort", workspaceDocumentSortRecent+", "+workspaceDocumentSortName, filter.Sort)
	case values.Has("page") && (filter.PageID == "" || len(filter.PageID) > maxGraphIdentifierLength):
		return filter, fmt.Sprintf("page is a page's ID of at most %d characters, not %.80q", maxGraphIdentifierLength, values.Get("page"))
	case len(filter.BlockIDs) > workspaceDocumentsBlocksMost:
		return filter, fmt.Sprintf("block is given at most %d times, not %d", workspaceDocumentsBlocksMost, len(filter.BlockIDs))
	}
	return filter, ""
}

// holdersRead are the blocks a read looks in, and the index that walks them
// in a workspace latest first: those of documents alone where only
// documents' kinds are asked for, else every block that holds a file.
func (filter workspaceDocumentsFilter) holdersRead() (types []string, index string) {
	kinds := filter.Kinds
	if len(kinds) == 0 {
		kinds = workspaceDocumentKindsOfDocuments
	}
	documents := !slices.ContainsFunc(kinds, func(kind string) bool { return !slices.Contains(workspaceDocumentKindsOfDocuments, kind) })
	if documents && !filter.Every {
		return workspaceDocumentHolders, workspaceDocumentsIndex
	}
	return workspaceFileHolders, workspaceFileBlocksIndex
}

// scanWorkspaceDocuments reads the next files after the cursor in the
// filter's order, whether or not the person can read their pages. Each of
// the two places files are in — blocks and files properties — is read on
// its own, in that order and no further than one batch, and the two are
// then put in order together: so a batch walks the workspace's file blocks
// latest first by their index from the cursor on, and stops, rather than
// reading and sorting all of them for each batch. A page's files are read
// so too, all of the workspace's and the caller keeping those under the
// page, unless byPages: then by the pages under it (workspaceDocumentsTree).
func scanWorkspaceDocuments(app core.App, workspaceID string, filter workspaceDocumentsFilter, after workspaceDocumentsCursor,
	byPages bool) ([]storedWorkspaceDocument, error) {
	params := dbx.Params{"workspaceId": workspaceID, "batch": workspaceDocumentsScanBatch, "pageId": filter.PageID}
	where := []string{"[[file_id]] != ''"}
	if !filter.Every {
		kinds := filter.Kinds
		if len(kinds) == 0 {
			kinds = workspaceDocumentKindsOfDocuments
		}
		names := make([]string, len(kinds))
		for index, kind := range kinds {
			names[index] = "{:kind" + strconv.Itoa(index) + "}"
			params["kind"+strconv.Itoa(index)] = kind
		}
		where = append(where, "[[kind]] IN ("+strings.Join(names, ", ")+")")
	}
	if filter.Query != "" {
		where = append(where, "(instr(leafen_folded([[nm]]), leafen_folded({:query})) > 0 OR ([[extract_status]] = 'done' AND instr(lower([[extract_text]]), {:query}) > 0))")
		params["query"] = filter.Query
	}
	order := "[[updated]] DESC, [[block_id]] DESC"
	if filter.Sort == workspaceDocumentSortName {
		order = "[[nm]] ASC, [[block_id]] ASC"
		if after.BlockID != "" {
			where = append(where, "([[nm]] > {:afterName} OR ([[nm]] = {:afterName} AND [[block_id]] > {:afterBlock}))")
		}
	} else if after.BlockID != "" {
		// The first term lets each place seek to the cursor in its index.
		where = append(where, "[[updated]] <= {:afterUpdated}",
			"([[updated]] < {:afterUpdated} OR ([[updated]] = {:afterUpdated} AND [[block_id]] < {:afterBlock}))")
	}
	params["afterName"], params["afterUpdated"], params["afterBlock"] = after.Name, after.Updated, after.BlockID

	blockWhere, valueWhere := []string{"1"}, []string{"1"}
	under := ""
	if byPages {
		under = workspaceDocumentsUnderSQL
		blockWhere = append(blockWhere, "[[block]].[[page_id]] IN (SELECT [[id]] FROM [[under_page]])")
		valueWhere = append(valueWhere, "[[value]].[[row_id]] IN (SELECT [[id]] FROM [[under_page]])")
	}
	types, blockIndex := filter.holdersRead()
	blockIndex = " INDEXED BY [[" + blockIndex + "]]"
	valueIndex := " INDEXED BY [[idx_leafen_row_values_workspace_files]]"
	blockWorkspace, valueWorkspace := "[[block]].[[workspace_id]]", "[[value]].[[workspace_id]]"
	if byPages || len(filter.BlockIDs) > 0 {
		// A page's or some blocks' files are found by their page and ID, then
		// put in order: the workspace's term is kept from choosing its index
		// ("+"), which walks all its files in order to find the few.
		blockIndex, valueIndex = "", ""
		blockWorkspace, valueWorkspace = "+"+blockWorkspace, "+"+valueWorkspace
	}
	if len(filter.BlockIDs) > 0 {
		blocks, rows := []string{}, []string{}
		for index, block := range filter.BlockIDs {
			name := "block" + strconv.Itoa(index)
			params[name] = block
			blocks = append(blocks, "{:"+name+"}")
			if row, _, property := strings.Cut(block, ":"); property {
				params["row"+strconv.Itoa(index)] = row
				rows = append(rows, "{:row"+strconv.Itoa(index)+"}")
			}
		}
		blockWhere = append(blockWhere, "[[block]].[[id]] IN ("+strings.Join(blocks, ", ")+")")
		valueWhere = append(valueWhere, "[[value]].[[row_id]] IN ("+strings.Join(rows, ", ")+")")
		where = append(where, "[[block_id]] IN ("+strings.Join(blocks, ", ")+")")
	}
	// Each place's files with their kind, those asked for in order, a batch of them.
	kept := func(files string) string {
		return "SELECT *, " + workspaceFileKindSQL + " AS [[kind]] FROM (" + files + ") WHERE " + strings.Join(where, " AND ") +
			" ORDER BY " + order + " LIMIT {:batch}"
	}
	blocks := kept(`
		SELECT [[block]].[[id]] AS [[block_id]], [[block]].[[page_id]] AS [[page_id]], [[block]].[[content]] AS [[content]],
			[[block]].[[created_by]] AS [[created_by]], [[block]].[[updated]] AS [[updated]], [[block]].[[type]] AS [[holder]],
			COALESCE(json_extract([[block]].[[content]], '$.fileId'), '') AS [[file_id]],
			lower(COALESCE(json_extract([[block]].[[content]], '$.name'), '')) AS [[nm]],
			lower(trim(COALESCE(json_extract([[block]].[[content]], '$.contentType'), ''))) AS [[ct]],
			'' AS [[property_id]], [[extract]].[[status]] AS [[extract_status]], [[extract]].[[text]] AS [[extract_text]],
			[[extract]].[[partial]] AS [[extract_partial]]
		FROM {{leafen_blocks}} [[block]]` + blockIndex + `
		CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[block]].[[page_id]]
		LEFT JOIN {{leafen_file_text_extracts}} [[extract]] ON [[extract]].[[file_id]] = json_extract([[block]].[[content]], '$.fileId')
		WHERE ` + blockWorkspace + ` = {:workspaceId} AND [[block]].[[type]] IN ('` + strings.Join(types, "', '") + `')
			AND json_valid([[block]].[[content]])
			AND [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[in_trash]] = FALSE
			AND [[page]].[[database_template]] = FALSE AND [[page]].[[deletion_job_id]] = ''
			AND [[page]].[[notion_import_staging]] = FALSE AND ` + strings.Join(blockWhere, " AND "))
	// A database page's files properties hold files too, each named by its
	// page, property and place in the value, and added by its maker as its
	// "Created by" reads them.
	values := kept(`
		SELECT [[value]].[[row_id]] || ':' || [[value]].[[property_id]] || ':' || [[attachment]].[[key]] AS [[block_id]],
			[[value]].[[row_id]] AS [[page_id]], [[attachment]].[[value]] AS [[content]],
			` + keptCreatedBySQL("[[value]].[[row_id]]", "[[row_record]]") + ` AS [[created_by]], [[value]].[[updated]] AS [[updated]],
			'files' AS [[holder]],
			COALESCE(json_extract([[attachment]].[[value]], '$.fileId'), '') AS [[file_id]],
			lower(COALESCE(json_extract([[attachment]].[[value]], '$.name'), '')) AS [[nm]],
			lower(trim(COALESCE(json_extract([[attachment]].[[value]], '$.contentType'), ''))) AS [[ct]],
			[[value]].[[property_id]] AS [[property_id]], [[extract]].[[status]] AS [[extract_status]],
			[[extract]].[[text]] AS [[extract_text]], [[extract]].[[partial]] AS [[extract_partial]]
		FROM {{leafen_database_row_values}} [[value]]` + valueIndex + `
		JOIN json_each(CASE WHEN json_valid([[value]].[[value]]) THEN [[value]].[[value]] ELSE '[]' END) AS [[attachment]]
		JOIN {{leafen_pages}} [[row_record]] ON [[row_record]].[[id]] = [[value]].[[row_id]]
		LEFT JOIN {{leafen_file_text_extracts}} [[extract]] ON [[extract]].[[file_id]] = json_extract([[attachment]].[[value]], '$.fileId')
		WHERE ` + valueWorkspace + ` = {:workspaceId} AND [[value]].[[type]] = 'files'
			AND json_type([[attachment]].[[value]]) = 'object'
			AND [[row_record]].[[workspace]] = {:workspaceId} AND [[row_record]].[[in_trash]] = FALSE
			AND [[row_record]].[[database_template]] = FALSE AND [[row_record]].[[deletion_job_id]] = ''
			AND [[row_record]].[[notion_import_staging]] = FALSE
			AND ` + databaseRowNotTrashedSQL("[[value]].[[row_id]]") + `
			AND ` + databasePropertyNotTrashedSQL("[[value]].[[property_id]]") + ` AND ` + strings.Join(valueWhere, " AND "))
	rows := []storedWorkspaceDocument{}
	err := app.DB().NewQuery(under + `
		SELECT [[block_id]], [[page_id]], [[content]], [[created_by]], [[updated]], [[nm]], [[kind]], [[property_id]],
			CASE WHEN [[extract_status]] = 'done' THEN substr([[extract_text]], 1, 2000) ELSE '' END AS [[text]],
			COALESCE([[extract_partial]], '') AS [[partial]]
		FROM (SELECT * FROM (` + blocks + `) UNION ALL SELECT * FROM (` + values + `))
		ORDER BY ` + order + `
		LIMIT {:batch}
	`).Bind(params).All(&rows)
	return rows, err
}

// workspaceDocumentsUnderSQL is a page and every page under it: its
// sub-pages, the pages of the databases on it, and theirs in turn. Each step
// looks its children up from the page it is on.
const workspaceDocumentsUnderSQL = `WITH RECURSIVE [[under_page]] ([[id]]) AS (
	SELECT {:pageId}
	UNION
	SELECT [[child]].[[id]] FROM [[under_page]]
	CROSS JOIN {{leafen_pages}} AS [[child]] ON [[child]].[[workspace]] = {:workspaceId} AND [[child]].[[parent_id]] = [[under_page]].[[id]]
	UNION
	SELECT [[row]].[[id]] FROM [[under_page]]
	CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[page_id]] = [[under_page]].[[id]]
		AND [[row]].[[data_source_id]] NOT IN (` + heldDatabaseSourcesSQL + `)
	UNION
	SELECT [[row]].[[id]] FROM [[under_page]]
	CROSS JOIN (` + heldDatabaseStandsSQL + `) AS [[stand]] ON [[stand]].[[home]] = [[under_page]].[[id]]
	CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[page_id]] IN ([[stand]].[[home]], [[stand]].[[other]])
		AND [[row]].[[data_source_id]] = [[stand]].[[source_id]]
)
`
