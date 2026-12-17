package app

import (
	"context"
	"crypto/hmac"
	"io"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A picture on another site, read for the person copying it to the clipboard
// (web lib/copyImage.ts). A site that gives other sites no leave to read its
// pictures (no CORS) still shows them on a page, but the page can't read one
// to copy it, so it asks its own server here. Only a person signed in asks;
// the address goes through the same public-only guards as a link read
// (url_metadata_fetch.go, outbound_public_network_policy.go): no private,
// loopback, link-local or shared address, checked again at each connection
// and each redirect, the person's reads held to a few at once
// (outbound_fetch_gate.go). The answer is a picture's bytes alone, at most
// 20 MB, sent as the kind they sniff as; an SVG, which can hold scripts, and
// anything that is no picture are refused.
//
// The same way, at an address the server signed (outsidePictureAddress), a
// screen shows a picture a link's preview named (link_preview.go): an <img>
// carries no sign-in, so the signature is what it holds, and it reaches only
// the pictures the server itself named.

const (
	outsideImagePath       = "/outside-image"
	outsideImageSignedPath = "/outside-image/signed"
	outsideImageMaxBytes   = 20 << 20
	outsideImageTimeout    = 30 * time.Second
)

func registerOutsideImageRoutes(event *core.ServeEvent) {
	client := newURLMetadataHTTPClient()
	client.Timeout = outsideImageTimeout
	event.Router.GET(apiRoot+outsideImagePath, func(request *core.RequestEvent) error {
		return readOutsideImage(request, client)
	})
	event.Router.GET(apiRoot+outsideImageSignedPath, func(request *core.RequestEvent) error {
		return readSignedOutsideImage(request, client)
	})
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
// keeps it a day, as the picture an address names seldom changes.
func readSignedOutsideImage(event *core.RequestEvent, client *http.Client) error {
	query := event.Request.URL.Query()
	address := query.Get("url")
	signature, err := outsidePictureSignature(event.App, address)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeRequestFailed,
			"Couldn't check the picture's address.", err)
	}
	if address == "" || !hmac.Equal([]byte(signature), []byte(query.Get("t"))) {
		return apiError(event, http.StatusNotFound, errorCodeNotFound,
			"Picture not found: the address isn't one Leafen gave for a link's preview.")
	}
	current, err := normalizeURLMetadataURL(address)
	if err != nil {
		return urlMetadataRouteError(event, err)
	}
	holder := requestLimitHolder(event)
	if user, ok := authenticatedUser(event); ok {
		holder = user.Id
	}
	release, refused, admitted := outboundFetches.admitWaiting(event, holder, outboundFetchQueueWait)
	if !admitted {
		return refused
	}
	defer release()
	return sendOutsideImage(event, client, current, "private, max-age=86400")
}

// sendOutsideImage reads the picture at a public address, following its
// redirects as a link read does, and answers it.
func sendOutsideImage(event *core.RequestEvent, client *http.Client, current, cache string) error {
	ctx, cancel := context.WithTimeout(event.Request.Context(), outsideImageTimeout)
	defer cancel()
	for redirects := 0; ; redirects++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			return urlMetadataRouteError(event, errURLMetadataInvalidURL)
		}
		request.Header.Set("Accept", "image/*")
		request.Header.Set("User-Agent", "LeafenBot/1.0")
		response, err := client.Do(request)
		if err != nil {
			return urlMetadataRouteError(event, classifyURLMetadataFetchError(ctx, err))
		}
		if response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest {
			location := strings.TrimSpace(response.Header.Get("Location"))
			_ = response.Body.Close()
			if redirects >= urlMetadataMaxRedirects {
				return urlMetadataRouteError(event, errURLMetadataRedirectLimit)
			}
			if current, err = resolveURLMetadataRedirect(current, location); err != nil || location == "" {
				return urlMetadataRouteError(event, errURLMetadataFetchFailed)
			}
			continue
		}
		picture, kind, err := readOutsidePicture(response)
		if err != nil {
			return urlMetadataRouteError(event, err)
		}
		header := event.Response.Header()
		header.Set("Cache-Control", cache)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		return event.Blob(http.StatusOK, kind, picture)
	}
}

// readOutsidePicture reads an answer's picture and the kind it sniffs as.
func readOutsidePicture(response *http.Response) ([]byte, string, error) {
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone {
		return nil, "", errURLMetadataNotFound
	}
	if response.StatusCode != http.StatusOK {
		return nil, "", errURLMetadataFetchFailed
	}
	if response.ContentLength > outsideImageMaxBytes {
		return nil, "", errURLMetadataResponseTooLarge
	}
	picture, err := io.ReadAll(io.LimitReader(response.Body, outsideImageMaxBytes+1))
	if err != nil {
		return nil, "", errURLMetadataFetchFailed
	}
	if len(picture) > outsideImageMaxBytes {
		return nil, "", errURLMetadataResponseTooLarge
	}
	kind := http.DetectContentType(picture)
	if !strings.HasPrefix(kind, "image/") || strings.HasPrefix(kind, "image/svg") {
		return nil, "", refuse(errURLMetadataFetchFailed, "the address holds no picture")
	}
	return picture, kind, nil
}
