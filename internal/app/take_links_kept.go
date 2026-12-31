package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The files a link that follows its things gave before the one it gives now:
// for an hour whoever's window showed one may take that very one, as long as
// no less of the things may be had than as it was made. Making the link's
// file anew, by its maker's hand, ends them all.

const (
	takeLinkKeptFor   = time.Hour
	takeLinkKeptEach  = 3
	takeLinkKeptBytes = 1 << 30
)

type keptTakeLink struct {
	Reach string `db:"reach"`
	Key   string `db:"file_key"`
	Bytes int64  `db:"file_bytes"`
}

// keptTakeLinkFile is the file a window showed, while it is kept.
func keptTakeLinkFile(app core.App, linkID, sha256 string, now time.Time) (keptTakeLink, bool, error) {
	kept := keptTakeLink{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[reach]],[[file_key]],[[file_bytes]] FROM {{leafen_take_link_kept}}
		WHERE [[link]]={:link} AND [[sha256]]={:sha} AND [[until]]>{:now}`).Bind(dbx.Params{"link": linkID, "sha": sha256, "now": now.UnixMilli()}), &kept)
	return kept, found, err
}

// keepTakeLinkBefore keeps the file a link gave until now beside those it has,
// and answers the files that are kept no longer for it: past three of the link's, or a gigabyte
// of all links', the oldest go.
func keepTakeLinkBefore(txApp core.App, link storedTakeLink, now time.Time) ([]string, error) {
	if link.FileKey == "" || link.FileSHA256 == "" {
		return nil, nil
	}
	if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_take_link_kept}} ([[link]],[[sha256]],[[reach]],[[file_key]],[[file_bytes]],[[until]])
		VALUES ({:link},{:sha},{:reach},{:key},{:bytes},{:until})
		ON CONFLICT ([[link]],[[sha256]]) DO UPDATE SET [[reach]]=excluded.[[reach]],[[until]]=excluded.[[until]]`).
		Bind(dbx.Params{"link": link.ID, "sha": link.FileSHA256, "reach": link.Reach, "key": link.FileKey, "bytes": link.FileBytes,
			"until": now.Add(takeLinkKeptFor).UnixMilli()}).Execute(); err != nil {
		return nil, err
	}
	return dropTakeLinkKept(txApp, `[[until]]<={:now} OR [[file_key]] IN (
			SELECT [[file_key]] FROM (SELECT [[file_key]],
				ROW_NUMBER() OVER (PARTITION BY [[link]] ORDER BY [[until]] DESC,[[sha256]]) AS [[nth]],
				SUM([[file_bytes]]) OVER (ORDER BY [[until]] DESC,[[link]],[[sha256]]) AS [[held]] FROM {{leafen_take_link_kept}})
			WHERE [[nth]]>{:each} OR [[held]]>{:most})`, dbx.Params{"now": now.UnixMilli(), "each": takeLinkKeptEach, "most": int64(takeLinkKeptBytes)})
}

// forgetTakeLinkKept ends every file kept of a link, answering them.
func forgetTakeLinkKept(txApp core.App, linkID string) ([]string, error) {
	return dropTakeLinkKept(txApp, `[[link]]={:link}`, dbx.Params{"link": linkID})
}

func dropTakeLinkKept(txApp core.App, which string, params dbx.Params) ([]string, error) {
	files := []string{}
	if err := queryColumn(txApp.DB().NewQuery(`SELECT [[file_key]] FROM {{leafen_take_link_kept}} WHERE `+which).Bind(params), &files); err != nil || len(files) == 0 {
		return nil, err
	}
	_, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_take_link_kept}} WHERE ` + which).Bind(params).Execute()
	return files, err
}

// removeTakeLinkFiles takes files off the disk; one still being read there,
// where the system holds it, is the sweep's.
func removeTakeLinkFiles(app core.App, keys ...string) {
	for _, key := range keys {
		_ = removeTakeLinkFile(app, key)
	}
}
