package app

import (
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"syscall"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An upload's failure that no rule named says why as far as the server
// knows it, never a bare "Couldn't save the file." (an agent's upload whose
// name the storage refused heard only that, and could tell neither what was
// wrong nor whether to send it again): a disk that filled as the file was
// written is told as a full disk is (data_disk_refusal.go), storage the
// server can't write to as that, anything else by the step it failed at,
// with sending the same file again as the way on. Every upload road answers
// so: the app's and an API's (/files, its parts), an agent's upload address,
// a form's, and Notion's API's file uploads.

// fileUploadStorageUnwritable is said of storage the server can't write to.
const fileUploadStorageUnwritable = "Couldn't save the file: the server can't write to its file storage " +
	"(its data folder is read-only or not the server's to write). The server's administrator has to give it back; " +
	"then send the same file again."

// fileUploadFailedStep is the step of an upload a stage names, in words.
func fileUploadFailedStep(stage string) string {
	switch {
	case strings.HasSuffix(stage, "-digest"):
		return "reading the file the request sent"
	case strings.HasSuffix(stage, "-replay"):
		return "finding the file this request stored before"
	case strings.HasSuffix(stage, "-admit"), strings.HasSuffix(stage, "-prepare"):
		return "recording the upload"
	case strings.HasPrefix(stage, "mcp-capability"):
		return "checking the upload address"
	case strings.Contains(stage, "part"):
		return "storing the file's part"
	case strings.Contains(stage, "cancel"):
		return "canceling the upload"
	}
	return "storing the file"
}

// fileUploadFailureWords is what failed and the way on, after what the
// road says it couldn't do.
func fileUploadFailureWords(couldnt, stage string) string {
	return couldnt + ": the server failed while " + fileUploadFailedStep(stage) +
		". Send the same file again; if it fails again, the server's administrator can find what went wrong by this answer's reference."
}

// fileUploadStorageFailure is how a failure of the storage itself is
// answered, when it is one: a full disk, or storage the server can't write.
func fileUploadStorageFailure(event *core.RequestEvent, err error, stage string) (error, bool) {
	switch {
	case diskFull(err):
		return writeServerDiskLow(event, "file-upload", errors.Join(errServerDiskLow, err)), true
	case errors.Is(err, fs.ErrPermission), errors.Is(err, syscall.EROFS):
		return writeAPIError(event, http.StatusServiceUnavailable, errorCodeFileUploadStorageUnavailable,
			fileUploadStorageUnwritable, "file_upload", stage, fileStorageUnavailableCauseCode, err,
			diagnosticSourcePosition(2)), true
	}
	return nil, false
}

// knownFileUploadFailure is whether a failure is one the upload's own table
// names (fileUploadError), on every road.
func knownFileUploadFailure(err error) bool {
	for _, known := range []error{
		errServerDiskLow, errFileUploadExpired, errFileUploadNotFound, errFileUploadIncomplete,
		errFileUploadUnavailable, errFileUploadOtherRequest, errFileUploadPartConflict,
		errFileUploadPartHash, errFileUploadPartMismatch, errProductFileIntegrity,
	} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
}
