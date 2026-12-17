package messenger

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an agent's person is asked before it does what administrators alone
// do: whom it puts in which place, what it opens to whom, what is deleted
// for good. An installed app does none of it (installed_apps.go).

var adminQuestions = map[string]asking{
	"admin.users.setOwner":                           {ko: "소유자로 만들기", en: "Make someone an owner", once: true, about: (*question).member},
	"admin.users.setAdmin":                           {ko: "관리자로 만들기", en: "Make someone an administrator", about: (*question).member},
	"admin.users.setRegular":                         {ko: "일반 멤버로 바꾸기", en: "Make someone a regular member", about: (*question).member},
	"admin.users.setGuest":                           {ko: "게스트로 바꾸기", en: "Make someone a guest", about: (*question).member},
	"admin.users.setExpiration":                      {ko: "게스트의 기한 바꾸기", en: "Change until when someone is a guest", about: (*question).member},
	"admin.users.remove":                             {ko: "멤버 비활성화", en: "Deactivate a member", about: (*question).member},
	"admin.users.deactivate":                         {ko: "멤버 비활성화", en: "Deactivate a member", about: (*question).member},
	"admin.users.restore":                            {ko: "멤버 다시 활성화", en: "Activate a member again", about: (*question).member},
	"admin.users.access.pause":                       {ko: "프런트라인 멤버의 액세스 일시 중지", en: "Pause frontline members’ access", about: (*question).signedOut},
	"admin.users.access.resume":                      {ko: "프런트라인 멤버의 액세스 재개", en: "Resume frontline members’ access", about: (*question).signedOut},
	"admin.users.setFrontline":                       {ko: "프런트라인 멤버로 바꾸거나 되돌리기", en: "Make someone a frontline member, or one no longer", about: (*question).member},
	"admin.frontline.set":                            {ko: "프런트라인 액세스 관리 켜거나 끄기", en: "Turn frontline access on or off", once: true, about: (*question).administers},
	"admin.users.invite":                             {ko: "워크스페이스에 초대", en: "Invite someone to the workspace", about: (*question).inviting},
	"admin.users.assign":                             {ko: "워크스페이스에 사람 넣기", en: "Put someone in a workspace", about: (*question).member},
	"admin.users.session.reset":                      {ko: "로그인 끝내기", en: "Log someone out", about: (*question).signedOut},
	"admin.users.session.resetBulk":                  {ko: "여러 사람의 로그인 끝내기", en: "Log several people out", about: (*question).signedOut},
	"admin.users.session.invalidate":                 {ko: "기기 하나의 로그인 끝내기", en: "Log someone out on one device", about: (*question).signedOut},
	"admin.inviteRequests.approve":                   {ko: "초대 요청 승인", en: "Approve a request to invite someone", about: (*question).inviteRequest},
	"admin.roles.addAssignments":                     {ko: "채널 관리자로 만들기", en: "Make people channel managers", about: (*question).managers},
	"admin.roles.removeAssignments":                  {ko: "채널 관리자에서 빼기", en: "Make people channel managers no longer", about: (*question).managers},
	"admin.usergroups.create":                        {ko: "사용자 그룹 만들기", en: "Make a user group", about: (*question).adminGroup},
	"admin.usergroups.update":                        {ko: "사용자 그룹 바꾸기", en: "Change a user group", about: (*question).adminGroup},
	"admin.usergroups.addUsers":                      {ko: "사용자 그룹에 사람 추가", en: "Add people to a user group", about: (*question).adminGroup},
	"admin.usergroups.removeUsers":                   {ko: "사용자 그룹에서 사람 빼기", en: "Remove people from a user group", about: (*question).adminGroup},
	"admin.usergroups.addChannels":                   {ko: "사용자 그룹의 사람들을 채널에 넣기", en: "Put a user group’s people in channels", about: (*question).adminGroup},
	"admin.usergroups.removeChannels":                {ko: "사용자 그룹의 채널 빼기", en: "Take channels from a user group", about: (*question).adminGroup},
	"admin.usergroups.addTeams":                      {ko: "사용자 그룹을 다른 워크스페이스에서도 쓰기", en: "Make a user group one of other workspaces too", about: (*question).adminGroup},
	"admin.usergroups.uploadUsers":                   {ko: "파일로 사용자 그룹에 사람 추가", en: "Add people to a user group from a file", about: (*question).adminGroup},
	"admin.usergroups.removeTeams":                   {ko: "사용자 그룹을 워크스페이스에서 빼기", en: "Make a user group one of some workspaces no longer", about: (*question).adminGroup},
	"admin.conversations.restrictAccess.addGroup":    {ko: "비공개 채널을 그룹의 사람만 쓰게 하기", en: "Keep a private channel to a group’s people", about: (*question).accessGroup},
	"admin.conversations.restrictAccess.removeGroup": {ko: "비공개 채널에서 그룹 빼기", en: "Take a group off a private channel", about: (*question).accessGroup},

	"admin.conversations.archive":              {ko: "채널 보관", en: "Archive a channel", about: (*question).anyChannels},
	"admin.conversations.bulkArchive":          {ko: "채널 여러 개 보관", en: "Archive several channels", about: (*question).anyChannels},
	"admin.conversations.unarchive":            {ko: "채널 보관 취소", en: "Bring back an archived channel", about: (*question).anyChannels},
	"admin.conversations.rename":               {ko: "채널 이름 바꾸기", en: "Rename a channel", about: (*question).anyChannels},
	"admin.conversations.delete":               {ko: "채널 영구 삭제", en: "Delete a channel for good", final: true, once: true, about: (*question).erased},
	"admin.conversations.bulkDelete":           {ko: "채널 여러 개 영구 삭제", en: "Delete several channels for good", final: true, once: true, about: (*question).erased},
	"admin.conversations.invite":               {ko: "채널에 사람 추가", en: "Add people to a channel", about: (*question).anyChannels},
	"admin.conversations.kick":                 {ko: "채널에서 사람 빼기", en: "Remove people from a channel", about: (*question).anyChannels},
	"admin.conversations.convertToPublic":      {ko: "비공개 채널을 공개로 바꾸기", en: "Make a private channel public", once: true, about: (*question).opened},
	"admin.conversations.convertToPrivate":     {ko: "공개 채널을 비공개로 바꾸기", en: "Make a public channel private", about: (*question).anyChannels},
	"admin.conversations.setTeams":             {ko: "채널을 다른 워크스페이스와 공유", en: "Share a channel with other workspaces", once: true, about: (*question).opened},
	"admin.conversations.bulkMove":             {ko: "채널을 다른 워크스페이스로 옮기기", en: "Move channels to another workspace", about: (*question).anyChannels},
	"admin.conversations.setConversationPrefs": {ko: "채널 권한 바꾸기", en: "Change who may post in a channel", about: (*question).channelPrefs},
	"admin.conversations.setCustomRetention":   {ko: "채널 메시지 보존 기간 바꾸기", en: "Change how long a channel keeps messages", once: true, about: (*question).retention},

	"admin.rules.set":                         {ko: "워크스페이스 설정 바꾸기", en: "Change the workspace’s settings", once: true, about: (*question).workspaceRules},
	"admin.settings.set":                      {ko: "워크스페이스의 이름·이메일 표시와 기본 설정 바꾸기", en: "Change how the workspace shows names and emails, and its defaults", once: true, about: (*question).workspaceSettings},
	"admin.settings.setDomain":                {ko: "워크스페이스 URL 바꾸기", en: "Change the workspace’s URL", once: true, about: (*question).workspaceDomain},
	"admin.teams.settings.setDiscoverability": {ko: "워크스페이스를 찾아 참여할 수 있는 사람 바꾸기", en: "Change who finds a workspace to join", once: true, about: (*question).administers},
	"admin.workspace.delete":                  {ko: "워크스페이스 영구 삭제", en: "Delete the workspace for good", final: true, once: true, about: (*question).wholeWorkspace},
	"admin.emoji.remove":                      {ko: "사용자 지정 이모티콘 삭제", en: "Delete a custom emoji", final: true, about: (*question).emoji},
	"admin.apps.approve":                      {ko: "앱 승인", en: "Approve an app", about: (*question).appPolicy},
	"admin.apps.uninstall":                    {ko: "앱 제거", en: "Take an app out", about: (*question).appPolicy},
	"admin.workflows.unpublish":               {ko: "워크플로 게시 취소", en: "Unpublish workflows", about: (*question).anyWorkflows},
	"admin.workflows.collaborators.add":       {ko: "워크플로에 관리자 추가", en: "Have people manage workflows", about: (*question).anyWorkflows},
	"admin.workflows.collaborators.remove":    {ko: "워크플로에서 관리자 빼기", en: "Have people manage workflows no longer", about: (*question).anyWorkflows},

	"admin.legalHolds.release": {ko: "법적 보존 해제", en: "Release a legal hold", final: true, once: true, about: (*question).hold},
	"admin.discovery.create":   {ko: "준법 내보내기", en: "Gather conversations for a case", once: true, about: (*question).discovery},
	"admin.export.link":        {ko: "워크스페이스 데이터 내보내기", en: "Export the workspace’s data", once: true, about: (*question).exported},
	"admin.dlp.alerts.resolve": {ko: "데이터 유출 방지 알림 처리", en: "Settle a DLP alert", about: (*question).alert},
	"admin.dlp.rules.remove":   {ko: "데이터 유출 방지 규칙 삭제", en: "Delete a DLP rule", final: true, about: (*question).dlpRule},
	"admin.barriers.delete":    {ko: "정보 차단 삭제", en: "Take an information barrier away", once: true, about: (*question).barrier},

	"apps.install":           {ko: "앱 설치", en: "Install an app", about: (*question).ownApp},
	"apps.remove":            {ko: "앱 제거", en: "Take an app out", about: (*question).ownApp},
	"apps.manifest.delete":   {ko: "앱 영구 삭제", en: "Delete an app for good", final: true, once: true, about: (*question).ownApp},
	"apps.collaborators.add": {ko: "앱을 돌보는 사람 추가", en: "Have someone look after an app", about: (*question).ownApp},
	"apps.collaborators.set": {ko: "앱을 돌보는 사람 바꾸기", en: "Change who looks after an app", about: (*question).ownApp},
	"apps.secrets.renew":     {ko: "앱의 비밀 새로 만들기", en: "Replace an app’s secret", final: true, once: true, about: (*question).ownApp},
	"apps.tokens.create":     {ko: "앱 토큰 만들기", en: "Make an app’s token", once: true, about: (*question).ownApp},
	"apps.webhooks.create":   {ko: "들어오는 웹후크 만들기", en: "Make an incoming webhook", about: (*question).ownApp},
	"bridges.connect":        {ko: "Slack 워크스페이스 연결", en: "Connect a Slack workspace", once: true, about: (*question).administers},
	"bridges.add":            {ko: "채널을 Slack 채널과 연결", en: "Join a channel to one on Slack", once: true, about: (*question).bridged},
	"imports.people.claim":   {ko: "가져온 사람이 누구인지 정하기", en: "Say who an imported person is", final: true, about: (*question).claimed},
	"team.profile.set":       {ko: "프로필 칸 바꾸기", en: "Change the profile’s fields", about: (*question).administers},
}

// administers has the caller look after the workspace, or ends there.
func (asked *question) administers() error {
	_, err := asked.web.adminOf(asked.ctx, asked.call)
	return err
}

func (asked *question) member() error {
	if err := asked.administers(); err != nil {
		return err
	}
	person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, arg(asked.call, "user_id"))
	if err != nil {
		return found(err, "user_not_found")
	}
	asked.to = quoted(person.Name())
	switch asked.call.Method {
	case "admin.users.setGuest":
		places, err := asked.places("channel_ids")
		if err != nil {
			return err
		}
		asked.add("이 채널만 보게 됩니다: %s", "They then read these channels alone: %s", places)
	case "admin.users.remove", "admin.users.deactivate":
		asked.add("더 들어올 수 없고, 쓴 글은 남습니다.", "They can’t come in any more; what they wrote stays.")
	}
	return nil
}

// signedOut names whose sign-ins a call ends, and where.
func (asked *question) signedOut() error {
	if err := asked.administers(); err != nil {
		return err
	}
	ids := listed(asked.call, "user_ids")
	if id := arg(asked.call, "user_id"); id != "" {
		ids = []string{id}
	}
	if user, _, ok := strings.Cut(arg(asked.call, "session_id"), "."); ok {
		ids = []string{user}
	}
	names := []string{}
	for _, id := range ids {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return found(err, "user_not_found")
		}
		names = append(names, quoted(person.Name()))
	}
	asked.to = short(strings.Join(names, ", "), 400)
	switch {
	case asked.call.Method == "admin.users.session.invalidate":
		asked.add("그 기기에서 다시 로그인해야 합니다.", "They log in again on that device.")
	case arg(asked.call, "mobile_only") == "true":
		asked.add("휴대폰·태블릿에서 다시 로그인해야 합니다.", "They log in again on their phones and tablets.")
	case arg(asked.call, "web_only") == "true":
		asked.add("브라우저·컴퓨터 앱에서 다시 로그인해야 합니다.", "They log in again in browsers and the computer app.")
	default:
		asked.add("모든 기기에서 다시 로그인해야 합니다.", "They log in again on every device.")
	}
	return nil
}

// accessGroup names the channel and group a call keeps it to, and who
// leaves for it.
func (asked *question) accessGroup() error {
	if err := asked.administers(); err != nil {
		return err
	}
	channel, err := asked.web.anyChannel(asked.ctx, asked.me, arg(asked.call, "channel_id"))
	if err != nil {
		return err
	}
	group, err := asked.me.data.Usergroup(asked.ctx, asked.me.workspace.Org, arg(asked.call, "group_id"))
	if err != nil {
		return found(err, "group_not_found")
	}
	asked.to = "#" + short(channel.Name, 80)
	if asked.call.Method == "admin.conversations.restrictAccess.addGroup" {
		asked.add("@%s 그룹의 사람만 남고 다른 사람은 채널에서 빠집니다.", "Only @%s’s people stay; the rest leave the channel.", short(group.Handle, 80))
	} else {
		asked.add("@%s 그룹으로만 들어와 있던 사람은 채널에서 빠집니다.", "Those in it by @%s alone leave the channel.", short(group.Handle, 80))
	}
	return nil
}

// places are the channels a call names, as an administrator finds them.
func (asked *question) places(field string) (string, error) {
	named, err := names(asked.call, field)
	if err != nil {
		return "", err
	}
	places := []string{}
	for _, id := range named {
		channel, err := asked.web.anyChannel(asked.ctx, asked.me, id)
		if err != nil {
			return "", err
		}
		places = append(places, "#"+short(channel.Name, 80))
	}
	return short(strings.Join(places, ", "), 400), nil
}

func (asked *question) inviting() (err error) {
	if asked.me, err = asked.web.adminIn(asked.ctx, asked.call); err != nil { // into the workspace team_id names
		return err
	}
	asked.call.Args["emails"] = arg(asked.call, "email")
	if flag(asked.call, "is_restricted") || flag(asked.call, "is_ultra_restricted") {
		asked.call.Args["type"] = "multi_channel_guest"
	}
	return asked.newcomers()
}

func (asked *question) inviteRequest() error {
	if err := asked.administers(); err != nil {
		return err
	}
	one, err := asked.me.data.InviteRequestByID(asked.ctx, asked.me.workspace.ID, arg(asked.call, "invite_request_id"))
	if err != nil {
		return found(err, "invite_request_not_found")
	}
	asked.to = quoted(one.Email)
	return nil
}

func (asked *question) managers() error {
	people, err := asked.people("user_ids")
	if err != nil {
		return err
	}
	places, err := asked.places("entity_ids")
	asked.to = places
	asked.add("사람: %s", "People: %s", people)
	return err
}

func (asked *question) adminGroup() error {
	if err := asked.administers(); err != nil {
		return err
	}
	if asked.call.Method == "admin.usergroups.create" {
		asked.to = quoted(arg(asked.call, "name"))
		return nil
	}
	id, refusal := arg(asked.call, "id"), "invalid_usergroup"
	if id == "" {
		id, refusal = arg(asked.call, "usergroup_id"), "usergroup_not_found"
	}
	group, err := asked.me.data.Usergroup(asked.ctx, asked.me.workspace.Org, id)
	if err != nil {
		return found(err, refusal)
	}
	asked.to = "@" + short(group.Handle, 80)
	if name := arg(asked.call, "name"); name != "" && name != group.Name {
		asked.add("새 이름: %s", "New name: %s", short(name, 80))
	}
	if arg(asked.call, "users") != "" || asked.call.Args["users"] != nil {
		people, err := asked.people("users")
		if err != nil {
			return err
		}
		asked.add("사람: %s", "People: %s", people)
	}
	if places, err := asked.places("channel_ids"); err != nil {
		return err
	} else if places != "" {
		asked.add("채널: %s", "Channels: %s", places)
	}
	return nil
}

func (asked *question) anyChannels() error {
	if err := asked.administers(); err != nil {
		return err
	}
	if asked.call.Args["channel_id"] == nil && asked.call.Args["channel_ids"] == nil {
		asked.call.Args["channel_id"] = arg(asked.call, "channel")
	}
	field := "channel_ids"
	if arg(asked.call, "channel_id") != "" {
		field = "channel_id"
	}
	places, err := asked.places(field)
	if err != nil {
		return err
	}
	asked.to = places
	if people, err := asked.people("user_ids"); err != nil {
		return err
	} else if people != "" {
		asked.add("사람: %s", "People: %s", people)
	}
	if asked.call.Method == "admin.conversations.rename" {
		asked.add("새 이름: #%s", "New name: #%s", short(arg(asked.call, "name"), 80))
	}
	return nil
}

func (asked *question) erased() error {
	asked.add("안의 메시지가 모든 사람에게서 영구 삭제됩니다.", "Every message in it is deleted for everyone, for good.")
	return asked.anyChannels()
}

func (asked *question) opened() error {
	asked.add("지난 메시지까지 모든 멤버가 읽을 수 있게 됩니다.", "Every member can then read it, its earlier messages too.")
	return asked.anyChannels()
}

func (asked *question) channelPrefs() error {
	if prefs := arg(asked.call, "prefs"); prefs != "" {
		asked.sent = append(asked.sent, short(prefs, 500))
	}
	return asked.anyChannels()
}

func (asked *question) retention() error {
	days, err := number(asked.call, "duration_days", 0)
	if err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	if days > 0 {
		asked.final = true
		asked.add("%d일이 지난 메시지는 영구 삭제됩니다.", "Messages older than %d days are deleted for good.", days)
	} else {
		asked.add("메시지를 계속 보존합니다.", "Messages are kept for good.")
	}
	return asked.anyChannels()
}

func (asked *question) wholeWorkspace() error {
	if err := asked.administers(); err != nil {
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("메시지와 파일, 앱이 모두 삭제되고 되돌릴 수 없습니다.", "Its messages, files and apps are all deleted, and nothing brings them back.")
	return nil
}

func (asked *question) workspaceRules() error {
	if err := asked.administers(); err != nil {
		return err
	}
	given := map[string]any{}
	if _, err := structured(asked.call, "rules", &given); err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	asked.to = quoted(asked.me.workspace.Name)
	for _, name := range slices.Sorted(maps.Keys(given)) {
		days, _ := given[name].(float64)
		switch {
		case name == "keep_messages" && days > 0:
			asked.final = true
			asked.add("%d일이 지난 메시지는 영구 삭제됩니다.", "Messages older than %d days are deleted for good.", int(days))
		case name == "keep_files" && days > 0:
			asked.final = true
			asked.add("%d일이 지난 파일은 영구 삭제됩니다.", "Files older than %d days are deleted for good.", int(days))
		default:
			value, _ := json.Marshal(given[name])
			asked.sent = append(asked.sent, short(name+": "+string(value), 120))
		}
	}
	return nil
}

func (asked *question) scoped(app store.App, manifest appdoc.Manifest) {
	asked.to = quoted(app.Name)
	if scopes := askedScopes(manifest); len(scopes) > 0 {
		asked.add("앱이 쓰는 권한: %s", "What it may use: %s", short(strings.Join(scopes, ", "), 400))
	}
}

func (asked *question) appPolicy() error {
	if err := asked.administers(); err != nil {
		return err
	}
	app, manifest, err := asked.policyApp()
	if err != nil {
		return err
	}
	asked.scoped(app, manifest)
	if asked.call.Method == "admin.apps.approve" {
		asked.add("모든 멤버가 이 앱을 설치할 수 있게 됩니다.", "Every member can then install it.")
	}
	return nil
}

func (asked *question) ownApp() error {
	_, app, manifest, err := asked.web.app(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.scoped(app, manifest)
	for _, field := range []string{"user_id", "users"} {
		if people, err := asked.people(field); err != nil {
			return err
		} else if people != "" {
			asked.add("이 앱을 편집하고 앱의 비밀을 볼 수 있게 되는 사람: %s", "Who can then change the app and see its secrets: %s", people)
		}
	}
	return nil
}

func (asked *question) dlpRule() error {
	if err := asked.administers(); err != nil {
		return err
	}
	rules, err := asked.me.data.DLPRules(asked.ctx, asked.me.workspace.Org)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(rules, func(one store.DLPRule) bool { return one.ID == arg(asked.call, "rule_id") })
	if at < 0 {
		return slackapi.Refuse("rule_not_found")
	}
	asked.to = quoted(rules[at].Name)
	return nil
}

func (asked *question) barrier() error {
	if err := asked.administers(); err != nil {
		return err
	}
	barriers, err := asked.me.data.Barriers(asked.ctx, asked.me.workspace.Org)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(barriers, func(one store.Barrier) bool { return one.ID == arg(asked.call, "barrier_id") })
	if at < 0 {
		return slackapi.Refuse("barrier_not_found")
	}
	group, err := asked.me.data.Usergroup(asked.ctx, asked.me.workspace.Org, barriers[at].Primary)
	if err != nil {
		return err
	}
	asked.to = "@" + short(group.Handle, 80)
	asked.add("막아 두었던 사람들이 다시 서로 이야기할 수 있게 됩니다.", "People kept apart can talk with each other again.")
	return nil
}

func (asked *question) anyWorkflows() error {
	if err := asked.administers(); err != nil {
		return err
	}
	ids, err := names(asked.call, "workflow_ids")
	if err != nil {
		return err
	}
	titles := []string{}
	for _, id := range ids {
		one, err := asked.me.data.WorkflowByID(asked.ctx, id)
		if err != nil {
			return found(err, "workflow_not_found")
		}
		titles = append(titles, quoted(one.Title))
	}
	asked.to = short(strings.Join(titles, ", "), 400)
	if people, err := asked.people("collaborator_ids"); err != nil {
		return err
	} else if people != "" {
		asked.add("사람: %s", "People: %s", people)
	}
	return nil
}

func (asked *question) hold() error {
	if err := asked.administers(); err != nil {
		return err
	}
	holds, err := asked.me.data.LegalHolds(asked.ctx, asked.me.workspace.Org)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(holds, func(one store.Hold) bool { return one.ID == arg(asked.call, "hold_id") && one.ReleasedAt == 0 })
	if at < 0 {
		return slackapi.Refuse("hold_not_found")
	}
	asked.to = quoted(holds[at].Name)
	asked.add("이 보존으로만 남아 있던 삭제된 메시지가 영구 삭제됩니다.", "The deleted messages it alone kept go for good.")
	return nil
}

func (asked *question) discovery() error {
	if err := asked.administers(); err != nil {
		return err
	}
	people, err := asked.people("users")
	if err != nil {
		return err
	}
	places, err := asked.places("channels")
	if err != nil {
		return err
	}
	if people != "" {
		asked.add("이 사람들이 있는 모든 대화: %s", "Every conversation these people are in: %s", people)
	}
	if places != "" {
		asked.add("채널: %s", "Channels: %s", places)
	}
	asked.add("비공개 채널과 다이렉트 메시지도 들어갑니다.", "Private channels and direct messages are in it too.")
	return nil
}

func (asked *question) exported() error {
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("공개 채널의 모든 메시지를 받는 링크를 만듭니다.", "It makes a link to every message of the public channels.")
	return asked.administers()
}

func (asked *question) alert() error {
	if err := asked.administers(); err != nil {
		return err
	}
	switch arg(asked.call, "action") {
	case "delete":
		asked.final = true
		asked.add("메시지를 모든 사람에게서 영구 삭제합니다.", "Deletes the message for everyone, for good.")
	case "restore":
		asked.add("숨긴 메시지를 다시 보이게 합니다.", "Shows the hidden message again.")
	case "dismiss":
		return errNothingToAsk
	}
	return nil
}

func (asked *question) bridged() error {
	if err := asked.administers(); err != nil {
		return err
	}
	if id := arg(asked.call, "channel"); id != "" {
		channel, err := asked.web.anyChannel(asked.ctx, asked.me, id)
		if err != nil {
			return err
		}
		asked.to = "#" + short(channel.Name, 80)
	}
	links, err := asked.me.data.SlackLinks(asked.ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(links, func(one store.SlackLink) bool { return one.Workspace == asked.me.workspace.ID })
	if at < 0 {
		return slackapi.Refuse("not_connected")
	}
	asked.add("이제부터 이 채널의 글이 외부(연결된 Slack ‘%s’)에도 보입니다.", "From then on what is said in it is read outside too: the connected Slack workspace ‘%s’.", short(links[at].TeamName, 80))
	return nil
}

func (asked *question) claimed() error {
	if err := asked.administers(); err != nil {
		return err
	}
	person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, arg(asked.call, "user"))
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Refuse("user_not_found")
	} else if err != nil {
		return err
	}
	asked.to = quoted(person.Name())
	asked.add("가져온 사람의 글과 다이렉트 메시지가 이 사람의 것이 됩니다.", "What the imported person wrote, and their direct messages, become this person’s.")
	return nil
}
