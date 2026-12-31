package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/outbound"
)

// A page's screens draw a picture another site keeps at the address the
// server signed for it, and ask here for those of all the pictures they are
// about to draw at once. The answer names each as the server has it: where a
// picture shows, once its site gave it, or that there is none, so a browser's
// few connections to this server are never held by pictures still on their
// way from slow sites. Those not read yet are left out, and asked about
// again.
//
// Whoever is signed in may ask about any address, as they may have the server
// read any (readOutsideImage); anyone else only about those the server signed
// for what it showed them (public_content_pictures.go). An address on the
// reader's own network — this computer's, a private one's — isn't the
// server's to read: the answer leaves it to the browser, as it leaves one at a
// name that leads nowhere, so that no one learns by it what the server's own
// network has (given_addresses.go).

const (
	outsideImageAddressesPath   = "/outside-image/addresses"
	outsidePicturesAskMost      = 100
	outsidePicturesAskMostBytes = 512 << 10
	// outsidePicturesAskWait is how long an ask waits for the first picture
	// to come, and outsidePicturesAskGrace for others after it.
	outsidePicturesAskWait  = 10 * time.Second
	outsidePicturesAskGrace = 40 * time.Millisecond
	// outsidePictureHostWait is how long finding where a name leads may take.
	outsidePictureHostWait = 2 * time.Second
)

type outsidePicturesAsk struct {
	Pictures []outsidePictureAsked `json:"pictures"`
}

// outsidePictureAsked is a picture by its own address, and the signature the
// server gave for it beside what it showed, for one asking without a sign-in.
type outsidePictureAsked struct {
	URL       string `json:"url"`
	Signature string `json:"t,omitempty"`
}

// outsidePicturePlace is where a picture shows: at an address on this server,
// at its own, or nowhere, by the status that says why; Off when that is this
// server's outside connections being turned off.
type outsidePicturePlace struct {
	Shown  string `json:"shown,omitempty"`
	Own    bool   `json:"own,omitzero"`
	Failed int    `json:"failed,omitzero"`
	Off    bool   `json:"off,omitzero"`
}

type outsidePicturesAnswer struct {
	Pictures map[string]outsidePicturePlace `json:"pictures"`
}

func askOutsidePictures(event *core.RequestEvent, pictures *outsidePictures) error {
	ask := outsidePicturesAsk{}
	if err := event.BindBody(&ask); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeURLMetadataInvalidURL,
			refusalMessage("Check the pictures asked about.", bodyRefusalReason("pictures asked about", err)))
	}
	if len(ask.Pictures) == 0 || len(ask.Pictures) > outsidePicturesAskMost {
		return refuseMissingInput(event, errorCodeURLMetadataInvalidURL, "pictures", "the addresses of 1 to 100 pictures other sites keep, each as {\"url\": …}.")
	}
	user, signedIn := authenticatedUser(event)
	holder := requestLimitHolder(event)
	if signedIn {
		holder = user.Id
	}
	answer := outsidePicturesAnswer{Pictures: map[string]outsidePicturePlace{}}
	// What is asked for, by the address it is read at.
	wanted := map[string][]string{}
	for _, asked := range ask.Pictures {
		if !signedIn && (asked.URL == "" || !outsidePictureSigned(event.App, asked.URL, asked.Signature)) {
			answer.Pictures[asked.URL] = outsidePicturePlace{Failed: http.StatusNotFound}
			continue
		}
		read, err := normalizeOutsidePictureURL(asked.URL)
		if err != nil {
			answer.Pictures[asked.URL] = outsidePicturePlaceOf(event.Request.Context(), event.App, asked.URL, err)
			continue
		}
		wanted[read] = append(wanted[read], asked.URL)
	}
	addresses, goings := make([]string, 0, len(wanted)), []outsideGoing{}
	for read := range wanted {
		addresses = append(addresses, read)
		goings = append(goings, goesToWeb(addressAsAsked(read)))
	}
	if held, err := heldBeforeOutside(event, goings...); held {
		return err
	}
	giveTurnsBack(event.Request)
	for read, err := range pictures.settle(event.Request.Context(), addresses, holder, len(answer.Pictures) > 0) {
		for _, address := range wanted[read] {
			answer.Pictures[address] = outsidePicturePlaceOf(event.Request.Context(), event.App, address, err)
		}
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, answer)
}

// outsidePicturePlaceOf is where a picture shows, given what reading it came
// to.
func outsidePicturePlaceOf(ctx context.Context, app core.App, address string, err error) outsidePicturePlace {
	switch {
	case err == nil:
		if shown := outsidePictureAddress(app, address); shown != "" {
			return outsidePicturePlace{Shown: shown}
		}
	case errors.Is(err, errOutboundNowhere), errors.Is(err, errURLMetadataUnsafeDestination) && onOwnNetwork(ctx, address):
		return outsidePicturePlace{Own: true}
	case errors.Is(err, errURLMetadataNotFound):
		return outsidePicturePlace{Failed: http.StatusNotFound}
	case errors.Is(err, errOutwardConnectionsOff):
		return outsidePicturePlace{Failed: http.StatusBadGateway, Off: true}
	}
	return outsidePicturePlace{Failed: http.StatusBadGateway}
}

// onOwnNetworkAsWritten is whether an address was refused for being this
// computer's or a private network's by how it is written.
func onOwnNetworkAsWritten(err error) bool { return errors.Is(err, errURLMetadataUnsafeDestination) }

// onOwnNetwork is whether an address leads, by every address its host has,
// to this computer or a private network: never to a site outside. One that
// only redirects there is a site outside.
func onOwnNetwork(ctx context.Context, address string) bool {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if literal, err := netip.ParseAddr(host); err == nil {
		return !outbound.Public(literal)
	}
	ctx, cancel := context.WithTimeout(ctx, outsidePictureHostWait)
	defer cancel()
	// dropped read: a name that leads nowhere now is no one's own network
	found, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(found) == 0 {
		return false
	}
	for _, one := range found {
		if outbound.Public(one) {
			return false
		}
	}
	return true
}

// settle reads pictures not had yet and gives what became of each: nil for
// one now kept. Those had already are given at once; otherwise it waits for
// the first, and a moment for others beside it. One still being read, or
// waiting its turn, is left out. atOnce waits for none, its asker having
// something to be told already.
func (pictures *outsidePictures) settle(ctx context.Context, addresses []string, holder string, atOnce bool) map[string]error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	settled := map[string]error{}
	type read struct {
		address string
		err     error
	}
	came := make(chan read, len(addresses))
	coming := 0
	for _, address := range addresses {
		if had, err := pictures.had(address); had {
			settled[address] = err
			continue
		}
		coming++
		go func() {
			err := guardedError(nil, "outside picture", func() error {
				file, _, err := pictures.open(ctx, address, holder)
				if err == nil {
					_ = file.Close()
				}
				return err
			})
			came <- read{address, err}
		}()
	}
	wait := outsidePicturesAskWait
	if atOnce || len(settled) > 0 {
		wait = outsidePicturesAskGrace
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for ; coming > 0; coming-- {
		select {
		case one := <-came:
			// One that waited its turn in vain is asked about again.
			if errors.Is(one.err, errOutsidePictureBusy) || errors.Is(one.err, context.Canceled) {
				continue
			}
			if len(settled) == 0 && wait != outsidePicturesAskGrace {
				timer.Reset(outsidePicturesAskGrace)
			}
			settled[one.address] = one.err
		case <-timer.C:
			return settled
		case <-ctx.Done():
			return settled
		}
	}
	return settled
}
