package messenger

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// What files and canvases say is looked over by the rules as messages are: a
// file's words once it is shared on a message, a canvas's as it is given to
// others and then what changes in it. Pictures, video, sound, files' names,
// lists, files kept elsewhere and canvases in channels shared with other
// organizations aren't. Reading a file takes a while, so each is looked over
// beside the requests, one at a time, from what the write that shared it wrote
// down (store/dlp_files.go). One a rule hides nobody opens until an
// administrator shows it again.

// lookTries is how often reading a file is tried, and lookAgain how long
// after the first failure the next one is, doubling.
const (
	lookTries = 5
	lookAgain = time.Minute
)

// fileLooks looks files over, one at a time.
type fileLooks struct {
	web  *web
	turn sync.Mutex
}

// looksWait says that a kept write left a file to look over.
func (service *Service) looksWait() {
	select {
	case service.looks <- struct{}{}:
	default:
	}
}

// run looks over what waits for as long as the file is open.
func (looks *fileLooks) run() {
	w := looks.web
	for {
		if data := w.service.Data(); data != nil && looks.next(w.loops.ctx(), data) {
			select {
			case <-w.loops.over():
				return
			default:
				continue
			}
		}
		select {
		case <-w.loops.over():
			return
		case <-w.service.looks:
		case <-time.After(lookAgain):
		}
	}
}

// next looks over the first file due; false for none, and for one that
// couldn't be let go of, so it isn't looked over again and again at once.
func (looks *fileLooks) next(ctx context.Context, data *store.Store) bool {
	looks.turn.Lock()
	defer looks.turn.Unlock()
	one, err := data.NextLook(ctx, looks.web.now())
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			guard.Failed("files to look over read", err)
		}
		return false
	}
	_, unkept := looks.settle(ctx, data, one)
	return unkept == nil
}

// settle looks a file over and lets go of it, or has it tried again later:
// why it couldn't be read, and why that couldn't be kept.
func (looks *fileLooks) settle(ctx context.Context, data *store.Store, one store.Look) (unread, unkept error) {
	unread = looks.web.lookOver(ctx, data, one)
	if ctx.Err() != nil {
		return unread, ctx.Err()
	}
	guard.Failed("file looked over", unread)
	return unread, data.Write(ctx, func(writer *store.Writer) error {
		if unread != nil && one.Tries+1 < lookTries {
			return writer.LookLater(one.Seq, looks.web.now().Add(lookAgain<<one.Tries))
		}
		return writer.Looked(one.Seq)
	})
}

// now looks a file over at once where it waits, and is the file as it
// stands then: for what would take it out of the server for good.
func (looks *fileLooks) now(ctx context.Context, data *store.Store, file store.File) (store.File, error) {
	looks.turn.Lock()
	defer looks.turn.Unlock()
	waiting, err := data.LooksAt(ctx, file.PK)
	if err != nil {
		return file, err
	}
	for _, one := range waiting {
		if unread, unkept := looks.settle(ctx, data, one); unread != nil || unkept != nil {
			return file, errors.Join(unread, unkept)
		}
	}
	return data.FileByPK(ctx, file.PK)
}

// lookOver looks over a file that waits.
func (w *web) lookOver(ctx context.Context, data *store.Store, one store.Look) error {
	file, err := data.FileByPK(ctx, one.File)
	if errors.Is(err, store.ErrNotFound) || err == nil && (file.Deleted || file.Hidden) {
		return nil
	} else if err != nil {
		return err
	}
	if file.Filetype == store.CanvasFiletype {
		canvas, err := data.CanvasOf(ctx, file.PK)
		if err != nil {
			return goneNow(err)
		}
		return w.catchFile(ctx, data, file, func() ([]store.DLPAlert, error) {
			return w.canvasCaught(ctx, data, file, canvas.EditedBy, "", canvas.Words)
		})
	}
	channel, err := lookedIn(ctx, data, file, one)
	if err != nil || channel.Kind == "" {
		return goneNow(err)
	}
	rules, err := w.dlp.of(ctx, data, file.Org)
	if err != nil {
		return err
	}
	// What a rule found in a file it found wherever else the file goes.
	told, err := data.DLPRulesOnFile(ctx, file.PK, w.alertsSince())
	if err != nil {
		return err
	}
	rules = slices.DeleteFunc(rulesIn(rules, channel), func(one dlpReady) bool {
		_, already := told[one.rule.ID]
		return already
	})
	return w.catchFile(ctx, data, file, func() ([]store.DLPAlert, error) {
		return w.foundInFile(ctx, rules, sayingFile{key: file.StoredKey, name: file.Name, mimetype: file.Mimetype, size: file.Size},
			store.DLPAlert{Conversation: channel.PK, TS: one.TS, File: file.PK, User: one.User})
	})
}

// lookedIn is the conversation a file waiting to be looked over is in: its
// message's, or — of one in a comment — that of the canvas or the list
// commented on (canvasPlace), of no kind for one its owner alone opens.
func lookedIn(ctx context.Context, data *store.Store, file store.File, one store.Look) (store.Channel, error) {
	if one.Conversation != 0 {
		return data.ChannelByPK(ctx, 0, one.Conversation)
	}
	comments, err := data.CommentsWith(ctx, file.PK)
	if err != nil {
		return store.Channel{}, err
	}
	for _, comment := range comments {
		on, err := data.FileByPK(ctx, comment.File)
		if err != nil {
			return store.Channel{}, err
		}
		if place, _, err := canvasPlace(ctx, data, on); err != nil || place.Kind != "" {
			return place, err
		}
	}
	return store.Channel{}, nil
}

// goneNow is no error for what went while it waited.
func goneNow(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// rulesIn are the rules that look in a conversation of a channel's kind, a
// list of their own.
func rulesIn(rules []dlpReady, channel store.Channel) []dlpReady {
	open := channel.Kind == "public" || channel.Kind == "private"
	return slices.DeleteFunc(slices.Clone(rules), func(one dlpReady) bool { return !open && !one.finder.conditions.Direct })
}

// catchFile keeps what the rules find in a file, hides it where one says so
// and tells those it reaches.
func (w *web) catchFile(ctx context.Context, data *store.Store, file store.File, look func() ([]store.DLPAlert, error)) error {
	alerts, err := look()
	if err != nil || len(alerts) == 0 {
		return err
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return keepCaught(writer, file, alerts) }); err != nil {
		return err
	}
	w.fileCaught(ctx, data, file, alerts)
	return nil
}

// hides says whether an alert hides what it is of.
func hides(alert store.DLPAlert) bool { return alert.Action == "tombstone" }

func keepCaught(writer *store.Writer, file store.File, alerts []store.DLPAlert) error {
	for _, alert := range alerts {
		if err := writer.AddDLPAlert(alert); err != nil {
			return err
		}
	}
	if !slices.ContainsFunc(alerts, hides) {
		return nil
	}
	return writer.HideFile(file.PK, true)
}

// fileCaught tells whoever a file reaches that it is hidden, and the
// administrators that there is something to look over.
func (w *web) fileCaught(ctx context.Context, data *store.Store, file store.File, alerts []store.DLPAlert) {
	if slices.ContainsFunc(alerts, hides) {
		w.fileShownAnew(ctx, data, file)
	}
	workspaces := map[string]store.Workspace{}
	for _, alert := range alerts {
		if channel, err := data.ChannelByPK(ctx, 0, alert.Conversation); err == nil {
			for _, id := range channel.Workspaces {
				workspaces[id] = store.Workspace{ID: id, Org: file.Org}
			}
		}
		if len(workspaces) > 0 {
			break
		}
		theirs, _ := data.MemberOf(ctx, alert.User)
		for _, one := range theirs {
			workspaces[one.ID] = one
		}
	}
	for _, workspace := range workspaces {
		w.toAdministrators(ctx, caller{data: data, workspace: workspace}, realtime.Event{"type": "dlp_alert"})
	}
}

// fileShownAnew has the screens that show a file draw it as it is now:
// hidden, or shown again. A canvas's open ones are asked again whether they
// may stay.
func (w *web) fileShownAnew(ctx context.Context, data *store.Store, file store.File) {
	if file.Given() {
		w.canvases.recheck(file.ID)
		return
	}
	if comments, err := data.CommentsWith(ctx, file.PK); err != nil {
		guard.Failed("hidden file told", err)
	} else {
		guard.Failed("hidden file told", w.fileLeftComments(ctx, caller{data: data, workspace: store.Workspace{Org: file.Org}}, comments))
	}
	shares, err := data.FileShares(ctx, file.PK)
	if err != nil {
		guard.Failed("hidden file told", err)
		return
	}
	for _, share := range shares {
		channel, err := data.ChannelByPK(ctx, 0, share.Conversation)
		if err != nil {
			continue
		}
		message, err := data.Message(ctx, share.Conversation, share.TS)
		if err != nil || message.Deleted {
			continue
		}
		people, err := data.PeopleByPK(ctx, store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, usersOf([]store.Stored{message}))
		if err != nil {
			continue
		}
		if accounts, err := data.MemberAccounts(ctx, channel.PK); err == nil {
			at, object := store.TS(w.now().UnixMicro()), w.messageWithFiles(ctx, message, people, firstWorkspace(channel))
			w.live.Send(accounts, realtime.Event{"type": "message", "subtype": "message_changed", "hidden": true, "channel": channel.ID, "channel_type": channelType(channel.Kind),
				"message": object, "previous_message": object, "ts": at, "event_ts": at})
		}
	}
}

// foundInFile are the alerts of a file's words, each as it is but for its
// rule and what that found.
func (w *web) foundInFile(ctx context.Context, rules []dlpReady, file sayingFile, as store.DLPAlert) ([]store.DLPAlert, error) {
	if len(rules) == 0 || file.size > leakMost || !file.mayHoldWords() {
		return nil, nil
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, errNotOpen
	}
	source, err := area.Open(ctx, file.key)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	found := []store.DLPAlert{}
	err = file.words(ctx, source, func(words string) bool {
		rules = slices.DeleteFunc(rules, func(one dlpReady) bool {
			what := one.finder.find(words)
			if what != "" {
				found = append(found, w.alertOf(one.rule, what, as))
			}
			return what != ""
		})
		return len(rules) > 0
	})
	return found, err
}

// alertOf is an alert of what a rule found.
func (w *web) alertOf(rule store.DLPRule, what string, as store.DLPAlert) store.DLPAlert {
	as.Rule, as.Action, as.Found, as.CreatedAt = rule.ID, rule.Action, covered(what), w.now().Unix()
	return as
}

// canvasCaught are the alerts of what a canvas says now and didn't before
// ("" for all of it): none while it is its owner's alone or in channels
// shared with other organizations alone, nor by a rule whose alert of it
// still waits — or, of all of it, one that gave any.
func (w *web) canvasCaught(ctx context.Context, data *store.Store, file store.File, by int64, before, now string) ([]store.DLPAlert, error) {
	rules, err := w.dlp.of(ctx, data, file.Org)
	if err != nil || len(rules) == 0 || before == now {
		return nil, err
	}
	place, at, err := canvasPlace(ctx, data, file)
	if err != nil || place.Kind == "" {
		return nil, err
	}
	told, err := data.DLPRulesOnFile(ctx, file.PK, w.alertsSince())
	if err != nil {
		return nil, err
	}
	found, part := []store.DLPAlert{}, changedPart(before, now)
	for _, one := range rulesIn(rules, place) {
		if waits, already := told[one.rule.ID]; waits || already && before == "" {
			continue
		}
		if what := one.finder.findNew(part, before); what != "" {
			found = append(found, w.alertOf(one.rule, what, store.DLPAlert{Conversation: at, File: file.PK, User: by}))
		}
	}
	return found, nil
}

// canvasPlace is where a canvas is, for the rules: a channel it is in, or a
// direct message or a person it was given to, none (a kind of "") where
// nobody else has it but in channels shared with other organizations. at is
// the conversation, 0 for none.
func canvasPlace(ctx context.Context, data *store.Store, file store.File) (place store.Channel, at int64, err error) {
	grants, err := data.FileGrants(ctx, file.PK)
	if err != nil {
		return place, 0, err
	}
	if file.Home != 0 {
		grants = append([]store.FileGrant{{Conversation: file.Home}}, grants...)
	}
	for _, grant := range grants {
		if grant.Conversation == 0 {
			place.Kind = cmpOr(place.Kind, "im")
			continue
		}
		channel, err := data.ChannelByPK(ctx, 0, grant.Conversation)
		if errors.Is(err, store.ErrNotFound) || err == nil && channel.ExtShared && !channel.Frozen {
			continue
		} else if err != nil {
			return place, 0, err
		}
		if channel.Kind == "public" || channel.Kind == "private" {
			return channel, channel.PK, nil
		}
		place, at = channel, channel.PK
	}
	if file.Everyone != "" {
		place.Kind = "public"
	}
	return place, at, nil
}

// mayLeave looks over a file's words before it goes to the server that
// keeps a channel, where nothing here can hide it afterwards.
func (w *web) mayLeave(ctx context.Context, me caller, channel store.Channel, file sayingFile) error {
	rules, err := w.dlp.of(ctx, me.data, me.workspace.Org)
	if err != nil || me.itself {
		return err
	}
	alerts, err := w.foundInFile(ctx, rulesIn(rules, channel), file, store.DLPAlert{Conversation: channel.PK, User: me.user.PK})
	if err != nil {
		return err
	}
	seen := caught{alerts: alerts, hidden: slices.ContainsFunc(alerts, hides)}
	if seen.hidden {
		return w.refuseCaught(ctx, me, seen)
	}
	return w.noteCaught(ctx, me, seen, 0)
}

// alertedFile is the file an alert is of, as the administrators' list shows
// it: one hidden with an address of their own to read it by, and a canvas's
// words.
func (w *web) alertedFile(ctx context.Context, data *store.Store, one store.DLPAlert, object map[string]any) error {
	if one.File == 0 {
		return nil
	}
	file, err := data.FileByPK(ctx, one.File)
	if err != nil {
		return goneNow(err)
	}
	about := map[string]any{"id": file.ID, "title": file.Title, "name": file.Name, "kind": "file"}
	object["file"] = about
	canvas := file.Filetype == store.CanvasFiletype
	if canvas {
		about["kind"] = "canvas"
	}
	if file.Deleted || !file.Hidden || one.ResolvedAt != 0 {
		return nil
	}
	if canvas {
		kept, err := data.CanvasOf(ctx, file.PK)
		object["text"] = cutTo(kept.Words, maxText)
		return goneNow(err)
	}
	about["url_private_download"] = w.lookLink(ctx, file)
	return nil
}

// resolveFile settles an alert of a file: dismissed, the file shown again,
// or deleted.
func (w *web) resolveFile(ctx context.Context, me caller, one store.DLPAlert, what string) error {
	file, err := me.data.FileByPK(ctx, one.File)
	if err != nil {
		return err
	}
	if what == "delete" && !file.Deleted {
		if err := w.deleteFile(ctx, caller{data: me.data, workspace: me.workspace, user: store.User{PK: one.User}}, file); err != nil {
			return err
		}
	}
	about := map[string]any{"type": "file", "file": map[string]any{"id": file.ID, "name": cmpOr(file.Title, file.Name), "filetype": file.Filetype}}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if what == "restore" {
			if err := writer.HideFile(file.PK, false); err != nil {
				return err
			}
		}
		if err := writer.ResolveDLPAlert(one.ID, me.user.PK, what, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, "dlp_violation_"+what, about, nil)
	}); err != nil {
		return err
	}
	if what == "restore" && !file.Deleted {
		w.fileShownAnew(ctx, me.data, file)
	}
	return nil
}

// lookLink is the address an administrator reads a hidden file by, for an
// hour: nobody else is told it.
func (w *web) lookLink(ctx context.Context, file store.File) string {
	return w.signedLink(ctx, "look:", file, time.Hour) + "&look=1&download=1"
}

// looksAtHidden says whether a request reads a hidden file by such an
// address.
func looksAtHidden(request *http.Request) bool { return request.URL.Query().Get("look") != "" }

// noteCaught keeps the alerts of what was said where another server keeps
// the conversation, by its time there (0 where it isn't known).
func (w *web) noteCaught(ctx context.Context, me caller, seen caught, ts int64) error {
	if len(seen.alerts) == 0 {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return seen.note(writer, ts) }); err != nil {
		return err
	}
	w.tellCaught(ctx, me, seen)
	return nil
}
