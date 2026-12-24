package v3

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"leafen.org/leafen/internal/drive/thumbs"
	"leafen.org/leafen/internal/pdfpages"
	"leafen.org/leafen/internal/servedfiles"
)

// The small pictures of files, as the Drive API's files resource gives them:
// hasThumbnail, thumbnailLink and thumbnailVersion. The drive draws a picture
// file's and a PDF's first page itself, the first time someone asks for it, and
// keeps it for every version and copy with the same content. Of any other kind
// — an office file, a film — it shows the one given with the file
// (contentHints.thumbnail), which the API takes for a file that can't be drawn;
// new content leaves it behind. Whoever may see a file sees its picture, one
// who may not take its content too, as its preview (seen.go) — so a content a
// password keeps shut has none (kept_shut.go).

// ThumbnailPath is where the small pictures answer, under the drive's path.
const ThumbnailPath = "/drive/thumbnail/"

const (
	// thumbnailLife is how long a link lasts at least; links made within a
	// turn of it are the same, so a browser keeps the pictures it has.
	thumbnailLife = 12 * time.Hour
	// thumbnailWait is how long a picture is waited for while others are
	// being drawn.
	thumbnailWait = 20 * time.Second
	// givenMost is the largest picture given with a file, the Drive API's 2 MB.
	givenMost = 2 << 20
)

// drawingThumbnails draws a content's picture once however many ask.
var drawingThumbnails singleflight.Group

// thumbnail is what the files row says of an item's picture: whether one
// was made or given (made above 0), none can be drawn (below 0), or none was
// tried (not Valid).
type thumbnail struct {
	made          sql.NullInt64
	width, height sql.NullInt64
}

// thumbnailSelect reads thumbnail's columns for files f: the one given for
// the item before the content's own.
const thumbnailSelect = `
	(SELECT CASE WHEN t.key IS NULL THEN -1 ELSE t.made END FROM revisions r JOIN thumbnails t ON t.blob = r.blob AND t.file_id IN ('', f.id)
		WHERE r.id = f.head_revision_id ORDER BY t.file_id DESC LIMIT 1),
	(SELECT t.width FROM revisions r JOIN thumbnails t ON t.blob = r.blob AND t.file_id = '' WHERE r.id = f.head_revision_id AND t.width > 0),
	(SELECT t.height FROM revisions r JOIN thumbnails t ON t.blob = r.blob AND t.file_id = '' WHERE r.id = f.head_revision_id AND t.height > 0)`

// hasThumbnail says whether a list shows the item's picture: one is kept, or
// the drive can draw it when asked.
func (item *file) hasThumbnail() bool {
	if item.Thumbnail.made.Valid {
		return item.Thumbnail.made.Int64 > 0
	}
	size := item.Size.Int64
	return item.HeadRevision.Valid && size > 0 && (thumbs.Draws(item.MimeType) && size <= thumbs.MostBytes || isPDF(item.MimeType) && size <= pdfpages.BytesMost)
}

func isPDF(mimeType string) bool {
	base, _, _ := strings.Cut(mimeType, ";")
	return base == "application/pdf"
}

// thumbnailShown is what an item's resource says of its picture, for
// someone who may see it: whether it has one and where it is shown from, and
// the picture's size where the drive knows it.
type thumbnailShown struct {
	has           bool
	version, link string
	size          *imageMediaMetadataWire
}

func (item *file) thumbnailShown(person member, role string) thumbnailShown {
	shown := thumbnailShown{version: "0"}
	if item.Thumbnail.width.Valid && item.Thumbnail.height.Valid {
		width, height := float64(item.Thumbnail.width.Int64), float64(item.Thumbnail.height.Int64)
		shown.size = &imageMediaMetadataWire{Width: &width, Height: &height}
	}
	if !item.hasThumbnail() || !atLeast(role, "reader") {
		return shown
	}
	version := max(item.Thumbnail.made.Int64, 1)
	shown.has, shown.version = true, strconv.FormatInt(version, 10)
	shown.link = person.origin + thumbnailLink(person, item, version, time.Now())
	return shown
}

// thumbnailLink is the address an item's picture is shown from: the
// person's for the content the item has, so a new version's is another.
func thumbnailLink(person member, item *file, version int64, now time.Time) string {
	userID := person.UserID
	life := int64(thumbnailLife / time.Second)
	until := strconv.FormatInt((now.Unix()/life+2)*life, 10)
	mark := item.SHA256.String
	if len(mark) > 12 {
		mark = mark[:12]
	}
	mark += "-" + strconv.FormatInt(version, 36)
	// Given to a screen that shows apps' files, it is asked again by that door.
	if person.apps != nil && !person.apps.told {
		mark += appsMark
	}
	return ThumbnailPath + strings.Join([]string{userID, item.ID, mark, until, thumbnailSignature(userID, item.ID, mark, until)}, ".")
}

func thumbnailSignature(userID, fileID, mark, until string) string {
	mac := hmac.New(sha256.New, contentKey)
	fmt.Fprintf(mac, "thumbnail|%s|%s|%s|%s", userID, fileID, mark, until)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// thumbnailByKey answers a picture's address, drawing the picture where it
// wasn't yet. It is the person's: each request asks again whether they may
// still see the file.
func (api *API) thumbnailByKey(response http.ResponseWriter, request *http.Request) {
	fields := strings.Split(request.PathValue("key"), ".")
	if len(fields) != 5 || !hmac.Equal([]byte(thumbnailSignature(fields[0], fields[1], fields[2], fields[3])), []byte(fields[4])) {
		http.NotFound(response, request)
		return
	}
	if until, err := strconv.ParseInt(fields[3], 10, 64); err != nil || time.Now().Unix() > until {
		writeError(response, http.StatusForbidden, "forbidden", "This address has lapsed; read the file again.")
		return
	}
	_, door := doorBy(fields[2])
	item, role, ok := api.addressed(response, request, fields[0], fields[1], door)
	if !ok {
		return
	}
	if !item.hasThumbnail() || !atLeast(role, "reader") {
		http.NotFound(response, request)
		return
	}
	key, err := api.thumbnailKey(request.Context(), item)
	if err != nil {
		noteFailure(err)
		writeError(response, http.StatusServiceUnavailable, "backendError", "Backend Error")
		return
	}
	if key == "" {
		http.NotFound(response, request)
		return
	}
	picture, err := api.files.Open(request.Context(), key)
	if err != nil {
		noteFailure(err)
		writeError(response, http.StatusServiceUnavailable, "backendError", "Backend Error")
		return
	}
	defer picture.Close()
	response.Header().Set("Cache-Control", "private, max-age=43200, immutable")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: "thumbnail.jpg", Type: "image/jpeg"}, false, picture); err != nil {
		writeBackendError(response, err)
	}
}

// thumbnailKey is where the item's picture is kept, drawn now when it wasn't
// yet; "" where none can be drawn.
func (api *API) thumbnailKey(ctx context.Context, item *file) (string, error) {
	var blob string
	var key sql.NullString
	var tried bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT r.blob, t.key, t.blob IS NOT NULL FROM revisions r
		LEFT JOIN thumbnails t ON t.blob = r.blob AND t.file_id IN ('', ?) WHERE r.id = ? ORDER BY t.file_id DESC LIMIT 1`,
		item.ID, item.HeadRevision.String).Scan(&blob, &key, &tried)
	if err != nil || tried {
		return key.String, err
	}
	if api.files == nil {
		return "", errors.New("drive: no stored files")
	}
	// Drawn for whoever asked first, and kept even if they leave meanwhile.
	drawn, err, _ := drawingThumbnails.Do(blob, func() (any, error) {
		waiting, stop := context.WithTimeout(context.WithoutCancel(ctx), thumbnailWait)
		defer stop()
		return api.drawThumbnail(waiting, blob, item.MimeType, item.Size.Int64)
	})
	if err != nil {
		return "", err
	}
	return drawn.(string), nil
}

// drawThumbnail draws and keeps a content's picture, or that none can be.
func (api *API) drawThumbnail(ctx context.Context, blob, mimeType string, size int64) (string, error) {
	draw := api.drawPicture
	if isPDF(mimeType) {
		draw = api.drawFirstPage
	}
	picture, err := draw(ctx, blob, size)
	if err != nil && !errors.Is(err, thumbs.ErrNone) {
		return "", err
	}
	var key any
	if err == nil {
		put, err := api.files.Put(ctx, bytes.NewReader(picture.JPEG), int64(len(picture.JPEG)))
		if err != nil {
			return "", err
		}
		key = put.Key
	}
	if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO thumbnails (blob, file_id, key, width, height, made) VALUES (?, '', ?, ?, ?, ?)
		ON CONFLICT (blob, file_id) DO NOTHING`, blob, key, picture.Width, picture.Height, time.Now().UnixMilli()); err != nil {
		if key != nil {
			_ = api.files.Delete(context.WithoutCancel(ctx), key.(string))
		}
		return "", err
	}
	if key == nil {
		return "", nil
	}
	return key.(string), nil
}

func (api *API) drawPicture(ctx context.Context, blob string, size int64) (thumbs.Picture, error) {
	source, err := api.openContent(ctx, blob)
	if err != nil {
		return thumbs.Picture{}, err
	}
	defer source.Close()
	return thumbs.Draw(ctx, source, size)
}

// drawFirstPage draws a PDF's, twice as wide as it is kept, to be shrunk as a
// picture is; one with a password or one that can't be read has none.
func (api *API) drawFirstPage(ctx context.Context, blob string, _ int64) (thumbs.Picture, error) {
	page, err := pdfpages.Draw(ctx, api.pdfAt(blob), 0, 2*thumbs.CoverWidth)
	if errors.Is(err, pdfpages.ErrProtected) || errors.Is(err, pdfpages.ErrUnreadable) {
		return thumbs.Picture{}, thumbs.ErrNone
	}
	if err != nil {
		return thumbs.Picture{}, err
	}
	picture, err := thumbs.Draw(ctx, bytes.NewReader(page), int64(len(page)))
	return thumbs.Picture{JPEG: picture.JPEG}, err
}

// takeThumbnail draws the small picture of the one a client gave with a
// file and puts it in the stored files, before the write that keeps it: what
// came is drawn anew, so nothing of the client's bytes is served. No hint is
// no key, and neither is one of a content a password keeps shut (keptShut):
// body is the content it comes with, nil for what the file named id holds.
func (api *API) takeThumbnail(ctx context.Context, wanted *metadata, id string, body *content) error {
	if wanted.ContentHints == nil || wanted.ContentHints.Thumbnail == nil || wanted.ContentHints.Thumbnail.Image == "" || api.files == nil {
		return nil
	}
	text := strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(wanted.ContentHints.Thumbnail.Image), "=")
	given, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(given) > givenMost {
		return invalid("contentHints.thumbnail.image must be a picture of at most 2 MB in URL-safe base64.")
	}
	waiting, stop := context.WithTimeout(ctx, thumbnailWait)
	defer stop()
	if body == nil {
		body = &content{}
		err := api.store.DB().QueryRowContext(ctx, `SELECT r.blob FROM files f JOIN revisions r ON r.id = f.head_revision_id WHERE f.id = ?`, id).Scan(&body.key)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	// One whose content can't be read now isn't taken either: a picture is
	// only a hint, and is given again.
	if shut, err := api.keptShut(waiting, body); err != nil || shut {
		return ctx.Err()
	}
	picture, err := thumbs.Draw(waiting, bytes.NewReader(given), int64(len(given)))
	if errors.Is(err, thumbs.ErrNone) {
		return invalid("contentHints.thumbnail.image isn't a picture the drive can read.")
	}
	if err != nil {
		return err
	}
	put, err := api.files.Put(ctx, bytes.NewReader(picture.JPEG), int64(len(picture.JPEG)))
	if err != nil {
		return err
	}
	wanted.thumbnail = givenThumbnail{key: put.Key, of: body}
	return nil
}

// givenThumbnail is where a picture given with a file was put, and the
// content it was looked at for; none has no key.
type givenThumbnail struct {
	key string
	of  *content
}

// keepThumbnail keeps the picture given for an item's content as it now is
// (takeThumbnail), in the transaction that writes the item: not where the
// item has another content by then. One the drive draws itself keeps its own.
func keepThumbnail(ctx context.Context, q querier, fileID string, given givenThumbnail) error {
	if given.key == "" {
		return nil
	}
	var blob, mimeType string
	err := q.QueryRowContext(ctx, `SELECT r.blob, f.mime_type FROM files f JOIN revisions r ON r.id = f.head_revision_id WHERE f.id = ?`, fileID).
		Scan(&blob, &mimeType)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (thumbs.Draws(mimeType) || blob != given.of.key) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO thumbnails (blob, file_id, key, made) VALUES (?, ?, ?, ?)
		ON CONFLICT (blob, file_id) DO UPDATE SET key = excluded.key, made = max(excluded.made, made + 1)`,
		blob, fileID, given.key, time.Now().UnixMilli())
	return err
}

// copyThumbnail gives a copy the picture its original was given.
func copyThumbnail(ctx context.Context, q querier, from, to string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO thumbnails (blob, file_id, key, made)
		SELECT t.blob, ?, t.key, t.made FROM files f JOIN revisions r ON r.id = f.head_revision_id
		JOIN thumbnails t ON t.blob = r.blob AND t.file_id = f.id WHERE f.id = ? ON CONFLICT DO NOTHING`, to, from)
	return err
}

// forgetThumbnails lets go of the pictures of contents no version holds any
// more, and of those given for items that are gone, a day after they were
// made; their bytes go with the stored files' clean-up. It goes round them
// as forgetContents goes round the contents.
func (api *API) forgetThumbnails(ctx context.Context, now time.Time) error {
	return api.walk(ctx, "thumbnails", "blob", now.Add(-24*time.Hour).UTC().Format(timeLayout),
		`(NOT EXISTS (SELECT 1 FROM revisions r WHERE r.blob = thumbnails.blob) AND NOT EXISTS (SELECT 1 FROM purged_revisions r WHERE r.blob = thumbnails.blob)
		OR file_id <> '' AND NOT EXISTS (SELECT 1 FROM files f WHERE f.id = thumbnails.file_id) AND NOT EXISTS (SELECT 1 FROM purged_files f WHERE f.id = thumbnails.file_id))`)
}
