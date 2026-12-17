package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// metadata is a file resource as a client writes it.
type metadata struct {
	// carried is for what the drive brings from elsewhere itself (carry.go).
	carried bool
	// unseen is for what is made without the person at it: brought by an
	// import, or a paper every signer gets. What they make, upload or copy
	// themselves is theirs as last opened then.
	unseen bool
	// copyOf is the file this one is made a copy of.
	copyOf *file
	// keepForever keeps the version written for good (keepRevisionForever),
	// and quiet leaves a new item out of the access its maker gives new ones
	// (ignoreDefaultVisibility).
	keepForever, quiet bool

	ID              *string            `json:"id"`
	Name            *string            `json:"name"`
	MimeType        *string            `json:"mimeType"`
	Description     *string            `json:"description"`
	Parents         []string           `json:"parents"`
	Starred         *bool              `json:"starred"`
	RemovedByMe     *bool              `json:"removedByMe"`
	SpamByMe        *bool              `json:"spamByMe"`
	FolderColorRgb  *string            `json:"folderColorRgb"`
	CreatedTime     *string            `json:"createdTime"` // a new item's alone
	ModifiedTime    *string            `json:"modifiedTime"`
	ViewedByMeTime  *string            `json:"viewedByMeTime"`
	Properties      map[string]*string `json:"properties"`
	AppProperties   map[string]*string `json:"appProperties"`
	ShortcutDetails *struct {
		TargetID string `json:"targetId"`
	} `json:"shortcutDetails"`
	OriginalFilename             *string             `json:"originalFilename"`
	Trashed                      *bool               `json:"trashed"`
	WritersCanShare              *bool               `json:"writersCanShare"`
	CopyRequiresWriterPermission *bool               `json:"copyRequiresWriterPermission"`
	DownloadRestrictions         *downloadInput      `json:"downloadRestrictions"`
	InheritedPermissionsDisabled *bool               `json:"inheritedPermissionsDisabled"`
	ContentRestrictions          *[]restrictionInput `json:"contentRestrictions"`
	ContentHints                 *contentHints       `json:"contentHints"`

	// LeafenDescription is the description with its formatting; describe makes
	// Description of it, and formatted what is kept of it.
	LeafenDescription *[]descriptionLineWire `json:"leafenDescription"`
	formatted         sql.NullString

	// LeafenUnsuggested says the person wants the item suggested to them no more, or again.
	LeafenUnsuggested *bool `json:"leafenUnsuggested"`

	// thumbnail is where the picture of contentHints was put (takeThumbnail).
	thumbnail string
}

// ask takes in what a write asks beside the resource, in its address.
func (wanted *metadata) ask(values url.Values) {
	wanted.keepForever = values.Get("keepRevisionForever") == "true"
	wanted.quiet = values.Get("ignoreDefaultVisibility") == "true"
}

// downloadInput is downloadRestrictions as a write gives it: the item's own
// restriction for readers and for writers.
type downloadInput struct {
	ItemDownloadRestriction *struct {
		RestrictedForReaders *bool `json:"restrictedForReaders"`
		RestrictedForWriters *bool `json:"restrictedForWriters"`
	} `json:"itemDownloadRestriction"`
}

// apiError is a refusal a write answers with.
type apiError struct {
	status          int
	reason, message string
	// about are whom it is about, each an error of its own in the answer's
	// list with its place (location), when a client goes on from them.
	about []string
}

func (err *apiError) Error() string { return err.message }

func invalid(message string) error {
	return &apiError{status: http.StatusBadRequest, reason: "invalid", message: message}
}

func forbidden(reason, message string) error {
	return &apiError{status: http.StatusForbidden, reason: reason, message: message}
}

// about says whom a refusal is about, an address, for the client to show or
// to share with the rest.
func about(err error, whom ...string) error {
	var refusal *apiError
	if errors.As(err, &refusal) {
		refusal.about = whom
	}
	return err
}

func notFound(id string) error {
	return &apiError{status: http.StatusNotFound, reason: "notFound", message: "File not found: " + id + "."}
}

// writeFailure answers a write's error.
func writeFailure(response http.ResponseWriter, err error) {
	var refusal *apiError
	if errors.As(err, &refusal) && len(refusal.about) > 0 {
		list := []any{}
		for _, about := range refusal.about {
			list = append(list, map[string]any{"domain": "global", "reason": refusal.reason, "message": refusal.message,
				"locationType": "parameter", "location": about})
		}
		writeJSON(response, refusal.status, map[string]any{"error": map[string]any{"code": refusal.status, "message": refusal.message, "errors": list}})
		return
	}
	if errors.As(err, &refusal) {
		writeError(response, refusal.status, refusal.reason, refusal.message)
		return
	}
	writeBackendError(response)
}

// usable is an ID a client may give an item: one generateIds could make.
var usable = regexp.MustCompile(`^[A-Za-z0-9_-]{20,64}$`)

// googleEditorType says whether a MIME type is one of Google's editors'
// own formats, which the drive doesn't make: a file stays in the format it
// came in (Word, Excel, PowerPoint, Hangul), opened and saved as itself,
// never turned into a format only one company's editors read.
func googleEditorType(mimeType string) bool {
	return strings.HasPrefix(mimeType, "application/vnd.google-apps.") && mimeType != FolderType && mimeType != ShortcutType
}

// parentFor is the folder a new item goes in: the one asked for, which the
// person may add to, or their My Drive.
func (api *API) parentFor(ctx context.Context, q querier, person member, parents []string) (*file, error) {
	if len(parents) > 1 {
		return nil, forbidden("cannotAddParent", "Increasing the number of parents is not allowed.")
	}
	id := "root"
	if len(parents) == 1 {
		id = parents[0]
	}
	parent, _, err := api.find(ctx, q, person, id, "writer")
	if err != nil {
		return nil, findRefusal(err, id)
	}
	if !parent.isFolder() {
		return nil, invalid("The specified parent is not a folder.")
	}
	return parent, nil
}

// findRefusal is find's refusal as the answer it is, by the ID asked of.
func findRefusal(err error, id string) error {
	switch {
	case errors.Is(err, errNotFound):
		return notFound(id)
	case errors.Is(err, errInsufficient):
		return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	return err
}

// noteChange records a change to an item in the change log and raises its
// version: the way every client hears of it.
func noteChange(ctx context.Context, q querier, id string) error {
	return noteChangeLeaving(ctx, q, id, "")
}

// noteChangeLeaving is noteChange for an item that left a folder (left, ""
// for none): whoever saw it there and no longer sees it hears it removed.
func noteChangeLeaving(ctx context.Context, q querier, id, left string) error {
	return logChange(ctx, q, id, left, "")
}

// noteChangeTaking is noteChange for a permission taken off the item: whom it
// reached (takenFrom), who no longer sees the item, hears it removed.
func noteChangeTaking(ctx context.Context, q querier, id string, perm permission) error {
	return logChange(ctx, q, id, "", takenFrom(perm))
}

func logChange(ctx context.Context, q querier, id, left, taken string) error {
	if _, err := q.ExecContext(ctx, `UPDATE files SET version = version + 1 WHERE id = ?`, id); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO changes (change_type, file_id, removed, time, left_parent, taken_from)
		VALUES ('file', ?, 0, ?, NULLIF(?, ''), NULLIF(?, ''))`, id, Now(), left, taken)
	return err
}

// keepState writes what a person keeps about an item: column = value.
func keepState(ctx context.Context, q querier, fileID, userID, column string, value any) error {
	switch column {
	case "starred", "removed", "viewed_by_me_time", "modified_by_me_time", "shared_with_me_time", "spam_time", "unsuggested":
	default:
		return errors.New("v3: no such state " + column)
	}
	_, err := q.ExecContext(ctx, `INSERT INTO file_user_state (file_id, user_id, `+column+`) VALUES (?, ?, ?)
		ON CONFLICT (file_id, user_id) DO UPDATE SET `+column+` = excluded.`+column, fileID, userID, value)
	return err
}

// mergeProperties writes a key-value map onto the one kept: a null value
// takes its key away.
func mergeProperties(kept sql.NullString, changes map[string]*string) (any, error) {
	merged := map[string]string{}
	if kept.Valid {
		_ = json.Unmarshal([]byte(kept.String), &merged)
	}
	for key, value := range changes {
		if len(key)+lenOf(value) > 124 {
			return nil, invalid("The size of a property, its key and value, may be at most 124 bytes.")
		}
		if value == nil {
			delete(merged, key)
		} else {
			merged[key] = *value
		}
	}
	if len(merged) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(merged)
	return string(encoded), err
}

func lenOf(value *string) int {
	if value == nil {
		return 0
	}
	return len(*value)
}

// colorPattern is a folder color, #rrggbb.
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// folderColors are the colors a folder may take, Google's folderColorPalette
// as its picker lays them out, the one a folder has before it is given any last.
var folderColors = []string{
	"#ac725e", "#d06b64", "#f83a22", "#fa573c", "#ff7537", "#ffad46", "#fad165", "#fbe983",
	"#b3dc6c", "#7bd148", "#16a765", "#42d692", "#92e1c0", "#9fe1e7", "#9fc6e7", "#4986e7",
	"#9a9cff", "#b99aff", "#a47ae2", "#cd74e6", "#f691b2", "#cca6ac", "#cabdbf", "#8f8f8f",
}

// folderColor is the palette's color nearest to one given, as Google keeps
// a color it doesn't have; false for what is no color.
func folderColor(given string) (string, bool) {
	if !colorPattern.MatchString(given) {
		return "", false
	}
	parts := func(color string) (at [3]int) {
		for index := range at {
			value, _ := strconv.ParseUint(color[1+2*index:3+2*index], 16, 8)
			at[index] = int(value)
		}
		return at
	}
	wanted, nearest, least := parts(given), "", -1
	for _, color := range folderColors {
		far := 0
		for index, value := range parts(color) {
			far += (value - wanted[index]) * (value - wanted[index])
		}
		if least < 0 || far < least {
			nearest, least = color, far
		}
	}
	return nearest, true
}

// writeTime reads a time a client writes, in the API's form.
func writeTime(text string) (string, error) {
	when, err := parseQueryTime(text)
	if err != nil {
		return "", invalid("Invalid value for a time: " + text)
	}
	return when, nil
}
