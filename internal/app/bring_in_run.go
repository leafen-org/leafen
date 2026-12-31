package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/outbound"
)

// What a link gives comes in by one job, a turn at a time: what it is is read
// and the person asked; its file comes and is counted; each part is looked
// through and given to its service, which brings it in over as many turns as it
// needs. A turn writes where it is before the next, so a server that stopped
// goes on from there, asking the service for the last turn once more. What takes
// long and writes nothing goes on beside the jobs (bring_in_beside.go).
//
// Nothing the file or its server says decides anything here. A part's bytes are
// counted again before a service sees them, what it holds is what its service
// finds in it, and a risky file comes in only where the person chose the very
// one that is there.

// bringInHost is the server as a bringing in needs it.
type bringInHost struct {
	app    core.App
	tasks  *bringInTasks
	folder string
	// packing are those whose other Leafen makes the file now, by their ID.
	packing sync.Map
	// kind is a kind of thing by its ID, and whether the service that has it is on.
	kind func(id string) bringInKind
	// met says whether what a part needs is here.
	met func(ctx context.Context, need bringin.Need) (bool, error)
	// by is a person as the services know them, false for an account that may not act now.
	by func(userID string) (account.Identity, bool, error)
	// reviewed is the entry of Leafen's list a part is, nil for none, or why the list took it back (reviewedPart).
	reviewed func(kind string, version int, sha256 string, bytes int64) (entry *reviewedEntry, revoked map[string]string, err error)
	// listed is what Leafen's list keeps under the number a file goes by, nil for none.
	listed func(share string) (*reviewedEntry, error)
	// room says whether the data folder's disk takes so many bytes more.
	room func(bytes int64) error
	// open reads what sealed a link (storedBringIn.LinkCipher), and seal seals it.
	open, seal func(text string) (string, error)
	// uploaded opens a file a person put here in parts, and here the file of a link of this very
	// server's, with what the link says of it: neither is gone to over the network.
	uploaded func(ctx context.Context, owner, uploadID string) (*outbound.Taken, error)
	drops    func(owner, uploadID string) error
	here     func(ctx context.Context, link outbound.LeafenLink) (bringin.About, *outbound.Taken, error)
	// passes says that a failure is the store's own, busy or away for a while.
	passes func(err error) bool
	// ended is called once for each that ended by itself, for its person to hear of it, and
	// changed for one that has to be chosen again, as what its link gives changed since.
	ended   func(bring storedBringIn, parts []storedBringInPart) error
	changed func(bring storedBringIn) error
}

type bringInKind struct {
	bringin.Kind
	Service bringin.Service
	// Known says a service here has it, and On that the service is on; Of names the service.
	Known, On bool
	Of        string
}

// reads says whether a part of this version can be brought in.
func (kind bringInKind) reads(version int) bool {
	return version == kind.Version || slices.Contains(kind.Reads, version)
}

// bringInSource is where a file comes from: a link's Leafen and token, with no
// Leafen for a link of this server's own; a published page whose Leafen is asked
// for the token; an address of a file kept elsewhere; or an upload of the
// person's.
type bringInSource struct {
	Origin string `json:"origin,omitempty"`
	Token  string `json:"token,omitempty"`
	Page   string `json:"page,omitempty"`
	File   string `json:"file,omitempty"`
	Upload string `json:"upload,omitempty"`
	// Listed says it is of Leafen's own list, which had its address.
	Listed bool `json:"listed,omitzero"`
	// Seen is what the file hashes to that the person was shown, "" where that isn't known.
	Seen string `json:"seen,omitempty"`
}

// opens opens the source's file from a byte on: the one its person was shown, or
// none (errBringInFileChanged). Its Leafen is asked for that one, and whichever
// it gives is known by its tag before any of it is kept.
func (host *bringInHost) opens(ctx context.Context, bring storedBringIn, source bringInSource, from int64, tag string) (*outbound.Taken, error) {
	if source.Token == "" {
		if source.Upload != "" {
			return host.uploaded(ctx, bring.Owner, source.Upload)
		}
		return outbound.SharedFile(ctx, source.File, from, tag)
	}
	var taken *outbound.Taken
	var err error
	if source.Origin == "" {
		_, taken, err = host.here(ctx, host.link(bring.ID, source))
	} else {
		taken, err = outbound.LeafenFile(ctx, host.link(bring.ID, source), from, tag)
	}
	host.packs(bring.ID, err)
	if said := (*outbound.LeafenSaid)(nil); errors.As(err, &said) && said.Status == http.StatusPreconditionFailed {
		return nil, errBringInFileChanged
	}
	if err != nil {
		return nil, err
	}
	if source.Seen != "" && bringInDigestTag.MatchString(taken.Tag) && taken.Tag != `"`+source.Seen+`"` {
		return nil, errors.Join(errBringInFileChanged, taken.Body.Close())
	}
	return taken, nil
}

// bringInPacking is another Leafen making the file now: since when it is waited
// for, and when it says it was first asked.
type bringInPacking struct {
	since time.Time
	asked int64
}

// packs keeps whether the other Leafen makes the file now, for the window to say
// so and for it to be told when it was first asked: what is written all the time
// is so taken in the end. It says how long it is made already.
func (host *bringInHost) packs(id string, err error) time.Duration {
	said := (*outbound.LeafenSaid)(nil)
	if !errors.As(err, &said) || said.Code != errorCodeTakeLinkPacking {
		host.packing.Delete(id)
		return 0
	}
	packing := bringInPacking{since: time.Now(), asked: said.Asked}
	if before, found := host.packing.Load(id); found {
		packing.since = before.(bringInPacking).since
	}
	host.packing.Store(id, packing)
	return time.Since(packing.since)
}

// link is a source's link as it is asked now.
func (host *bringInHost) link(id string, source bringInSource) outbound.LeafenLink {
	link := outbound.LeafenLink{Origin: source.Origin, Token: source.Token, SHA256: source.Seen}
	if packing, found := host.packing.Load(id); found {
		link.Asked = packing.(bringInPacking).asked
	}
	return link
}

// bringInNext is what is next: whether the job is over, or how long to leave it.
type bringInNext struct {
	Over bool
	Rest time.Duration
	// Tried says this turn failed and is taken once more, which is counted, and
	// Looks that it only looked at what goes on beside it, which leaves the count as it was.
	Tried, Looks bool
	Done, Total  int
}

const (
	// bringInLook is how long the job leaves what goes on beside it before it looks again.
	bringInLook = 700 * time.Millisecond
	// bringInAskedTooMuch is how many times a Leafen that is asked too much is asked again before the person
	// is asked anything, and bringInPacksMost how long one that makes the file is waited for.
	bringInAskedTooMuch = 12
	bringInPacksMost    = 10 * time.Minute
)

// bringInTries are how long a service's failed turn is left before it is taken again.
var bringInTries = []time.Duration{2 * time.Second, 15 * time.Second, time.Minute}

// step takes one turn. tries is how many turns before this one failed in a row.
// An error is this server's own store's, and the job is tried again for it.
func (host *bringInHost) step(ctx context.Context, id string, tries int) (bringInNext, error) {
	bring, parts, err := loadBringIn(host.app, id)
	if errors.Is(err, sql.ErrNoRows) {
		host.forget(id)
		return bringInNext{Over: true}, nil
	}
	if err != nil {
		return bringInNext{}, err
	}
	switch bring.State {
	case bringInReading:
		return host.read(ctx, bring, tries)
	case bringInRunning, bringInWaiting:
		return host.run(ctx, bring, parts, tries)
	case bringInCanceled, bringInUndoing:
		host.forget(id)
		return host.putAway(ctx, bring, parts, tries)
	}
	return bringInNext{Over: true}, nil
}

// forget gives up all that goes on beside the jobs for one.
func (host *bringInHost) forget(id string) {
	host.packing.Delete(id)
	host.tasks.forget(id)
	host.tasks.forget(bringInFileTask(id))
	host.tasks.forget(bringInLookTask(id))
}

// beside has something go on beside the jobs, a file of a person's where filesOf names them, and says whether it is over: one
// given up, as the server stops, isn't, and is begun again.
func (host *bringInHost) beside(name, filesOf string, work func(context.Context, *bringInTask) (any, error)) (over bool, value any, err error) {
	if over, value, err = host.tasks.start(name, filesOf, work).ended(); over {
		host.tasks.forget(name)
	}
	if errors.Is(err, context.Canceled) {
		return false, nil, nil
	}
	return over, value, err
}

func bringInFileTask(id string) string { return id + "/file" }
func bringInLookTask(id string) string { return id + "/look" }

// path is where a bringing in's file is.
func (host *bringInHost) path(bring storedBringIn) string {
	return filepath.Join(host.folder, filepath.Base(bring.FileKey))
}

func (host *bringInHost) source(bring storedBringIn) (bringInSource, error) {
	if bring.LinkCipher == "" {
		return bringInSource{}, nil
	}
	opened, err := host.open(bring.LinkCipher)
	if err != nil {
		return bringInSource{}, err
	}
	return readKept[bringInSource](opened)
}

// bringInAnswer is what was read of a thing before the person is asked.
type bringInAnswer struct {
	source bringInSource
	about  bringin.About
}

// read reads what there is to bring in: what a link says of its file, or, of a
// file, the file itself.
func (host *bringInHost) read(ctx context.Context, bring storedBringIn, tries int) (bringInNext, error) {
	source, err := host.source(bring)
	if err != nil {
		return bringInNext{}, err
	}
	if source.Token == "" && source.Page == "" {
		file, over, err := host.file(bring, source, 0)
		switch {
		case !over:
			return bringInNext{Rest: bringInLook, Looks: true}, nil
		case source.Listed && errors.Is(err, errBringInFileChanged):
			return host.fails(bring, nil, errBringInListedChanged)
		case err != nil:
			return host.fails(bring, nil, err)
		}
		return host.asks(bring, source, file.about, file.sha256)
	}
	over, value, err := host.beside(bring.ID, "", func(ctx context.Context, _ *bringInTask) (any, error) { return host.asksAbout(ctx, bring.ID, source) })
	if !over {
		return bringInNext{Rest: bringInLook, Looks: true}, nil
	}
	packs := host.packs(bring.ID, err)
	if said := (*outbound.LeafenSaid)(nil); errors.As(err, &said) && said.After > 0 {
		if packs > 0 && packs < bringInPacksMost || packs == 0 && tries < bringInAskedTooMuch {
			return bringInNext{Rest: said.After, Tried: true}, nil
		}
	}
	if err != nil {
		return host.fails(bring, nil, err)
	}
	answer := value.(bringInAnswer)
	return host.asks(bring, answer.source, answer.about, "")
}

// asksAbout asks a link's Leafen what it gives, and a published page's for the link first.
func (host *bringInHost) asksAbout(ctx context.Context, id string, source bringInSource) (bringInAnswer, error) {
	answer := bringInAnswer{source: source}
	if source.Origin == "" {
		answer.source.Seen = ""
		about, taken, err := host.here(ctx, host.link(id, answer.source))
		if err == nil {
			answer.source.Seen = strings.Trim(taken.Tag, `"`)
			err = taken.Body.Close()
		}
		answer.about = about
		return answer, err
	}
	if source.Token == "" {
		token, err := outbound.LeafenTokenAt(ctx, source.Origin, source.Page)
		if said := (*outbound.LeafenSaid)(nil); errors.As(err, &said) && said.Status == 404 {
			return answer, errors.Join(errBringInNotTaken, err)
		}
		if err != nil {
			return answer, bringInNowhere{source.Origin, err}
		}
		answer.source.Token = token
	}
	answer.source.Seen = ""
	raw, seen, err := outbound.LeafenAbout(ctx, host.link(id, answer.source), bringin.AboutMost)
	if err != nil {
		return answer, bringInNowhere{answer.source.Origin, err}
	}
	answer.source.Seen = seen
	answer.about, err = bringin.ParseAbout(raw)
	return answer, err
}

// asks keeps what there is, and leaves it to the person.
func (host *bringInHost) asks(bring storedBringIn, source bringInSource, about bringin.About, sha256 string) (bringInNext, error) {
	told, err := keptJSON(about)
	if err != nil {
		return bringInNext{}, err
	}
	upload := source.Upload
	source.Upload = ""
	sealed, err := host.sealed(source)
	if err != nil {
		return bringInNext{}, err
	}
	before := bring.BeforeJSON
	if before == told {
		before = ""
	}
	moved, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInAsking, "about_json": told, "before_json": before, "share_id": about.Share,
		"link_cipher": sealed, "file_sha256": sha256})
	if err == nil && moved && upload != "" {
		// Its file is here now, in its own place.
		err = host.drops(bring.Owner, upload)
	}
	if err == nil && moved && bring.BeforeJSON != "" {
		// Its person chose before, and may have closed the window since.
		err = host.changed(bring)
	}
	return bringInNext{Over: err == nil}, err
}

// sealed is where a file comes from as it is kept, "" for nowhere it could be had from again.
func (host *bringInHost) sealed(source bringInSource) (string, error) {
	if source == (bringInSource{}) {
		return "", nil
	}
	raw, err := keptJSON(source)
	if err != nil {
		return "", err
	}
	return host.seal(raw)
}

// fails ends one that brings nothing in, with why. What of its file came stays a while, to be gone on with.
func (host *bringInHost) fails(bring storedBringIn, parts []storedBringInPart, cause error) (bringInNext, error) {
	host.app.Logger().Warn("a shared file wasn't imported", "bringIn", bring.ID, "error", cause)
	why, err := keptJSON(bringInFailure(cause))
	if err != nil {
		return bringInNext{}, err
	}
	moved, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInFailed, "failure_json": why, "ended": time.Now().UnixMilli()})
	if err != nil || !moved || bring.State == bringInReading && bring.BeforeJSON == "" {
		return bringInNext{Over: err == nil}, err
	}
	bring.State, bring.FailureJSON = bringInFailed, why
	return bringInNext{Over: true}, host.ended(bring, parts)
}

// countedShareFile is a file that is here and whole: what it says of itself, and what it hashes to.
type countedShareFile struct {
	about  bringin.About
	sha256 string
}

// file has a bringing in's file here and counted, going on beside the jobs until
// it is. said is how long its link said it is, 0 for one nothing was said of.
func (host *bringInHost) file(bring storedBringIn, source bringInSource, said int64) (countedShareFile, bool, error) {
	path := host.path(bring)
	if bring.FileSHA256 != "" && source.Token != "" {
		source.Seen = bring.FileSHA256
	}
	filesOf := bring.Owner
	if source == (bringInSource{}) {
		filesOf = "" // it is here already
	}
	over, value, err := host.beside(bringInFileTask(bring.ID), filesOf, func(ctx context.Context, task *bringInTask) (any, error) {
		_, missing := os.Stat(path)
		if missing != nil && !errors.Is(missing, os.ErrNotExist) {
			return nil, missing
		}
		var err error
		file, comes := countedShareFile{sha256: bring.FileSHA256}, path
		switch {
		case (missing != nil || bring.FileSHA256 == "") && source != bringInSource{}:
			// It has its place only once it was counted: until then nothing takes it for the file.
			comes = path + bringInComingSuffix
			var sum string
			if sum, err = host.fetches(ctx, task, bring, source, said, comes); err != nil {
				return nil, bringInNowhere{source.Origin, err}
			}
			// Gone from here since it was read — data brought back from a backup —, only the same is taken for it.
			if source.Seen != "" && source.Seen != sum || file.sha256 != "" && file.sha256 != sum {
				return nil, errors.Join(errBringInFileChanged, os.Remove(comes), os.Remove(comes+bringInTagSuffix))
			}
			file.sha256 = sum
		case missing != nil:
			return nil, errBringInFileLost
		}
		if file.about, file.sha256, err = countBringInFile(ctx, comes, file.sha256); err != nil {
			if comes != path && ctx.Err() == nil {
				// It came as its server keeps it and isn't whole: kept, it would be taken again for the one mended there since.
				_ = os.Remove(comes)
				_ = os.Remove(comes + bringInTagSuffix)
			}
			return nil, err
		}
		if comes != path {
			if err := os.Rename(comes, path); err != nil {
				return nil, err
			}
			_ = os.Remove(comes + bringInTagSuffix)
		}
		return file, nil
	})
	if !over || err != nil {
		return countedShareFile{}, over, err
	}
	return value.(countedShareFile), true, nil
}

// fetches has a source's file come to a path, no longer than its link said it is, and answers what it hashes to.
func (host *bringInHost) fetches(ctx context.Context, task *bringInTask, bring storedBringIn, source bringInSource, said int64, path string) (string, error) {
	return fetchBringInFile(ctx, task, bringInFetchAsk{Path: path, Most: said, Room: host.room,
		Begins: func(head []byte) error { _, err := bringin.AboutSize(head[:bringin.HeadBytes]); return err },
		From: func(ctx context.Context, from int64, tag string) (*outbound.Taken, error) {
			return host.opens(ctx, bring, source, from, tag)
		}})
}

// countBringInFile reads what a file says of itself and counts its parts against
// it, and what it hashes to where that isn't known.
func countBringInFile(ctx context.Context, path, sha256 string) (bringin.About, string, error) {
	file, share, err := openShareFile(path)
	if err != nil {
		return bringin.About{}, "", err
	}
	defer file.Close()
	if err := share.Verify(ctx); err != nil {
		return bringin.About{}, "", err
	}
	if sha256 == "" {
		sha256, err = digestBringInFile(file)
	}
	return share.About, sha256, err
}

func openShareFile(path string) (*os.File, *bringin.File, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	share, err := bringin.OpenFile(file, info.Size())
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	return file, share, nil
}

func (host *bringInHost) run(ctx context.Context, bring storedBringIn, parts []storedBringInPart, tries int) (bringInNext, error) {
	by, acts, err := host.by(bring.Owner)
	if err != nil {
		return bringInNext{}, err
	}
	if !acts {
		// Whose account may do nothing any more brings nothing in: what was made is put away.
		_, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInCanceled})
		return bringInNext{}, err
	}
	about, err := readKept[bringin.About](bring.AboutJSON)
	if err != nil {
		return bringInNext{}, err
	}
	goes := func(part storedBringInPart) bool {
		return part.State == bringInPartChosen || part.State == bringInPartRunning
	}
	at := slices.IndexFunc(parts, func(part storedBringInPart) bool {
		// One to be put away whose service is off waits for it, after the others.
		return goes(part) && (part.FailureJSON == "" || !host.kind(part.Kind).Known || host.kind(part.Kind).On)
	})
	if at < 0 {
		at = slices.IndexFunc(parts, goes)
	}
	if at < 0 {
		return host.settles(ctx, bring, parts)
	}
	part := parts[at]
	if part.FailureJSON != "" {
		return host.clears(ctx, bring, part, tries)
	}
	if part.BroughtJSON == "" {
		// A file that was here before anything was chosen — sent here, or kept elsewhere and read whole —
		// was counted then, and its parts aren't told what they are yet: without that no part is reviewed,
		// nor found once its review is revoked.
		if _, missing := os.Stat(host.path(bring)); bring.FileSHA256 == "" || part.SHA256 == "" || errors.Is(missing, os.ErrNotExist) {
			return host.brings(bring, parts, about)
		}
	}
	turn := bringInPartTurn{host: host, bring: bring, about: about, parts: parts, part: part, by: by, tries: tries}
	return turn.take(ctx)
}

// brings has the file here before its parts are gone through.
func (host *bringInHost) brings(bring storedBringIn, parts []storedBringInPart, about bringin.About) (bringInNext, error) {
	source, err := host.source(bring)
	if err != nil {
		return bringInNext{}, err
	}
	said := about.Bytes
	if source.Token == "" {
		said = 0
	}
	file, over, err := host.file(bring, source, said)
	switch {
	case !over:
		next := bringInNext{Rest: bringInLook, Looks: true}
		if bring.State == bringInWaiting {
			_, err = moveBringIn(host.app, bring, dbx.Params{"state": bringInRunning})
		}
		return next, err
	case errors.Is(err, errBringInFileChanged):
		return host.sawAnother(bring, parts)
	case err != nil:
		return host.losesFile(bring, parts, err)
	}
	if bring.FileSHA256 == "" {
		told, err := keptJSON(file.about)
		if err != nil {
			return bringInNext{}, err
		}
		if told != bring.AboutJSON {
			// Its server said the file is the one that was shown, and it says something else of itself.
			// It is here now: the person chooses among what it has.
			moved, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInAsking, "before_json": bring.AboutJSON, "about_json": told, "share_id": file.about.Share, "file_sha256": file.sha256})
			if err == nil && moved {
				err = host.changed(bring)
			}
			return bringInNext{Over: err == nil && moved}, err
		}
	}
	return bringInNext{}, host.app.RunInTransaction(func(txApp core.App) error {
		if moved, err := moveBringIn(txApp, bring, dbx.Params{"state": bringInRunning, "file_sha256": file.sha256}); err != nil || !moved {
			return err
		}
		for _, part := range parts {
			said, found := aboutPart(file.about, part.N)
			if !found || part.State == bringInPartIn || part.State == bringInPartUndone {
				continue
			}
			if err := keepBringInPart(txApp, part, dbx.Params{"version": said.Version, "sha256": said.SHA256}); err != nil {
				return err
			}
		}
		return nil
	})
}

// sawAnother is a link that gives another file now than the one that was shown.
// Nothing made of that one yet, the person is shown what there is and chooses
// again, the places they chose standing as they did; else what is in stays, and
// the rest can't be had any more.
func (host *bringInHost) sawAnother(bring storedBringIn, parts []storedBringInPart) (bringInNext, error) {
	if slices.ContainsFunc(parts, bringInPartBegun) {
		return host.losesFile(bring, parts, errBringInFileLost)
	}
	moved, err := moveBringIn(host.app, bring, dbx.Params{"state": bringInReading, "before_json": bring.AboutJSON, "file_sha256": ""})
	if err == nil && moved {
		// What came of the one that was shown is of no use.
		host.drop(bring)
	}
	return bringInNext{}, err
}

// bringInPartBegun says whether something may have been made of a part.
func bringInPartBegun(part storedBringInPart) bool {
	return part.State == bringInPartIn || part.State == bringInPartRunning || part.State == bringInPartWaiting
}

// losesFile is a file that couldn't be had. Where nothing was made of it yet the
// whole of it ends there, its parts still chosen, to be gone on with; else what
// is in stays, and the rest is left with why.
func (host *bringInHost) losesFile(bring storedBringIn, parts []storedBringInPart, cause error) (bringInNext, error) {
	if !slices.ContainsFunc(parts, bringInPartBegun) {
		return host.fails(bring, parts, cause)
	}
	why, err := keptJSON(bringInFailure(cause))
	if err != nil {
		return bringInNext{}, err
	}
	return bringInNext{}, host.app.RunInTransaction(func(txApp core.App) error {
		for _, part := range parts {
			switch {
			case part.State == bringInPartChosen:
				err = leavesBringInPart(txApp, part, cause)
			case part.State != bringInPartIn && bringInPartBegun(part):
				err = keepBringInPart(txApp, part, dbx.Params{"state": bringInPartRunning, "failure_json": why, "waits_json": "", "turn_state": "", "brought_json": ""})
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// settles is a bringing in with nothing left to do but what waits: it waits, or it is over.
func (host *bringInHost) settles(ctx context.Context, bring storedBringIn, parts []storedBringInPart) (bringInNext, error) {
	waits, next, err := host.waiting(ctx, bring, parts)
	if err != nil || waits {
		return next, err
	}
	state, failure := bringInFailed, ""
	for _, part := range parts {
		if part.State == bringInPartIn {
			state = bringInDone
		} else if failure == "" {
			failure = part.FailureJSON
		}
	}
	if state == bringInDone {
		failure = ""
	}
	moved, err := moveBringIn(host.app, bring, dbx.Params{"state": state, "failure_json": failure, "ended": time.Now().UnixMilli()})
	if err != nil || !moved {
		return bringInNext{}, err
	}
	// Its file is of use only while a part that didn't come in may be asked for again.
	if !slices.ContainsFunc(parts, func(part storedBringInPart) bool { return part.FailureJSON != "" }) {
		host.drop(bring)
	}
	bring.State, bring.FailureJSON = state, failure
	return bringInNext{Over: true}, host.ended(bring, parts)
}

// drop lets go of a bringing in's file; one that stays is cleared with those no line has.
func (host *bringInHost) drop(bring storedBringIn) {
	if bring.FileKey == "" {
		return
	}
	path := host.path(bring)
	for _, path := range []string{path, path + bringInComingSuffix, path + bringInComingSuffix + bringInTagSuffix} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			host.app.Logger().Warn("an imported file wasn't let go of", "bringIn", bring.ID, "error", err)
		}
	}
}

// givesUp ends what a turn that can't be taken any more was at: the part, for
// the rest to go on, or all of it where nothing was begun. It says whether that was all.
func (host *bringInHost) givesUp(id string, cause error) (over bool, err error) {
	bring, parts, err := loadBringIn(host.app, id)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	why, err := keptJSON(bringInFailure(cause))
	if err != nil {
		return false, err
	}
	switch bring.State {
	case bringInReading:
		_, err := host.fails(bring, parts, cause)
		return err == nil, err
	case bringInRunning, bringInWaiting:
		for _, part := range parts {
			switch {
			case part.State == bringInPartChosen, part.State == bringInPartRunning && part.FailureJSON != "":
				return false, leavesBringInPart(host.app, part, cause)
			case part.State == bringInPartRunning:
				return false, keepBringInPart(host.app, part, dbx.Params{"failure_json": why, "turn_state": "", "brought_json": ""})
			}
		}
		_, err := host.fails(bring, parts, cause)
		return err == nil, err
	case bringInCanceled, bringInUndoing:
		for _, part := range slices.Backward(parts) {
			switch {
			case part.State == bringInPartIn && part.FailureJSON == "":
				return false, keepBringInPart(host.app, part, dbx.Params{"failure_json": why, "turn_state": ""})
			case part.State == bringInPartRunning, part.State == bringInPartWaiting:
				return false, leavesBringInPart(host.app, part, cause)
			}
		}
	}
	return true, nil
}
