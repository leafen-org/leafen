package messenger

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Links an app knows more of than their page says: it hears of those at its
// domains (link_shared) and puts its own preview on the message
// (chat.unfurl), as Slack's.

// appOfLink says whether a link is at one of an app's domains, or under one.
func appOfLink(domains []string, link string) (string, bool) {
	parsed, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimPrefix(domain, "*."))
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return domain, true
		}
	}
	return "", false
}

// linksShared tells the apps whose domains a message's links are at, where
// their bot may read it.
func (w *web) linksShared(ctx context.Context, me caller, channel store.Channel, ts, thread int64, links []string) {
	if len(links) == 0 {
		return
	}
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	for _, one := range installed {
		if one.installation.Org != me.workspace.Org || len(one.manifest.Features.Unfurls) == 0 || one.installation.Bot == me.bot {
			continue
		}
		theirs := []map[string]any{}
		for _, link := range links {
			if domain, ok := appOfLink(one.manifest.Features.Unfurls, link); ok {
				theirs = append(theirs, map[string]any{"domain": domain, "url": link})
			}
		}
		if len(theirs) == 0 {
			continue
		}
		place, err := me.data.ChannelByPK(ctx, one.bot.PK, channel.PK)
		if err != nil || !place.IsMember && place.Kind != "public" {
			continue
		}
		event := realtime.Event{"type": "link_shared", "channel": channel.ID, "is_bot_user_member": place.IsMember, "user": me.user.ID, "message_ts": store.TS(ts),
			"unfurl_id": "C" + store.TS(ts) + "." + channel.ID, "source": "conversations_history", "links": theirs, "event_ts": store.TS(w.now().UnixMicro())}
		if thread != 0 {
			event["thread_ts"] = store.TS(thread)
		}
		w.tellApp(ctx, one.installation, event)
	}
}

func (w *web) chatUnfurl(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	one, err := w.used(ctx, me, me.app)
	if err != nil {
		return nil, err
	}
	ts, at := arg(call, "ts"), arg(call, "channel")
	if id := arg(call, "unfurl_id"); ts == "" && strings.HasPrefix(id, "C") {
		if dot := strings.LastIndex(id, "."); dot > 1 {
			ts, at = id[1:dot], id[dot+1:]
		}
	}
	stamp, ok := store.ParseTS(ts)
	if !ok {
		return nil, slackapi.Refuse("missing_ts")
	}
	if at == "" {
		return nil, slackapi.Refuse("missing_channel")
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, at)
	if err != nil || !channel.IsMember && channel.Kind != "public" {
		return nil, slackapi.Refuse("cannot_find_channel")
	}
	before, err := me.data.Message(ctx, channel.PK, stamp)
	if err != nil || before.Deleted {
		return nil, slackapi.Refuse("cannot_find_message")
	}
	if words := arg(call, "user_auth_message"); words != "" || flag(call, "user_auth_required") {
		return slackapi.Result{}, w.askSignIn(ctx, me, channel, before, call)
	}
	var unfurls map[string]map[string]any
	if _, err := structured(call, "unfurls", &unfurls); err != nil {
		return nil, slackapi.Refuse("cannot_parse_attachment")
	}
	// Work Objects come as the metadata's entities, each by the link it unfurls.
	entities, err := unfurlEntities(call)
	if err != nil {
		return nil, err
	}
	if len(unfurls)+len(entities) == 0 {
		return nil, slackapi.Refuse("missing_unfurls")
	}
	if unfurls == nil {
		unfurls = map[string]map[string]any{}
	}
	for link, card := range entities {
		if had := unfurls[link]; had != nil {
			had["entity"] = card["entity"]
		} else {
			unfurls[link] = card
		}
	}
	// Its administrators may keep its link previews out (admin.apps.config.set).
	if config, err := me.data.AdminAppConfigOf(ctx, me.app, me.workspace.Org); err == nil && config.Preview == "no_preview" {
		return slackapi.Result{}, nil
	}
	links := messageLinks(before.Text, before.Blocks)
	cards := map[string]map[string]any{}
	for link, card := range unfurls {
		if _, theirs := appOfLink(one.manifest.Features.Unfurls, link); !theirs {
			return nil, slackapi.Refuse("cannot_unfurl_url")
		}
		there := false
		for _, has := range links {
			there = there || has == link
		}
		if !there {
			return nil, slackapi.Refuse("cannot_unfurl_url")
		}
		ownCard(card)
		if list, has := card["blocks"]; has {
			raw, _ := json.Marshal(list)
			blocks, _, err := blocksOf(string(raw))
			if err != nil {
				return nil, err
			}
			card["blocks"] = json.RawMessage(blocks)
		}
		card["from_url"], card["original_url"], card["app_unfurl_url"], card["is_app_unfurl"] = link, link, link, true
		card["app_id"], card["bot_id"] = me.app, me.bot
		cards[link] = card
	}
	w.putPreviews(ctx, me, channel, stamp, cards)
	return slackapi.Result{}, nil
}

// askSignIn has an app ask whoever posted a link to sign in to it, seen by
// them alone.
func (w *web) askSignIn(ctx context.Context, me caller, channel store.Channel, message store.Stored, call *slackapi.Call) error {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User})
	if err != nil {
		return err
	}
	words := arg(call, "user_auth_message")
	if link := arg(call, "user_auth_url"); words == "" && strings.HasPrefix(link, "https://") {
		words = "<" + link + ">"
	}
	if words == "" {
		return nil
	}
	said := *call
	said.Args = map[string]any{"channel": channel.ID, "user": people[message.User].ID, "text": words}
	if message.ThreadTS != 0 {
		said.Args["thread_ts"] = store.TS(message.ThreadTS)
	}
	_, err = w.chatPostEphemeral(ctx, &said)
	return err
}
