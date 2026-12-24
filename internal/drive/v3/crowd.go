package v3

import (
	"context"
	"sync"
	"time"
)

// How many items a folder holds at most: 500,000 directly in one — folders,
// files and shortcuts —, what is in the folders in it aside, and any number at
// My Drive's own top. What is in the trash isn't counted. A folder of that many
// still lists its first page in well under a tenth of a second, as every list
// reads only as far as it shows.
const folderItemsMost = 500_000

// How many items an account and a shared drive have at most, what is in the
// trash among them.
const (
	accountItemsMost = 500_000_000
	driveItemsMost   = 1_000_000
)

// oneMoreOf says whether a person, or a shared drive where one is named, may
// have an item more, by what the drive keeps of each (the usage table).
func (api *API) oneMoreOf(ctx context.Context, q querier, userID, driveID string) error {
	if driveID != "" {
		if app, err := api.appOf(ctx, q, driveID); err != nil || app != "" {
			return err
		}
		userID = ""
	}
	var items int
	if err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT items FROM usage WHERE owner_id = ? AND drive_id = ?), 0)`, userID, driveID).Scan(&items); err != nil {
		return err
	}
	switch {
	case driveID != "" && items >= driveItemsMost:
		return forbidden("teamDriveFileLimitExceeded", "The file limit for this shared drive has been exceeded.")
	case driveID == "" && items >= accountItemsMost:
		return forbidden("activeItemCreationLimitExceeded", "This account has exceeded the creation limit of 500 million items. To create more items, permanently delete some items.")
	}
	return nil
}

// crowds keeps what was counted of large folders for a moment: each item
// that goes in is counted up from there, so thousands brought into one
// folder don't each count what it holds. What is counted up may be more than
// is there — an item taken out meanwhile, a write that failed —, so at the
// limit a folder is counted again before it is said to be full.
type crowds struct {
	mutex sync.Mutex
	seen  map[string]crowd
}

type crowd struct {
	items int
	until time.Time
}

const (
	crowdKept  = time.Minute
	crowdLarge = 10_000 // a folder with fewer is counted each time, in no time
	crowdsMost = 1_000
)

// oneMoreIn says whether one more item may go in a folder, and counts it in.
func (api *API) oneMoreIn(ctx context.Context, q querier, parent *file) error {
	// A shared drive's items are limited together, not folder by folder.
	if parent.Drive.Valid || !parent.Parent.Valid {
		return nil
	}
	return api.crowd(ctx, q, parent.ID, 1)
}

// crowd refuses a folder that holds all it may, and counts items more in.
func (api *API) crowd(ctx context.Context, q querier, folder string, more int) error {
	crowds, now := &api.crowds, time.Now()
	crowds.mutex.Lock()
	known, ok := crowds.seen[folder]
	if ok = ok && now.Before(known.until) && known.items < folderItemsMost; ok {
		known.items += more
		crowds.seen[folder] = known
	}
	crowds.mutex.Unlock()
	if ok {
		return nil
	}
	var items int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE parent_id = ? AND trashed = 0`, folder).Scan(&items); err != nil {
		return err
	}
	if items >= folderItemsMost {
		return forbidden("numChildrenInNonRootLimitExceeded", "The limit for this folder's number of children (files and folders) has been exceeded.")
	}
	if items >= crowdLarge {
		crowds.mutex.Lock()
		if crowds.seen == nil || len(crowds.seen) >= crowdsMost {
			crowds.seen = map[string]crowd{}
		}
		crowds.seen[folder] = crowd{items + more, now.Add(crowdKept)}
		crowds.mutex.Unlock()
	}
	return nil
}
