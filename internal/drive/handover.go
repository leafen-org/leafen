package drive

import (
	"context"
	"fmt"
	"sync"

	v3 "leafen.org/leafen/internal/drive/v3"
	"leafen.org/leafen/internal/handover"
)

// Takeover is the drive taking the place of the documents' WebDAV drive
// app (internal/handover): once the drive answers, it takes in the files
// people kept in the app's "Files" — each person's own into their My Drive,
// each organization's shared folder into a shared drive of its own
// (v3.TakePlace) — and the app's old address leads into the drive's WebDAV
// door (v3.MovedAddress). An install whose places all came is taken down by
// the documents; one that didn't, or whose files changed meanwhile, keeps the
// app as it is, and take is handed its files again: while the server runs
// once they changed, else at the next start.
func (service *Service) Takeover() handover.Takeover {
	return handover.Takeover{AppID: "app.leafen.webdav", Slug: "webdav", Endpoint: "dav", Take: service.take, Moved: service.moved}
}

// taking keeps two takings of the app's files from running at once.
var taking sync.Mutex

func (service *Service) take(source handover.Source) {
	// Handed as the drive's routes are made, its file open: the API is made
	// here, before the other routes' are, and the taking runs beside the start.
	ctx := context.Background()
	if !service.enabled(ctx) || !service.ready() {
		return
	}
	api := service.api
	go func() {
		taking.Lock()
		defer taking.Unlock()
		failed := func(place handover.Place, err error) {
			if source.Failed != nil {
				source.Failed(ctx, place, err)
			}
		}
		// A failure, or a panic, in it reaches no one but the server's log.
		defer func() {
			if recovered := recover(); recovered != nil {
				failed(handover.Place{}, fmt.Errorf("drive: taking the app's files stopped: %v", recovered))
			}
		}()
		places, err := source.Places(ctx)
		if err != nil {
			failed(handover.Place{}, err)
			return
		}
		held, installs := map[string]bool{}, []string{}
		for _, place := range places {
			if _, seen := held[place.Install]; !seen {
				held[place.Install] = true
				installs = append(installs, place.Install)
			}
			if err := api.TakePlace(ctx, source, place); err != nil {
				held[place.Install] = false
				failed(place, err)
			}
		}
		for _, install := range installs {
			if !held[install] {
				continue
			}
			if err := source.Taken(ctx, install); err != nil {
				failed(handover.Place{Install: install}, err)
			}
		}
	}()
}

func (service *Service) moved(ctx context.Context, userID string, path []string) (string, bool) {
	if !service.ready() {
		// Under maintenance it leads by the path alone.
		var none *v3.API
		return none.MovedAddress(ctx, "", path)
	}
	return service.api.MovedAddress(ctx, userID, path)
}
