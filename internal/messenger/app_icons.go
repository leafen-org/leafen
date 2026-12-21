package messenger

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"

	"golang.org/x/image/draw"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// apps.icon.set, as Slack's: the app's owner, or the app managing it, gives
// a square-ish picture (512 to 2000 pixels a side) as a file or a public
// address; it becomes the picture of the app's bots, and of those installed
// later (step 60 keeps it with the app).
func (w *web) appsIconSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	raw, err := w.iconGiven(ctx, call)
	if err != nil {
		return nil, err
	}
	picture, _, err := decodeWithin(raw)
	if err != nil {
		return nil, slackapi.Refuse("error_bad_format")
	}
	bounds := picture.Bounds()
	if bounds.Dx() < 512 || bounds.Dy() < 512 || bounds.Dx() > 2000 || bounds.Dy() > 2000 {
		return nil, slackapi.Refuse("invalid_icon_size")
	}
	side := min(bounds.Dx(), bounds.Dy())
	x, y := bounds.Min.X+(bounds.Dx()-side)/2, bounds.Min.Y+(bounds.Dy()-side)/2
	out := image.NewRGBA(image.Rect(0, 0, photoSide, photoSide))
	draw.CatmullRom.Scale(out, out.Bounds(), picture, image.Rect(x, y, x+side, y+side), draw.Src, nil)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, out); err != nil {
		return nil, err
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	stored, err := area.Put(ctx, bytes.NewReader(encoded.Bytes()), int64(encoded.Len()))
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAppIcon(app.ID, stored.Key) }); err != nil {
		return nil, err
	}
	installations, err := me.data.Installations(ctx, app.Org, app.ID)
	if err != nil {
		return nil, err
	}
	for _, one := range installations {
		if one.BotUser != 0 {
			if _, err := w.changePhoto(ctx, me, store.User{PK: one.BotUser}, stored.Key); err != nil {
				return nil, err
			}
		}
	}
	return slackapi.Result{}, w.appsChanged(ctx, me)
}

// iconGiven is the picture a call gives: its file, or what its public
// address answers — one of them, as Slack's.
func (w *web) iconGiven(ctx context.Context, call *slackapi.Call) ([]byte, error) {
	var files int
	if form := call.Request.MultipartForm; form != nil {
		files = len(form.File["file"])
	}
	address := arg(call, "url")
	switch {
	case files == 0 && address == "":
		return nil, slackapi.Refuse("missing_arguments")
	case files > 0 && address != "":
		return nil, slackapi.Refuse("invalid_parameters")
	case files > 0:
		header := call.Request.MultipartForm.File["file"][0]
		if header.Size > photoMost {
			return nil, slackapi.Refuse("invalid_icon_size")
		}
		file, err := header.Open()
		if err != nil {
			return nil, slackapi.Refuse("unable_to_open_file")
		}
		defer file.Close()
		return io.ReadAll(io.LimitReader(file, photoMost))
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" || parsed.Host == "" {
		return nil, slackapi.Refuse("icon_not_accessible")
	}
	fetch, cancel := context.WithTimeout(ctx, appWait)
	defer cancel()
	request, err := http.NewRequestWithContext(fetch, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, slackapi.Refuse("icon_not_accessible")
	}
	response, err := w.appClient.Do(request)
	if err != nil {
		return nil, slackapi.Refuse("icon_not_accessible")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, slackapi.Refuse("icon_not_accessible")
	}
	return io.ReadAll(io.LimitReader(response.Body, photoMost))
}
