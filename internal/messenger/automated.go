package messenger

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's automated messages and channel prefixes, as Slack's
// customize pages: words someone says in a channel and the answer the
// workspace gives at once in its own name — its name and icon, said to be
// set by its administrators —, and the standard beginnings of channel
// names, offered as a channel is named. Everyone reads them; who changes
// them is the workspace's rule (auto_replies — everyone, as Slack's, or
// administrators). Slack's Web API has neither; these are the messenger's own.

func (w *web) registerAutomated(api *slackapi.API) {
	api.Handle("team.autoReplies.list", reading(w.autoRepliesList))
	api.Handle("team.autoReplies.save", changing(w.autoRepliesSave))
	api.Handle("team.autoReplies.remove", changing(w.autoRepliesRemove))
	api.Handle("team.channelPrefixes.list", changing(w.prefixesList))
	api.Handle("team.channelPrefixes.add", changing(w.prefixesAdd))
	api.Handle("team.channelPrefixes.remove", changing(w.prefixesRemove))
}

// The longest keyword list and answers an automated message keeps, a
// prefix and its description (Slack's: 10 and 80 letters).
const (
	mostAutoWords   = 4000
	mostPrefix      = 10
	mostDescription = 80
)

// customizes refuses who may not change what the workspace's rule keeps to
// its administrators.
func (w *web) customizes(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return me, err
	}
	return me, w.allowed(ctx, me, isAdmin(person.Role), func(set rules) string { return set.AutoReplies })
}

func autoReplyObject(one store.AutoReply, people map[int64]store.Person) map[string]any {
	object := map[string]any{"id": one.ID, "keywords": one.Keywords, "replies": one.Replies, "edited_at": one.EditedAt}
	if person, ok := people[one.EditedBy]; ok {
		object["edited_by"] = person.ID
	}
	return object
}

func (w *web) autoRepliesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	found, err := me.data.AutoReplies(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	editors := []int64{}
	for _, one := range found {
		editors = append(editors, one.EditedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, editors)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, one := range found {
		objects = append(objects, autoReplyObject(one, people))
	}
	return slackapi.Result{"auto_replies": objects}, nil
}

// lines are the words of an argument split at commas (keywords) or line
// breaks (answers), each kept once, none empty.
func lines(words, by string) []string {
	found := []string{}
	for _, one := range strings.Split(words, by) {
		if one = strings.TrimSpace(one); one != "" && !containsFold(found, one) {
			found = append(found, one)
		}
	}
	return found
}

func containsFold(list []string, word string) bool {
	for _, one := range list {
		if strings.EqualFold(one, word) {
			return true
		}
	}
	return false
}

// autoRepliesSave adds an automated message, or changes the one id names.
func (w *web) autoRepliesSave(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.customizes(ctx, call)
	if err != nil {
		return nil, err
	}
	keywords, replies := lines(arg(call, "keywords"), ","), lines(arg(call, "replies"), "\n")
	if len(keywords) == 0 || len(replies) == 0 || len(arg(call, "keywords")) > mostAutoWords || len(arg(call, "replies")) > mostAutoWords {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	id := arg(call, "id")
	if id != "" {
		found, err := me.data.AutoReplies(ctx, me.workspace.ID)
		if err != nil {
			return nil, err
		}
		known := false
		for _, one := range found {
			known = known || one.ID == id
		}
		if !known {
			return nil, slackapi.Refuse("not_found")
		}
	} else if id, err = ids.Named("Ar", 10); err != nil {
		return nil, err
	}
	one := store.AutoReply{ID: id, Workspace: me.workspace.ID, Keywords: keywords, Replies: replies, EditedBy: me.user.PK, EditedAt: w.now().Unix()}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SaveAutoReply(one) }); err != nil {
		return nil, err
	}
	w.autos.drop(me.workspace.ID)
	return slackapi.Result{"auto_reply": autoReplyObject(one, map[int64]store.Person{me.user.PK: {ID: me.user.ID}})}, nil
}

func (w *web) autoRepliesRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.customizes(ctx, call)
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.DeleteAutoReply(me.workspace.ID, arg(call, "id")) })
	w.autos.drop(me.workspace.ID)
	if err == store.ErrNotFound {
		return nil, slackapi.Refuse("not_found")
	}
	return slackapi.Result{}, err
}

// firstPrefixes are the prefixes a workspace starts with, as Slack's, in
// the language of whoever first opens them.
var firstPrefixes = map[string][][2]string{
	"ko": {{"도움말", "주제에 대한 문의, 지원 및 리소스"}, {"팀", "부서 또는 팀의 업데이트 및 작업"}, {"프로젝트", "프로젝트에서 협력하고 이에 관해 논의함"}},
	"en": {{"help", "Questions, support and resources for a topic"}, {"team", "Updates and work for a department or team"}, {"proj", "Collaborating on and discussing a project"}},
}

// prefixesList are the workspace's channel prefixes, put in the first time
// they are asked for.
func (w *web) prefixesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	language := "en"
	if w.service.language != nil {
		if said, err := w.service.language(ctx, me.account.UserID); err == nil && strings.HasPrefix(said, "ko") {
			language = "ko"
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.SeedOnce(me.workspace.ID, "prefixes_seeded", func() error {
			for at, one := range firstPrefixes[language] {
				if err := writer.AddChannelPrefix(me.workspace.ID, store.ChannelPrefix{Prefix: one[0], Description: one[1], AddedAt: int64(at)}); err != nil {
					return err
				}
			}
			return nil
		})
		return err
	}); err != nil {
		return nil, err
	}
	found, err := me.data.ChannelPrefixes(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	adders := []int64{}
	for _, one := range found {
		adders = append(adders, one.AddedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, adders)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, one := range found {
		object := map[string]any{"prefix": one.Prefix, "description": one.Description}
		if person, ok := people[one.AddedBy]; ok {
			object["added_by"] = person.ID
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"prefixes": objects}, nil
}

func (w *web) prefixesAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.customizes(ctx, call)
	if err != nil {
		return nil, err
	}
	prefix, description := strings.ToLower(arg(call, "prefix")), arg(call, "description")
	if prefix == "" || utf8.RuneCountInString(prefix) > mostPrefix || utf8.RuneCountInString(description) > mostDescription || strings.ContainsAny(prefix, " .#") {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddChannelPrefix(me.workspace.ID, store.ChannelPrefix{Prefix: prefix, Description: description, AddedBy: me.user.PK, AddedAt: w.now().Unix()})
	})
	if err == store.ErrTaken {
		return nil, slackapi.Refuse("already_exists")
	}
	return slackapi.Result{"prefix": map[string]any{"prefix": prefix, "description": description, "added_by": me.user.ID}}, err
}

func (w *web) prefixesRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.customizes(ctx, call)
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.RemoveChannelPrefix(me.workspace.ID, arg(call, "prefix"))
	})
	if err == store.ErrNotFound {
		return nil, slackapi.Refuse("not_found")
	}
	return slackapi.Result{}, err
}

// answerAutomatically answers a person's message in a channel that says a
// keyword of one of its workspace's automated messages: one of its answers,
// picked at random, in the workspace's name, where the message is — its
// thread, for a reply.
func (w *web) answerAutomatically(ctx context.Context, me caller, channel store.Channel, posted store.Stored) {
	if channel.Kind != "public" && channel.Kind != "private" || me.app != "" || me.bot != "" || posted.Bot != "" || posted.Subtype != "" && posted.Subtype != "thread_broadcast" {
		return
	}
	place := me.workspace
	if len(channel.Workspaces) > 0 && channel.Workspaces[0] != me.workspace.ID {
		for _, one := range me.workspaces {
			if one.ID == channel.Workspaces[0] {
				place = one
			}
		}
	}
	// Answered at all as the workspace lets them (admin › permissions).
	if set, err := settingsOf(ctx, me.data, place.ID); err != nil || !set.AutoAnswers {
		return
	}
	index, err := w.autos.of(ctx, me.data, place.ID)
	if err != nil {
		return
	}
	one, said := index.first(posted.Text)
	if !said || len(one.Replies) == 0 {
		return
	}
	answer := one.Replies[rand.IntN(len(one.Replies))]
	icon, _ := teamIcon(place)["image_68"].(string)
	fields := map[string]string{"username": place.Name, "icon_url": icon}
	w.sayAutomatically(ctx, me, channel, posted.ThreadTS, answer, fields)
}

// sayAutomatically posts the workspace's answer — no person's, the
// workspace's name and icon beside it — and tells the channel's people.
func (w *web) sayAutomatically(ctx context.Context, me caller, channel store.Channel, thread int64, text string, fields map[string]string) {
	metadata, _ := json.Marshal(fields)
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		ts, err = writer.Post(store.Message{Conversation: channel.PK, ThreadTS: thread, Subtype: "slackbot_response", Text: text, Metadata: string(metadata), At: w.now()})
		return err
	}); err != nil {
		return
	}
	message := map[string]any{"type": "message", "subtype": "slackbot_response", "text": text, "ts": store.TS(ts), "username": fields["username"],
		"icons": map[string]any{"image_48": fields["icon_url"]}}
	if thread != 0 {
		message["thread_ts"] = store.TS(thread)
	}
	w.sendMessage(ctx, me, channel, message)
}
