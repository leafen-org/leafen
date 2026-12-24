package app

import (
	"errors"
	"net/http"
	"strings"
	"time"
)

// PocketBase's S3 client sends its requests with Go's shared client and gives
// them no time, so a storage that takes a request and answers nothing — a
// bucket's server whose disk hangs, or the proxy before it — was waited for
// without end, and the backup asked for after it never began. Those requests
// go under the watch a WebDAV server's do (scheduled_backup_webdav_moving.go),
// told from any other the shared client sends by how S3 signs them, and their
// answers are read no further than an answer goes (scheduled_backup_s3_answers.go);
// the rest go as they did.

// s3UploadLetGoStill is how long the request that lets go of an upload given
// up may stand still. The client sends it after the upload it was for, under
// no context that ends, so a place that answered the upload nothing isn't
// waited for a second time; parts it doesn't hear of go by the bucket's own
// rule for uploads never finished.
const s3UploadLetGoStill = 10 * time.Second

const s3SignedBy = "AWS4-HMAC-SHA256 "

// errS3UploadNotLetGo is that request unanswered: what the upload met, which
// is told with it, is why it failed.
var errS3UploadNotLetGo = errors.New("the storage didn't answer the request to let go of an upload given up")

func init() { http.DefaultClient.Transport = s3RequestsMoving{} }

type s3RequestsMoving struct{}

func (s3RequestsMoving) RoundTrip(request *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(request.Header.Get("Authorization"), s3SignedBy) {
		return http.DefaultTransport.RoundTrip(request)
	}
	if request.Method != http.MethodDelete || !request.URL.Query().Has("uploadId") {
		response, err := watchBackupRequest(request.Context(), webdavBackupStill).do(http.DefaultTransport.RoundTrip, request)
		return s3AnswerRead(request, response), err
	}
	response, err := watchBackupRequest(request.Context(), min(webdavBackupStill, s3UploadLetGoStill)).do(http.DefaultTransport.RoundTrip, request)
	if placeSilent(err) {
		err = errS3UploadNotLetGo
	}
	return s3AnswerRead(request, response), err
}

// CloseIdleConnections is the shared client's, which asks its transport.
func (s3RequestsMoving) CloseIdleConnections() {
	if transport, ok := http.DefaultTransport.(interface{ CloseIdleConnections() }); ok {
		transport.CloseIdleConnections()
	}
}
