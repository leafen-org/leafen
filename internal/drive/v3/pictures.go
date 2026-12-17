package v3

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // the kinds a theme's picture may be
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"leafen.org/leafen/internal/servedfiles"
)

// A shared drive's own theme: a picture cut from an image the drive keeps,
// as Google's backgroundImageFile — a band across it, 80 wide to 9 high, by
// where it starts and how wide it is of the image, the middle of the whole
// width when it isn't said. It is cut once and kept with the drive, so the
// image may change or go after.

// pictureInput is backgroundImageFile: the image, and the band's place in it
// by the image's own size.
type pictureInput struct {
	ID string   `json:"id"`
	X  *float64 `json:"xCoordinate"`
	Y  *float64 `json:"yCoordinate"`
	W  *float64 `json:"width"`
}

// themePicture is the picture cut, and the colour most like it, which the
// drive's icon takes.
type themePicture struct {
	bytes []byte
	color string
}

// The picture's size, as small as Google lets an image's band be, and how
// large an image is read for one.
const (
	pictureWidth   = 1280
	pictureHeight  = 144
	pictureMost    = 64 << 20
	picturePixels  = 64_000_000
	pictureQuality = 88
)

func picturePath(mark string) string { return Root + "pictures/" + mark }

// cutPicture cuts a theme's picture from an image the person may open.
func (api *API) cutPicture(ctx context.Context, person member, wanted pictureInput) (*themePicture, error) {
	db := api.store.DB()
	item, role, err := api.find(ctx, db, person, wanted.ID, "reader")
	if err != nil {
		return nil, err
	}
	if !mayTakeContent(item, role) {
		return nil, errInsufficient
	}
	tooSmall := invalid(fmt.Sprintf("The image is smaller than %dx%d pixels.", pictureWidth, pictureHeight))
	notImage := invalid("The file isn't an image a theme can be made from: a PNG, JPEG, GIF or WebP.")
	if !strings.HasPrefix(item.MimeType, "image/") || !item.HeadRevision.Valid {
		return nil, notImage
	}
	if item.Size.Int64 > pictureMost {
		return nil, invalid("The image is too large.")
	}
	var key string
	if err := db.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&key); err != nil {
		return nil, err
	}
	source, err := api.openContent(ctx, key)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	size, _, err := image.DecodeConfig(source)
	if err != nil {
		return nil, notImage
	}
	if size.Width < pictureWidth || size.Height < pictureHeight {
		return nil, tooSmall
	}
	if size.Width*size.Height > picturePixels {
		return nil, invalid("The image is too large.")
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	whole, _, err := image.Decode(source)
	if err != nil {
		return nil, notImage
	}
	bounds := whole.Bounds()
	width := float64(bounds.Dx())
	if wanted.W != nil {
		width *= *wanted.W
	}
	// A short image's band is as wide as its height lets it be.
	width = min(width, float64(bounds.Dy())*pictureWidth/pictureHeight)
	height := width * pictureHeight / pictureWidth
	x, y := (float64(bounds.Dx())-width)/2, (float64(bounds.Dy())-height)/2
	if wanted.X != nil {
		x = *wanted.X * float64(bounds.Dx())
	}
	if wanted.Y != nil {
		y = *wanted.Y * float64(bounds.Dy())
	}
	if width < pictureWidth-0.5 {
		return nil, tooSmall
	}
	if x < 0 || y < 0 || x+width > float64(bounds.Dx())+0.5 || y+height > float64(bounds.Dy())+0.5 {
		return nil, invalid("The background image's place is outside the image.")
	}
	band := image.Rect(int(x), int(y), int(x+width), int(y+height)).Add(bounds.Min)
	out := image.NewRGBA(image.Rect(0, 0, pictureWidth, pictureHeight))
	draw.CatmullRom.Scale(out, out.Bounds(), whole, band, draw.Src, nil)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, out, &jpeg.Options{Quality: pictureQuality}); err != nil {
		return nil, err
	}
	return &themePicture{bytes: encoded.Bytes(), color: averageColor(out)}, nil
}

// averageColor is a picture's colour on the whole, as colorRgb writes one.
func averageColor(picture *image.RGBA) string {
	var sum [3]int
	for at := 0; at+3 < len(picture.Pix); at += 4 {
		for channel := range sum {
			sum[channel] += int(picture.Pix[at+channel])
		}
	}
	count := len(picture.Pix) / 4
	return fmt.Sprintf("#%02x%02x%02x", sum[0]/count, sum[1]/count, sum[2]/count)
}

// keepPicture keeps a drive's new picture, or lets its picture go as it
// takes a theme of the gallery or a colour.
func keepPicture(ctx context.Context, q querier, driveID string, picture *themePicture, other bool) error {
	if picture != nil {
		_, err := q.ExecContext(ctx, `INSERT INTO drive_pictures (drive_id, mark, mime_type, bytes) VALUES (?, ?, 'image/jpeg', ?)
			ON CONFLICT (drive_id) DO UPDATE SET mark = excluded.mark, mime_type = excluded.mime_type, bytes = excluded.bytes`, driveID, NewID(), picture.bytes)
		return err
	}
	if other {
		_, err := q.ExecContext(ctx, `DELETE FROM drive_pictures WHERE drive_id = ?`, driveID)
		return err
	}
	return nil
}

// servePicture answers a theme's picture at its address, which is new for
// each picture and told only with the drive: an image tag, which can't sign
// its request, shows it, as a person's photo is shown.
func (api *API) servePicture(response http.ResponseWriter, request *http.Request) {
	var kind string
	var picture []byte
	err := api.store.DB().QueryRowContext(request.Context(), `SELECT mime_type, bytes FROM drive_pictures WHERE mark = ?`, request.PathValue("mark")).Scan(&kind, &picture)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Not Found")
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	response.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: "theme.jpg", Type: kind}, false, bytes.NewReader(picture)); err != nil {
		writeBackendError(response)
	}
}

// begins is the drive's file as a change of several statements starts on it.
type begins interface {
	BeginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error)
}

// inTransaction runs a change in one transaction of the drive's file.
func inTransaction(ctx context.Context, db begins, change func(querier) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}
