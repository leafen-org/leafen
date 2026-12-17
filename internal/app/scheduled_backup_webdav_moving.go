package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

// How long a request to a backup place may take — a WebDAV server's, or an
// S3 storage's (scheduled_backup_s3_moving.go): as long as it moves. A whole
// request held to ten minutes gave up a file that takes longer on the line
// there is, and each try again ended the same, so a large file never got to
// the place, nor came back from it in a restore. A request now ends once none
// of its body, nor of its answer, has moved for webdavBackupStill — the
// server may take its time over a file it has whole before it answers.

var webdavBackupStill = 10 * time.Minute

// backupPlaceStalled is a place given up since nothing it was asked moved for
// this long: a request to it, or what a folder of the server's own was asked
// (scheduled_backup_place_silent.go).
type backupPlaceStalled struct{ still time.Duration }

func (stalled backupPlaceStalled) Error() string {
	return "the backup location took and sent nothing for " + stalled.still.String()
}

// Timeout and Temporary make it the timeout it is to whoever asks an error
// of the network.
func (backupPlaceStalled) Timeout() bool   { return true }
func (backupPlaceStalled) Temporary() bool { return true }

// backupRequestMoving is one request's watch: moved says something of it did.
type backupRequestMoving struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	still  time.Duration
	timer  *time.Timer
	ended  atomic.Bool
}

func watchBackupRequest(ctx context.Context, still time.Duration) *backupRequestMoving {
	moving := &backupRequestMoving{still: still}
	moving.ctx, moving.cancel = context.WithCancelCause(ctx)
	moving.timer = time.AfterFunc(still, func() { moving.cancel(backupPlaceStalled{still}) })
	return moving
}

func (moving *backupRequestMoving) moved() {
	if !moving.ended.Load() {
		moving.timer.Reset(moving.still)
	}
}

func (moving *backupRequestMoving) end() {
	moving.ended.Store(true)
	moving.timer.Stop()
	moving.cancel(nil)
}

// err says what ended a request: the watch where it did, or the place given
// up before it was asked this, in place of the end that made.
func (moving *backupRequestMoving) err(err error) error {
	stalled, ok := context.Cause(moving.ctx).(backupPlaceStalled)
	var address *url.Error
	switch {
	case !ok:
		return err
	case errors.As(err, &address):
		return &url.Error{Op: address.Op, URL: address.URL, Err: stalled}
	}
	return stalled
}

// do sends a request under the watch, its answer's body read under it too.
func (moving *backupRequestMoving) do(send func(*http.Request) (*http.Response, error), request *http.Request) (*http.Response, error) {
	request = request.WithContext(moving.ctx)
	if request.Body != nil && request.Body != http.NoBody {
		request.Body = backupRequestSending{request.Body, moving}
		// Sent again from its start, on another connection, it is watched too.
		if again := request.GetBody; again != nil {
			request.GetBody = func() (io.ReadCloser, error) {
				body, err := again()
				if err != nil {
					return nil, err
				}
				return backupRequestSending{body, moving}, nil
			}
		}
	}
	response, err := send(request)
	if err != nil {
		err = moving.err(err)
		moving.end()
		return nil, err
	}
	moving.moved()
	response.Body = backupRequestAnswer{response.Body, moving}
	return response, nil
}

// backupRequestSending is a request's body as it goes.
type backupRequestSending struct {
	io.ReadCloser
	moving *backupRequestMoving
}

func (body backupRequestSending) Read(buffer []byte) (int, error) {
	read, err := body.ReadCloser.Read(buffer)
	body.moving.moved()
	return read, err
}

// backupRequestAnswer is an answer's body as it comes.
type backupRequestAnswer struct {
	io.ReadCloser
	moving *backupRequestMoving
}

func (body backupRequestAnswer) Read(buffer []byte) (int, error) {
	read, err := body.ReadCloser.Read(buffer)
	body.moving.moved()
	if err != nil && err != io.EOF {
		err = body.moving.err(err)
	}
	return read, err
}

func (body backupRequestAnswer) Close() error {
	err := body.ReadCloser.Close()
	body.moving.end()
	return err
}
