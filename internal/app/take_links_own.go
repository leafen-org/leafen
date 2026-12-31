package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/outbound"
)

// openOwnShare opens a link of this server's own as another Leafen would, with
// nothing asked over the network: what it says of its file, and the file — the
// one the link names by what it hashes to, where it names one.
func openOwnShare(ctx context.Context, app core.App, link outbound.LeafenLink) (bringin.About, *outbound.Taken, error) {
	held, err := loadTakeLinkByToken(app, link.Token)
	if err != nil {
		return bringin.About{}, nil, ownShareSays(err)
	}
	now := time.Now()
	gift, err := takeLinkGiftOf(ctx, app, held, takeAsk{since: takeAskedSince(link.Asked, now), sha256: link.SHA256, shown: link.SHA256 != ""})
	if err != nil {
		return bringin.About{}, nil, ownShareSays(err)
	}
	file, err := openTakeLinkFile(app, gift)
	if errors.Is(err, os.ErrNotExist) {
		return bringin.About{}, nil, ownShareSays(errors.Join(errTakeLinkGone, loseTakeLinkFile(app, gift.Link)))
	}
	if err != nil {
		return bringin.About{}, nil, err
	}
	return gift.About, &outbound.Taken{Body: file, Size: gift.Bytes, Tag: gift.tag()}, nil
}

// ownShareSays is a link's no as another Leafen is told it; an error that isn't one stays as it is.
func ownShareSays(err error) error {
	var later takeLinkLater
	switch {
	case errors.As(err, &later):
		return errors.Join(err, &outbound.LeafenSaid{Status: http.StatusServiceUnavailable, Code: errorCodeTakeLinkPacking,
			After: takeLinkAskAgain * time.Second, Asked: later.asked.UnixMilli()})
	case errors.Is(err, errTakeLinkChanged):
		return errors.Join(err, &outbound.LeafenSaid{Status: http.StatusPreconditionFailed, Code: errorCodeTakeLinkChanged})
	case errors.Is(err, errTakeLinkGone):
		return errors.Join(err, &outbound.LeafenSaid{Status: http.StatusNotFound, Code: errorCodeTakeLinkOff})
	}
	return err
}
