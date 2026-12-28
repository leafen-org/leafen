package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// A file put on a page anew — a copy kept beside a file, a file added to a
// page — may be there and the answer lost on the way back, and it is then
// asked for again: by the browser itself, which sends a request anew, as
// often as it takes, when a connection it kept ends with no answer; or by the
// person, who was told it isn't there. Put there each time, one press left a
// page with one for every answer lost. So each is made as a block known from
// what was asked, and one asked for again is the one there.
//
// What a person keeps as a copy once more has what they wrote since, a file
// of its own: their screen names the files it asked with before and was never
// answered about (earlier). The copy is one with them: it is made as the block
// known from the first of them, so that one that comes later than those after
// it finds it there, and what is in it by any of them gives way to the new
// file, its next version — unless another was put in it since, which stays as
// it is, a copy made beside.

// pageFileEarlierMax is how many files asked with before are looked for: the
// first, whose block the copy is, and the last ones.
const pageFileEarlierMax = 32

// errPageFileThere ends a change that would put a file where it is already.
var errPageFileThere = errors.New("the file is there already")

// pageFileCopyAsk is what a copy of a file is asked for with: its name, the
// file's own when empty, the name when that one is in use ("{n}" for its
// number), and the files this same copy was asked with before, the first
// first.
type pageFileCopyAsk struct {
	Name, Numbered string
	Earlier        []string
	// Reaches is whether the asker may save to a copy made before: its block,
	// or its file in a files property, by its ID. All of them where nil.
	Reaches func(id string) bool
}

func (ask pageFileCopyAsk) reaches(id string) bool {
	return ask.Reaches == nil || ask.Reaches(id)
}

// pageFileCopyBlockID is the block a copy asked for with a file is made as,
// beside the block of the file it is a copy of.
func pageFileCopyBlockID(besideID, fileID string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("leafen:page-file-copy:v1\x00"+besideID+"\x00"+fileID)).String()
}

// pageFileAddBlockID is the block a person's request adds a file to a page
// as; one that names no request is made anew.
func pageFileAddBlockID(actorID, pageID, fileID, requestID string) string {
	if requestID == "" {
		return uuid.NewString()
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(strings.Join([]string{"leafen:page-file-add:v1", actorID, pageID, fileID, requestID}, "\x00"))).String()
}

// pageFileBlockThere is the page's block of an ID made from what was asked,
// where it holds a file.
func pageFileBlockThere(app core.App, pageID, blockID string) (storedNotionBlock, graphFileBlockContent, bool, error) {
	block, found, err := loadStoredNotionBlock(app, blockID)
	if err != nil || !found || block.PageID != pageID {
		return storedNotionBlock{}, graphFileBlockContent{}, false, err
	}
	content, parseErr := parseGraphFileBlockContent(json.RawMessage(block.Content))
	return block, content, parseErr == nil && content.FileID != "", nil
}

// freePageFileBlockID is the first of the IDs that no block has, on any page,
// or a new one.
func freePageFileBlockID(app core.App, ids ...string) (string, error) {
	for _, id := range ids {
		if _, found, err := loadStoredNotionBlock(app, id); err != nil {
			return "", err
		} else if !found {
			return id, nil
		}
	}
	return uuid.NewString(), nil
}

// pageFileCopyNow is the copy asked for with a file, where the page has it
// from an asking before: done, with this file in it or gone on with since, or
// else with what was asked before in it. None where it isn't there, or holds
// what this asker didn't ask with.
func pageFileCopyNow(app core.App, pageID, besideID, fileID string, ask pageFileCopyAsk) (block storedNotionBlock, content graphFileBlockContent, there, done bool, err error) {
	if block, content, there, err = pageFileBlockThere(app, pageID, pageFileCopyBlockID(besideID, fileID)); err != nil || there {
		return block, content, there, true, err
	}
	for _, asked := range slices.Backward(ask.Earlier) {
		if block, content, there, err = pageFileBlockThere(app, pageID, pageFileCopyBlockID(besideID, asked)); err != nil {
			break
		}
		if done = content.FileID == fileID; there && ask.reaches(block.ID) && (done || slices.Contains(ask.Earlier, content.FileID)) {
			return block, content, true, done, nil
		}
	}
	return storedNotionBlock{}, graphFileBlockContent{}, false, false, err
}

// earlierRowFileCopy is the same among a files property's files, which are
// known by the file alone: the place of one held by any of these, but for the
// one the copy is of, or -1.
func earlierRowFileCopy(target rowFileTarget, files []string, reaches func(id string) bool) int {
	return slices.IndexFunc(target.Items, func(item graphFileValueItem) bool {
		return slices.Contains(files, item.FileID) && (target.Index < 0 || target.Items[target.Index].FileID != item.FileID) && reaches(item.FileID)
	})
}

// pageFilesAskedBefore is which of the files a request says it asked with
// before are the person's own uploads to the workspace.
func pageFilesAskedBefore(app core.App, personID, workspaceID string, earlier []string) ([]string, error) {
	if len(earlier) > pageFileEarlierMax {
		earlier = append(slices.Clone(earlier[:1]), earlier[len(earlier)-pageFileEarlierMax+1:]...)
	}
	mine := make([]string, 0, len(earlier))
	for _, fileID := range earlier {
		var uploaded bool
		if err := app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_files}} WHERE [[id]] = {:id} AND [[workspace]] = {:workspace} AND [[created_by]] = {:person})
		`).Bind(dbx.Params{"id": fileID, "workspace": workspaceID, "person": personID}).Row(&uploaded); err != nil {
			return nil, err
		}
		if uploaded {
			mine = append(mine, fileID)
		}
	}
	return mine, nil
}

// pageFileCopyReaches is whether a request may save to a copy, named as held
// names it: an app held to the file it opened, to those it keeps alone.
func pageFileCopyReaches(event *core.RequestEvent, held func(id string) string) func(id string) bool {
	authority, keyed := userKeyOf(event)
	return func(id string) bool { return !keyed || appOpenedFileReaches(authority, held(id)) }
}
