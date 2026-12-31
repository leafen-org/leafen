package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// "Drive에 사본 저장": a page's uploaded file copied into its reader's own
// drive (Leafen Drive, the service beside the documents) by the server, for
// anyone who may download it — a reader of the page too, under the same
// check and the same organization rule on files going out as its download.
// The bytes go from the large-file folder into the drive's upload route
// inside the server (service_inner_routes.go), as they are read: no browser
// holds them and none crosses the network, so a file of gigabytes copies as
// a small one does, from a phone too. What would refuse the copy — no room
// on the server's disk or in the person's drive — is asked first, so it is
// refused at once with its reason, before any byte moves. The copy is the
// person's own, apart from the file it was made from, which stays as it is.

// driveCopyUploadTarget is the drive's upload route, as Google's Drive API
// takes a file's resource and content in one request; the answer names the
// new file and the address the drive shows it at.
const driveCopyUploadTarget = "/upload/drive/v3/files?uploadType=multipart&fields=id%2CwebViewLink"

// driveCopyRoomTarget is what the person's drive holds and may hold.
const driveCopyRoomTarget = "/drive/v3/about?fields=storageQuota"

// driveCopyNoRoomMessage says a copy the person's drive has no room for:
// the room it needs is made in My Drive, by deleting or moving files there.
const driveCopyNoRoomMessage = "Your drive has no room for this file: free space in My Drive by removing files there."

// driveCopyRefusal is the drive's own refusal of a request: its status and
// the reason and words its error names.
type driveCopyRefusal struct {
	status  int
	reason  string
	message string
}

func (refusal driveCopyRefusal) Error() string {
	return fmt.Sprintf("the drive answered %d %s", refusal.status, refusal.reason)
}

func copyProductFileToDrive(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	_, known := accountIdentity(event)
	if !ok || !known {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	read, err := authorizeProductFileRead(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("id")))
	if err != nil {
		return writeProductFileReadError(event, err, false)
	}
	defer read.Filesystem.Close()
	record := read.Record
	copyID, readable := driveCopyRequested(event, user.Id, record.Id)
	if !readable {
		return apiError(event, http.StatusBadRequest, errorCodeFileUploadInvalid, "Check the copy's request.")
	}
	if copyID != "" {
		made, there, taken, answered, err := driveCopyThere(event, copyID)
		switch {
		case !answered:
			return driveCopyUnavailable(event)
		case err != nil:
			return writeDriveCopyRefusal(event, err)
		case there:
			return event.JSON(http.StatusOK, made)
		case taken:
			copyID = ""
		}
	}
	size := int64(record.GetFloat("size"))
	// The server's disk takes the copy's bytes above its floor, or refuses now.
	if err := requireStoredFilesDiskRoom(event.App, size); err != nil {
		return writeServerDiskLow(event, "file-drive-copy", err)
	}
	room, answered, err := driveCopyRoom(event, size)
	switch {
	case !answered:
		return driveCopyUnavailable(event)
	case err != nil:
		return writeDriveCopyRefusal(event, err)
	case !room:
		return apiError(event, http.StatusForbidden, errorCodeFileDriveCopyNoRoom,
			driveCopyNoRoomMessage)
	}
	putting, err := carryingBroughtFile(driveCopyContext(event), event.App, record.Id)
	if err != nil {
		return writeProductFileReadError(event, err, false)
	}
	content, err := read.Filesystem.GetReader(record.BaseFilesPath() + "/" + record.GetString("blob"))
	if err != nil {
		return writeProductFileReadError(event, err, false)
	}
	defer content.Close()
	made, answered, err := sendDriveCopy(putting, event, copyID, record.GetString("original_name"), record.GetString("content_type"), content)
	// The same request sent again while the first was still being made.
	if refusal := (driveCopyRefusal{}); answered && copyID != "" && errors.As(err, &refusal) && refusal.reason == "duplicate" {
		if first, there, _, _, lookErr := driveCopyThere(event, copyID); lookErr == nil && there {
			made, err = first, nil
		}
	}
	switch {
	case !answered:
		return driveCopyUnavailable(event)
	case err != nil:
		return writeDriveCopyRefusal(event, err)
	}
	// The file went out of the page as a download does, into the drive.
	recordRequestReads(event, record.GetString("workspace"), user.Id,
		contentRead{Kind: "file", ID: record.Id, How: contentReadOpen})
	return event.JSON(http.StatusOK, made)
}

// driveCopyContext is what a copy's requests to the drive run under: a copy
// the person asked for finishes though they leave before it does.
func driveCopyContext(event *core.RequestEvent) context.Context {
	return context.WithoutCancel(event.Request.Context())
}

// driveCopyRoom says whether the person's drive has room for size more
// bytes; false for answered when the drive doesn't answer on this server.
func driveCopyRoom(event *core.RequestEvent, size int64) (room, answered bool, err error) {
	identity, _ := accountIdentity(event)
	answer, answered, err := serveServiceInside(driveCopyContext(event), event.App, event.Request, identity, http.MethodGet, driveCopyRoomTarget, nil, nil)
	if !answered || err != nil {
		return false, answered, err
	}
	if answer.status != http.StatusOK {
		return false, true, driveCopyRefusalOf(answer)
	}
	// about.get as driveCopyRoomTarget asks it: the storage alone.
	var about struct {
		StorageQuota storageQuotaWire `json:"storageQuota"`
	}
	if err := json.Unmarshal(answer.body.Bytes(), &about); err != nil {
		return false, true, err
	}
	// A drive with no limit takes any file the disk does.
	if about.StorageQuota.Limit == "" {
		return true, true, nil
	}
	limit, limitErr := strconv.ParseInt(about.StorageQuota.Limit, 10, 64)
	usage, usageErr := strconv.ParseInt(about.StorageQuota.Usage, 10, 64)
	if limitErr != nil || usageErr != nil {
		return false, true, errors.Join(limitErr, usageErr)
	}
	return usage+size <= limit, true, nil
}

// sendDriveCopy sends the file's name and bytes into the person's My Drive
// as one upload, the bytes read from the store as the drive takes them in, by
// the ID it is to have or, "", one of the drive's; ctx says whether it came
// from outside (carryingBroughtFile).
func sendDriveCopy(ctx context.Context, event *core.RequestEvent, copyID, name, contentType string, content io.Reader) (fileDriveCopy, bool, error) {
	identity, _ := accountIdentity(event)
	about := map[string]any{"name": name, "parents": []string{"root"}}
	if copyID != "" {
		about["id"] = copyID
	}
	resource, err := json.Marshal(about)
	if err != nil {
		return fileDriveCopy{}, true, err
	}
	pipe, sending := io.Pipe()
	parts := multipart.NewWriter(sending)
	written := make(chan error, 1)
	go func() {
		// A defect in writing is the copy's error (panic_guard.go).
		err := guardedError(event.App, "drive copy", func() error {
			return writeDriveCopyParts(parts, resource, contentType, content)
		})
		_ = sending.CloseWithError(err)
		written <- err
	}()
	header := http.Header{"Content-Type": {"multipart/related; boundary=" + parts.Boundary()}}
	answer, answered, err := serveServiceInside(ctx, event.App, event.Request, identity, http.MethodPost, driveCopyUploadTarget, header, pipe)
	// A drive that stopped reading early leaves the rest unsent.
	_ = pipe.CloseWithError(io.ErrClosedPipe)
	<-written
	if !answered || err != nil {
		return fileDriveCopy{}, answered, err
	}
	if answer.status != http.StatusOK {
		return fileDriveCopy{}, true, driveCopyRefusalOf(answer)
	}
	var made fileDriveCopy
	if err := json.Unmarshal(answer.body.Bytes(), &made); err != nil || made.ID == "" || made.WebViewLink == "" {
		return fileDriveCopy{}, true, errors.Join(errors.New("the drive's answer names no file"), err)
	}
	return made, true, nil
}

// writeDriveCopyParts writes the upload's two parts — the file's resource,
// then its bytes as stored — and its end, or answers what stopped it.
func writeDriveCopyParts(parts *multipart.Writer, resource []byte, contentType string, content io.Reader) error {
	if contentType == "" {
		contentType = defaultFileContentType
	}
	part, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err == nil {
		_, err = part.Write(resource)
	}
	if err == nil {
		part, err = parts.CreatePart(textproto.MIMEHeader{"Content-Type": {contentType}})
	}
	if err == nil {
		_, err = io.Copy(part, content)
	}
	if err == nil {
		err = parts.Close()
	}
	return err
}

// driveCopyRefusalOf reads the drive's error answer as Google's Drive API
// words one: its code, its first reason and its message.
func driveCopyRefusalOf(answer *serviceInnerAnswer) error {
	var said struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	refusal := driveCopyRefusal{status: answer.status}
	if json.Unmarshal(answer.body.Bytes(), &said) == nil {
		refusal.message = said.Error.Message
		if len(said.Error.Errors) > 0 {
			refusal.reason = said.Error.Errors[0].Reason
		}
	}
	return refusal
}

// writeDriveCopyRefusal answers a copy the drive refused or failed on: no
// room in the person's drive, the drive's own refusal in its words (its
// rule for the person's part of the organization, a file larger than it
// takes), or a failure of the drive's.
func writeDriveCopyRefusal(event *core.RequestEvent, err error) error {
	var refusal driveCopyRefusal
	if !errors.As(err, &refusal) || refusal.status >= http.StatusInternalServerError {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeFileDriveCopyFailed,
			"Couldn't save a copy to the drive.", err)
	}
	if refusal.reason == "storageQuotaExceeded" {
		return apiError(event, http.StatusForbidden, errorCodeFileDriveCopyNoRoom,
			driveCopyNoRoomMessage)
	}
	message := refusal.message
	if message == "" {
		message = "The drive refused the copy."
	}
	status := http.StatusForbidden
	if refusal.status == http.StatusRequestEntityTooLarge {
		status = refusal.status
	}
	return apiErrorFrom(event, status, errorCodeFileDriveCopyRefused, message, err)
}

// driveCopyUnavailable answers a copy asked while the drive doesn't answer
// on this server: off, or under maintenance.
func driveCopyUnavailable(event *core.RequestEvent) error {
	return apiError(event, http.StatusConflict, errorCodeFileDriveCopyUnavailable,
		"Leafen Drive isn't on for this server now.")
}
