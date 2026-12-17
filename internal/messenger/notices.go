package messenger

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Notifications away from the screens, as Slack's: a message that calls on
// someone — a mention, a keyword, a direct message, a reply in their thread
// — and, where they hear of every post, any post, goes to their browsers
// and phones by push at once, and by mail a while later if still unread.
// As each falls due it is asked again: one read meanwhile, muted, out of
// the conversation, deleted, or while their notifications are paused (but
// for a sender's "그래도 알리기") doesn't go. The server's delivery sends them
// from the messenger's own outboxes (UseDelivery).

// mailDelay is how long a notice waits before it goes by mail, as Slack
// mails what is still unread after a while.
const mailDelay = 15 * time.Minute

type notices struct {
	server *delivery.Server
	push   *delivery.PushOutbox
	// posts are the pushes of those who hear of every post.
	posts *delivery.PushOutbox
	mail  *delivery.MailOutbox
	// waiting says that a message's notices wait to be spread.
	waiting chan struct{}
	// subscribed asks the server whether a person has a device for the
	// messenger's pushes; reach is what it said lately.
	subscribed func(ctx context.Context, account string) (bool, error)
	reach      map[string]reachKnown
}

// reachKnown is when a person was last found to have a device.
type reachKnown struct {
	at time.Time
}

// UseDelivery takes the server's delivery, which sends the messenger's
// notices by push and mail: the server hands it as it starts, and its
// outboxes run once the messenger's file is open.
func (service *Service) UseDelivery(server *delivery.Server) {
	service.mu.Lock()
	service.notices.server = server
	service.mu.Unlock()
	service.startNotices()
}

// startNotices runs the outboxes once both the delivery and the file are
// there, each time the file opens: a server started again in the same
// program has a delivery of its own, and the one before sends no more.
func (service *Service) startNotices() {
	service.mu.RLock()
	server, opening := service.notices.server, service.openings.Now()
	service.mu.RUnlock()
	if server == nil || opening.Over() {
		return
	}
	opening.Once(func() {
		files := currentFile{service: service}
		push := server.PushOutbox(delivery.PushQueue{Store: files, Table: "messenger_push_outbox", Operation: "messenger-push",
			Service: Name, Push: service.pushOf, Unread: service.unreadOf})
		posts := server.PushOutbox(delivery.PushQueue{Store: files, Table: "messenger_post_outbox", Operation: "messenger-post-push",
			Service: Name, Push: service.postPushOf})
		mail := server.MailOutbox(delivery.MailQueue{Store: files, Table: "messenger_mail_outbox", Operation: "messenger-mail",
			Letter: service.letterOf})
		service.mu.Lock()
		service.notices.push, service.notices.posts, service.notices.mail = push, posts, mail
		if service.notices.subscribed == nil {
			service.notices.subscribed = func(ctx context.Context, account string) (bool, error) {
				service.mu.RLock()
				push := service.notices.push
				service.mu.RUnlock()
				return push.Subscribed(ctx, nil, account)
			}
		}
		service.mu.Unlock()
		beside := loops{opening: opening}
		beside.run("notices spread", func() { service.spreadNotices(beside) })
		beside.run("notices away", func() { service.tellAway(beside) })
		server.Run(push)
		server.Run(posts)
		server.Run(mail)
	})
}

// noticeID names a notice: whom, which message, and whether its sender
// asked it to go though their notifications are paused.
func noticeID(user, conversation, ts int64, anyway bool) string {
	id := fmt.Sprintf("n:%d:%d:%d", user, conversation, ts)
	if anyway {
		id += ":anyway"
	}
	return id
}

func parseNoticeID(id string) (user, conversation, ts int64, anyway, ok bool) {
	parts := strings.Split(id, ":")
	if len(parts) < 4 || parts[0] != "n" && parts[0] != phoneNotice {
		return 0, 0, 0, false, false
	}
	var err1, err2, err3 error
	user, err1 = strconv.ParseInt(parts[1], 10, 64)
	conversation, err2 = strconv.ParseInt(parts[2], 10, 64)
	ts, err3 = strconv.ParseInt(parts[3], 10, 64)
	return user, conversation, ts, len(parts) == 5 && parts[4] == "anyway", err1 == nil && err2 == nil && err3 == nil
}

// spreadsAtOnce is how many messages' notices a turn spreads, and
// spreadAgain how long one that failed waits to be tried again.
const (
	spreadsAtOnce = 50
	spreadAgain   = 15 * time.Second
	// reachKept is how long a person's having a device is gone by: an active
	// channel asks about the same people with every message.
	reachKept = 30 * time.Second
)

// noticesWait says that a kept write left notices to spread.
func (service *Service) noticesWait() {
	select {
	case service.notices.waiting <- struct{}{}:
	default:
	}
}

// spreadNotices spreads what posted messages may notify people of into the
// outboxes for as long as the file is open: as each write is kept, and what
// a stopped server left as it starts.
func (service *Service) spreadNotices(beside loops) {
	for {
		more, err := service.spreadTurn(beside.ctx(), time.Now())
		if more && err == nil {
			continue
		}
		again := time.NewTimer(spreadAgain)
		if err == nil {
			again.Stop()
		}
		select {
		case <-service.notices.waiting:
		case <-again.C:
		case <-beside.over():
			return
		}
		again.Stop()
	}
}

// spreadTurn spreads the oldest messages' notices, each message's in one
// transaction with letting go of what was kept of it.
func (service *Service) spreadTurn(ctx context.Context, now time.Time) (bool, error) {
	data := service.Data()
	if data == nil {
		return false, nil
	}
	spreads, err := data.Spreads(ctx, spreadsAtOnce)
	if err != nil {
		return false, err
	}
	for _, spread := range spreads {
		if err := service.spreadOne(ctx, data, spread, now); err != nil {
			return false, err
		}
	}
	return len(spreads) == spreadsAtOnce, nil
}

// spreadOne puts one message's notices in the outboxes: a push at once for
// whom it called on and, in an outbox of their own, for whoever hears of
// every post, of those who have a device for it; a mail later for whom it
// called on.
func (service *Service) spreadOne(ctx context.Context, data *store.Store, spread store.Spread, now time.Time) error {
	service.mu.RLock()
	push, posts, mail := service.notices.push, service.notices.posts, service.notices.mail
	service.mu.RUnlock()
	listeners := []int64{}
	if spread.Everyone {
		var err error
		if listeners, err = data.EveryPostListeners(ctx, spread.Conversation, spread.Author, now.Unix()); err != nil {
			return err
		}
	}
	accounts, err := data.AccountsOf(ctx, append(slices.Clone(spread.Called), listeners...))
	if err != nil {
		return err
	}
	calls, hears, mails := []delivery.Queued{}, []delivery.Queued{}, []delivery.Queued{}
	for i, user := range append(slices.Clone(spread.Called), listeners...) {
		account, ok := accounts[user]
		called := i < len(spread.Called)
		if !ok || !called && slices.Contains(spread.Called, user) {
			continue
		}
		item := delivery.Queued{ID: noticeID(user, spread.Conversation, spread.TS, false), Place: Name, UserID: account, Due: now.UnixMilli()}
		reached, err := service.reached(ctx, account, now)
		if err != nil {
			return err
		}
		// Its computers' push at once, its phones' as they say (notices_devices.go).
		items, err := service.onDevices(ctx, data, user, item, now)
		if err != nil {
			return err
		}
		switch {
		case reached && called:
			calls = append(calls, items...)
		case reached:
			hears = append(hears, items...)
		}
		if !called {
			continue
		}
		if mailed, due, err := service.mailDue(ctx, account, now); err != nil {
			return err
		} else if mailed {
			item.Due = due
			mails = append(mails, item)
		}
	}
	// Those only invited hear by mail alone, at their address (invitee_notices.go).
	invited, err := service.inviteeMails(ctx, data, spread.Called, accounts, now)
	if err != nil {
		return err
	}
	mails = append(mails, invited...)
	err = currentFile{service: service}.RunInTransaction(func(in delivery.Store) error {
		if err := push.Queue(ctx, in, now.UnixMilli(), calls...); err != nil {
			return err
		}
		if err := posts.Queue(ctx, in, now.UnixMilli(), hears...); err != nil {
			return err
		}
		if err := mail.Queue(ctx, in, now.UnixMilli(), mails...); err != nil {
			return err
		}
		_, err := in.DB().NewQuery(`DELETE FROM notice_spreads WHERE seq = {:seq}`).WithContext(ctx).Bind(dbx.Params{"seq": spread.Seq}).Execute()
		return err
	})
	if err != nil {
		return err
	}
	if len(calls) > 0 {
		push.Wake()
	}
	if len(hears) > 0 {
		posts.Wake()
	}
	if len(mails) > 0 {
		mail.Wake()
	}
	return nil
}

// reached says whether a person has a browser, a phone or Leafen's app on a
// computer the messenger's pushes go to. Only the spreading asks, one person
// after another. A yes is kept a while; a no is asked again each time, so a
// device that joins — the computer app asking for the first time — hears of
// the very next message.
func (service *Service) reached(ctx context.Context, account string, now time.Time) (bool, error) {
	notices := &service.notices
	if kept, ok := notices.reach[account]; ok && now.Sub(kept.at) < reachKept {
		return true, nil
	}
	has, err := notices.subscribed(ctx, account)
	if err != nil || !has {
		return false, err
	}
	if len(notices.reach) > 10000 {
		clear(notices.reach)
	}
	notices.reach[account] = reachKnown{at: now}
	return true, nil
}

// told is a notice as it reads: its title, its line and where it opens; the
// person's preferences it was read by, and whether it says a huddle began.
type told struct {
	title, line, link, language string
	prefs                       map[string]string
	huddle                      bool
	// sender is who wrote it, and alone whether its title is theirs.
	sender string
	alone  bool
}

var (
	mentionText = regexp.MustCompile(`<@([A-Z0-9]+)(?:\|[^>]*)?>`)
	specialText = regexp.MustCompile(`<!(here|channel|everyone)(?:\|[^>]*)?>`)
	groupText   = regexp.MustCompile(`<!subteam\^(S[A-Z0-9]+)(?:\|[^>]*)?>`)
	channelText = regexp.MustCompile(`<#[A-Z0-9]+\|([^>]*)>`)
	linkText    = regexp.MustCompile(`<([^|>]+)\|([^>]+)>|<([^>]+)>`)
)

// readNotice works out whether a notice still goes and how it reads: false
// for one whose message was deleted or read, whose person left, muted it,
// hears of nothing there — on the kind of device it is for, of a post
// (every post) or of a call (notices_devices.go) — or has paused their
// notifications (but for one sent anyway).
func (service *Service) readNotice(ctx context.Context, id string, now time.Time, post bool) (told, bool, error) {
	data := service.Data()
	user, conversation, ts, anyway, ok := parseNoticeID(id)
	if data == nil || !ok {
		return told{}, false, nil
	}
	message, err := data.Message(ctx, conversation, ts)
	if err == store.ErrNotFound || (err == nil && message.Deleted) {
		return told{}, false, nil
	}
	if err != nil {
		return told{}, false, err
	}
	thread := int64(0)
	if message.ThreadTS != 0 && message.ThreadTS != message.TS && message.Subtype != "thread_broadcast" {
		thread = message.ThreadTS
	}
	state, err := data.Notice(ctx, user, conversation, thread)
	if err != nil {
		return told{}, false, err
	}
	read := state.LastRead >= ts
	if thread != 0 {
		read = state.ThreadRead >= ts
	}
	muted := state.MutedUntil == 1 || state.MutedUntil > now.Unix()
	if !state.Member || state.Paused || read || muted {
		return told{}, false, nil
	}
	prefs, err := data.Prefs(ctx, user)
	if err != nil || quiet(state, prefs, strings.HasPrefix(id, phoneNotice+":"), post) {
		return told{}, false, err
	}
	channel, err := data.ChannelByPK(ctx, user, conversation)
	if err != nil {
		return told{}, false, err
	}
	people, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org}, []int64{message.User, user})
	if err != nil || !heard(prefs, message, thread, people[user].ID) {
		return told{}, false, err
	}
	// One the person hides is heard of nowhere, "그래도 알리기" or not.
	if hiddenBy(prefs, people[message.User].ID) {
		return told{}, false, nil
	}
	// Paused, only a sender's "그래도 알리기" or a VIP heard of always comes.
	if !anyway && dndFromPrefs(prefs, now).Paused && !vipHeard(prefs, people[message.User].ID) {
		return told{}, false, nil
	}
	sender := people[message.User].Name()
	text := asLine(service.plain(ctx, data, channel.Org, message.Text))
	notice := told{link: fmt.Sprintf("%sarchives/%s/p%s", Prefix, channel.ID, strings.ReplaceAll(store.TS(ts), ".", "")),
		prefs: prefs, huddle: message.Subtype == huddleSubtype}
	if thread != 0 {
		notice.link += fmt.Sprintf("?thread_ts=%s&cid=%s", store.TS(thread), channel.ID)
	}
	notice.sender, notice.alone = sender, channel.Kind == "im"
	if channel.Kind == "im" {
		notice.title, notice.line = sender, text
	} else {
		name := "#" + channel.Name
		if channel.Kind == "mpim" {
			name = sender
		}
		notice.title, notice.line = name, sender+": "+text
	}
	notice.language = "en"
	service.mu.RLock()
	language := service.language
	service.mu.RUnlock()
	if language != nil {
		if accounts, err := data.AccountsOf(ctx, []int64{user}); err == nil {
			if tag, err := language(ctx, accounts[user]); err == nil {
				notice.language = tag
			}
		}
	}
	if message.Subtype == huddleSubtype {
		notice.line = strings.Replace(notice.line, text, huddleWords[delivery.WrittenLanguage(notice.language)], 1)
	}
	return notice, true, nil
}

// huddleWords say someone began a huddle, in the languages the server
// writes.
var huddleWords = map[string]string{"en": "Started a huddle", "ko": "허들을 시작했습니다"}

// mostNotice is how much of a message a notice says.
const mostNotice = 300

// asLine is a message's plain words as a notice's line has them: what was
// written for &, < and >, and no longer than a notice is.
func asLine(text string) string {
	text = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(text)
	if runes := []rune(text); len(runes) > mostNotice {
		text = string(runes[:mostNotice]) + "…"
	}
	return text
}

// plain is a message's words as they read, all of them: names for mentions
// and channels, links' words.
func (service *Service) plain(ctx context.Context, data *store.Store, org, text string) string {
	text = mentionText.ReplaceAllStringFunc(text, func(found string) string {
		id := mentionText.FindStringSubmatch(found)[1]
		if person, err := data.PersonByID(ctx, store.Workspace{Org: org}, id); err == nil {
			return "@" + person.Name()
		}
		return "@" + id
	})
	named := []string{}
	for _, found := range groupText.FindAllStringSubmatch(text, -1) {
		named = append(named, found[1])
	}
	if handles, err := data.GroupHandles(ctx, org, named); err == nil && len(named) > 0 {
		text = groupText.ReplaceAllStringFunc(text, func(found string) string {
			id := groupText.FindStringSubmatch(found)[1]
			if handle := handles[id]; handle != "" {
				return "@" + handle
			}
			return "@" + id
		})
	}
	text = specialText.ReplaceAllString(text, "@$1")
	text = channelText.ReplaceAllString(text, "#$1")
	return linkText.ReplaceAllString(text, "$2$3")
}

// chatNotifyAnyway sends a direct message's notice to its people whose
// notifications are paused, as Slack's "그래도 알리기": the sender's own
// message (channel, ts), at once.
func (w *web) chatNotifyAnyway(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if message.User != me.user.PK || (channel.Kind != "im" && channel.Kind != "mpim") {
		return nil, slackapi.Refuse("cant_notify")
	}
	w.service.mu.RLock()
	push := w.service.notices.push
	w.service.mu.RUnlock()
	if push == nil {
		return nil, slackapi.Refuse("notifications_unavailable")
	}
	members, err := me.data.ConversationMemberPKs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	accounts, err := me.data.AccountsOf(ctx, members)
	if err != nil {
		return nil, err
	}
	now := w.now()
	items := []delivery.Queued{}
	for user, account := range accounts {
		if user != me.user.PK {
			items = append(items, delivery.Queued{ID: noticeID(user, channel.PK, message.TS, true), Place: Name, UserID: account, Due: now.UnixMilli()})
		}
	}
	if err := push.Queue(ctx, nil, now.UnixMilli(), items...); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}
