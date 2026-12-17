package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A link's preview for a service beside the documents — the card under a
// messenger message with a link in it — is read as the documents read a link
// for its card (url_metadata*.go): public http and https addresses only,
// checked again at each connection and each redirect, with the same limits
// on redirects, header and body sizes and each step's time, and the person's
// reads counted with their reads on the documents' pages, a few at once
// (outbound_fetch_gate.go). Its icon and picture are addresses on this
// server, through the outside picture route (outside_image_route.go), so the
// browser of whoever sees the card never goes to the other site itself.

// LinkPreview is what the server read of a public page for its preview: the
// address it ended at after its redirects, its title, description and
// site's name, and its site's icon and its own picture as addresses on this
// server — a path from the server's root, which a screen the server doesn't
// serve, or an answer that gives a client an address, joins to the server's
// own address — "" for none. Title is never "" (the address's host name
// stands in for a page with none); Description is the page's description,
// else its first paragraph.
type LinkPreview struct {
	URL, Title, Description, SiteName, IconURL, ImageURL string
}

var (
	// ErrLinkPreviewRefused is a link that is no public http or https
	// address — another scheme, a private, loopback or link-local host, a
	// name and password in it, too long — or one that led to such an
	// address: reading it again won't change that.
	ErrLinkPreviewRefused = errors.New("leafen: the link is no public http or https address")
	// ErrLinkPreviewBusy is a read that found the person's reads, or the
	// server's, full for a while: a later try may go.
	ErrLinkPreviewBusy = errors.New("leafen: too many links are being read at once")
	// errLinkPreviewNotServing is a read before the server serves, or once
	// it stopped.
	errLinkPreviewNotServing = errors.New("leafen: the server isn't serving")
)

// linkPreviewReads is the serving server's way of reading a link, which
// ReadLinkPreview uses: a service is mounted before the server is made, and
// reads only once it serves.
type linkPreviewReads struct {
	app      core.App
	metadata *urlMetadataService
}

var servingLinkPreviews atomic.Pointer[linkPreviewReads]

// serveLinkPreviews hands ReadLinkPreview the serving server's way of reading
// a link, as the documents' link reads are registered.
func serveLinkPreviews(app core.App, metadata *urlMetadataService) {
	servingLinkPreviews.Store(&linkPreviewReads{app: app, metadata: metadata})
}

// ReadLinkPreview reads a public page's preview for a person, by their
// account's ID: for a service's own work, done with no request — such as a
// posted message's links, read after it goes. While the person has as many
// reads in flight as they may, it waits a while for one to end, then answers
// ErrLinkPreviewBusy; a link no public address is ErrLinkPreviewRefused at
// once; any other error is a read that failed (the page didn't answer in
// time, said nothing is there, was too large), or ctx's own when it ended.
// Before the server serves, and once it stopped, it reads nothing.
func ReadLinkPreview(ctx context.Context, userID, link string) (LinkPreview, error) {
	reads := servingLinkPreviews.Load()
	if reads == nil {
		return LinkPreview{}, errLinkPreviewNotServing
	}
	if userID == "" {
		return LinkPreview{}, errors.New("leafen: a link's preview is read for a person, and none was named")
	}
	if _, err := normalizeURLMetadataURL(link); err != nil {
		return LinkPreview{}, linkPreviewError(err)
	}
	release, held := outboundFetches.hold(ctx, userID, outboundFetchQueueWait)
	if !held {
		if err := ctx.Err(); err != nil {
			return LinkPreview{}, err
		}
		return LinkPreview{}, ErrLinkPreviewBusy
	}
	defer release()
	metadata, err := reads.metadata.Fetch(ctx, link)
	if err != nil {
		return LinkPreview{}, linkPreviewError(err)
	}
	return LinkPreview{
		URL: metadata.URL, Title: metadata.Title, Description: metadata.Description, SiteName: metadata.SiteName,
		IconURL:  outsidePictureAddress(reads.app, metadata.IconURL),
		ImageURL: outsidePictureAddress(reads.app, metadata.ImageURL),
	}, nil
}

// linkPreviewError tells a link that is no public address from a read that
// failed.
func linkPreviewError(err error) error {
	if errors.Is(err, errURLMetadataInvalidURL) || errors.Is(err, errURLMetadataUnsafeDestination) {
		return fmt.Errorf("%w: %w", ErrLinkPreviewRefused, err)
	}
	return err
}

// outsidePictureAddress is the address on this server that shows a picture
// on another site (outside_image_route.go), signed so that it reaches that
// picture alone; "" for no picture, or when the server's key can't be read.
func outsidePictureAddress(app core.App, picture string) string {
	if picture == "" {
		return ""
	}
	signature, err := outsidePictureSignature(app, picture)
	// The key unread, the card goes without its picture, not without itself.
	if err != nil {
		return ""
	}
	return apiRoot + outsideImageSignedPath + "?" + url.Values{"url": {picture}, "t": {signature}}.Encode()
}

// outsidePictureSignature signs a picture's address with the server's key.
func outsidePictureSignature(app core.App, picture string) (string, error) {
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("leafen-outside-picture\n" + picture))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18]), nil
}
