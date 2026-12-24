package messenger

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif" // an emoji may be a GIF, still or moving
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/image/draw"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
)

// The emoji an organization's people add: pictures of their own, and other
// names for an emoji. Anyone but a guest adds one; whoever added it or an
// administrator takes it away.
func (w *web) registerEmoji(api *slackapi.API) {
	api.Handle(emojiListMethod, reading(w.emojiList))
	api.Handle(emojiAdminListMethod, reading(w.emojiAdminList))
	api.Handle(emojiAddMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.emojiAdd})
	api.Handle(emojiRemoveMethod, changing(w.emojiRemove))
	api.Handle(adminEmojiListMethod, reading(w.adminEmojiList))
	api.Handle(adminEmojiAddMethod, changing(w.adminEmojiAdd))
	api.Handle(adminEmojiAddAliasMethod, changing(w.adminEmojiAlias))
	api.Handle(adminEmojiRemoveMethod, changing(w.adminEmojiRemove))
	api.Handle(adminEmojiRenameMethod, changing(w.adminEmojiRename))
}

const (
	// emojiSide is how large an emoji's picture is kept.
	emojiSide = 128
	// emojiMoving is how much a moving picture weighs at most: it is kept as
	// it came.
	emojiMoving = 128 << 10
)

// ownEmoji is what an emoji of one's own may be called.
// 100 letters at most, counted apart (bounded_rules.go).
var ownEmoji = boundedRule{rule: regexp.MustCompile(`^[\p{L}\p{M}\p{N}_'-]+$`), most: 100}

func emojiAddress(one store.Emoji) string {
	if one.AliasFor != "" {
		return "alias:" + one.AliasFor
	}
	_, name, _ := strings.Cut(one.ImageKey, "/")
	return Prefix + "emoji/" + name
}

func (w *web) emojiList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Emojis(ctx, me.workspace.Org)
	own := map[string]string{}
	for _, one := range list {
		own[one.Name] = emojiAddress(one)
	}
	return slackapi.Answer(emojiListWire{Emoji: own, CacheTS: store.TS(w.now().UnixMicro())}), err
}

func (w *web) emojiAdminList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Emojis(ctx, me.workspace.Org)
	objects := []ownEmojiWire{}
	for _, one := range list {
		objects = append(objects, ownEmojiWire{Name: one.Name, URL: emojiAddress(one), IsAlias: one.AliasFor != "", AliasFor: one.AliasFor, Created: one.CreatedAt, UserID: one.By,
			CanDelete: isAdmin(person.Role) || one.By == me.user.ID})
	}
	return slackapi.Answer(emojiAdminListWire{Emoji: objects}), err
}

// emojiAdd adds an emoji: a picture (image), or another name of one that is
// there (mode alias, alias_for).
func (w *web) emojiAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.newEmoji(ctx, call)
	if err != nil {
		return nil, err
	}
	if arg(call, "mode") == "alias" {
		one.AliasFor = strings.Trim(arg(call, "alias_for"), ":")
		// A name of a name stands for what that one does.
		other, err := me.data.EmojiNamed(ctx, me.workspace.Org, one.AliasFor)
		if err == nil && other.AliasFor != "" {
			one.AliasFor = other.AliasFor
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if one.AliasFor == "" || !emojiRule.MatchString(one.AliasFor) && errors.Is(err, store.ErrNotFound) {
			return nil, slackapi.Refuse("emoji_not_found")
		}
		return w.keepEmoji(ctx, me, one)
	}
	picture, err := readEmoji(call)
	if err != nil {
		return nil, err
	}
	return w.keepEmojiPicture(ctx, me, one, picture)
}

// keepEmojiPicture keeps an emoji's picture, made ready (emojiPicture), in
// the server's large-file folder and the emoji with it.
func (w *web) keepEmojiPicture(ctx context.Context, me caller, one store.Emoji, picture []byte) (slackapi.Result, error) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	stored, err := area.Put(ctx, bytes.NewReader(picture), int64(len(picture)))
	if err != nil {
		return nil, err
	}
	one.ImageKey = stored.Key
	result, err := w.keepEmoji(ctx, me, one)
	if err != nil && !me.data.EmojiPicture(stored.Key) {
		_ = area.Delete(context.WithoutCancel(ctx), stored.Key)
	}
	return result, err
}

// emojiFree refuses a name an emoji may not have, or one that is taken.
func (w *web) emojiFree(ctx context.Context, me caller, name string) error {
	if !ownEmoji.MatchString(name) {
		return slackapi.Refuse("error_bad_name_i18n")
	}
	_, err := me.data.EmojiNamed(ctx, me.workspace.Org, name)
	if err == nil {
		return slackapi.Refuse("error_name_taken")
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

func (w *web) keepEmoji(ctx context.Context, me caller, one store.Emoji) (slackapi.Result, error) {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AddEmoji(me.workspace.Org, me.user.PK, one, w.now()) }); err != nil {
		return nil, err
	}
	w.sendToWholeOrg(ctx, me, realtime.Event(slackapi.Fields(emojiChangedEventWire{Type: emojiChangedEvent, Subtype: "add", Name: one.Name, Value: emojiAddress(one),
		EventTS: store.TS(w.now().UnixMicro())})))
	return slackapi.Answer(emojiAddedWire{Name: one.Name, URL: emojiAddress(one)}), nil
}

// readEmoji is the picture a call carries as an emoji's: a still one made to
// fit, a moving one as it is.
func readEmoji(call *slackapi.Call) ([]byte, error) {
	form := call.Request.MultipartForm
	if form == nil || len(form.File["image"]) == 0 {
		return nil, slackapi.Refuse("no_image_uploaded")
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
	raw, err := io.ReadAll(io.LimitReader(file, photoMost))
	if err != nil {
		return nil, err
	}
	return emojiPicture(raw)
}

// emojiPicture is an emoji's picture as it is kept: a moving one as it came,
// within its weight; any other drawn square at the emoji's size.
func emojiPicture(raw []byte) ([]byte, error) {
	// A moving one is kept as it came, so its bytes are weighed first.
	if _, kind, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && kind == "gif" && len(raw) > emojiMoving {
		return nil, slackapi.Refuse("too_large")
	}
	picture, kind, err := decodeWithin(raw)
	if err != nil {
		return nil, err
	}
	if kind == "gif" {
		return raw, nil
	}
	bounds := picture.Bounds()
	large := max(bounds.Dx(), bounds.Dy())
	width, height := max(1, bounds.Dx()*emojiSide/large), max(1, bounds.Dy()*emojiSide/large)
	out := image.NewRGBA(image.Rect(0, 0, emojiSide, emojiSide))
	x, y := (emojiSide-width)/2, (emojiSide-height)/2
	draw.CatmullRom.Scale(out, image.Rect(x, y, x+width, y+height), picture, bounds, draw.Src, nil)
	var encoded bytes.Buffer
	err = png.Encode(&encoded, out)
	return encoded.Bytes(), err
}

func (w *web) emojiRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.ownEmoji(ctx, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.dropEmoji(ctx, me, one)
}

// newEmoji is the emoji an emoji.add makes, by the name it is given: one
// nobody has, by someone who may make one.
func (w *web) newEmoji(ctx context.Context, call *slackapi.Call) (caller, store.Emoji, error) {
	one := store.Emoji{Name: strings.ToLower(strings.Trim(arg(call, "name"), ":"))}
	me, admin, err := w.appMaker(ctx, call)
	if err == nil {
		err = w.allowed(ctx, me, admin, func(set rules) string { return set.Emoji })
	}
	if err == nil {
		err = w.emojiFree(ctx, me, one.Name)
	}
	return me, one, err
}

// ownEmoji is the emoji an emoji.remove takes away: one of the caller's own,
// or any as an administrator.
func (w *web) ownEmoji(ctx context.Context, call *slackapi.Call) (caller, store.Emoji, error) {
	me, admin, err := w.appMaker(ctx, call)
	if err != nil {
		return me, store.Emoji{}, err
	}
	one, err := me.data.EmojiNamed(ctx, me.workspace.Org, strings.Trim(arg(call, "name"), ":"))
	if err != nil {
		return me, one, found(err, "emoji_not_found")
	}
	if !admin && one.By != me.user.ID {
		err = slackapi.Refuse("no_permission")
	}
	return me, one, err
}

func (w *web) dropEmoji(ctx context.Context, me caller, one store.Emoji) error {
	gone := []string{one.Name}
	list, err := me.data.Emojis(ctx, me.workspace.Org)
	if err != nil {
		return err
	}
	for _, other := range list {
		if other.AliasFor == one.Name {
			gone = append(gone, other.Name)
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.RemoveEmoji(me.workspace.Org, one.Name) }); err != nil {
		return err
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if one.ImageKey != "" && area != nil && !me.data.EmojiPicture(one.ImageKey) {
		_ = area.Delete(context.WithoutCancel(ctx), one.ImageKey)
	}
	w.sendToWholeOrg(ctx, me, realtime.Event(slackapi.Fields(emojiChangedEventWire{Type: emojiChangedEvent, Subtype: "remove", Names: gone, EventTS: store.TS(w.now().UnixMicro())})))
	return nil
}

// serveEmoji answers an emoji's picture at its address.
func (w *web) serveEmoji(response http.ResponseWriter, request *http.Request) {
	name, data := request.PathValue("key"), w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if len(name) != 32 || data == nil || area == nil || !data.EmojiPicture(name[:2]+"/"+name) {
		http.NotFound(response, request)
		return
	}
	picture, err := area.Open(request.Context(), name[:2]+"/"+name)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer picture.Close()
	start := make([]byte, 6)
	if _, err := io.ReadFull(picture, start); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
		return
	}
	if _, err := picture.Seek(0, io.SeekStart); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
		return
	}
	kind := "image/png"
	if string(start[:4]) == "GIF8" {
		kind = "image/gif"
	}
	response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: "emoji", Type: kind, Modified: picture.ModTime()}, false, picture); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}

// adminOf is a call's caller as an administrator.
func (w *web) adminOf(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, admin, err := w.appMaker(ctx, call)
	if err == nil && !admin {
		err = slackapi.Refuse("not_an_admin")
	}
	return me, err
}

func (w *web) adminEmojiList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Emojis(ctx, me.workspace.Org)
	own := map[string]adminEmojiWire{}
	for _, one := range list {
		own[one.Name] = adminEmojiWire{URL: emojiAddress(one), DateCreated: one.CreatedAt, UploadedBy: one.By}
	}
	return slackapi.Answer(adminEmojiListWire{Emoji: own}), err
}

// adminEmojiAdd is Slack's admin.emoji.add: an emoji (name) of the picture at
// an address (url), fetched as the apps' requests are — never one of the
// server's own network or a private one — and kept as an uploaded one.
func (w *web) adminEmojiAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one := store.Emoji{Name: strings.ToLower(strings.Trim(arg(call, "name"), ":"))}
	if one.Name == "" {
		return nil, slackapi.Refuse("error_missing_name")
	}
	if err := w.emojiFree(ctx, me, one.Name); err != nil {
		return nil, err
	}
	address, err := url.Parse(arg(call, "url"))
	if err != nil || address.Scheme != "https" && address.Scheme != "http" || address.Host == "" {
		return nil, slackapi.Refuse("error_bad_upload")
	}
	fetch, cancel := context.WithTimeout(ctx, appWait)
	defer cancel()
	request, err := http.NewRequestWithContext(fetch, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, slackapi.Refuse("error_bad_upload")
	}
	response, err := w.appClient.Do(request)
	if err != nil {
		return nil, slackapi.Refuse("error_bad_upload")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, slackapi.Refuse("error_bad_upload")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, photoMost+1))
	if err != nil {
		return nil, slackapi.Refuse("error_bad_upload")
	}
	if len(raw) > photoMost {
		return nil, slackapi.Refuse("error_too_big")
	}
	picture, err := emojiPicture(raw)
	if err != nil {
		return nil, err
	}
	return w.keepEmojiPicture(ctx, me, one, picture)
}

func (w *web) adminEmojiAlias(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.adminOf(ctx, call); err != nil {
		return nil, err
	}
	call.Args["mode"] = "alias"
	return w.emojiAdd(ctx, call)
}

func (w *web) adminEmojiRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.adminOf(ctx, call); err != nil {
		return nil, err
	}
	return w.emojiRemove(ctx, call)
}

func (w *web) adminEmojiRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one, err := me.data.EmojiNamed(ctx, me.workspace.Org, strings.Trim(arg(call, "name"), ":"))
	if err != nil {
		return nil, found(err, "emoji_not_found")
	}
	to := strings.ToLower(strings.Trim(arg(call, "new_name"), ":"))
	if err := w.emojiFree(ctx, me, to); err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.RenameEmoji(me.workspace.Org, one.Name, to) }); err != nil {
		return nil, err
	}
	was := one.Name
	one.Name = to
	w.sendToWholeOrg(ctx, me, realtime.Event(slackapi.Fields(emojiChangedEventWire{Type: emojiChangedEvent, Subtype: "rename", OldName: was, NewName: to, Value: emojiAddress(one),
		EventTS: store.TS(w.now().UnixMicro())})))
	return slackapi.Result{}, nil
}
