package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Leafen's list of what it reviewed is read every six hours, as the app
// catalog is, and again where someone looks through it or brings something in
// and it was read over an hour ago. A list that can't be read, isn't signed or
// comes before the one held leaves that one, saying why; nothing else waits for
// it. A server that keeps to its network has it with an app catalog's bundle.

const (
	sharedListEvery      = 6 * time.Hour
	sharedListAskedAgain = time.Hour
	sharedListTurn       = 30 * time.Minute
	sharedListReadMost   = 90 * time.Second
	// sharedListWaitMost is how long someone waits for it to be read again. Where that came to nothing and took
	// over sharedListSlow, those who ask within sharedListLeft don't wait for it once more.
	sharedListWaitMost = 15 * time.Second
	sharedListSlow     = 3 * time.Second
	sharedListLeft     = 2 * time.Minute
)

var sharedListClient = &http.Client{Timeout: sharedListReadMost, CheckRedirect: func(request *http.Request, via []*http.Request) error {
	if len(via) >= 3 || !allowedReleaseManifestURL(request.URL.String()) {
		return errSharedListUnreachable
	}
	return nil
}}

var errSharedListUnreachable = errors.New("LEAFEN_SHARED_LIST_UNREACHABLE")

// sharedListReads has one reading of it at a time for each server, closed once it is
// over, and until when it isn't asked for, by those who would wait for it.
var sharedListReads = struct {
	sync.Mutex
	under map[core.App]chan struct{}
	left  map[core.App]time.Time
}{under: map[core.App]chan struct{}{}, left: map[core.App]time.Time{}}

// registerSharedList reads the list for as long as the server runs.
func registerSharedList(event *core.ServeEvent) {
	if sharedListURL == "" || appOfficialCatalogKey == "" {
		return
	}
	app := event.App
	serverBackgroundOf(app).run("shared list", func(ctx context.Context) {
		for {
			// dropped error: the list held says why it wasn't read (last_error), and it is asked for again
			_ = refreshSharedList(ctx, app, sharedListEvery)
			// What was being brought in as the list was read is looked at once it is in.
			if err := applySharedListRevocations(app, time.Now()); err != nil {
				app.Logger().Warn("leafen shared list upkeep failed", "error", err)
			}
			if !waitUnlessStopped(ctx, sharedListTurn) {
				return
			}
		}
	})
}

// freshSharedList is the list as someone is shown it or brings something in by
// it: read again first where that was over an hour ago, but not waited for long.
func freshSharedList(ctx context.Context, app core.App) (*heldSharedList, error) {
	ctx, cancel := context.WithTimeout(ctx, sharedListWaitMost)
	defer cancel()
	// dropped error: what was read before is answered, saying when that was
	_ = refreshSharedList(ctx, app, sharedListAskedAgain)
	return readHeldSharedList(app, time.Now())
}

// listedShare is where the file of a reviewed entry is, and what it is there: one
// that is anything else when it comes isn't the entry's, and is refused.
func listedShare(app core.App, id string) (address, sha256 string, bytes int64, err error) {
	held, err := readHeldSharedList(app, time.Now())
	if err != nil {
		return "", "", 0, err
	}
	entry := held.shownEntry(id)
	if entry == nil || entry.Gone {
		return "", "", 0, errSharedListNotFound
	}
	return entry.URL, entry.SHA256, entry.Bytes, nil
}

// refreshSharedList reads the list again where it was last read over `older` ago.
func refreshSharedList(ctx context.Context, app core.App, older time.Duration) error {
	stored, due, err := sharedListDue(app, older)
	if err != nil || !due {
		return err
	}
	sharedListReads.Lock()
	left := time.Now().Before(sharedListReads.left[app]) && older < sharedListEvery
	sharedListReads.Unlock()
	if left {
		return errSharedListUnreachable
	}
	began := time.Now()
	select {
	case <-readSharedListBehind(app, stored):
	case <-ctx.Done():
		leavesSharedList(app, began)
		return ctx.Err()
	}
	// What came of it is in the row, whoever read it.
	stored, err = loadStoredSharedList(app)
	if err == nil && stored.LastError != "" {
		return errors.New(stored.LastError)
	}
	return err
}

// sharedListDue says whether the list is to be read again: it was over `older` ago.
func sharedListDue(app core.App, older time.Duration) (storedSharedList, bool, error) {
	if sharedListURL == "" || appOfficialCatalogKey == "" || outwardURLRefused(sharedListURL) != nil {
		return storedSharedList{}, false, nil
	}
	stored, err := loadStoredSharedList(app)
	if err != nil {
		return stored, false, err
	}
	since := time.Since(time.UnixMilli(stored.FetchedAt))
	// Read later than now, by a clock put back since, it is read again.
	fresh := stored.URL == sharedListURL && stored.PublicKey == appOfficialCatalogKey && since >= 0 && since < older
	return stored, !fresh, nil
}

// askSharedListAgain has it read again where it was over an hour ago, for what
// begins to come in, which doesn't wait for it: whether a part is reviewed is told
// as its window is shown, and once it is in.
func askSharedListAgain(app core.App) error {
	stored, due, err := sharedListDue(app, sharedListAskedAgain)
	if err == nil && due {
		readSharedListBehind(app, stored)
	}
	return err
}

// readSharedListBehind reads it behind whoever asks, once for all who do: it
// goes on though they stop waiting, and ends as the server begins to stop.
func readSharedListBehind(app core.App, stored storedSharedList) <-chan struct{} {
	sharedListReads.Lock()
	defer sharedListReads.Unlock()
	if over := sharedListReads.under[app]; over != nil {
		return over
	}
	over := make(chan struct{})
	end := func() {
		sharedListReads.Lock()
		delete(sharedListReads.under, app)
		sharedListReads.Unlock()
		close(over)
	}
	sharedListReads.under[app] = over
	if !serverBackgroundOf(app).run("shared list reading", func(ctx context.Context) {
		defer end()
		began := time.Now()
		// Why it couldn't be read is kept in the row (last_error).
		if err := readSharedList(ctx, app, stored); err != nil {
			leavesSharedList(app, began)
		}
	}) {
		delete(sharedListReads.under, app)
		close(over)
	}
	return over
}

// leavesSharedList has it not asked for awhile by those who would wait, where waiting since `began` came to nothing slowly.
func leavesSharedList(app core.App, began time.Time) {
	if time.Since(began) > sharedListSlow {
		sharedListReads.Lock()
		sharedListReads.left[app] = time.Now().Add(sharedListLeft)
		sharedListReads.Unlock()
	}
}

// readSharedList asks for the list and keeps it. Its signature is asked for
// first: where that signs the list held, nothing changed.
func readSharedList(parent context.Context, app core.App, stored storedSharedList) error {
	ctx, cancel := context.WithTimeout(parent, sharedListReadMost)
	defer cancel()
	now := time.Now()
	same := stored.URL == sharedListURL && stored.PublicKey == appOfficialCatalogKey
	signature, err := fetchSharedListBytes(ctx, sharedListURL+".sig", 4096)
	text := ""
	if err == nil && same && stored.MadeAt > 0 {
		if text, err = loadSharedListText(app); err != nil {
			return err
		}
	}
	if text != "" && sharedListSigned(appOfficialCatalogKey, []byte(text), signature) {
		return keepSharedListRead(app, dbx.Params{"fetched_at": now.UnixMilli(), "last_error": ""}, now)
	}
	var raw []byte
	if err == nil {
		raw, err = fetchSharedListBytes(ctx, sharedListURL, sharedListMaxBytes)
	}
	if err == nil {
		err = keepSharedList(app, sharedListURL, raw, signature, now)
	}
	// Stopped with the server, it isn't the list's failure.
	if err != nil && parent.Err() == nil {
		return errors.Join(err, keepSharedListFailure(app, err))
	}
	return err
}

func fetchSharedListBytes(ctx context.Context, address string, limit int64) ([]byte, error) {
	if !allowedReleaseManifestURL(address) {
		return nil, fmt.Errorf("%w: the address is https, or http only on this machine", errSharedListUnreachable)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errSharedListUnreachable
	}
	request.Header.Set("User-Agent", "Leafen")
	response, err := sharedListClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errSharedListUnreachable, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s answered %d", errSharedListUnreachable, response.Request.URL.Host, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: too large or cut short", errSharedListUnreachable)
	}
	return data, nil
}

// keepSharedList verifies a list by Leafen's key and keeps it in place of the
// one held, unless it was made before that: given again, a list from before
// something was taken back would have it reviewed once more.
func keepSharedList(app core.App, address string, raw, signature []byte, now time.Time) error {
	list, err := verifySharedList(appOfficialCatalogKey, raw, signature)
	if err != nil {
		return err
	}
	if list.Made.Sub(now) > sharedListAhead {
		return refuse(errSharedListInvalid, "the list says it was made on %s, later than this server's clock", list.Made.Format(time.DateOnly))
	}
	stored, err := loadStoredSharedList(app)
	if err != nil {
		return err
	}
	// Under another key serials are counted anew.
	if stored.PublicKey == appOfficialCatalogKey && list.Serial < stored.Serial {
		return refuse(errSharedListInvalid, "the list is number %d, before number %d held", list.Serial, stored.Serial)
	}
	for _, passed := range list.PassedOver {
		app.Logger().Warn("leafen shared list line passed over", "line", passed)
	}
	return keepSharedListRead(app, dbx.Params{"url": address, "public_key": appOfficialCatalogKey, "list_json": string(raw), "serial": list.Serial,
		"made_at": list.Made.UnixMilli(), "fetched_at": now.UnixMilli(), "last_error": ""}, now)
}

// keepSharedListRead writes what a reading gave, then has what it takes back found here.
func keepSharedListRead(app core.App, given dbx.Params, now time.Time) error {
	if err := writeSharedListRow(app, given); err != nil {
		return err
	}
	return applySharedListRevocations(app, now)
}

func keepSharedListFailure(app core.App, why error) error {
	return writeSharedListRow(app, dbx.Params{"last_error": appOneLine(why.Error(), 300)})
}

func writeSharedListRow(app core.App, given dbx.Params) error {
	return app.RunInTransaction(func(tx core.App) error {
		result, err := tx.DB().Update("leafen_shared_lists", given, dbx.HashExp{"id": sharedListID}).Execute()
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed > 0 {
			return err
		}
		made := dbx.Params{"id": sharedListID, "url": sharedListURL, "public_key": appOfficialCatalogKey}
		for name, value := range given {
			made[name] = value
		}
		_, err = tx.DB().Insert("leafen_shared_lists", made).Execute()
		return err
	})
}

// takeBundledSharedList keeps the list an app catalog's bundle came with. The
// catalog may be anyone's; the list is Leafen's or none, and one that isn't
// leaves the bundle as it is.
func takeBundledSharedList(app core.App, bundle *zip.Reader, now time.Time) {
	if appOfficialCatalogKey == "" {
		return
	}
	found := map[string][]byte{}
	for _, entry := range bundle.File {
		if entry.Name != "shared.json" && entry.Name != "shared.json.sig" || entry.UncompressedSize64 > sharedListMaxBytes {
			continue
		}
		opened, err := entry.Open()
		if err != nil {
			return
		}
		data, err := io.ReadAll(io.LimitReader(opened, sharedListMaxBytes+1))
		_ = opened.Close()
		if err != nil {
			return
		}
		found[entry.Name] = data
	}
	if found["shared.json"] == nil {
		return
	}
	if err := keepSharedList(app, sharedListURL, found["shared.json"], found["shared.json.sig"], now); err != nil {
		app.Logger().Warn("leafen shared list of a bundle not kept", "error", err)
		_ = keepSharedListFailure(app, err) // dropped error: it is in the log above
	}
}
