package messenger

import (
	"context"
	"math"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Keeping: what the workspaces' rules let go of, swept now and then (the
// settings' data retention, by the kind of conversation; files by their own
// rule).

// keepRules lets go of what is past its rule, conversation by conversation:
// each by a rule of its own, else by those of the workspaces it is in (the
// longest of them), a direct message — in no workspace — by the longest of
// its organization's, so no workspace's rule reaches another's
// conversations. Only what is past a rule is read.
func (w *web) keepRules(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	set, orgs := map[string]keeps{}, map[string][]store.Workspace{}
	for _, workspace := range workspaces {
		one, err := rulesOf(ctx, data, workspace.ID)
		if err != nil {
			// A rule unread lets nothing go by it.
			return
		}
		more, err := settingsOf(ctx, data, workspace.ID)
		if err != nil {
			return
		}
		set[workspace.ID] = keeps{rules: one, settings: more}
		orgs[workspace.Org] = append(orgs[workspace.Org], workspace)
	}
	for org, theirs := range orgs {
		w.keepOrg(ctx, data, org, theirs, set)
	}
	w.keepGone(ctx, data)
	w.dropUnrestored(ctx, data)
	// What released holds kept of deleted messages goes too, once a hold
	// changed (and once as the server starts).
	if !w.holdsSettled.Swap(true) {
		for _, drop := range []func(*store.Writer, int) (int64, error){(*store.Writer).DropReleased, (*store.Writer).ReleaseHeldFiles} {
			for went := int64(1); went > 0; {
				if data.Write(ctx, func(writer *store.Writer) (err error) {
					went, err = drop(writer, forgottenAtOnce)
					return err
				}) != nil {
					w.holdsSettled.Store(false)
					return
				}
			}
		}
	}
}

// keepRulesAlone is keepRules on its own, never twice at once: the
// schedule's other work goes on meanwhile.
func (w *web) keepRulesAlone() {
	if !w.keeping.CompareAndSwap(false, true) {
		return
	}
	defer w.keeping.Store(false)
	w.keepRules(context.Background())
}

// longest is the longer of two rules' days, 0 keeping for good; -1 is no
// rule yet.
func longest(one, other int) int {
	switch {
	case one < 0:
		return other
	case one == 0 || other == 0:
		return 0
	}
	return max(one, other)
}

// forgottenAtOnce is how many messages or files go in one write.
const forgottenAtOnce = 200

// keeps are a workspace's rules and settings as the sweep reads them.
type keeps struct {
	rules    rules
	settings settings
}

// messageDays is for how many days a workspace keeps the messages of a kind
// of conversation (public, private, im, mpim), 0 for good: its retention
// for the kind, else its rules' keep_messages.
func (set keeps) messageDays(kind string) int {
	if one, ok := set.settings.Retention[retentionKind(kind)]; ok {
		return one.Days
	}
	return set.rules.KeepMessages
}

func (w *web) keepOrg(ctx context.Context, data *store.Store, org string, workspaces []store.Workspace, set map[string]keeps) {
	looseMessages, looseFiles := -1, -1
	for _, workspace := range workspaces {
		looseMessages, looseFiles = longest(looseMessages, set[workspace.ID].messageDays("im")), longest(looseFiles, set[workspace.ID].rules.KeepFiles)
	}
	places, err := data.RetentionPlaces(ctx, org)
	if err != nil {
		return
	}
	now := w.now()
	// Before when a conversation's messages and files go; 0 for never.
	messagesBefore, filesBefore := map[int64]int64{}, map[int64]int64{}
	for _, place := range places {
		messages, files := looseMessages, looseFiles
		if len(place.Workspaces) > 0 {
			messages, files = -1, -1
			for _, workspace := range place.Workspaces {
				one, ok := set[workspace]
				if !ok {
					messages, files = 0, 0
					break
				}
				messages, files = longest(messages, one.messageDays(place.Kind)), longest(files, one.rules.KeepFiles)
			}
		}
		if place.Own.Valid {
			messages = int(place.Own.Int64)
		}
		switch {
		case place.Erased:
			messagesBefore[place.PK], filesBefore[place.PK] = math.MaxInt64, now.Unix()+1
		default:
			if messages > 0 {
				messagesBefore[place.PK] = now.Add(-time.Duration(messages) * 24 * time.Hour).UnixMicro()
			}
			if files > 0 {
				filesBefore[place.PK] = now.Add(-time.Duration(files) * 24 * time.Hour).Unix()
			}
		}
	}
	for _, place := range places {
		if before := messagesBefore[place.PK]; before != 0 {
			w.forgetIn(ctx, data, place.PK, before)
		}
	}
	// A file goes once every place it is in would let it go: each conversation,
	// and what is in none — a canvas, a list, a comment — by the longest rule;
	// one in none any more, by the last it was in.
	lets := func(file store.FileDue) bool {
		if (len(file.Places) == 0 || file.Held) && (looseFiles <= 0 || file.CreatedAt >= now.Add(-time.Duration(looseFiles)*24*time.Hour).Unix()) {
			return false
		}
		for _, place := range file.Places {
			if before := filesBefore[place]; before == 0 || file.CreatedAt >= before {
				return false
			}
		}
		return true
	}
	// gone lets go of what the rules let go of, and counts what they keep;
	// -1 when a file couldn't be let go of, which stops the sweep.
	gone := func(files []store.FileDue) (kept int) {
		for _, file := range files {
			if !lets(file) {
				kept++
				continue
			}
			found, err := data.FileByID(ctx, file.ID)
			if err != nil || w.deleteFile(ctx, caller{data: data, workspace: workspaces[0]}, found) != nil {
				return -1
			}
		}
		return kept
	}
	for _, place := range places {
		before := filesBefore[place.PK]
		// What another conversation keeps is gone past, so the rest of
		// this one's are let go of in the same sweep.
		for after := (store.FileDue{}); before != 0; {
			files, err := data.OutdatedFilesIn(ctx, place.PK, before, after, forgottenAtOnce)
			if err != nil || len(files) == 0 || gone(files) == -1 {
				break
			}
			after = files[len(files)-1]
		}
	}
	for after := (store.FileDue{}); ; {
		files, err := data.LooseFiles(ctx, org, now.Unix(), after, forgottenAtOnce)
		if err != nil || len(files) == 0 || gone(files) == -1 {
			break
		}
		after = files[len(files)-1]
	}
	w.keepCanvasesAndDeleted(ctx, data, org, workspaces, set, looseFiles)
}

// keepCanvasesAndDeleted lets go of the canvases and lists past the
// organization's longest canvas period, and of the deleted files (and
// canvases) its retention kept, once their period is past.
func (w *web) keepCanvasesAndDeleted(ctx context.Context, data *store.Store, org string, workspaces []store.Workspace, set map[string]keeps, fileDays int) {
	canvasDays, filesKept, canvasesKept := -1, false, false
	for _, workspace := range workspaces {
		one := set[workspace.ID].settings
		canvasDays, filesKept, canvasesKept = longest(canvasDays, one.CanvasDays), filesKept || one.FilesKeepDeleted, canvasesKept || one.CanvasKeepDeleted
	}
	now := w.now()
	if canvasDays > 0 {
		before := now.Add(-time.Duration(canvasDays) * 24 * time.Hour).Unix()
		for after := (store.FileDue{}); ; {
			due, err := data.CanvasesDue(ctx, org, before, after, forgottenAtOnce)
			if err != nil || len(due) == 0 {
				break
			}
			for _, one := range due {
				found, err := data.FileByID(ctx, one.ID)
				if err != nil || w.deleteFile(ctx, caller{data: data, workspace: workspaces[0]}, found) != nil {
					return
				}
				w.canvases.close(one.ID)
			}
			after = due[len(due)-1]
		}
	}
	for _, kept := range []struct {
		on       bool
		canvases bool
		days     int
	}{{filesKept, false, fileDays}, {canvasesKept, true, canvasDays}} {
		if !kept.on || kept.days <= 0 {
			continue
		}
		before := now.Add(-time.Duration(kept.days) * 24 * time.Hour).Unix()
		for went := int64(1); went > 0; {
			if data.Write(ctx, func(writer *store.Writer) (err error) {
				went, err = writer.ForgetKeptDeleted(org, kept.canvases, before, forgottenAtOnce)
				return err
			}) != nil {
				return
			}
		}
	}
}

// forgetIn lets go of a conversation's messages written before a time, a
// few hundred read at once, the oldest first, and let go of in short writes
// (inTurns), a thread's replies before its first message.
func (w *web) forgetIn(ctx context.Context, data *store.Store, conversation, before int64) {
	forgot := false
	// Its people hear that its history changed at once, as Slack's
	// channel_history_changed (group_ and im_ for the other kinds).
	defer func() {
		if forgot {
			w.tellHistoryChanged(ctx, data, conversation)
		}
	}()
	for {
		times, err := data.OutdatedIn(ctx, conversation, before, forgottenAtOnce)
		if err != nil || len(times) == 0 {
			return
		}
		forgot = true
		if inTurns(ctx, data, len(times), func(writer *store.Writer, at int) error {
			ts := times[len(times)-1-at]
			if err := writer.Delete(conversation, ts, w.now()); err != nil {
				return err
			}
			return writer.ForgetTimes(conversation, []int64{ts})
		}, nil) != nil || len(times) < forgottenAtOnce {
			return
		}
	}
}

// tellHistoryChanged tells a conversation's people its history changed at
// once (many messages gone), its newest message now.
func (w *web) tellHistoryChanged(ctx context.Context, data *store.Store, conversation int64) {
	channel, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return
	}
	accounts, err := data.MemberAccounts(ctx, conversation)
	if err != nil || len(accounts) == 0 {
		return
	}
	kind := map[string]string{"public": "channel_history_changed", "private": "group_history_changed", "im": "im_history_changed", "mpim": "group_history_changed"}[channel.Kind]
	now := store.TS(w.now().UnixMicro())
	latest := ""
	if last, err := data.LatestMessage(ctx, conversation); err == nil {
		latest = store.TS(last.TS)
	}
	w.live.Send(accounts, realtime.Event{"type": kind, "channel": channel.ID, "latest": latest, "ts": now, "event_ts": now})
}
