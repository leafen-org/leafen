package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A picture on another site, read for a person, or an agent of theirs, by its
// own address. A site that gives other sites no leave to read its pictures
// (no CORS) still shows them on a page, but a program there can't read one,
// so it asks its own server here. Only a person signed in asks; the address
// goes through the same public-only guards as a link read
// (url_metadata_fetch.go, outbound_public_network_policy.go): no private,
// loopback, link-local or shared address, checked again at each connection
// and each redirect, the person's reads held to a few at once
// (outbound_fetch_gate.go). The answer is a picture's bytes alone, at most
// 20 MB, sent as the kind they sniff as, an SVG cleaned of what could run
// (outside_image_kinds.go); anything that is no picture is refused.
//
// The same way, at an address the server signed (outsidePictureAddress), a
// screen shows a picture another site keeps — a link's preview's, one an app
// put in a message (link_preview.go) —, so whoever looks never
// asks that site themselves: an <img> carries no sign-in, so the signature
// is what it holds, and it reaches only the pictures the server itself
// signed. Each is read once and kept a while (outside_image_kept.go). The
// pages' screens ask for those addresses as the server has the pictures
// (outside_image_ask.go).

const (
	outsideImagePath       = "/outside-image"
	outsideImageSignedPath = "/outside-image/signed"
	outsideImageMaxBytes   = 20 << 20
	outsideImageTimeout    = 30 * time.Second
	// outsidePictureMostURLChars bounds a picture's own address: storage
	// services sign theirs with keys longer than a link's.
	outsidePictureMostURLChars = 4096
	// outsidePictureReader is whom a picture's site is told asks, with where
	// to learn of it: some refuse a program that doesn't say (Wikimedia its
	// larger files).
	outsidePictureReader = "LeafenBot/1.0 (+https://leafen.org)"
)

func registerOutsideImageRoutes(event *core.ServeEvent) {
	client := newURLMetadataHTTPClient()
	client.Timeout = outsideImageTimeout
	event.Router.GET(apiRoot+outsideImagePath, func(request *core.RequestEvent) error {
		return readOutsideImage(request, client)
	})
	// One shown is given its own time, as it may be larger (outsidePictureTimeout).
	showing := newURLMetadataHTTPClient()
	showing.Timeout = outsidePictureTimeout
	pictures := newOutsidePictures(event.App.DataDir(), showing)
	event.Router.GET(apiRoot+outsideImageSignedPath, func(request *core.RequestEvent) error {
		return readSignedOutsideImage(request, pictures)
	})
	event.Router.POST(apiRoot+outsideImageAddressesPath, func(request *core.RequestEvent) error {
		return askOutsidePictures(request, pictures)
	}).Bind(requestBodyLimit(outsidePicturesAskMostBytes))
}

func readOutsideImage(event *core.RequestEvent, client *http.Client) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	current, err := normalizeURLMetadataURL(event.Request.URL.Query().Get("url"))
	if err != nil {
		return urlMetadataRouteError(event, err)
	}
	release, refused, admitted := admitOutboundFetch(event, user.Id)
	if !admitted {
		return refused
	}
	defer release()
	return sendOutsideImage(event, client, current, "private, no-store")
}

// readSignedOutsideImage is a picture at the address the server signed for
// it. A screen draws its pictures all at once, so each counts against whoever
// asks — their person when the request is signed in, else its address
// (requestLimitHolder) — and waits its turn rather than failing; the browser
// keeps it a day, as the picture an address names seldom changes. One
// waiting holds none of the server's turns (giveTurnsBack).
func readSignedOutsideImage(event *core.RequestEvent, pictures *outsidePictures) error {
	query := event.Request.URL.Query()
	address := query.Get("url")
	if address == "" || !outsidePictureSigned(event.App, address, query.Get("t")) {
		return apiError(event, http.StatusNotFound, errorCodeNotFound,
			"Picture not found: the address isn't one Leafen gave for a picture on another site.")
	}
	current, err := normalizeOutsidePictureURL(address)
	if err != nil {
		return urlMetadataRouteError(event, err)
	}
	holder := requestLimitHolder(event)
	if user, ok := authenticatedUser(event); ok {
		holder = user.Id
	}
	giveTurnsBack(event.Request)
	picture, kind, err := pictures.open(event.Request.Context(), current, holder)
	if errors.Is(err, errOutsidePictureBusy) {
		return tooManyOutboundFetches(event)
	}
	if err != nil {
		return urlMetadataRouteError(event, err)
	}
	defer picture.Close()
	outsidePictureHeaders(event.Response.Header(), "private, max-age=86400", kind)
	http.ServeContent(event.Response, event.Request, "", time.Time{}, picture)
	return nil
}

// normalizeOutsidePictureURL is a picture's public address as it is asked for.
func normalizeOutsidePictureURL(address string) (string, error) {
	return normalizeOutsideURL(address, outsidePictureMostURLChars)
}

// outsidePictureSigned is whether the server gave the signature for the
// picture's address.
func outsidePictureSigned(app core.App, address, given string) bool {
	signature, err := outsidePictureSignature(app, address)
	// dropped read: the server's key unread, no address is one it gave
	return err == nil && hmac.Equal([]byte(signature), []byte(given))
}

// sendOutsideImage reads the picture at a public address and answers it,
// kept by nobody.
func sendOutsideImage(event *core.RequestEvent, client *http.Client, address, cache string) error {
	ctx, cancel := context.WithTimeout(event.Request.Context(), outsideImageTimeout)
	defer cancel()
	response, err := requestOutsidePicture(ctx, client, address, outsideImageMaxBytes)
	if err != nil {
		return urlMetadataRouteError(event, err)
	}
	picture, kind, err := readOutsidePicture(response)
	if err != nil {
		return urlMetadataRouteError(event, err)
	}
	outsidePictureHeaders(event.Response.Header(), cache, kind)
	return event.Blob(http.StatusOK, kind, picture)
}

// requestOutsidePicture asks for the picture at a public address, following
// its redirects as a link read does: an answer that says it is there and no
// larger than most, which the caller reads and closes.
func requestOutsidePicture(ctx context.Context, client *http.Client, current string, most int64) (*http.Response, error) {
	for redirects := 0; ; redirects++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			return nil, errURLMetadataInvalidURL
		}
		request.Header.Set("Accept", "image/*")
		request.Header.Set("User-Agent", outsidePictureReader)
		response, err := client.Do(request)
		if err != nil {
			return nil, outsidePictureReachError(classifyURLMetadataFetchError(ctx, err), redirects)
		}
		if response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest {
			location := strings.TrimSpace(response.Header.Get("Location"))
			_ = response.Body.Close()
			if redirects >= urlMetadataMaxRedirects {
				return nil, outsidePictureMissing(errURLMetadataRedirectLimit)
			}
			if current, err = resolveURLMetadataRedirect(current, location); err != nil || location == "" {
				return nil, outsidePictureMissing(errURLMetadataFetchFailed)
			}
			continue
		}
		refused := error(nil)
		switch {
		case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
			refused = errURLMetadataNotFound
		case response.StatusCode != http.StatusOK:
			refused = errURLMetadataFetchFailed
		case response.ContentLength > most:
			refused = errURLMetadataResponseTooLarge
		}
		if refused != nil {
			_ = response.Body.Close()
			return nil, outsidePictureMissing(refused)
		}
		return response, nil
	}
}

// outsidePictureReachError is what kept a picture from being asked for: a
// site that sends on to a private network, or nowhere, is a site that gave
// none, not a picture on that network (outsidePicturePlaceOf).
func outsidePictureReachError(err error, redirects int) error {
	if redirects > 0 && (errors.Is(err, errURLMetadataUnsafeDestination) || errors.Is(err, errOutboundNowhere)) {
		return outsidePictureMissing(errURLMetadataFetchFailed)
	}
	return err
}

// readOutsidePicture reads an answer's picture and the kind it sniffs as.
func readOutsidePicture(response *http.Response) ([]byte, string, error) {
	defer response.Body.Close()
	picture, err := io.ReadAll(io.LimitReader(response.Body, outsideImageMaxBytes+1))
	if err != nil {
		return nil, "", errURLMetadataFetchFailed
	}
	if len(picture) > outsideImageMaxBytes {
		return nil, "", errURLMetadataResponseTooLarge
	}
	if holdsOutsideDrawing(response.Header.Get("Content-Type"), picture[:min(len(picture), 512)]) {
		picture, err = outsideDrawing(bytes.NewReader(picture))
		return picture, outsideDrawingKind, err
	}
	kind, err := outsidePictureKind(picture)
	return picture, kind, err
}
