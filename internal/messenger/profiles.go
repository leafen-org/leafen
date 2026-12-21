package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif" // photos may come as GIF
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // and as WebP

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
)

// Profiles, as Slack's Web API answers them: users.profile.get and
// users.profile.set (real and display name, title, phone, pronouns, how the
// name is said, the day one started, the status), users.setPhoto (a square
// cut of the picture, kept at photoSide pixels) and users.deletePhoto; every
// change goes to the workspace as user_change. A photo is served at an
// address no one can guess (/messenger/photos/<key>), as Slack's are, so it
// shows wherever the person's name does.

const (
	photoSide = 512
	// photoMost is the most a picture uploaded for a person, a workspace's
	// logo, an emoji, an app or a workflow may weigh, as Slack's 10 MB.
	photoMost = 10 << 20
)

func (w *web) registerProfiles(api *slackapi.API) {
	w.registerNameRecordings(api)
	api.Handle("users.profile.get", reading(w.profileGet))
	api.Handle("team.profile.get", reading(w.teamProfile))
	api.Handle("team.profile.set", changing(w.teamProfileSet))
	api.Handle("users.profile.set", changing(w.profileSet))
	api.Handle("users.setPhoto", slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.setPhoto})
	api.Handle("users.deletePhoto", changing(w.deletePhoto))
}

// appPicture is the photo of an app without a picture of its own.
const appPicture = "app"

// photoURL is where a profile's photo is served, "" when it has none.
func photoURL(profile store.Profile) string {
	if profile.PhotoKey == "" {
		return ""
	}
	_, name, _ := strings.Cut(profile.PhotoKey, "/")
	return Prefix + "photos/" + name
}

// profileObject is a person's profile as Slack's Web API writes it.
func profileObject(workspace store.Workspace, person store.Person) map[string]any {
	profile := person.Profile
	text, canonical, emoji, expires := statusNow(profile, time.Now())
	object := map[string]any{
		"real_name": person.RealName, "real_name_normalized": person.RealName,
		"display_name": person.DisplayName, "display_name_normalized": person.DisplayName,
		"title": profile.Title, "phone": profile.Phone, "pronouns": profile.Pronouns, "email": profile.Email,
		"name_pronunciation": profile.NamePronunciation, "start_date": profile.StartDate,
		"status_text": text, "status_text_canonical": canonical, "status_emoji": emoji, "status_expiration": expires,
		"team": workspace.ID, "avatar_hash": "",
	}
	if url := photoURL(profile); url != "" {
		object["avatar_hash"] = strconv.FormatInt(profile.PhotoChanged, 36)
		object["is_custom_image"] = true
		for _, side := range []string{"24", "32", "48", "72", "192", "512", "1024", "original"} {
			object["image_"+side] = url
		}
	}
	if url := photoURL(store.Profile{PhotoKey: profile.OutsidePhotoKey}); url != "" {
		object["outside_image_512"] = url
	}
	if recording := nameRecordingObject(profile.NameRecording); recording != nil {
		object["name_recording"] = recording
	}
	// An app's bot says its app, and its ID as a bot, its app taken out or not.
	if person.App != "" {
		object["api_app_id"] = person.App
	}
	if person.Bot.ID != "" {
		object["bot_id"] = person.Bot.ID
	}
	return object
}

// zoneOf is a person's time zone as Slack's user object writes it: its
// name, label and offset from UTC in seconds now.
func zoneOf(name string, now time.Time) (string, string, int) {
	zone, err := time.LoadLocation(name)
	if name == "" || err != nil {
		zone, name = time.Local, time.Local.String()
	}
	label, offset := now.In(zone).Zone()
	return name, label, offset
}

func (w *web) profileGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "user")
	if id == "" {
		id = me.user.ID
	}
	person, err := me.data.PersonByID(ctx, me.workspace, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("user_not_found")
	}
	if err != nil {
		return nil, err
	}
	// One a guest doesn't see is no one to them (guests_people.go).
	if seen, err := seesPerson(ctx, me, person.PK); err != nil {
		return nil, err
	} else if !seen {
		return nil, slackapi.Refuse("user_not_found")
	}
	profile := profileObject(me.workspace, person)
	values, err := me.data.ProfileValues(ctx, person.PK, me.workspace.Org)
	if err == nil {
		err = w.directoryValues(ctx, me, person, values)
	}
	profile["fields"] = values
	return slackapi.Result{"profile": profile}, err
}

// profileLimits are the most letters each field may hold.
var profileLimits = map[string]int{
	"real_name": 80, "display_name": 80, "title": 150, "phone": 50, "pronouns": 50, "name_pronunciation": 150,
	"start_date": 10, "status_text": 100, "status_emoji": 100,
}

var (
	emojiName = regexp.MustCompile(`^:[\p{Ll}\p{Lo}\p{N}_+'-]+(::skin-tone-[2-6])?:$`)
	dayForm   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func (w *web) profileSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// Whose profile it is: the caller's, or a member's an administrator
	// changes for them (profile_others.go).
	whose := me.user.PK
	if id := arg(call, "user"); id != "" && id != me.user.ID {
		other, err := w.otherProfile(ctx, call, me, id)
		if err != nil {
			return nil, err
		}
		whose = other.PK
	}
	fields := map[string]any{}
	switch profile := call.Args["profile"].(type) {
	case map[string]any:
		fields = profile
	case string:
		if strings.TrimSpace(profile) != "" && json.Unmarshal([]byte(profile), &fields) != nil {
			return nil, slackapi.Refuse("invalid_profile")
		}
	}
	if name := arg(call, "name"); name != "" {
		fields[name] = arg(call, "value")
	}
	if len(fields) == 0 {
		return nil, slackapi.Refuse("invalid_profile")
	}
	var own map[string]store.ProfileValue
	if given, ok := fields["fields"]; ok {
		delete(fields, "fields")
		if own, err = w.profileValues(ctx, me, given); err != nil {
			return nil, err
		}
	}
	edit := store.ProfileEdit{}
	text := func(name string) (*string, error) {
		value, ok := fields[name]
		if !ok {
			return nil, nil
		}
		said, _ := value.(string)
		said = strings.TrimSpace(said)
		if utf8.RuneCountInString(said) > profileLimits[name] {
			return nil, slackapi.Refuse("invalid_profile")
		}
		return &said, nil
	}
	for name, place := range map[string]**string{
		"real_name": &edit.RealName, "display_name": &edit.DisplayName, "title": &edit.Title, "phone": &edit.Phone,
		"pronouns": &edit.Pronouns, "name_pronunciation": &edit.NamePronunciation, "start_date": &edit.StartDate,
		"status_text": &edit.StatusText, "status_emoji": &edit.StatusEmoji,
	} {
		if *place, err = text(name); err != nil {
			return nil, err
		}
	}
	// A field it doesn't know is passed over, as Slack's: the profile is
	// answered as it stands.
	if edit.RealName != nil && *edit.RealName == "" {
		return nil, slackapi.Refuse("invalid_name_required")
	}
	if edit.StatusEmoji != nil && *edit.StatusEmoji != "" && !emojiName.MatchString(*edit.StatusEmoji) {
		return nil, slackapi.Refuse("profile_set_failed")
	}
	if edit.StartDate != nil && *edit.StartDate != "" {
		if _, err := time.Parse("2006-01-02", *edit.StartDate); !dayForm.MatchString(*edit.StartDate) || err != nil {
			return nil, slackapi.Refuse("invalid_profile")
		}
	}
	if value, ok := fields["status_expiration"]; ok {
		var expires int64
		switch number := value.(type) {
		case float64:
			expires = int64(number)
		case string:
			expires, _ = strconv.ParseInt(number, 10, 64)
		}
		if expires < 0 {
			return nil, slackapi.Refuse("invalid_profile")
		}
		edit.StatusExpires = &expires
	}
	if name, ok := fields["status_text_canonical"].(string); ok {
		name = canonicalStatus(name)
		edit.StatusCanonical = &name
	}
	fillStatus(&edit)
	paused := false
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.EditProfile(whose, me.workspace.Org, edit, w.now()); err != nil {
			return err
		}
		for field, value := range own {
			if err := writer.SetProfileValue(whose, field, value); err != nil {
				return err
			}
		}
		if whose != me.user.PK {
			return nil
		}
		var err error
		paused, err = pauseWithStatus(writer, me.user.PK, edit, flag(call, "pause_notifications"))
		return err
	}); err != nil {
		return nil, err
	}
	if paused {
		if _, err := w.announceDND(ctx, me); err != nil {
			return nil, err
		}
	}
	// Their profile changed, and their status with it when it was set.
	also := []string{profileChanged}
	if edit.StatusText != nil || edit.StatusEmoji != nil || edit.StatusExpires != nil || edit.StatusCanonical != nil {
		also = append(also, statusChanged)
	}
	person, err := w.personChanged(ctx, me, whose, also...)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"profile": profileObject(me.workspace, person)}, nil
}

// announceUser tells the person's workspace how they stand now
// (user_change) and says it.
func (w *web) announceUser(ctx context.Context, me caller) (store.Person, error) {
	return w.personChanged(ctx, me, me.user.PK)
}

// announceStatus is announceUser for a person whose status changed: the
// apps hear it as their profile and their status changed too, as Slack's.
func (w *web) announceStatus(ctx context.Context, me caller) (store.Person, error) {
	return w.personChanged(ctx, me, me.user.PK, profileChanged, statusChanged)
}

// What changed of a person besides their user_change, by the name an app
// hears it by (alsoKey): their profile, and of it their status.
const (
	profileChanged = "user_profile_changed"
	statusChanged  = "user_status_changed"
)

// personChanged is announceUser for anyone of the workspace's, a workflow's
// bot among them, with what else changed of them (profileChanged,
// statusChanged).
func (w *web) personChanged(ctx context.Context, me caller, user int64, also ...string) (store.Person, error) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{user})
	if err != nil {
		return store.Person{}, err
	}
	person, ok := people[user]
	if !ok {
		return person, store.ErrNotFound
	}
	event := realtime.Event{"type": "user_change", "user": userObject(me.workspace, person), "cache_ts": w.now().Unix()}
	if len(also) > 0 {
		event[alsoKey] = also
	}
	w.sendPersonToOrg(ctx, me, person.PK, event)
	return person, nil
}

// mostPixels is the most pixels an uploaded picture may have, as the
// drive's: past it the picture is refused before it is unpacked.
const mostPixels = 40_000_000

// decodeWithin unpacks an uploaded picture once its size, read from its
// head, is within mostPixels: a small file may say it is tens of thousands
// of pixels a side, and unpacked first it would take the server's memory
// before its size could be seen. Past the limit it is too_large, as Slack
// says of a picture too big; one that can't be read is bad_image.
func decodeWithin(raw []byte) (image.Image, string, error) { return decodeFrom(bytes.NewReader(raw)) }

// decodeFrom is decodeWithin of a picture read where it is kept — an upload
// past what is held in memory waits in a file —, never all of it read in first.
func decodeFrom(file io.ReadSeeker) (image.Image, string, error) {
	config, kind, err := image.DecodeConfig(file)
	if err != nil || config.Width < 1 || config.Height < 1 {
		return nil, "", slackapi.Refuse("bad_image")
	}
	if config.Width*config.Height > mostPixels {
		return nil, kind, slackapi.Refuse("too_large")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, kind, err
	}
	picture, kind, err := image.Decode(file)
	if err != nil {
		return nil, kind, slackapi.Refuse("bad_image")
	}
	if bounds := picture.Bounds(); bounds.Dx() < 1 || bounds.Dy() < 1 || bounds.Dx()*bounds.Dy() > mostPixels {
		return nil, kind, slackapi.Refuse("bad_image")
	}
	return picture, kind, nil
}

// readPhoto reads an uploaded picture, cuts the square asked of it (crop_x,
// crop_y, crop_w, else its middle) and gives it photoSide pixels a side, as
// PNG.
func readPhoto(call *slackapi.Call) ([]byte, error) {
	form := call.Request.MultipartForm
	if form == nil || len(form.File["image"]) == 0 {
		return nil, slackapi.Refuse("no_image")
	}
	header := form.File["image"][0]
	if header.Size > photoMost {
		return nil, slackapi.Refuse("too_large")
	}
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	picture, _, err := decodeFrom(file)
	if err != nil {
		return nil, err
	}
	bounds := picture.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	x, y := bounds.Min.X+(bounds.Dx()-side)/2, bounds.Min.Y+(bounds.Dy()-side)/2
	if width, err := strconv.Atoi(arg(call, "crop_w")); err == nil && width > 0 {
		cropX, _ := strconv.Atoi(arg(call, "crop_x"))
		cropY, _ := strconv.Atoi(arg(call, "crop_y"))
		if cropX < 0 || cropY < 0 || cropX+width > bounds.Dx() || cropY+width > bounds.Dy() {
			return nil, slackapi.Refuse("invalid_crop")
		}
		x, y, side = bounds.Min.X+cropX, bounds.Min.Y+cropY, width
	}
	return squareOf(picture, x, y, side)
}

// squareOf is a square of a picture as photos are kept.
func squareOf(picture image.Image, x, y, side int) ([]byte, error) {
	out := image.NewRGBA(image.Rect(0, 0, photoSide, photoSide))
	draw.CatmullRom.Scale(out, out.Bounds(), picture, image.Rect(x, y, x+side, y+side), draw.Src, nil)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, out); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

// putPhoto puts the picture a call uploads on someone's profile — the
// caller's, or the bot's of a workflow they manage.
func (w *web) putPhoto(ctx context.Context, me caller, who store.User, call *slackapi.Call) (slackapi.Result, error) {
	key, err := w.keepPhoto(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.changePhoto(ctx, me, who, key)
}

// keepPhoto stores the picture a call uploads, a square, and answers its
// key.
func (w *web) keepPhoto(ctx context.Context, call *slackapi.Call) (string, error) {
	photo, err := readPhoto(call)
	if err != nil {
		return "", err
	}
	return w.putInArea(ctx, photo)
}

// putInArea keeps a photo's bytes in the messenger's file area and answers their key.
func (w *web) putInArea(ctx context.Context, photo []byte) (string, error) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return "", slackapi.Refuse("service_unavailable")
	}
	stored, err := area.Put(ctx, bytes.NewReader(photo), int64(len(photo)))
	return stored.Key, err
}

// dropPhoto lets a stored picture nobody has any more go.
func (w *web) dropPhoto(ctx context.Context, data *store.Store, key string) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if key != "" && area != nil && !data.PhotoTaken(key) {
		_ = area.Delete(context.WithoutCancel(ctx), key)
	}
}

// changePhoto puts a stored photo on someone's profile ("" none), lets
// the one it replaces go and tells the workspace.
func (w *web) changePhoto(ctx context.Context, me caller, who store.User, key string) (slackapi.Result, error) {
	var old string
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		old, err = writer.SetPhoto(who.PK, me.workspace.Org, key, w.now())
		return err
	})
	if err != nil {
		w.dropPhoto(ctx, me.data, key)
		return nil, err
	}
	w.dropPhoto(ctx, me.data, old)
	person, err := w.personChanged(ctx, me, who.PK, profileChanged)
	if err != nil {
		return nil, err
	}
	profile := profileObject(me.workspace, person)
	return slackapi.Result{"profile": map[string]any{"avatar_hash": profile["avatar_hash"], "image_512": profile["image_512"]}}, nil
}

// servePhoto answers a profile photo at its address.
func (w *web) servePhoto(response http.ResponseWriter, request *http.Request) {
	name := request.PathValue("key")
	if name == appPicture {
		http.Redirect(response, request, "/icon-96.png", http.StatusFound)
		return
	}
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if len(name) != 32 || data == nil || area == nil {
		http.NotFound(response, request)
		return
	}
	key := name[:2] + "/" + name
	if !data.PhotoTaken(key) {
		http.NotFound(response, request)
		return
	}
	photo, err := area.Open(request.Context(), key)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer photo.Close()
	response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: "photo.png", Type: "image/png", Modified: photo.ModTime()}, false, photo); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}
