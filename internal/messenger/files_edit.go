package messenger

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A file edited by its uploader (files.edit), which the screens call: its
// title, a picture's words for what it shows (files_alt.go), a video's still
// picture (thumb, a picture put up for it), and the words of a
// file of words ("코드조각 편집"), which take their place in every message the
// file is on, and the kind they are read as (its "유형", by the ending of a
// file of that kind: "py", "txt"). What the call doesn't name stays as it is.
// The name and the arguments are ours.

const (
	// mostTitle is the longest a file's title may be.
	mostTitle = 255
	// mostWords is the most a file of words holds once it is edited here, in
	// bytes: as much as a snippet holds.
	mostWords = 1 << 20
)

// wordsKind is the name a kind of words is given by, its files' ending.
var wordsKind = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

// wordKinds are the kinds of file that are words, beside text's own.
var wordKinds = []string{"application/json", "application/xml", "application/x-sh", "application/javascript", "application/x-yaml", "application/sql"}

// editable says whether a file's words may be edited: one kept here, of a
// kind that is words.
func editable(file store.File) bool {
	return !file.Given() && file.URL == "" && file.StoredKey != "" && file.Media == "" &&
		(strings.HasPrefix(file.Mimetype, "text/") || slices.Contains(wordKinds, file.Mimetype))
}

// wordsEditable says whether a file's words may be edited here as they
// are: a file of words no longer than one edit may make it.
func wordsEditable(file store.File) bool {
	return editable(file) && file.Size <= mostWords
}

// editableMode is the Web API's editable of a file, whether it is kept to be
// edited where it is: a canvas or a list, or a file of words one may edit
// whole. The screens offer to edit one by it alone.
func editableMode(file store.File) bool {
	return file.Given() || !file.Hidden && wordsEditable(file)
}

func (w *web) filesEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if file.User != me.user.PK {
		return nil, slackapi.Refuse("not_allowed")
	}
	_, titled := call.Args["title"]
	_, described := call.Args["alt_txt"]
	words, rewritten := call.Args["content"].(string)
	_, typed := call.Args["filetype"]
	still := arg(call, "thumb")
	edited := file
	if still != "" && !strings.HasPrefix(file.Mimetype, "video/") {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if typed {
		if !editable(file) {
			return nil, slackapi.Refuse("not_text")
		}
		if edited.Filetype = strings.ToLower(strings.TrimSpace(arg(call, "filetype"))); !wordsKind.MatchString(edited.Filetype) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		// Plain words are the Web API's "text", whatever ends their name.
		if edited.Filetype == "txt" {
			edited.Filetype = "text"
		}
	}
	if titled {
		if edited.Title = filenames.Kept(arg(call, "title")); edited.Title == "" || utf8.RuneCountInString(edited.Title) > mostTitle {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	if described {
		if edited.Alt, err = altArg(arg(call, "alt_txt")); err != nil {
			return nil, err
		}
	}
	if rewritten {
		if !editable(file) {
			return nil, slackapi.Refuse("not_text")
		}
		if len(words) > mostWords {
			return nil, slackapi.Refuse("file_too_large")
		}
		if !utf8.ValidString(words) {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		w.service.mu.RLock()
		area := w.service.files
		w.service.mu.RUnlock()
		if area == nil {
			return nil, slackapi.Refuse("service_unavailable")
		}
		stored, err := area.Put(ctx, strings.NewReader(words), int64(len(words)))
		if err != nil {
			return nil, err
		}
		edited.StoredKey, edited.Size = stored.Key, int64(len(words))
		defer func() {
			// What wasn't taken after all is held by nothing.
			if edited.StoredKey == "" {
				_ = area.Delete(context.WithoutCancel(ctx), stored.Key)
			}
		}()
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if titled && edited.Title != file.Title {
			if err := writer.SetFileTitle(file, edited.Title); err != nil {
				return err
			}
		}
		if described {
			if err := writer.SetFileAlt(file.PK, edited.Alt); err != nil {
				return err
			}
		}
		if still != "" {
			if err := writer.SetFileStill(&edited, still); err != nil {
				return err
			}
		}
		if typed && edited.Filetype != file.Filetype {
			if err := writer.SetFileType(file.PK, edited.Filetype); err != nil {
				return err
			}
		}
		if rewritten {
			return writer.SetFileContent(file, edited.StoredKey, edited.Size, w.now())
		}
		return nil
	})
	if err != nil {
		if rewritten {
			edited.StoredKey = ""
		}
		if errors.Is(err, store.ErrFileKept) {
			return nil, slackapi.Refuse("file_kept")
		}
		if errors.Is(err, store.ErrNotUploaded) {
			return nil, slackapi.Refuse("file_upload_not_complete")
		}
		return nil, found(err, "file_not_found")
	}
	w.tellFileReach(ctx, me, edited, fileEvent(w.fileSaid(fileChangeEvent, file.ID)))
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(fileAnswer{File: w.fileRecord(ctx, edited, people)}), nil
}
