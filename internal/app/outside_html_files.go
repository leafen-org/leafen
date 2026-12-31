package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An HTML file an embed shows runs as its page is opened, with whatever
// addresses its own scripts ask for (app_platform_html.go): what they are can't
// be read off it. Putting one on a page is asked about as an address there
// is (goesToReached), by the file's bytes; a file never changes under its ID.

// framedFileMark begins, among the addresses a change reaches, a file an embed
// shows. No address begins so.
const framedFileMark = "file\x00"

// framedFiles is the uploaded file a block of that type runs, where it is an
// HTML file: which of them are is the files' to say (goesToFrames).
func framedFiles(content any, blockType string) []string {
	if blockType != graphBlockTypeEmbed {
		return []string{}
	}
	raw, err := json.Marshal(content)
	shown := graphFileBlockContent{}
	if err != nil || json.Unmarshal(raw, &shown) != nil || shown.FileID == "" {
		return []string{}
	}
	return []string{framedFileMark + shown.FileID}
}

// goesToFrames are those of the files that are HTML and that the page doesn't
// run already.
func goesToFrames(app core.App, pageID string, fileIDs []string) ([]outsideGoing, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	named, params := make([]any, len(fileIDs)), dbx.Params{"page": pageID}
	for index, fileID := range fileIDs {
		named[index] = fileID
	}
	files := []struct {
		Name  string `db:"original_name"`
		Bytes string `db:"sha256"`
	}{}
	if err := queryAll(app.DB().Select("original_name", "sha256").Distinct(true).From("leafen_files").
		Where(dbx.And(dbx.In("id", named...), dbx.NewExp(`[[content_type]] LIKE 'text/html%' AND [[sha256]] NOT IN (
			SELECT [[file]].[[sha256]] FROM {{leafen_blocks}} [[block]] JOIN {{leafen_files}} [[file]] ON [[file]].[[id]] = json_extract([[block]].[[content]], '$.fileId')
			WHERE [[block]].[[page_id]] = {:page} AND [[block]].[[type]] = 'embed')`, params))).OrderBy("original_name", "sha256").Build(), &files); err != nil {
		return nil, err
	}
	if len(files) > reachedEach {
		all, names := make([]string, len(files)), make([]string, len(files))
		for index, file := range files {
			all[index], names[index] = file.Bytes, saidWhole(file.Name)
		}
		shown := strings.Join(names, ", ")
		return []outsideGoing{{Kind: outsideWeb, Tool: "html", Places: all, Says: mcpWords{
			fmt.Sprintf(outsideSaysRuns[0], shown), fmt.Sprintf(outsideSaysRuns[1], shown)}}}, nil
	}
	goings := make([]outsideGoing, len(files))
	for index, file := range files {
		name := saidWhole(file.Name)
		goings[index] = outsideGoing{Kind: outsideWeb, Tool: "html", Places: []string{file.Bytes},
			Says: mcpWords{fmt.Sprintf(outsideSaysRuns[0], name), fmt.Sprintf(outsideSaysRuns[1], name)}}
	}
	return goings, nil
}
