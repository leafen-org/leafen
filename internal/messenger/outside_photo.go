package messenger

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The photo people of other organizations are shown, as Slack's "외부
// 사람들에게 표시되는 프로필 사진": another than one's own people see, put on
// and taken off by the photo's methods with outside=true; without one, they
// are shown the photo itself. A server a conversation is shared with is told
// which it is with the profile (takeProfile), fetches it from the address
// photos are served at, as no one can guess it, and keeps a copy of its own,
// drawn anew from the picture it holds.

func (w *web) setPhoto(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if !flag(call, "outside") {
		return w.putPhoto(ctx, me, me.user, call)
	}
	key, err := w.keepPhoto(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.changeOutsidePhoto(ctx, me, key)
}

func (w *web) deletePhoto(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if flag(call, "outside") {
		return w.changeOutsidePhoto(ctx, me, "")
	}
	return w.changePhoto(ctx, me, me.user, "")
}

// changeOutsidePhoto puts a stored photo on the caller's profile as the one
// for other organizations ("" none), lets the one it replaces go and tells
// the workspace.
func (w *web) changeOutsidePhoto(ctx context.Context, me caller, key string) (slackapi.Result, error) {
	var old string
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		old, err = writer.SetOutsidePhoto(me.user.PK, me.workspace.Org, key, w.now())
		return err
	})
	if err != nil {
		w.dropPhoto(ctx, me.data, key)
		return nil, err
	}
	w.dropPhoto(ctx, me.data, old)
	person, err := w.personChanged(ctx, me, me.user.PK, profileChanged)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"profile": map[string]any{"outside_image_512": photoURL(store.Profile{PhotoKey: person.Profile.OutsidePhotoKey})}}, nil
}

// photoShownOutside names the photo of a profile other organizations are
// shown, as photos are served, "" for none.
func photoShownOutside(profile store.Profile) string {
	key := profile.OutsidePhotoKey
	if key == "" {
		key = profile.PhotoKey
	}
	_, name, _ := strings.Cut(key, "/")
	return name
}

var photoName = regexp.MustCompile(`^[0-9a-zA-Z]{32}$`)

// keepTheirPhoto keeps here the photo another server shows of one of its
// people, by the name it has there ("" for none). One told of before is here
// already; a server that tells of none, as older ones, changes nothing.
func (w *web) keepTheirPhoto(ctx context.Context, me caller, person store.Person, address string, told any) {
	name, ok := told.(string)
	if !ok || name != "" && !photoName.MatchString(name) {
		return
	}
	org := me.workspace.Org
	if from, err := me.data.PhotoFrom(ctx, person.PK, org); err != nil || from == name {
		return
	}
	key := ""
	if name != "" {
		photo, err := w.theirPhoto(ctx, me.data, address, name)
		if err != nil {
			return
		}
		if key, err = w.putInArea(ctx, photo); err != nil {
			return
		}
	}
	var old string
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if old, err = writer.SetPhoto(person.PK, org, key, w.now()); err != nil {
			return err
		}
		return writer.SetPhotoFrom(person.PK, org, name)
	}); err != nil {
		w.dropPhoto(ctx, me.data, key)
		return
	}
	w.dropPhoto(ctx, me.data, old)
	_, _ = w.personChanged(ctx, me, person.PK, profileChanged)
}

// theirPhoto fetches a photo from the server that serves it, read as any
// picture someone uploads is: within its size, and kept as the square drawn
// from it, never the bytes that came. The address is the messenger's own
// there, its path in it.
func (w *web) theirPhoto(ctx context.Context, data *store.Store, address, name string) ([]byte, error) {
	asking, cancel := context.WithTimeout(ctx, lookupWait)
	defer cancel()
	request, err := http.NewRequestWithContext(asking, http.MethodGet, strings.TrimRight(address, "/")+"/photos/"+name, nil)
	if err != nil {
		return nil, err
	}
	response, err := w.clientFor(asking, data, address).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > photoMost {
		return nil, slackapi.Refuse("bad_image")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, photoMost))
	if err != nil {
		return nil, err
	}
	picture, _, err := decodeWithin(raw)
	if err != nil {
		return nil, err
	}
	bounds := picture.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	return squareOf(picture, bounds.Min.X+(bounds.Dx()-side)/2, bounds.Min.Y+(bounds.Dy()-side)/2, side)
}
