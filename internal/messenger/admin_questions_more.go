package messenger

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// More of what an agent's person is asked before it does what administrators
// alone do (admin_questions.go): what keeps the organization safe — which
// addresses its anomaly events leave out, a DLP rule changed —, who may use
// an app or a function and with whose login, an app's restriction lifted,
// people let talk again or let out of a shared channel, and what a hold or a
// channel's retention lets go of for good. Where a call only keeps more, or
// narrows, nothing is asked (errNothingToAsk).

func init() {
	for method, one := range map[string]asking{
		appsAuthExternalClientSecretAddMethod:       {ko: "앱이 외부 서비스에 쓰는 비밀 바꾸기", en: "Change the secret an app uses with an external service", once: true, about: (*question).ownApp},
		appsAuthExternalStartMethod:                 {ko: "앱에서 외부 서비스에 로그인", en: "Log in to an external service for an app", about: (*question).ownApp},
		"admin.audit.anomaly.allow.updateItem":      {ko: "이상 징후 허용 목록 바꾸기", en: "Change the anomaly allow list", once: true, about: (*question).anomalyList},
		"admin.functions.permissions.set":           {ko: "함수를 쓸 수 있는 사람 바꾸기", en: "Change who may use a function", about: (*question).functionAccess},
		"admin.apps.permissions.set":                {ko: "앱을 쓸 수 있는 사람 바꾸기", en: "Change who may use an app", kind: "admin.apps.permissions", about: (*question).appAccess},
		"admin.apps.permissions.add":                {ko: "앱을 쓸 수 있는 사람·채널 추가", en: "Let more people or channels use an app", kind: "admin.apps.permissions", about: (*question).appAccess},
		"admin.apps.permissions.remove":             {ko: "앱을 쓸 수 있는 사람·채널 빼기", en: "Let fewer people or channels use an app", kind: "admin.apps.permissions", about: (*question).appAccess},
		"admin.apps.collaborators.remove":           {ko: "앱의 공동 작업자 제거", en: "Take a collaborator off an app", about: (*question).collaboratorTaken},
		"admin.apps.takeOver":                       {ko: "앱 이어받기", en: "Take an app over", once: true, about: (*question).takenOver},
		"admin.apps.config.set":                     {ko: "앱의 연결 설정 바꾸기", en: "Change an app’s connection settings", once: true, about: (*question).appConfig},
		"admin.apps.clearResolution":                {ko: "앱 제한 풀기", en: "Lift an app’s restriction", about: (*question).restrictionLifted},
		"admin.barriers.update":                     {ko: "정보 차단 바꾸기", en: "Change an information barrier", once: true, about: (*question).barrierChanged},
		"admin.legalHolds.update":                   {ko: "법적 보존 바꾸기", en: "Change a legal hold", once: true, about: (*question).holdChanged},
		"admin.conversations.removeCustomRetention": {ko: "채널 메시지 보존 기간을 워크스페이스 설정으로 되돌리기", en: "Have a channel keep messages as the workspace does", once: true, about: (*question).retentionRemoved},
		"admin.conversations.disconnectShared":      {ko: "공유 채널 연결 해제", en: "Disconnect a shared channel", about: (*question).disconnected},
		"admin.dlp.rules.set":                       {ko: "데이터 손실 방지 규칙 바꾸기", en: "Change a DLP rule", about: (*question).dlpChanged},
		"admin.emoji.add":                           {ko: "사용자 지정 이모티콘 추가", en: "Add a custom emoji", kind: "emoji.add", about: (*question).adminEmoji},
	} {
		adminQuestions[method] = one
	}
}

func (asked *question) anomalyList() error {
	if _, err := asked.web.anomalyAdmin(asked.ctx, asked.call); err != nil {
		return err
	}
	list, err := anomalyAllowGiven(asked.call)
	if err != nil {
		return err
	}
	org, err := asked.web.orgName(asked.ctx, asked.me.data, asked.me.workspace.Org, asked.web.callerLanguage(asked.ctx, asked.me))
	if err != nil {
		return err
	}
	asked.to = quoted(cmp.Or(org, asked.me.workspace.Name))
	if len(list.CIDR)+len(list.ASNs) == 0 {
		asked.add("목록을 비웁니다: 모든 요청을 다시 이상 징후로 살핍니다.", "It empties the list: every request is looked over for anomalies again.")
		return nil
	}
	if len(list.CIDR) > 0 {
		asked.add("믿는 IP 범위: %s", "Trusted IP ranges: %s", short(strings.Join(list.CIDR, ", "), 400))
	}
	if len(list.ASNs) > 0 {
		numbers := []string{}
		for _, one := range list.ASNs {
			numbers = append(numbers, strconv.FormatInt(one, 10))
		}
		asked.add("믿는 ASN: %s", "Trusted ASNs: %s", short(strings.Join(numbers, ", "), 400))
	}
	asked.add("여기서 온 요청은 이상 징후로 알리지 않습니다. 지금 목록을 모두 바꿉니다.", "Requests from them aren’t reported as anomalies; the list now kept is replaced whole.")
	return nil
}

func (asked *question) functionAccess() error {
	if err := asked.administers(); err != nil {
		return err
	}
	one, allowed, err := asked.web.adminAccessGiven(asked.ctx, asked.me, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(cmp.Or(one.function.Title, one.callback))
	switch allowed.Type {
	case "everyone":
		asked.add("모든 사람이 워크플로에서 쓸 수 있습니다.", "Everyone may use it in their workflows.")
	case "app_collaborators":
		asked.add("앱 협업자만 쓸 수 있습니다.", "Only the app’s collaborators may use it.")
	case "no_one":
		asked.add("아무도 쓸 수 없습니다.", "No one may use it.")
	default:
		people, err := asked.people("user_ids")
		if err != nil {
			return err
		}
		asked.add("이 사람들만 쓸 수 있습니다: %s", "Only these people may use it: %s", people)
	}
	return nil
}

// aclWords are who may use an app, as an administrator says it.
var aclWords = map[string][2]string{
	"everyone": {"모든 멤버가 쓸 수 있습니다.", "Every member may use it."}, "no_one": {"아무도 쓸 수 없습니다.", "No one may use it."},
	"named_entities":         {"이 사람·그룹만 쓸 수 있습니다.", "Only these people and groups may use it."},
	"named_entities_exclude": {"이 사람·그룹 말고 모두 쓸 수 있습니다.", "Everyone but these people and groups may use it."},
}

func (asked *question) appAccess() error {
	me, app, err := asked.web.aclApp(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	_, groups, _, err := asked.web.aclEntities(asked.ctx, me, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(app.Name)
	if asked.call.Method == "admin.apps.permissions.set" {
		words, known := aclWords[arg(asked.call, "permission_type")]
		if !known {
			return slackapi.Refuse("invalid_permission_type")
		}
		asked.tell(asked.own(words[0], words[1]))
	} else if acl, err := me.data.AdminAppACLOf(asked.ctx, app.ID, app.Org); err != nil || acl.Kind == "" {
		return cmp.Or(err, slackapi.Refuse("app_acl_not_found"))
	}
	if people, err := asked.people("user_ids"); err != nil {
		return err
	} else if people != "" {
		asked.add("사람: %s", "People: %s", people)
	}
	handles := []string{}
	for _, id := range groups {
		if group, err := me.data.Usergroup(asked.ctx, me.workspace.Org, id); err == nil {
			handles = append(handles, groupCalled(group))
		}
	}
	if len(handles) > 0 {
		asked.add("그룹: %s", "Groups: %s", short(strings.Join(handles, ", "), 400))
	}
	places, err := asked.places("channel_ids")
	switch mode := arg(asked.call, "channel_restriction_mode"); {
	case err != nil || places == "":
	case mode == "specific_channels":
		asked.add("이 채널에서만: %s", "In these channels alone: %s", places)
	case mode == "all_channels_except":
		asked.add("이 채널 말고 모든 채널에서: %s", "In every channel but these: %s", places)
	default:
		asked.add("채널: %s", "Channels: %s", places)
	}
	return err
}

func (asked *question) appConfig() error {
	_, app, err := asked.web.aclApp(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(app.Name)
	switch arg(asked.call, "workflow_auth_strategy") {
	case "builder_choice":
		asked.add("워크플로를 만든 사람이 자기 로그인을 단계에 빌려줄 수 있습니다.", "A workflow’s builder may lend their login to its steps.")
	case "end_user_only":
		asked.add("단계를 쓰는 사람마다 직접 로그인합니다.", "Each person logs in for its steps themselves.")
	case "":
	default:
		return slackapi.Refuse("invalid_workflow_auth_strategy")
	}
	var domains struct {
		URLs   []string `json:"urls"`
		Emails []string `json:"emails"`
	}
	if given, err := structured(asked.call, "domain_restrictions", &domains); err != nil {
		return slackapi.Refuse("invalid_domains")
	} else if given {
		if len(domains.URLs) > 0 {
			asked.add("연결할 수 있는 주소: %s", "Addresses it may be connected to: %s", short(strings.Join(domains.URLs, ", "), 400))
		}
		if len(domains.Emails) > 0 {
			asked.add("연결할 수 있는 이메일 도메인: %s", "Email domains it may be connected to: %s", short(strings.Join(domains.Emails, ", "), 400))
		}
	}
	if preview := arg(asked.call, "rich_link_preview_type"); preview != "" {
		asked.sent = append(asked.sent, "rich_link_preview_type: "+short(preview, 80))
	}
	return nil
}

// policyApp is the app an administrator's decision names: by its ID, or by
// a member's request for it.
func (asked *question) policyApp() (store.App, appdoc.Manifest, error) {
	id := arg(asked.call, "app_id")
	if arg(asked.call, "request_id") != "" {
		number, ok := appRequestArg(asked.call)
		if !ok {
			return store.App{}, appdoc.Manifest{}, slackapi.Refuse("request_not_found")
		}
		one, err := asked.me.data.AppRequest(asked.ctx, asked.me.workspace.ID, number)
		if err != nil {
			return store.App{}, appdoc.Manifest{}, found(err, "request_not_found")
		}
		id = one.App
	}
	return asked.web.appHere(asked.ctx, asked.me, id)
}

// restrictionLifted asks where a decision cleared lets a restricted app in
// again; clearing an approval only narrows.
func (asked *question) restrictionLifted() error {
	if err := asked.administers(); err != nil {
		return err
	}
	app, _, err := asked.policyApp()
	if err != nil {
		return err
	}
	said, err := asked.me.data.AppPolicyOf(asked.ctx, asked.me.workspace.ID, app.ID)
	if err != nil || said.Status != "restricted" {
		return cmp.Or(err, errNothingToAsk)
	}
	asked.to = quoted(app.Name)
	asked.add("멤버가 이 앱을 다시 설치하거나 요청할 수 있게 됩니다.", "Members may install it, or ask for it, again.")
	return nil
}

// barrierWords are what a barrier keeps, as people read it.
var barrierWords = map[string][2]string{"im": {"다이렉트 메시지", "direct messages"}, "mpim": {"그룹 다이렉트 메시지", "group direct messages"}, "call": {"통화", "calls"}}

// barrierChanged asks where a barrier changed lets people talk again: a
// group, or a way, it no longer keeps them from, or another group kept.
func (asked *question) barrierChanged() error {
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
	was, others, subjects := barriers[at], listed(asked.call, "barriered_from_usergroup_ids"), listed(asked.call, "restricted_subjects")
	if len(subjects) == 0 {
		subjects = barrierSubjects
	}
	handle := func(id string) string {
		if group, err := asked.me.data.Usergroup(asked.ctx, asked.me.workspace.Org, id); err == nil {
			return groupCalled(group)
		}
		return id
	}
	asked.to = handle(was.Primary)
	freed, kept := []string{}, []string{}
	for _, id := range was.Others {
		if !slices.Contains(others, id) {
			freed = append(freed, handle(id))
		}
	}
	for _, subject := range was.Subjects {
		if words, known := barrierWords[subject]; known && !slices.Contains(subjects, subject) {
			kept = append(kept, map[bool]string{true: words[0], false: words[1]}[asked.ko])
		}
	}
	primary := arg(asked.call, "primary_usergroup_id")
	if primary != "" && primary != was.Primary {
		asked.add("막는 그룹이 %s에서 %s(으)로 바뀝니다.", "The group kept apart becomes %[2]s, not %[1]s.", handle(was.Primary), handle(primary))
	} else if len(freed)+len(kept) == 0 {
		return errNothingToAsk
	}
	if len(freed) > 0 {
		asked.add("다시 이야기할 수 있게 되는 그룹: %s", "Groups they can talk with again: %s", strings.Join(freed, ", "))
	}
	if len(kept) > 0 {
		asked.add("더는 막지 않는 것: %s", "No longer kept from them: %s", strings.Join(kept, ", "))
	}
	return nil
}

// holdChanged asks where a hold changed lets go of what it kept: people or
// conversations it no longer covers, or a shorter time.
func (asked *question) holdChanged() error {
	if err := asked.administers(); err != nil {
		return err
	}
	me := asked.me
	holds, err := me.data.LegalHolds(asked.ctx, me.workspace.Org)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(holds, func(one store.Hold) bool { return one.ID == arg(asked.call, "hold_id") && one.ReleasedAt == 0 })
	if at < 0 {
		return slackapi.Refuse("hold_not_found")
	}
	was := holds[at]
	if name := strings.TrimSpace(arg(asked.call, "name")); name == "" || len([]rune(name)) > 100 {
		return slackapi.Refuse("invalid_name")
	}
	people, channels := listed(asked.call, "users"), listed(asked.call, "channels")
	if len(people)+len(channels) == 0 {
		return slackapi.Refuse("invalid_arguments")
	}
	staying := map[int64]bool{}
	for _, id := range people {
		person, err := me.data.PersonByID(asked.ctx, me.workspace, id)
		if err != nil {
			return found(err, "user_not_found")
		}
		staying[person.PK] = true
	}
	for _, id := range channels {
		channel, err := asked.web.anyChannel(asked.ctx, me, id)
		if err != nil {
			return err
		}
		staying[channel.PK] = true
	}
	asked.to = quoted(was.Name)
	leaving := slices.DeleteFunc(slices.Clone(was.People), func(pk int64) bool { return staying[pk] })
	if len(leaving) > 0 {
		named, err := me.data.PeopleByPK(asked.ctx, me.workspace, leaving)
		if err != nil {
			return err
		}
		names := []string{}
		for _, pk := range leaving {
			names = append(names, short(named[pk].Name(), 40))
		}
		asked.add("보존에서 빠지는 사람: %s", "Who leaves the hold: %s", short(strings.Join(names, ", "), 400))
	}
	places := []string{}
	for _, pk := range was.Conversations {
		if channel, err := me.data.ChannelByPK(asked.ctx, me.user.PK, pk); err == nil && !staying[pk] {
			places = append(places, "#"+short(channel.Name, 80))
		}
	}
	if len(places) > 0 {
		asked.add("보존에서 빠지는 채널: %s", "Channels that leave the hold: %s", short(strings.Join(places, ", "), 400))
	}
	from, err := number(asked.call, "start_date", int(was.From))
	if err != nil {
		return err
	}
	until, err := number(asked.call, "end_date", int(was.Until))
	if err != nil {
		return err
	}
	shorter := int64(from) > was.From || until != 0 && (was.Until == 0 || int64(until) < was.Until)
	if shorter {
		asked.add("보존하는 기간이 줄어듭니다.", "It keeps a shorter time.")
	}
	if len(leaving)+len(places) == 0 && !shorter {
		return errNothingToAsk
	}
	asked.final = true
	asked.add("이 보존으로만 남아 있던 삭제된 메시지가 영구 삭제됩니다.", "The deleted messages it alone kept go for good.")
	return nil
}

func (asked *question) retentionRemoved() error {
	if err := asked.anyChannels(); err != nil {
		return err
	}
	set, err := rulesOf(asked.ctx, asked.me.data, asked.me.workspace.ID)
	if err != nil {
		return err
	}
	if set.KeepMessages > 0 {
		asked.final = true
		asked.addDays("워크스페이스 설정대로 %d일이 지난 메시지는 영구 삭제됩니다.", "As the workspace’s setting says, messages older than %s are deleted for good.", set.KeepMessages)
	} else {
		asked.add("워크스페이스 설정대로 메시지를 계속 보존합니다.", "As the workspace’s setting says, messages are kept for good.")
	}
	return nil
}

func (asked *question) disconnected() error {
	if err := asked.administers(); err != nil {
		return err
	}
	me := asked.me
	pk, err := me.data.ConversationPK(asked.ctx, arg(asked.call, "channel_id"))
	if err != nil {
		return slackapi.Refuse("channel_not_found")
	}
	channel, err := me.data.ChannelByPK(asked.ctx, me.user.PK, pk)
	if err != nil || channel.Org != me.workspace.Org {
		return slackapi.Refuse("channel_not_found")
	}
	asked.to = "#" + short(channel.Name, 80)
	if host, err := me.data.HostOf(asked.ctx, pk); err != nil {
		return err
	} else if host != "" {
		asked.add("이 조직의 사람은 이 채널에서 빠지고, 여기 있는 사본은 보관됩니다.", "This organization’s people leave it; its copy here is kept, archived.")
		return nil
	}
	if servers, err := me.data.SharedServers(asked.ctx, pk); err != nil {
		return err
	} else if len(servers) == 0 {
		return slackapi.Refuse("no_teams_to_disconnect")
	}
	asked.add("다른 조직의 사람은 이 채널을 더 읽을 수 없게 됩니다.", "The other organizations’ people can read it no longer.")
	return nil
}

// dlpChanged asks about a rule changed, not one made: a rule made only looks
// over more.
func (asked *question) dlpChanged() error {
	if arg(asked.call, "rule_id") == "" {
		return errNothingToAsk
	}
	if err := asked.administers(); err != nil {
		return err
	}
	rules, err := asked.me.data.DLPRules(asked.ctx, asked.me.workspace.Org, asked.web.alertsSince())
	if err != nil {
		return err
	}
	at := slices.IndexFunc(rules, func(one store.DLPRule) bool { return one.ID == arg(asked.call, "rule_id") })
	if at < 0 {
		return slackapi.Refuse("rule_not_found")
	}
	asked.to = quoted(rules[at].Name)
	if arg(asked.call, "is_enabled") == "false" {
		asked.add("규칙을 끕니다: 이 규칙이 찾던 것을 더 찾지 않습니다.", "It turns the rule off: what it found isn’t looked for any more.")
	} else if rules[at].Action == "tombstone" && arg(asked.call, "action") == "alert" {
		asked.add("찾은 메시지를 숨기지 않고 알리기만 합니다.", "Messages it finds are no longer hidden, only reported.")
	}
	if conditions := arg(asked.call, "conditions"); conditions != "" {
		asked.sent = append(asked.sent, "conditions: "+short(conditions, 400))
	}
	return nil
}

func (asked *question) adminEmoji() error {
	if err := asked.administers(); err != nil {
		return err
	}
	return asked.emoji()
}

// alert asks about settling what a rule found in a message, a file or a
// canvas.
func (asked *question) alert() error {
	if err := asked.administers(); err != nil {
		return err
	}
	what := arg(asked.call, "action")
	if what == "dismiss" {
		return errNothingToAsk
	}
	id, _ := strconv.ParseInt(arg(asked.call, "alert_id"), 10, 64)
	one, err := asked.me.data.DLPAlertByID(asked.ctx, asked.me.workspace.Org, id, asked.web.alertsSince())
	if err != nil {
		return found(err, "alert_not_found")
	}
	korean, english := "메시지를", "message"
	if one.File != 0 {
		korean, english = "파일을", "file"
		if file, err := asked.me.data.FileByPK(asked.ctx, one.File); err == nil {
			if asked.to = quoted(cmpOr(file.Title, file.Name)); file.Filetype == store.CanvasFiletype {
				korean, english = "캔버스를", "canvas"
			}
		}
	}
	switch what {
	case "delete":
		asked.final = true
		asked.add("%[1]s 모든 사람에게서 영구 삭제합니다.", "Deletes the %[2]s for everyone, for good.", korean, english)
	case "restore":
		asked.add("숨긴 %[1]s 다시 보이게 합니다.", "Shows the hidden %[2]s again.", korean, english)
	}
	return nil
}
