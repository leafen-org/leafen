package storedfiles

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// A service whose records write down the keys they let go of — a record
// deleted, or one whose key changed — hands them to the clean-up (Releases),
// and its area's clean-up then asks about those each hour rather than about
// every byte the area keeps: the bytes no record points to any more are let
// go of within the hour once a day old, as before, and the hour's work grows
// with what the service let go of, not with how much it keeps. The rest of
// the area is still walked, a part each hour (walkFoldersEachHour), so bytes
// whose record went without a word — a write stopped between the bytes and
// their record — are let go of within days. Every hour's turn asked the
// service about every file the area kept, and on an area of a million files,
// on a disk that seeks, the hour's turn came while the last one still ran.

// Release is a key a service's records let go of, as the service wrote it
// down: Seq orders them.
type Release struct {
	Seq int64
	Key string
}

// Released is how a service hands the clean-up the keys its records let go
// of. It writes each down as its record lets go of it, in the same write, so
// none is missed. Taken reads those written down after the Seq given (0 at
// first), in order, at most most of them; Done forgets those the clean-up has
// dealt with. An error from either keeps them all for the next hour.
type Released struct {
	Taken func(ctx context.Context, after int64, most int) ([]Release, error)
	Done  func(ctx context.Context, seqs []int64) error
}

const (
	// releasedAtOnce is how many released keys a read takes.
	releasedAtOnce = 500
	// walkFoldersEachHour is how many of an area's 256 folders the hour's
	// turn walks where its service passes on the keys its records let go
	// of: all of them within about five days.
	walkFoldersEachHour = 2
)

// Releases says how a service that registered its area hands the clean-up
// the keys its records let go of; the program's entry calls it beside
// Register, before the server starts. A service that registered no area, or
// no Taken or Done, is refused.
func Releases(service string, released Released) {
	if released.Taken == nil || released.Done == nil {
		panic(fmt.Sprintf("storedfiles: service %q passes on the keys it lets go of with a way to read them and to forget them", service))
	}
	areasMu.Lock()
	defer areasMu.Unlock()
	for index := range areas {
		if areas[index].service == service {
			areas[index].released = &released
			return
		}
	}
	panic(fmt.Sprintf("storedfiles: service %q passes on the keys it lets go of before registering its area", service))
}

// sweepReleased lets go of the bytes under the keys the service let go of
// that no record points to again and that are older than before; those not
// a day old yet are asked about next hour.
func (area Area) sweepReleased(ctx context.Context, backend *Backend, before time.Time, swept *Swept) error {
	for after := int64(0); ; {
		taken, err := area.released.Taken(ctx, after, releasedAtOnce)
		if err != nil {
			return fmt.Errorf("reading the keys %s let go of: %w", area.service, err)
		}
		done := []int64{}
		for _, release := range taken {
			if err := ctx.Err(); err != nil {
				return err
			}
			after = release.Seq
			dealt, err := area.sweepRelease(ctx, backend, before, release.Key, swept)
			if err != nil {
				return err
			}
			if dealt {
				done = append(done, release.Seq)
			}
		}
		if len(done) > 0 {
			if err := area.released.Done(ctx, done); err != nil {
				return fmt.Errorf("forgetting the keys %s let go of: %w", area.service, err)
			}
		}
		if len(taken) < releasedAtOnce {
			return nil
		}
	}
}

// sweepRelease deals with a key the service let go of: false while its bytes
// are not a day old.
func (area Area) sweepRelease(ctx context.Context, backend *Backend, before time.Time, key string, swept *Swept) (bool, error) {
	if !validKey(key) {
		return true, nil
	}
	reader, err := backend.Open(ctx, area.prefix()+key)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	size, written := reader.Size(), reader.ModTime()
	if err := reader.Close(); err != nil {
		return false, err
	}
	if !written.Before(before) {
		return false, nil
	}
	held, err := area.holds(ctx, key)
	if err != nil {
		return false, fmt.Errorf("asking %s whether it points to %s: %w", area.service, key, err)
	}
	if !held {
		if err := backend.Delete(ctx, area.prefix()+key); err != nil {
			return false, err
		}
		swept.Files++
		swept.Bytes += size
	}
	return true, nil
}

// sweepFolders are the area's folders an hour's turn walks: all of them for
// an area whose service passes on no keys, a part each hour for one that
// does, the hour naming which, so every folder comes round however often the
// server starts.
func (area Area) sweepFolders(now time.Time) []int {
	if area.released == nil {
		folders := make([]int, 256)
		for folder := range folders {
			folders[folder] = folder
		}
		return folders
	}
	first := int(now.Unix()/3600) * walkFoldersEachHour
	folders := make([]int, walkFoldersEachHour)
	for index := range folders {
		folders[index] = (first + index) % 256
	}
	return folders
}

// LetGo lets go now of the bytes under the keys the service's records let go of
// (Releases), where someone waits for their room: those written before a time,
// as a record of younger ones may be on its way. What a record points to again
// stays, as Holds says. Not all is done while a backup reads the folder or the
// area is being cleaned up, or where some are too young: to be asked again, or
// left to the hour's turn.
func (area Area) LetGo(ctx context.Context, before time.Time) (swept Swept, all bool, err error) {
	registered, found := Lookup(area.service)
	if !found || registered.released == nil {
		return swept, true, nil
	}
	backend, err := current()
	if err != nil {
		return swept, false, err
	}
	if _, running := sweeping.LoadOrStore(area.service, struct{}{}); running {
		return swept, false, nil
	}
	defer sweeping.Delete(area.service)
	release, alone, err := backend.Clearing()
	if err != nil || !alone {
		return swept, false, err
	}
	defer release()
	if err := registered.sweepReleased(ctx, backend, before, &swept); err != nil {
		return swept, false, err
	}
	left, err := registered.released.Taken(ctx, 0, 1)
	return swept, len(left) == 0, err
}
