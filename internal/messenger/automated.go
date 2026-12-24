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
	"leafen.org/leafen/internal/typedvalues"
)

// A workspace's automated messages and channel prefixes, the customize pages':
// words someone says in a channel and the answer the workspace gives at once in
// its own name — its name and icon, said to be set by its administrators —, and
// the standard beginnings of channel names, offered as a channel is named.
// Everyone reads them; who changes them is the workspace's rule (auto_replies —
// everyone, as it comes, or administrators). The Web API has neither; these are
// the messenger's own.

func (w *web) registerAutomated(api *slackapi.API) {
	api.Handle(teamAutoRepliesListMethod, reading(w.autoRepliesList))
	api.Handle(teamAutoRepliesSaveMethod, changing(w.autoRepliesSave))
	api.Handle(teamAutoRepliesRemoveMethod, changing(w.autoRepliesRemove))
	api.Handle(teamChannelPrefixesListMethod, changing(w.prefixesList))
	api.Handle(teamChannelPrefixesAddMethod, changing(w.prefixesAdd))
	api.Handle(teamChannelPrefixesRemoveMethod, changing(w.prefixesRemove))
}

// The longest keyword list and answers an automated message keeps, a prefix and
// its description (10 and 80 letters).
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

func autoReplyObject(one store.AutoReply, people map[int64]store.Person) autoReplyWire {
	return autoReplyWire{ID: one.ID, Keywords: one.Keywords, Replies: one.Replies, EditedAt: one.EditedAt, EditedBy: people[one.EditedBy].ID}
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
	objects := []autoReplyWire{}
	for _, one := range found {
		objects = append(objects, autoReplyObject(one, people))
	}
	return slackapi.Answer(autoRepliesAnswer{AutoReplies: objects}), nil
}

// eachOnce are an argument's keywords or answers, each kept once, none empty.
func eachOnce(words []string) []string {
	found := []string{}
	for _, one := range words {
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
	keywords, replies := eachOnce(typedvalues.Split(arg(call, "keywords"))), eachOnce(strings.Split(arg(call, "replies"), "\n"))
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
	return slackapi.Answer(autoReplySavedAnswer{AutoReply: autoReplyObject(one, map[int64]store.Person{me.user.PK: {ID: me.user.ID}})}), nil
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

// firstPrefixes are the prefixes a new workspace starts with, in the
// language of whoever first opens them.
var firstPrefixes = map[string][][2]string{
	"ko": {{"업무", "프로젝트나 맡은 일을 함께 진행"}, {"부서", "부서나 팀의 소식과 일"}, {"질문", "궁금한 것을 묻고 답하기"}},
	"en": {{"work", "Projects and other work done together"}, {"dept", "News and work of a department or team"}, {"ask", "Questions and answers on a topic"}},
}

// earlierPrefixes are those of a workspace made before (store.FirstLists),
// put in when it first opens them, whenever that is.
var earlierPrefixes = map[string][][2]string{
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
	began, err := me.data.WorkspaceSetting(ctx, me.workspace.ID, store.FirstLists)
	if err != nil {
		return nil, err
	}
	first := firstPrefixes
	if began == "" {
		first = earlierPrefixes
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.SeedOnce(me.workspace.ID, "prefixes_seeded", func() error {
			for at, one := range first[language] {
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
	objects := []channelPrefixWire{}
	for _, one := range found {
		objects = append(objects, channelPrefixWire{Prefix: one.Prefix, Description: one.Description, AddedBy: people[one.AddedBy].ID})
	}
	return slackapi.Answer(channelPrefixesAnswer{Prefixes: objects}), nil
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
	return slackapi.Answer(channelPrefixAddedAnswer{Prefix: channelPrefixWire{Prefix: prefix, Description: description, AddedBy: me.user.ID}}), err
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
	if rules, err := me.data.RulesOfChannel(ctx, channel.PK); err != nil || rules.Automated != nil && !rules.Automated.Enabled {
		return
	}
	one, said := index.first(posted.Text)
	if !said || len(one.Replies) == 0 {
		return
	}
	answer := one.Replies[rand.IntN(len(one.Replies))]
	fields := map[string]string{"username": place.Name, "icon_url": teamIcon(place).Image68}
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
