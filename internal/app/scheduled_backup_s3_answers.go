package app

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"unsafe"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem/blob"
)

// S3 storage answers a listing a page of a thousand objects at a time and a
// refusal in a few lines, and PocketBase's client reads each such answer
// whole before it looks at it. A storage that answers with no end — broken,
// or meaning harm — would fill the server's memory with one, so no more of an
// answer is read than s3AnswerMost; a longer one isn't an answer S3 gives,
// and what it was asked for fails saying so. A file's own bytes go as they
// come: their reader takes them a piece at a time. Its listing, too, gathers
// every object under a prefix before it hands any over — half a million
// contents in a backup's place, a hundred megabytes of them — so a backup's
// store goes through the objects a page at a time.

// s3AnswerMost is how much of an answer is read: a page of a listing is
// under a megabyte even with the longest keys S3 allows.
const s3AnswerMost = 8 << 20

// errS3AnswerTooLong is an answer longer than that.
var errS3AnswerTooLong = errors.New("the S3 storage's answer is longer than any it gives, so it wasn't read")

// s3AnswerRead is an answer to an S3 request as it is read: a file's bytes as
// they come, any other answer no further than s3AnswerMost.
func s3AnswerRead(request *http.Request, response *http.Response) *http.Response {
	if response == nil || response.Body == nil || response.Body == http.NoBody {
		return response
	}
	if request.Method == http.MethodGet && response.StatusCode < 300 && !request.URL.Query().Has("list-type") {
		return response
	}
	response.Body = &s3AnswerBody{ReadCloser: response.Body, left: s3AnswerMost}
	return response
}

type s3AnswerBody struct {
	io.ReadCloser
	left int64
}

func (body *s3AnswerBody) Read(buffer []byte) (int, error) {
	// One byte past what is read says whether the answer goes on.
	if int64(len(buffer)) > body.left+1 {
		buffer = buffer[:body.left+1]
	}
	read, err := body.ReadCloser.Read(buffer)
	if int64(read) > body.left {
		read = int(body.left)
		body.left = 0
		return read, backupPlaceReadError{err: errS3AnswerTooLong}
	}
	body.left -= int64(read)
	return read, err
}

// errS3BucketUnreached is a PocketBase whose S3 client keeps its bucket
// elsewhere than this build reads it from.
var errS3BucketUnreached = errors.New("this build can't list S3 storage a page at a time")

// s3BucketOf is the bucket PocketBase's client lists from, which it keeps to
// itself: its listing that pages goes through the bucket alone.
func s3BucketOf(files *filesystem.System) (*blob.Bucket, error) {
	field := reflect.ValueOf(files).Elem().FieldByName("bucket")
	if !field.IsValid() || field.Type() != reflect.TypeFor[*blob.Bucket]() || field.IsNil() {
		return nil, errS3BucketUnreached
	}
	return (*blob.Bucket)(unsafe.Pointer(field.Pointer())), nil
}
