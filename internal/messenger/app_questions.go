package messenger

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an installed app's person is asked before it does what can't be
// taken back, lets people in, or says something people outside read: what
// it does, to what and to whom, by the names the person reads on their own
// screens. An agent's key is asked about the same, and about what
// administrators alone do (admin_questions.go), where its connection asks.

// asking is a method's question: what it does in Korean and in English, and
// whether it can't be undone.
type asking struct {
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
	web   *web
	ctx   context.Context
	me    caller
	call  *slackapi.Call
	ko    bool
	to    string
	lines []string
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

func (asked *question) add(ko, en string, values ...any) {
	asked.lines = append(asked.lines, asked.say(ko, en, values...))
}

// errNothingToAsk is a request its question finds nothing in to ask about.
var errNothingToAsk = errors.New("messenger: nothing to ask")

var questions = map[string]asking{
	"chat.delete":                     {ko: "메시지 삭제", en: "Delete a message", final: true, about: (*question).message},
	"conversations.archive":           {ko: "채널 보관", en: "Archive a channel", about: (*question).channel},
	"conversations.unarchive":         {ko: "채널 보관 취소", en: "Bring back an archived channel", about: (*question).channel},
	"conversations.rename":            {ko: "채널 이름 바꾸기", en: "Rename a channel", about: (*question).renamed},
	"conversations.invite":            {ko: "채널에 사람 추가", en: "Add people to a channel", about: (*question).invited},
	"conversations.retention.set":     {ko: "메시지 내역 바꾸기", en: "Change how long messages are kept", about: (*question).history},
	"conversations.mpimToPrivate":     {ko: "그룹 대화를 비공개 채널로 바꾸기", en: "Make a group conversation a private channel", about: (*question).renamed},
	"conversations.kick":              {ko: "채널에서 사람 빼기", en: "Remove someone from a channel", about: (*question).invited},
	"canvases.access.set":             {ko: "캔버스 공유", en: "Share a canvas", about: (*question).shared},
	"canvases.access.delete":          {ko: "캔버스 공유 취소", en: "Stop sharing a canvas", about: (*question).shared},
	"canvases.delete":                 {ko: "캔버스 영구 삭제", en: "Delete a canvas for good", final: true, about: (*question).shared},
	"slackLists.access.set":           {ko: "리스트 공유", en: "Share a list", about: (*question).shared},
	"links.share":                     {ko: "링크로 붙인 항목 공유", en: "Share what a link names", about: (*question).linkShared},
	"slackLists.access.delete":        {ko: "리스트 공유 취소", en: "Stop sharing a list", about: (*question).shared},
	"slackLists.delete":               {ko: "리스트 영구 삭제", en: "Delete a list for good", final: true, about: (*question).shared},
	"slackLists.items.delete":         {ko: "리스트 항목 삭제", en: "Delete an item of a list", final: true, about: (*question).items},
	"slackLists.items.deleteMultiple": {ko: "리스트 항목 삭제", en: "Delete items of a list", final: true, about: (*question).items},
	"files.delete":                    {ko: "파일 영구 삭제", en: "Delete a file for good", final: true, about: (*question).file},
	"files.sharedPublicURL":           {ko: "링크가 있는 누구나 파일을 보게 하기", en: "Let anyone with the link see a file", about: (*question).file},
	"files.sharing.limit":             {ko: "캔버스나 리스트를 공유할 수 있는 사람 바꾸기", en: "Change who can share a canvas or a list", about: (*question).limited},
	"files.comments.delete":           {ko: "댓글 삭제", en: "Delete a comment", final: true, about: (*question).comment},
	"emoji.add":                       {ko: "사용자 지정 이모티콘 추가", en: "Add a custom emoji", about: (*question).emoji},
	"emoji.remove":                    {ko: "사용자 지정 이모티콘 삭제", en: "Delete a custom emoji", final: true, about: (*question).emoji},
	"usergroups.create":               {ko: "사용자 그룹 만들기", en: "Make a user group", about: (*question).group},
	"usergroups.update":               {ko: "사용자 그룹 바꾸기", en: "Change a user group", about: (*question).group},
	"usergroups.disable":              {ko: "사용자 그룹 끄기", en: "Turn off a user group", about: (*question).group},
	"usergroups.enable":               {ko: "사용자 그룹 켜기", en: "Turn on a user group", about: (*question).group},
	"usergroups.users.update":         {ko: "사용자 그룹의 멤버 바꾸기", en: "Change who is in a user group", about: (*question).group},
	"users.deletePhoto":               {ko: "프로필 사진 삭제", en: "Delete your profile photo", final: true},
	"users.invites.send":              {ko: "워크스페이스에 초대", en: "Invite people to the workspace", about: (*question).newcomers},
	"users.invites.link":              {ko: "워크스페이스 초대 링크", en: "The workspace’s invitation link", about: (*question).inviteLink},
	"users.invites.resend":            {ko: "초대 다시 보내기", en: "Send an invitation again"},
	"users.invites.extend":            {ko: "초대 연장", en: "Extend an invitation"},
	"users.invites.revoke":            {ko: "초대 취소", en: "Take an invitation back"},
	"users.invites.revokeAll":         {ko: "보류 중인 초대 모두 삭제", en: "Revoke every pending invitation"},
	"workflows.delete":                {ko: "워크플로 삭제", en: "Delete a workflow", final: true, about: (*question).workflow},
	"workflows.publish":               {ko: "워크플로 게시", en: "Publish a workflow", about: (*question).workflow},
	"workflows.unpublish":             {ko: "워크플로 게시 취소", en: "Unpublish a workflow", about: (*question).workflow},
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
	does := asked.en
	if worded.ko {
		does = asked.ko
	}
	if worded.to != "" {
		does += " · " + worded.to
	}
	kind := asked.kind
	if kind == "" {
		kind = method
	}
	if asked.once {
		kind = ""
	}
	return account.AppQuestion{Does: does, Details: worded.lines, Sent: worded.sent, Final: asked.final || worded.final, Kind: kind, Always: asked.always}, nil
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
func short(text string, most int) string {
	text = strings.Join(strings.Fields(text), " ")
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most]) + "…"
	}
	return text
}

func quoted(name string) string { return "‘" + short(name, 80) + "’" }

// place names a conversation as its person reads it.
func (asked *question) place(named string) (string, error) {
	if strings.HasPrefix(named, "#") {
		return short(named, 80), nil
	}
	if strings.HasPrefix(named, "U") || strings.HasPrefix(named, "W") {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, named)
		return asked.say("%s 님과의 다이렉트 메시지", "your direct messages with %s", short(person.Name(), 80)), err
	}
	channel, err := asked.me.data.ConversationByID(asked.ctx, asked.me.user.PK, asked.me.workspace, named)
	if err != nil {
		return "", err
	}
	if channel.Kind == "public" || channel.Kind == "private" {
		return "#" + short(channel.Name, 80), nil
	}
	ids, err := asked.me.data.MemberIDs(asked.ctx, channel.PK)
	if err != nil {
		return "", err
	}
	others := []string{}
	for _, id := range ids {
		if id == asked.me.user.ID {
			continue
		}
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return "", err
		}
		others = append(others, short(person.Name(), 40))
	}
	return asked.say("%s 님과의 다이렉트 메시지", "your direct messages with %s", short(strings.Join(others, ", "), 120)), nil
}

func (asked *question) channel() (err error) {
	asked.to, err = asked.place(arg(asked.call, "channel"))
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
		asked.add("%s 님이 쓴 메시지입니다.", "Written by %s.", short(people[message.User].Name(), 80))
	}
	words := message.Text
	if words == "" {
		words = richtext.Words(message.Blocks)
	}
	if words != "" {
		asked.lines = append(asked.lines, quoted(short(words, 200)))
	}
	return asked.channel()
}

// history says what a conversation's messages are to be kept for.
func (asked *question) history() error {
	switch days := arg(asked.call, "duration_days"); {
	case arg(asked.call, "use_default") == "true":
		asked.add("워크스페이스 설정 사용", "The workspace’s setting")
	case days == "0":
		asked.add("모든 메시지 보관", "Keep all messages")
	default:
		asked.add("%s일 후에 메시지 삭제", "Messages deleted after %s days", short(days, 8))
	}
	return asked.channel()
}

func (asked *question) renamed() error {
	asked.add("새 이름: #%s", "New name: #%s", short(arg(asked.call, "name"), 80))
	return asked.channel()
}

// people are those a call names, by name.
func (asked *question) people(field string) (string, error) {
	ids, err := names(asked.call, field)
	if err != nil {
		return "", err
	}
	named := []string{}
	for _, id := range ids {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return "", err
		}
		named = append(named, short(person.Name(), 40))
	}
	return short(strings.Join(named, ", "), 400), nil
}

func (asked *question) invited() error {
	field := "users"
	if asked.call.Method == "conversations.kick" {
		field = "user"
	}
	people, err := asked.people(field)
	if err != nil {
		return err
	}
	if field == "users" {
		asked.add("추가할 사람: %s", "People to add: %s", people)
		asked.add("이 채널의 지난 메시지도 읽을 수 있게 됩니다.", "They can then read the channel’s earlier messages too.")
	} else {
		asked.add("뺄 사람: %s", "Who is removed: %s", people)
	}
	return asked.channel()
}

var accessWords = map[string][2]string{"read": {"보기", "can view"}, "comment": {"코멘트", "can comment"}, "write": {"편집", "can edit"}, "owner": {"소유", "owner"}}

func (asked *question) shared() error {
	id := arg(asked.call, "canvas_id")
	if id == "" {
		id = arg(asked.call, "list_id")
	}
	if id == "" {
		id = arg(asked.call, "id")
	}
	file, _, err := asked.web.givenByID(asked.ctx, asked.me, id)
	if err != nil {
		return err
	}
	asked.to = quoted(file.Title)
	if !strings.Contains(asked.call.Method, ".access.") {
		return nil
	}
	whom, err := asked.people("user_ids")
	if err != nil {
		return err
	}
	channels, err := names(asked.call, "channel_ids")
	if err != nil {
		return err
	}
	for _, id := range channels {
		place, err := asked.place(id)
		if err != nil {
			return err
		}
		whom = strings.TrimPrefix(whom+", "+place, ", ")
	}
	asked.add("누구: %s", "Who: %s", whom)
	if level, named := accessWords[arg(asked.call, "access_level")]; named {
		asked.add("할 수 있게 되는 일: %s", "What they can do: %s", map[bool]string{true: level[0], false: level[1]}[asked.ko])
	}
	return nil
}

// linkWords are a link's roles as the person reads them.
var linkWords = map[string][2]string{"reader": {"보기", "can view"}, "commenter": {"댓글", "can comment"}, "writer": {"편집", "can edit"}}

// linkShared names what a link names as the person sees it, the
// conversation it was put in, who of its people get access — those asked,
// else all who can't open it — and what they can then do.
func (asked *question) linkShared() error {
	channel, err := asked.web.conversation(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	link := arg(asked.call, "link")
	found, err := asked.web.reachOf(asked.ctx, asked.me, channel.PK, link)
	if err != nil {
		return err
	}
	asked.to = quoted(cmp.Or(found.card.Title, link))
	place, err := asked.place(channel.ID)
	if err != nil {
		return err
	}
	chosen := listArg(asked.call, "users")
	named := []string{}
	for _, at := range found.cant {
		if len(chosen) > 0 && !slices.Contains(chosen, found.users[at]) {
			continue
		}
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, found.users[at])
		if err != nil {
			return err
		}
		named = append(named, short(person.Name(), 40))
	}
	asked.add("대화: %s", "Conversation: %s", place)
	asked.add("누구: %s", "Who: %s", strings.Join(named, ", "))
	if level, ok := linkWords[arg(asked.call, "role")]; ok {
		asked.add("할 수 있게 되는 일: %s", "What they can do: %s", map[bool]string{true: level[0], false: level[1]}[asked.ko])
	}
	return nil
}

func (asked *question) items() error {
	open, err := asked.web.listByID(asked.ctx, asked.me, arg(asked.call, "list_id"))
	if err != nil {
		return err
	}
	asked.to = quoted(open.file.Title)
	if ids, err := names(asked.call, "ids"); err == nil && len(ids) > 1 {
		asked.add("항목 %d개", "%d items", len(ids))
	}
	return nil
}

func (asked *question) file() error {
	file, err := asked.web.file(asked.ctx, asked.me, asked.call)
	asked.to = quoted(file.Title)
	return err
}

func (asked *question) comment() error {
	_, file, comment, err := asked.web.ownComment(asked.ctx, asked.call, true)
	if err != nil {
		return err
	}
	asked.to = quoted(file.Title)
	asked.lines = append(asked.lines, quoted(short(comment.Text, 200)))
	return nil
}

func (asked *question) emoji() error {
	asked.to = ":" + short(strings.Trim(arg(asked.call, "name"), ":"), 80) + ":"
	return nil
}

func (asked *question) group() error {
	if asked.call.Method == "usergroups.create" {
		asked.to = quoted(arg(asked.call, "name"))
	} else {
		group, err := asked.web.usergroupNamed(asked.ctx, asked.me, asked.call)
		if err != nil {
			return err
		}
		asked.to = "@" + short(group.Handle, 80)
		if name := arg(asked.call, "name"); name != "" && name != group.Name {
			asked.add("새 이름: %s", "New name: %s", short(name, 80))
		}
	}
	if arg(asked.call, "users") == "" {
		return nil
	}
	people, err := asked.people("users")
	asked.add("멤버: %s", "Members: %s", people)
	return err
}

func (asked *question) newcomers() error {
	emails, err := names(asked.call, "emails")
	if err != nil {
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("초대할 주소: %s", "Invited: %s", short(strings.Join(emails, ", "), 400))
	switch arg(asked.call, "type") {
	case "multi_channel_guest", "single_channel_guest":
		channels, err := names(asked.call, "channel_ids")
		if err != nil {
			return err
		}
		places := []string{}
		for _, id := range channels {
			place, err := asked.place(id)
			if err != nil {
				return err
			}
			places = append(places, place)
		}
		asked.add("게스트로 이 채널만 봅니다: %s", "As guests of these channels alone: %s", short(strings.Join(places, ", "), 400))
	default:
		asked.add("멤버가 되어 모든 공개 채널을 읽을 수 있습니다.", "They become members, who can read every public channel.")
	}
	return nil
}

func (asked *question) inviteLink() error {
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("이 링크를 받은 사람은 누구나 멤버로 들어올 수 있습니다.", "Anyone with this link can join as a member.")
	return nil
}

func (asked *question) workflow() error {
	workflow, _, err := asked.web.workflowByID(asked.ctx, asked.me, arg(asked.call, "workflow_id"))
	asked.to = quoted(workflow.Title)
	if err == nil && asked.call.Method == "workflows.publish" {
		asked.add("이제부터 이 워크플로의 단계가 회원님의 이름으로 실행됩니다.", "From then on its steps run in your name.")
	}
	return err
}
