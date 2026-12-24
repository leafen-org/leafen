package messenger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an installed app's person is asked before it does what can't be
// taken back, lets people in, or says something people outside read: what
// it does, to what and to whom, by the names the person reads on their own
// screens. An agent's key is asked about the same, and about what
// administrators alone do (admin_questions.go), where its connection asks.

// asking is a method's question: what it does, and whether it can't be
// undone.
type asking struct {
	// means is what it does by its meaning, which the screens say in every
	// language (internal/meant): what an installed app may ask for has one.
	// ko and en are the words of what only an agent's person is asked, in
	// their conversation.
	means  meant.Line
	ko, en string
	final  bool
	// once is one a person says yes to for that time alone, never for an
	// hour; kind names what an hour's yes is to, the method itself where it
	// is "".
	once bool
	kind string
	// always is one asked on any connection, one handed everything too: an
	// agent's only proof of its person (account.Checks.TakeReauth) is their yes.
	always bool
	// outside is one someone in no workspace yet calls too (people.joiner).
	outside bool
	// about names what it is done to, and what more to say of it.
	about func(question *question) error
}

// question is one being worded.
type question struct {
	web  *web
	ctx  context.Context
	me   caller
	call *slackapi.Call
	ko   bool
	// what is what it is done to, by its meaning; to is that as only an
	// agent's person reads it. Neither is set where it isn't said.
	what  *meant.Value
	to    string
	lines []meant.Line
	// sent is what the request sets that has no words of its own.
	sent []string
	// final is what makes this one past undoing, where its method isn't
	// always.
	final bool
}

func (asked *question) say(ko, en string, values ...any) string {
	if asked.ko {
		return fmt.Sprintf(ko, values...)
	}
	return fmt.Sprintf(en, values...)
}

// own is a line in the server's own words, with nothing to fill in them.
func (asked *question) own(ko, en string) meant.Line {
	if asked.ko {
		return meant.Plain(ko)
	}
	return meant.Plain(en)
}

// add adds a line in the server's own words, which only an agent's person
// reads; tell one the screens know.
func (asked *question) add(ko, en string, values ...any) {
	asked.tell(meant.Plain(asked.say(ko, en, values...)))
}

func (asked *question) tell(lines ...meant.Line) { asked.lines = append(asked.lines, lines...) }

// errNothingToAsk is a request its question finds nothing in to ask about.
var errNothingToAsk = errors.New("messenger: nothing to ask")

var questions = map[string]asking{
	"chat.delete":                     {means: meant.MessengerDeletesMessage, final: true, about: (*question).message},
	"conversations.archive":           {means: meant.MessengerArchivesChannel, about: (*question).channel},
	"conversations.unarchive":         {means: meant.MessengerUnarchivesChannel, about: (*question).channel},
	"conversations.rename":            {means: meant.MessengerRenamesChannel, about: (*question).renamed},
	"conversations.invite":            {means: meant.MessengerAddsToChannel, about: (*question).invited},
	"conversations.retention.set":     {means: meant.MessengerSetsHistory, about: (*question).history},
	"conversations.mpimToPrivate":     {means: meant.MessengerMakesGroupPrivate, about: (*question).renamed},
	"conversations.kick":              {means: meant.MessengerRemovesFromChannel, about: (*question).invited},
	"canvases.access.set":             {means: meant.MessengerSharesCanvas, about: (*question).shared},
	"canvases.access.delete":          {means: meant.MessengerEndsCanvasShare, about: (*question).shared},
	"canvases.delete":                 {means: meant.MessengerDeletesCanvas, final: true, about: (*question).shared},
	"slackLists.access.set":           {means: meant.MessengerSharesList, about: (*question).shared},
	"links.share":                     {means: meant.MessengerSharesLink, about: (*question).linkShared},
	"slackLists.access.delete":        {means: meant.MessengerEndsListShare, about: (*question).shared},
	"slackLists.delete":               {means: meant.MessengerDeletesList, final: true, about: (*question).shared},
	"slackLists.items.delete":         {means: meant.MessengerDeletesListItem, final: true, about: (*question).items},
	"slackLists.items.deleteMultiple": {means: meant.MessengerDeletesListItems, final: true, about: (*question).items},
	"files.delete":                    {means: meant.MessengerDeletesFile, final: true, about: (*question).file},
	"files.sharedPublicURL":           {means: meant.MessengerOpensFile, about: (*question).file},
	"files.sharing.limit":             {means: meant.MessengerLimitsSharing, about: (*question).limited},
	"files.comments.delete":           {means: meant.MessengerDeletesComment, final: true, about: (*question).comment},
	"emoji.add":                       {means: meant.MessengerAddsEmoji, about: (*question).emoji},
	"emoji.remove":                    {means: meant.MessengerDeletesEmoji, final: true, about: (*question).emoji},
	"usergroups.create":               {means: meant.MessengerMakesGroup, about: (*question).group},
	"usergroups.update":               {means: meant.MessengerChangesGroup, about: (*question).group},
	"usergroups.disable":              {means: meant.MessengerTurnsGroupOff, about: (*question).group},
	"usergroups.enable":               {means: meant.MessengerTurnsGroupOn, about: (*question).group},
	"usergroups.users.update":         {means: meant.MessengerSetsGroupMembers, about: (*question).group},
	"users.deletePhoto":               {means: meant.MessengerDeletesPhoto, final: true},
	"users.invites.send":              {means: meant.MessengerInvites, about: (*question).newcomers},
	"users.invites.link":              {means: meant.MessengerInviteLink, about: (*question).inviteLink},
	"users.invites.resend":            {means: meant.MessengerSendsInvitationAgain},
	"users.invites.extend":            {means: meant.MessengerExtendsInvitation},
	"users.invites.revoke":            {means: meant.MessengerRevokesInvitation},
	"users.invites.revokeAll":         {means: meant.MessengerRevokesInvitations},
	"workflows.delete":                {means: meant.MessengerDeletesWorkflow, final: true, about: (*question).workflow},
	"workflows.publish":               {means: meant.MessengerPublishesWorkflow, about: (*question).workflow},
	"workflows.unpublish":             {means: meant.MessengerUnpublishesWorkflow, about: (*question).workflow},
}

// AppQuestion words what an installed app asks its person before a request
// AppRule says is asked about (app.Service's AppQuestion).
func (service *Service) AppQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	method, _ := strings.CutPrefix(request.URL.Path, Prefix+"api/")
	asked, known := questions[method]
	if !known {
		asked, known = adminQuestions[method]
	}
	person, signed := account.FromRequest(request)
	if !known || !signed || service.Data() == nil {
		return account.AppQuestion{}, nil
	}
	args, err := slackapi.Args(request)
	if err != nil {
		return account.AppQuestion{}, err
	}
	call := &slackapi.Call{Request: request, Args: args, Method: method, Person: person, Authed: true}
	if refusal := slackapi.RefusedFirst(call); refusal != nil {
		// Refused before it looks at anything: the answer, as the method's.
		return account.AppQuestion{}, account.AppRefusal{Status: http.StatusOK, Body: map[string]any{"ok": false, "error": refusal.Code}}
	}
	ctx := request.Context()
	find := service.web.people.member
	if asked.outside {
		find = service.web.people.joiner
	}
	me, err := find(ctx, call)
	worded := &question{web: service.web, ctx: ctx, me: me, call: call, ko: strings.HasPrefix(language, "ko")}
	if looks := refusedAnyway[method]; err == nil && looks != nil {
		err = looks(service.web, ctx, call)
	}
	if err == nil && asked.about != nil {
		err = asked.about(worded)
	}
	if errors.Is(err, errNothingToAsk) {
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) || errors.Is(err, store.ErrNotFound) {
		// What it is done to isn't there, or isn't theirs to do: that is the
		// answer, and nobody is asked for a yes that leads nowhere.
		code := "not_found"
		if refusal.Code != "" {
			code = refusal.Code
		}
		return account.AppQuestion{}, account.AppRefusal{Status: http.StatusOK, Body: map[string]any{"ok": false, "error": code}}
	} else if err != nil {
		return account.AppQuestion{}, err
	}
	does := asked.means
	if does.Means == "" {
		does = worded.own(asked.ko, asked.en)
	}
	switch {
	case worded.what != nil:
		does = meant.On(does, *worded.what)
	case worded.to != "":
		does = meant.On(does, meant.PlainWords(worded.to))
	}
	kind := asked.kind
	if kind == "" {
		kind = method
	}
	if asked.once {
		kind = ""
	}
	question := account.AppQuestion{Sent: worded.sent, Final: asked.final || worded.final, Kind: kind, Always: asked.always}
	question.Say(language, does, worded.lines, nil)
	return question, nil
}

// AgentAsks says which requests a connection's key makes wait for its
// person's yes (app.Service's AgentAsks): what an installed app asks about,
// and what administrators alone do that can't be taken back, lets people in
// or out, opens something to them or changes what keeps them safe — every
// change of administrators' but those admin_unasked.go says why it doesn't
// ask about, so one forgotten asks.
func AgentAsks(request *http.Request) bool {
	method, ok := strings.CutPrefix(request.URL.Path, Prefix+"api/")
	return ok && asksAgents(method)
}

func asksAgents(method string) bool {
	_, asks := questions[method]
	_, administers := adminQuestions[method]
	return asks || administers || strings.HasPrefix(method, "admin.") && slackapi.MethodChanges(method) && adminUnasked[method] == ""
}

// short is text on one line, no longer than one reads.
func short(text string, most int) string { return meant.OneLine(text, most) }

func quoted(name string) string { return "‘" + short(name, 80) + "’" }

// on is what a question is about.
func (asked *question) on(what meant.Value) { asked.what = &what }

// titled is a thing by its name.
func titled(name string) meant.Value { return meant.Quoted(meant.Text(name, 80)) }

// place names a conversation as its person reads it.
func (asked *question) place(named string) (meant.Value, error) {
	if strings.HasPrefix(named, "#") {
		return meant.Text(named, 80), nil
	}
	if strings.HasPrefix(named, "U") || strings.HasPrefix(named, "W") {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, named)
		return meant.Said(meant.MessengerDirectMessages(meant.Text(person.Name(), 80))), err
	}
	channel, err := asked.me.data.ConversationByID(asked.ctx, asked.me.user.PK, asked.me.workspace, named)
	if err != nil {
		return meant.Value{}, err
	}
	if channel.Kind == "public" || channel.Kind == "private" {
		return meant.Text("#"+channel.Name, 81), nil
	}
	ids, err := asked.me.data.MemberIDs(asked.ctx, channel.PK)
	if err != nil {
		return meant.Value{}, err
	}
	others := []meant.Value{}
	for _, id := range ids {
		if id == asked.me.user.ID {
			continue
		}
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return meant.Value{}, err
		}
		others = append(others, meant.Text(person.Name(), 40))
	}
	return meant.Said(meant.MessengerDirectMessages(meant.List(others))), nil
}

func (asked *question) channel() error {
	place, err := asked.place(arg(asked.call, "channel"))
	asked.on(place)
	return err
}

func (asked *question) message() error {
	channel, message, err := asked.web.message(asked.ctx, asked.me, asked.call, "ts")
	if err == nil {
		err = asked.web.deletable(asked.ctx, asked.me, channel, message)
	}
	if err != nil {
		return err
	}
	if message.User != asked.me.user.PK {
		people, err := asked.me.data.PeopleByPK(asked.ctx, asked.me.workspace, []int64{message.User})
		if err != nil {
			return err
		}
		asked.tell(meant.MessengerWrittenBy(meant.Text(people[message.User].Name(), 80)))
	}
	words := message.Text
	if words == "" {
		words = richtext.Words(message.Blocks)
	}
	if words != "" {
		asked.tell(meant.Only(meant.Quoted(meant.Text(words, 200))))
	}
	return asked.channel()
}

func (asked *question) renamed() error {
	asked.tell(meant.Field(meant.MessengerLabelNewName, meant.Text("#"+arg(asked.call, "name"), 81)))
	return asked.channel()
}

// whom are those a call names, by name.
func (asked *question) whom(field string) ([]meant.Value, error) {
	ids, err := names(asked.call, field)
	if err != nil {
		return nil, err
	}
	named := []meant.Value{}
	for _, id := range ids {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return nil, err
		}
		named = append(named, meant.Text(person.Name(), 40))
	}
	return named, nil
}

// people is whom as a line in the server's own words tells them, "" for none.
func (asked *question) people(field string) (string, error) {
	named, err := asked.whom(field)
	if err != nil || len(named) == 0 {
		return "", err
	}
	return meant.List(named).In(map[bool]string{true: "ko", false: "en"}[asked.ko]), nil
}

func (asked *question) invited() error {
	field := "users"
	if asked.call.Method == "conversations.kick" {
		field = "user"
	}
	people, err := asked.whom(field)
	if err != nil {
		return err
	}
	if field == "users" {
		asked.tell(meant.Field(meant.MessengerLabelAdded, meant.List(people)), meant.MessengerReadsEarlier)
	} else {
		asked.tell(meant.Field(meant.MessengerLabelRemoved, meant.List(people)))
	}
	return asked.channel()
}

func (asked *question) items() error {
	open, err := asked.web.listByID(asked.ctx, asked.me, arg(asked.call, "list_id"))
	if err != nil {
		return err
	}
	asked.on(titled(open.file.Title))
	if ids, err := names(asked.call, "ids"); err == nil && len(ids) > 1 {
		asked.tell(meant.MessengerItems(len(ids)))
	}
	return nil
}

func (asked *question) file() error {
	file, err := asked.web.file(asked.ctx, asked.me, asked.call)
	asked.on(titled(file.Title))
	return err
}

func (asked *question) comment() error {
	_, file, comment, err := asked.web.ownComment(asked.ctx, asked.call, true)
	if err != nil {
		return err
	}
	asked.on(titled(file.Title))
	said := comment.Text
	if said == "" {
		// Files alone are named.
		held, err := asked.me.data.CommentFiles(asked.ctx, []string{comment.ID})
		if err != nil {
			return err
		}
		names := []string{}
		for _, one := range held[comment.ID] {
			names = append(names, one.Name)
		}
		said = strings.Join(names, ", ")
	}
	asked.tell(meant.Only(meant.Quoted(meant.Text(said, 200))))
	return nil
}

func (asked *question) emoji() error {
	asked.on(meant.Text(":"+short(strings.Trim(arg(asked.call, "name"), ":"), 80)+":", 83))
	return nil
}

func (asked *question) group() error {
	if asked.call.Method == "usergroups.create" {
		asked.on(titled(arg(asked.call, "name")))
	} else {
		group, err := asked.web.usergroupNamed(asked.ctx, asked.me, asked.call)
		if err != nil {
			return err
		}
		asked.on(meant.Text("@"+group.Handle, 81))
		if name := arg(asked.call, "name"); name != "" && name != group.Name {
			asked.tell(meant.Field(meant.MessengerLabelNewName, meant.Text(name, 80)))
		}
	}
	if arg(asked.call, "users") == "" {
		return nil
	}
	people, err := asked.whom("users")
	asked.tell(meant.Field(meant.MessengerLabelMembers, meant.List(people)))
	return err
}

func (asked *question) newcomers() error {
	emails, err := names(asked.call, "emails")
	if err != nil {
		return err
	}
	asked.on(titled(asked.me.workspace.Name))
	asked.tell(meant.Field(meant.MessengerLabelInvited, meant.Names(emails)))
	switch arg(asked.call, "type") {
	case "multi_channel_guest", "single_channel_guest":
		channels, err := names(asked.call, "channel_ids")
		if err != nil {
			return err
		}
		places := []meant.Value{}
		for _, id := range channels {
			place, err := asked.place(id)
			if err != nil {
				return err
			}
			places = append(places, place)
		}
		asked.tell(meant.Field(meant.MessengerLabelGuestsOf, meant.List(places)))
	default:
		asked.tell(meant.MessengerComeAsMembers)
	}
	return nil
}

func (asked *question) inviteLink() error {
	asked.on(titled(asked.me.workspace.Name))
	asked.tell(meant.MessengerAnyoneJoins)
	return nil
}

func (asked *question) workflow() error {
	workflow, _, err := asked.web.workflowByID(asked.ctx, asked.me, arg(asked.call, "workflow_id"))
	asked.on(titled(workflow.Title))
	if err == nil && asked.call.Method == "workflows.publish" {
		asked.tell(meant.MessengerRunsAsYou)
	}
	return err
}
