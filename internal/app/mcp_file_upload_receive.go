package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"leafen.org/leafen/internal/filenames"
)

// An agent's file goes to its upload address whole, in one request, and the
// address takes as large a file as a person attaches on a page
// (fileTransferMaxFileBytes) — one limit for every road a file comes in by.
// The file is never held in memory, nor copied on its way: its part is read
// once, straight from the sender, into a spool of the server's own in the
// data folder, hashed as it comes, and the stored file is made from that
// spool. The disks are asked first — the spool's and the stored file's, both
// on one disk when it is one — so a file that won't fit is refused before a
// byte of it goes; a body whose length isn't said is held to the room as it
// comes.
//
// The address is good for five minutes to begin the upload in, judged as the
// request comes: an upload begun in time goes on for as long as its bytes
// keep coming, past the five minutes the server gives any other request's
// body, and its answer goes once the file is stored.

// mcpFileUploadQuietMost is how long an upload's body may stop coming before
// the server stops waiting for it.
const mcpFileUploadQuietMost = 2 * time.Minute

// mcpFileUploadMostParts is how many parts an upload's body may hold.
const mcpFileUploadMostParts = 1000

// mcpReceivedFile is the file an upload's body held, in its spool.
type mcpReceivedFile struct {
	dir    string
	path   string
	name   string
	size   int64
	digest string
}

// remove takes the spool away; the stored file is a copy of its own.
func (received mcpReceivedFile) remove() {
	if received.dir != "" {
		_ = os.RemoveAll(received.dir)
	}
}

// storedFile is the spool as the file to store, the blob named by its kept
// name's extension.
func (received *mcpReceivedFile) storedFile(kept string) (*filesystem.File, error) {
	if ext := mcpSpoolExtension(kept); ext != "" {
		named := received.path + ext
		if err := os.Rename(received.path, named); err != nil {
			return nil, err
		}
		received.path = named
	}
	return filesystem.NewFileFromPath(received.path)
}

// mcpSpoolExtension is a name's extension as a stored blob's name may hold it:
// letters and digits only, or none.
func mcpSpoolExtension(name string) string {
	ext := path.Ext(name)
	if len(ext) < 2 || len(ext) > 16 {
		return ""
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return ext
}

// mcpFileUploadSeen is what an upload's body held besides its file, for a
// refusal to say.
type mcpFileUploadSeen struct {
	contentType string
	multipart   bool
	// files are the file parts in the field, values the parts there with
	// no file name (curl -F 'file=<path'), taken as the file when there is
	// no file part.
	files, values int
	empty         bool
	// others are the fields of the file parts outside the field.
	others map[string]bool
}

// requireMCPFileUploadRoom refuses, before a byte is read, a body of length
// bytes the disks can't take: spooled in the data folder, then stored in the
// large-file folder — twice its bytes when the two are on one disk.
func requireMCPFileUploadRoom(app core.App, length int64) error {
	if length < 0 {
		return requireStoredFileRoom(app, 0)
	}
	if diskOfStoredFiles(app) == dataDisk {
		return requireStoredFileRoom(app, dataDiskPartsBytes(length))
	}
	return cmp.Or(requireStoredFileRoom(app, length), requireDataDiskRoom(app, length))
}

// mcpFileUploadRoom is the most a file may be that the disks take, spooled
// and stored, and whether the room holds it under the largest file.
func mcpFileUploadRoom(app core.App) (most int64, byRoom bool) {
	most = fileTransferMaxFileBytes
	room, known := storedFileRoom(app)
	if !known {
		return most, false
	}
	if diskOfStoredFiles(app) == dataDisk {
		room /= 2
	}
	if room < most {
		return room, true
	}
	return most, false
}

// receiveMCPFileUpload reads an upload's body, part by part as it comes, its
// file into a spool: the one file part in the field, or else the one part
// there with no file name. What it held otherwise is told in seen, and no
// file comes back.
func receiveMCPFileUpload(event *core.RequestEvent) (received mcpReceivedFile, seen mcpFileUploadSeen, err error) {
	request := event.Request
	seen.contentType = strings.ToLower(strings.TrimSpace(request.Header.Get("Content-Type")))
	mediaType, params, parseErr := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if parseErr != nil || mediaType != "multipart/form-data" || params["boundary"] == "" || request.Body == nil {
		return received, seen, nil
	}
	seen.multipart = true
	readBodyOnce(event)
	keepMCPFileUploadComing(event)
	received.dir, err = serverSpoolDir(event.App.DataDir(), "mcp-upload")
	if err != nil {
		return mcpReceivedFile{}, seen, err
	}
	received.path = filepath.Join(received.dir, "file")
	spool, err := os.OpenFile(received.path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		received.remove()
		return mcpReceivedFile{}, seen, err
	}
	defer spool.Close()
	most, byRoom := mcpFileUploadRoom(event.App)
	body := &mcpFileUploadBody{Reader: request.Body, control: http.NewResponseController(event.Response)}
	reader := multipart.NewReader(filenames.ReadableParts(body, params["boundary"]), params["boundary"])
	writer := &pacedSpoolWriter{file: spool, hasher: sha256.New()}
	taken := false
	for parts := 0; ; parts++ {
		part, nextErr := reader.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil || parts == mcpFileUploadMostParts {
			received.remove()
			return mcpReceivedFile{}, seen, mcpFileUploadBodyUnread(nextErr)
		}
		field := part.FormName()
		file := part.FileName() != ""
		switch {
		case field == "":
		case field != mcpFileUploadFormField:
			if file {
				seen.noteOther(field)
			}
		case file:
			seen.files++
			taken = seen.files == 1
		default:
			seen.values++
			taken = seen.files == 0 && seen.values == 1
		}
		if field != mcpFileUploadFormField || !taken {
			_ = part.Close()
			continue
		}
		taken = false
		if err := writer.restart(); err != nil {
			received.remove()
			return mcpReceivedFile{}, seen, err
		}
		received.name = ""
		if file {
			received.name = sentMultipartPartName(part)
		}
		size, copyErr := io.Copy(writer, io.LimitReader(part, most+1))
		_ = part.Close()
		switch {
		case copyErr != nil && writer.err != nil:
			received.remove()
			if diskFull(writer.err) {
				return mcpReceivedFile{}, seen, dataDiskRefusal(event.App, dataDiskPartsBytes(writer.size))
			}
			return mcpReceivedFile{}, seen, writer.err
		case copyErr != nil:
			received.remove()
			return mcpReceivedFile{}, seen, mcpFileUploadBodyUnread(copyErr)
		case size > most && byRoom:
			received.remove()
			return mcpReceivedFile{}, seen, dataDiskRefusal(event.App, dataDiskPartsBytes(size))
		case size > most:
			received.remove()
			return mcpReceivedFile{}, seen, fileUploadRefused("the file is larger than %s, the most a file may be", requestBodyAmount(most))
		}
		received.size = size
	}
	if seen.files > 1 || seen.files == 0 && seen.values != 1 || received.size <= 0 {
		seen.empty = seen.files <= 1 && (seen.files == 1 || seen.values == 1)
		received.remove()
		return mcpReceivedFile{}, seen, nil
	}
	if err := errors.Join(spool.Sync(), spool.Close()); err != nil {
		received.remove()
		return mcpReceivedFile{}, seen, err
	}
	received.digest = hex.EncodeToString(writer.hasher.Sum(nil))
	return received, seen, nil
}

func (seen *mcpFileUploadSeen) noteOther(field string) {
	if seen.others == nil {
		seen.others = map[string]bool{}
	}
	if len(field) > 40 {
		field = field[:40] + "…"
	}
	if len(seen.others) < mcpFileUploadMostParts {
		seen.others[field] = true
	}
}

// sentMultipartPartName is a file part's name, read as sentPartName reads
// one the multipart reader kept.
func sentMultipartPartName(part *multipart.Part) string {
	_, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	if err != nil || params["filename"] == "" {
		return part.FileName()
	}
	return filenames.PartName(params["filename"])
}

// mcpFileUploadBodyUnread is a body that ended, or couldn't be read, before
// its file did.
func mcpFileUploadBodyUnread(cause error) error {
	return errors.Join(fileUploadRefused("the body ended before its multipart form did; send the whole file again"), cause)
}

// readBodyOnce has a request's body read straight from its sender, not
// through the copy the router keeps of it to read it again: an upload of
// gigabytes is read once, into its own spool, not copied to the temporary
// folder on its way, and a part of one into its place, with no copy of it in
// memory. The route reads it once and nothing after it does.
func readBodyOnce(event *core.RequestEvent) {
	if kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept); keeps {
		if copied, ok := kept.ReadCloser.(*router.RereadableReadCloser); ok {
			kept.ReadCloser, kept.once = copied.ReadCloser, true
		}
		return
	}
	if copied, ok := event.Request.Body.(*router.RereadableReadCloser); ok {
		event.Request.Body = copied.ReadCloser
	}
}

// keepMCPFileUploadComing lets an upload's answer go however long its body
// took to come; how long the body may take is kept by its reader
// (mcpFileUploadBody).
func keepMCPFileUploadComing(event *core.RequestEvent) {
	_ = http.NewResponseController(event.Response).SetWriteDeadline(time.Time{})
}

// mcpFileUploadBody is an upload's body, the server waiting for more of it
// for mcpFileUploadQuietMost after the last of it came.
type mcpFileUploadBody struct {
	io.Reader
	control *http.ResponseController
	moved   time.Time
}

func (body *mcpFileUploadBody) Read(data []byte) (int, error) {
	if now := time.Now(); now.Sub(body.moved) > time.Second {
		_ = body.control.SetReadDeadline(now.Add(mcpFileUploadQuietMost))
		body.moved = now
	}
	return body.Reader.Read(data)
}
