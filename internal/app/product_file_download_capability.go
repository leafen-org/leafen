package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/filenames"
)

const fileDownloadCapabilityFormatVersion = 1

var (
	errFileDownloadCapabilityInvalid = errors.New(errorCodeFileDownloadCapabilityInvalid)
	errFileDownloadCapabilityExpired = errors.New(errorCodeFileDownloadCapabilityExpired)
)

type fileDownloadCapabilityPayload struct {
	FormatVersion int    `json:"formatVersion"`
	UserID        string `json:"userId"`
	FileID        string `json:"fileId"`
	ExpiresAt     int64  `json:"expiresAt"`
}

type authorizedProductFileRead struct {
	Record     *core.Record
	Filesystem *filesystem.System
}

func issueFileDownloadCapability(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	fileID := strings.TrimSpace(event.Request.PathValue("id"))
	read, err := authorizeProductFileRead(event.App, user.Id, fileID)
	if err != nil {
		return writeProductFileReadError(event, err, false)
	}
	read.Filesystem.Close()

	secret, err := fileDownloadCapabilitySecret(event.App)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusServiceUnavailable, errorCodeFileDownloadCapabilityUnavailable,
			"Couldn't create the file download URL.", "file-capability", "secret",
			errorCodeFileDownloadCapabilityUnavailable, err,
		)
	}
	token, expiresAt, err := sealFileDownloadCapabilityToken(secret, user.Id, read.Record.Id, time.Now().UTC())
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusServiceUnavailable, errorCodeFileDownloadCapabilityUnavailable,
			"Couldn't create the file download URL.", "file-capability", "seal",
			errorCodeFileDownloadCapabilityUnavailable, err,
		)
	}
	noteRequestGiven(event, user.Id, "file", read.Record.Id)
	path := strings.Replace(fileTransferDownloadCapabilityPath, "{token}", url.PathEscape(token), 1)
	return event.JSON(http.StatusOK, fileDownloadCapabilityResponse{
		URL: apiRoot + path, ExpiresAt: expiresAt,
	})
}

func downloadFileWithCapability(event *core.RequestEvent) error {
	token := strings.TrimSpace(event.Request.PathValue("token"))
	secret, err := fileDownloadCapabilitySecret(event.App)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusServiceUnavailable, errorCodeFileDownloadCapabilityUnavailable,
			"Couldn't check the file download URL.", "file-capability", "secret",
			errorCodeFileDownloadCapabilityUnavailable, err,
		)
	}
	payload, err := openFileDownloadCapabilityToken(secret, token, time.Now().UTC())
	if errors.Is(err, errFileDownloadCapabilityExpired) {
		return apiErrorWithCause(
			event, http.StatusUnauthorized, errorCodeFileDownloadCapabilityExpired,
			"The file download URL expired.", "file-capability", "expiry",
			errorCodeFileDownloadCapabilityExpired, err,
		)
	}
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusNotFound, errorCodeFileDownloadCapabilityInvalid,
			"The file download URL can't be used.", "file-capability", "open",
			errorCodeFileDownloadCapabilityInvalid, err,
		)
	}
	return serveAuthorizedProductFile(event, payload.UserID, payload.FileID, true)
}

func serveAuthorizedProductFile(
	event *core.RequestEvent,
	principalID string,
	fileID string,
	capability bool,
) error {
	countFileReader(event)
	read, err := authorizeProductFileRead(event.App, principalID, fileID)
	if err != nil {
		return writeProductFileReadError(event, err, capability)
	}
	defer read.Filesystem.Close()
	record := read.Record
	// A capability with a name after its token opens only the file of that
	// name (notion_hosted_file_address.go).
	if capability && !fileCapabilityNameFits(event.Request.PathValue("name"), record) {
		return writeProductFileReadError(event, permissionDenied(), capability)
	}
	serving := setStoredFileServing(event.Response.Header(), event.Request, record.GetString("original_name"), record.GetString("content_type"))
	if capability {
		event.Response.Header().Set("Cache-Control", "private, no-store")
		event.Response.Header().Set("Referrer-Policy", "no-referrer")
	}
	fileKey := record.BaseFilesPath() + "/" + record.GetString("blob")
	fsys := read.Filesystem
	// A video's still is a preview of it, read as no open of it.
	if productFilePosterAsked(event.Request.URL.Query()) {
		return serveProductFilePoster(event, fsys, record)
	}
	preview, outcome := productFilePreviewKey(event.Request.Context(), fsys, record, event.Request.URL.Query().Get("w"))
	switch {
	case preview != "":
		fileKey = preview
	case outcome == productFilePreviewBusy:
		event.Response.Header().Set("Cache-Control", "private, no-store")
	case outcome == productFilePreviewRefused:
		return refuseProductFilePreview(event)
	}
	showProductTextFileInline(event.Request, event.Response.Header())
	if err := serveStoredFile(
		fsys, event.Response, event.Request, fileKey, productFileResponseName(event.Request, record.GetString("original_name")), serving,
	); err != nil {
		return writeProductFileReadError(event, err, capability)
	}
	// A file given out is read for the read log (read_log.go): in
	// the app, or through a link the API or an agent's connection handed out.
	via := contentReadViaApp
	if capability {
		via = contentReadViaFileLink
	} else {
		noteRequestGiven(event, principalID, "file", record.Id)
	}
	recordContentReads(event.App, record.GetString("workspace"), contentReader{UserID: principalID, Via: via},
		[]contentRead{{Kind: "file", ID: record.Id, How: contentReadOpen}})
	return nil
}

// showProductTextFileInline shows a plain text or Markdown file in the tab its
// address opens in, a file opening in a new tab with its text shown (a
// .txt or .md in a files property or a comment); the store
// gives pictures, sounds, films and PDFs so already, and the rest to save.
// Markdown goes as plain text, which every browser shows where some save
// text/markdown. Asked with ?download=1 it is saved, as it was stored. It
// stays in its sandbox, read as text alone (nosniff), by the type it is served
// as (setStoredFileServing): one stored with no type goes by its name.
func showProductTextFileInline(request *http.Request, header http.Header) {
	if download, _ := strconv.ParseBool(request.URL.Query().Get("download")); download {
		return
	}
	base, _, _ := strings.Cut(header.Get("Content-Type"), ";")
	switch strings.ToLower(strings.TrimSpace(base)) {
	case "text/markdown", "text/x-markdown":
		header.Set("Content-Type", "text/plain")
		fallthrough
	case "text/plain":
		header.Set("Content-Disposition", "inline")
	}
}

// A block or property can name the same stored file differently. The
// download name is response presentation; storage identity and ACL do not
// depend on it. Keep the existing upload name bound and reject controls. The
// name a download goes by keeps what shows of it, by the rule every file name
// is kept by (filenames.Kept), so a direction override in a link's name, or
// in one kept before that rule, never turns a saved file's name around.
func productFileResponseName(request *http.Request, original string) string {
	name := strings.TrimSpace(request.URL.Query().Get("filename"))
	if name == "" || !utf8.ValidString(name) || len([]rune(name)) > 2000 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		name = original
	}
	return cmp.Or(filenames.Kept(name), name)
}

func authorizeProductFileRead(
	app core.App,
	principalID string,
	fileID string,
) (authorizedProductFileRead, error) {
	record, authorization, err := authorizeWorkspaceFile(
		app, principalID, strings.TrimSpace(fileID), permissionWorkspaceRead,
	)
	// A workspace's icon reads outside it too (held_icon_files.go).
	if isPermissionDenied(err) {
		record, authorization, err = authorizeWorkspaceIconFileRead(app, principalID, strings.TrimSpace(fileID))
	}
	if err != nil {
		return authorizedProductFileRead{}, err
	}
	if authorization.Organization.OrganizationID != "" {
		if err := enforceOrganizationDLPOutbound(
			app, authorization.Organization.OrganizationID, dlpOutboundFileDownloads,
		); err != nil {
			return authorizedProductFileRead{}, err
		}
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return authorizedProductFileRead{}, err
	}
	if err := verifyProductFileStorageIdentity(app, fsys, record); err != nil {
		fsys.Close()
		return authorizedProductFileRead{}, err
	}
	return authorizedProductFileRead{Record: record, Filesystem: fsys}, nil
}

func writeProductFileReadError(event *core.RequestEvent, err error, capability bool) error {
	if isDLPPolicyDecisionError(err) {
		return writeDLPPolicyError(event, err, "file-download")
	}
	if isPermissionDenied(err) {
		code := errorCodeFileNotFound
		message := "File not found."
		if capability {
			code = errorCodeFileDownloadCapabilityInvalid
			message = "The file download URL can't be used."
		}
		return apiErrorWithCause(
			event, http.StatusNotFound, code, message, "file-download", "authorize", code, err,
		)
	}
	if isProductFileIntegrityError(err) {
		return apiErrorWithCause(
			event, http.StatusConflict, errorCodeFileIntegrityFailed,
			"Couldn't verify the stored file's integrity.", "file-download", "integrity",
			errorCodeFileIntegrityFailed, err,
		)
	}
	code := errorCodeFileDownloadFailed
	if capability {
		code = errorCodeFileDownloadCapabilityUnavailable
	}
	return apiErrorWithCause(
		event, http.StatusServiceUnavailable, code, "Couldn't read the file.",
		"file-download", "storage", code, err,
	)
}

func fileDownloadCapabilitySecret(app core.App) (string, error) {
	return administratorSettingsSecret(app)
}

func fileDownloadCapabilityCipherKey(secret string) string {
	digest := sha256.Sum256([]byte("leafen-file-download-capability-v1\x00" + secret))
	return string(digest[:])
}

func sealFileDownloadCapabilityToken(
	secret string,
	userID string,
	fileID string,
	now time.Time,
) (string, int64, error) {
	return sealFileDownloadCapabilityTokenLasting(secret, userID, fileID, now, 0)
}

// sealFileDownloadCapabilityTokenLasting seals a capability that lasts
// lifetime, or the download capability's own when lifetime is 0.
func sealFileDownloadCapabilityTokenLasting(
	secret string,
	userID string,
	fileID string,
	now time.Time,
	lifetime time.Duration,
) (string, int64, error) {
	if lifetime <= 0 {
		lifetime = time.Duration(fileDownloadCapabilityTTLSeconds) * time.Second
	}
	expiresAt := now.Add(lifetime).UnixMilli()
	payload, err := json.Marshal(fileDownloadCapabilityPayload{
		FormatVersion: fileDownloadCapabilityFormatVersion,
		UserID:        userID, FileID: fileID, ExpiresAt: expiresAt,
	})
	if err != nil {
		return "", 0, err
	}
	cipher, err := security.Encrypt(payload, fileDownloadCapabilityCipherKey(secret))
	if err != nil {
		return "", 0, err
	}
	token := base64.RawURLEncoding.EncodeToString([]byte(cipher))
	if len(token) < 64 || len(token) > fileDownloadCapabilityTokenChars {
		return "", 0, errFileDownloadCapabilityInvalid
	}
	return token, expiresAt, nil
}

func openFileDownloadCapabilityToken(
	secret string,
	token string,
	now time.Time,
) (fileDownloadCapabilityPayload, error) {
	if len(token) < 64 || len(token) > fileDownloadCapabilityTokenChars {
		return fileDownloadCapabilityPayload{}, errFileDownloadCapabilityInvalid
	}
	cipher, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return fileDownloadCapabilityPayload{}, errFileDownloadCapabilityInvalid
	}
	plain, err := security.Decrypt(string(cipher), fileDownloadCapabilityCipherKey(secret))
	if err != nil {
		return fileDownloadCapabilityPayload{}, errFileDownloadCapabilityInvalid
	}
	payload := fileDownloadCapabilityPayload{}
	if json.Unmarshal(plain, &payload) != nil ||
		payload.FormatVersion != fileDownloadCapabilityFormatVersion ||
		payload.UserID == "" || len(payload.UserID) > maxWorkspacePermissionIdentifierLength ||
		payload.FileID == "" || len(payload.FileID) > maxWorkspacePermissionIdentifierLength ||
		payload.ExpiresAt <= 0 {
		return fileDownloadCapabilityPayload{}, errFileDownloadCapabilityInvalid
	}
	if now.UnixMilli() >= payload.ExpiresAt {
		return fileDownloadCapabilityPayload{}, errFileDownloadCapabilityExpired
	}
	return payload, nil
}
