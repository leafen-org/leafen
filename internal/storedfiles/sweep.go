package storedfiles

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Swept is what a clean-up of an area let go of.
type Swept struct {
	Files int
	Bytes int64
}

// sweeping holds the areas being cleaned up, by service.
var sweeping sync.Map

// Sweep lets go of the bytes in the service's area that its records no
// longer point to, of those written before before — the server passes a
// moment Grace ago. It asks the service's Holds of the keys its records let
// go of, where it hands them over (Releases), and of each byte in the
// folders of the area this turn walks (sweepFolders), a folder at a time; an
// error from Holds, or from the store, stops it there, keeping every byte it
// hadn't let go of. Only bytes under a key Put could have made are ever let
// go of. An area is cleaned up by one Sweep at a time: one called while
// another still runs returns at once, having let go of nothing — on a large
// area the hour's turn came while the last one still ran, and two, then
// three, walked the same folders.
func (area Area) Sweep(ctx context.Context, before time.Time) (Swept, error) {
	swept := Swept{}
	if _, running := sweeping.LoadOrStore(area.service, struct{}{}); running {
		return swept, nil
	}
	defer sweeping.Delete(area.service)
	backend, err := current()
	if err != nil {
		return swept, err
	}
	if area.released != nil {
		if err := area.sweepReleased(ctx, backend, before, &swept); err != nil {
			return swept, err
		}
	}
	for _, folder := range area.sweepFolders(time.Now()) {
		prefix := area.prefix() + fmt.Sprintf("%02x/", folder)
		kept, err := backend.List(ctx, prefix)
		if err != nil {
			return swept, err
		}
		for _, info := range kept {
			if err := ctx.Err(); err != nil {
				return swept, err
			}
			key, ok := strings.CutPrefix(info.Key, area.prefix())
			if !ok || !validKey(key) || !info.Modified.Before(before) {
				continue
			}
			held, err := area.holds(ctx, key)
			if err != nil {
				return swept, fmt.Errorf("asking %s whether it points to %s: %w", area.service, key, err)
			}
			if held {
				continue
			}
			if err := backend.Delete(ctx, info.Key); err != nil {
				return swept, err
			}
			swept.Files++
			swept.Bytes += info.Size
		}
	}
	return swept, nil
}
