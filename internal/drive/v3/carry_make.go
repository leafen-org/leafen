package v3

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"leafen.org/leafen/internal/handover"
)

// What a taking makes in the drive (carry_items.go): an item of the app's,
// in the folder its folder is, and the copy a file both sides wrote has the
// app's bytes in.

// folder is the folder in the drive an app's folder is, for something that
// comes into it: made again, in its place, where it was deleted in the
// drive, as what is new or written in the app since isn't to be lost with it.
func (taking *carrying) folder(ctx context.Context, q querier, id string) (string, error) {
	if id == taking.place.PageID {
		return taking.top, nil
	}
	item, listed := taking.items[id]
	if !listed || !item.Folder {
		return "", errors.New("the folder it is in isn't in the app's list")
	}
	held, err := taking.held(ctx, q, item)
	if err != nil {
		return "", err
	}
	actor := taking.actor(item.Maker)
	if held != nil && held.fileID != "" {
		here, _, err := taking.inDrive(ctx, q, actor, held.fileID)
		if err != nil {
			return "", err
		}
		if here != nil {
			return here.ID, nil
		}
	}
	parent, err := taking.folder(ctx, q, item.Parent)
	if err != nil {
		return "", err
	}
	fresh, err := taking.make(ctx, q, actor, parent, item, nil)
	if err != nil {
		return "", err
	}
	return fresh.fileID, taking.keep(ctx, q, id, fresh)
}

// make makes an item of the app's in a folder of the drive, saying where it
// came from.
func (taking *carrying) make(ctx context.Context, q querier, actor member, parent string, item handover.Item, body *content) (*carriedRow, error) {
	id, err := taking.insert(ctx, q, actor, parent, item.Name, item.ID, item, body)
	if err != nil {
		return nil, err
	}
	head, err := headOf(ctx, q, id)
	return &carriedRow{fileID: id, folder: item.Folder, appParent: item.Parent, appName: item.Name, appSHA: item.SHA256, appFile: item.FileID,
		parentID: parent, name: item.Name, revision: head}, err
}

func (taking *carrying) insert(ctx context.Context, q querier, actor member, parent, name, origin string, item handover.Item, body *content) (string, error) {
	now := Now()
	modified, created := carriedTime(item.Changed, now), carriedTime(item.Made, now)
	// What the app already held comes whatever its people may make now.
	wanted := metadata{fileChangeWire: fileChangeWire{Name: &name, Parents: []string{parent}, ModifiedTime: &modified}, carried: true}
	if item.Folder {
		folder := FolderType
		wanted.MimeType = &folder
	}
	id, err := taking.api.insertFile(ctx, q, actor, wanted, body)
	if err == nil {
		_, err = q.ExecContext(ctx, `UPDATE files SET created_time = ?, origin_source = ?, origin_id = ?, origin_path = ?, origin_owner = ?,
			origin_created_time = ?, origin_modified_time = modified_time WHERE id = ?`,
			created, carriedFromWebDAVApp, origin, item.Path, item.Maker, created, id)
	}
	return id, err
}

// beside keeps the app's bytes of a file both sides wrote, in a copy beside
// the drive's that says where it is from: the one made before, where nobody
// wrote on it since, else another.
func (taking *carrying) beside(ctx context.Context, q querier, actor member, here *file, item handover.Item, held *carriedRow, body *content) error {
	if held.copyID != "" {
		copied, role, err := taking.inDrive(ctx, q, actor, held.copyID)
		if err != nil {
			return err
		}
		if copied != nil && copied.HeadRevision.String == held.copyRevision && atLeast(role, "writer") {
			if locked, _ := copied.locked(); !locked {
				changed := carriedTime(item.Changed, Now())
				if err := taking.api.applyUpdate(ctx, q, actor, copied, role, metadata{fileChangeWire: fileChangeWire{ModifiedTime: &changed}}, "", "", body); err != nil {
					return err
				}
				held.copyRevision, err = headOf(ctx, q, copied.ID)
				return err
			}
		}
	}
	// Beside the drive's, or, where the actor may add nothing there, at the top.
	parent := here.Parent.String
	if folder, _, err := taking.api.find(ctx, q, actor, parent, "writer"); errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		parent = taking.top
	} else if err != nil {
		return err
	} else if folder.Trashed {
		parent = taking.top
	}
	words := " (changed in WebDAV drive"
	if strings.HasPrefix(taking.place.Path, webdavAppFiles[1]+"/") {
		words = " (WebDAV 드라이브에서 고침"
	}
	extension := path.Ext(here.Name)
	stem := strings.TrimSuffix(here.Name, extension)
	name := stem + words + ")" + extension
	for number := 2; ; number++ {
		var taken bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE parent_id = ? AND name = ? AND trashed = 0)`, parent, name).Scan(&taken); err != nil {
			return err
		}
		if !taken {
			break
		}
		name = fmt.Sprintf("%s%s %d)%s", stem, words, number, extension)
	}
	id, err := taking.insert(ctx, q, actor, parent, name, item.ID+"#"+item.SHA256, item, body)
	if err != nil {
		return err
	}
	held.copyID = id
	held.copyRevision, err = headOf(ctx, q, id)
	return err
}
