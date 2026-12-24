package messenger

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// channelIDRule is a conversation's ID as a preference names one.
var channelIDRule = regexp.MustCompile(`^[CGD][A-Z0-9]{2,30}$`)

// userIDRule is a person's (or a bot's) ID as a preference names one.
var userIDRule = regexp.MustCompile(`^[UWB][A-Z0-9]{2,30}$`)

// vipIDRule is a VIP's ID: a person's, a bot's, or a workflow's (Wf…): the list
// takes people, apps and workflows.
var vipIDRule = regexp.MustCompile(`^(?:[UWB][A-Z0-9]{2,30}|Wf[A-Z0-9]{2,30})$`)

// fileIDRule is a file's ID as a preference names one.
var fileIDRule = regexp.MustCompile(`^F[A-Z0-9]{2,30}$`)

// listViewRule is a list and a view of it — the one it opens on for them, or
// one they pinned —, "F…:View…".
var listViewRule = regexp.MustCompile(`^F[A-Z0-9]{2,30}:View[A-Z0-9]{2,30}$`)

// listPrefs are the preferences that are lists, of people, of
// conversations or of files, by the IDs each takes: comma separated, as
// many as mostListed holds. starred_files are the files the person starred
// (☆ — the Files tab's Starred).
var listPrefs = map[string]*regexp.Regexp{
	"vip_users": vipIDRule, "hidden_users": userIDRule, "search_exclude": channelIDRule, "alone_channels": channelIDRule, "unsuggested_channels": channelIDRule, "starred_files": fileIDRule,
	"list_default_views": listViewRule, "list_pinned_views": listViewRule,
}

// mostListed is how long a list may be, written: some thousands in it.
const mostListed = 64 << 10

func listIn(rule *regexp.Regexp) func(string) bool {
	return func(value string) bool {
		return value == "" || !slices.ContainsFunc(strings.Split(value, ","), func(id string) bool { return !rule.MatchString(id) })
	}
}

// prefRules are the preferences a person keeps on the server, by their names,
// and the values each takes: the emoji skin tone they picked ("1" the default
// chosen, "2"–"6" skin-tone-2…6; "" none chosen), so every device of theirs
// shows emoji in it; their keywords, comma separated (highlight_words); and
// what their Activity shows — direct messages, channels set to every new post,
// to-dos' reminders ("0" not, "" as by default, shown).
var prefRules = map[string]func(string) bool{
	"preferred_skin_tone": func(value string) bool { return value == "" || (len(value) == 1 && value[0] >= '1' && value[0] <= '6') },
	"highlight_words":     func(value string) bool { return utf8.RuneCountInString(value) <= 1000 },
	"activity_dms":        onOff,
	"activity_all_posts":  onOff,
	"activity_todos":      onOff,
	// The views they made of it, tabs beside its own (activity_views.go).
	"activity_views": activityViewsOK,
	// Working hours (Do Not Disturb's schedule) and the time zone they're
	// in; how a conversation left at its default is heard of.
	"dnd_enabled":    trueOrFalse,
	"dnd_days":       func(value string) bool { return value == "" || value == "weekdays" || value == "every_day" },
	"dnd_start_hour": clockOrNone,
	"dnd_end_hour":   clockOrNone,
	"tz": func(value string) bool {
		_, err := time.LoadLocation(value)
		return value == "" || (err == nil && value != "Local")
	},
	// The statuses the messenger puts on by itself: in focus mode ("" as by
	// default, on) and outside working hours ("" as by default, off).
	prefFocusStatus: trueOrFalse,
	prefOffHours:    trueOrFalse,
	// The statuses set lately, offered again (status_recents.go).
	recentStatusesPref: recentStatusesRule,
	// Asked for a picture's words as one is uploaded ("" as by default, not).
	"alt_text_reminder": trueOrFalse,
	// VIPs: the people, apps and workflows put first, comma separated;
	// whether they are heard of while notifications are paused ("" as by
	// default, not); and the sidebar's section of their unread messages (""
	// as by default, on).
	"vip_users": listIn(vipIDRule),
	// 비공개 및 가시성: people hidden — their messages not shown, their
	// mentions and direct messages heard of nowhere; who may find one by
	// email from another organization.
	"hidden_users":         listIn(userIDRule),
	"connect_discoverable": func(value string) bool { return value == "" || value == "anyone" || value == "nobody" },
	// Who may share one's contact (contact_share.go): anyone, those of one's
	// own organization ("org"), no one.
	contactPref:   func(value string) bool { return value == "" || value == "org" || value == "nobody" },
	"vip_always":  trueOrFalse,
	"vip_section": trueOrFalse,
	// The rail's tabs shown, in their order ("" every one as it comes), and
	// whether they show as icons alone.
	"nav_tabs":       railTabs,
	"nav_icons_only": trueOrFalse,
	// 메시지 및 미디어: whether who is typing shows ("" as by default, on),
	// and times on a 24-hour clock ("" as by default, as one's language).
	"display_typing": trueOrFalse,
	"clock_24":       trueOrFalse,
	// Emoji written as words, drawn big alone, one-click reactions over a
	// message; uploaded pictures inline, linked websites' pictures and
	// words ("" as by default: off, on, on; on, on, on).
	"emoji_plain":     trueOrFalse,
	"emoji_jumbo":     trueOrFalse,
	"quick_reactions": trueOrFalse,
	// Which three: one's most used ("frequent"), or the three one chose
	// ("" as by default — the workspace's until one chooses), comma separated.
	"quick_reactions_mode": func(value string) bool { return value == "" || value == "frequent" || value == "custom" },
	"quick_reactions_mine": func(value string) bool {
		names := strings.Split(value, ",")
		return value == "" || len(names) == 3 && !slices.ContainsFunc(names, func(name string) bool { return !emojiRule.MatchString(name) })
	},
	"inline_uploads": trueOrFalse,
	"link_images":    trueOrFalse,
	"link_previews":  trueOrFalse,
	// 언어 및 지역: the time zone set by itself from one's device ("" as by
	// default, on), and spell checking ("" as by default, on).
	"tz_auto":    trueOrFalse,
	"spellcheck": trueOrFalse,
	// 고급: smart quotes and symbols ("" on), Enter in a code block for a new
	// line (off), Enter for a new line with ⌘Enter sending (off), ⌘K the
	// quick switcher (on), ⌘F the messenger's search (off), asking before ⌘Z
	// unsends (on).
	"smart_quotes":         trueOrFalse,
	"code_enter_newline":   trueOrFalse,
	"enter_newline":        trueOrFalse,
	"cmd_k_switcher":       trueOrFalse,
	"cmd_f_search":         trueOrFalse,
	"confirm_unsend":       trueOrFalse,
	"format_markup":        trueOrFalse,
	"simple_links":         trueOrFalse,
	"sidebar_unreads":      trueOrFalse,
	"sidebar_split_direct": trueOrFalse,
	"sidebar_mentions_top": trueOrFalse,
	"away_ask":             trueOrFalse,
	// Asked before a file or a canvas is shared where another organization's
	// people are ("" as by default, asked).
	"external_file_warning":    trueOrFalse,
	"sidebar_external_section": trueOrFalse,
	"external_canvas_warning":  trueOrFalse,
	// A link whose shown words name another address is asked about first.
	"link_warning": trueOrFalse,
	// 홈: the sidebar's top rows hidden (comma separated), muted channels
	// hidden, private channels apart, people online first, people's photos
	// by their direct messages ("" on), Home's dot for what waits ("" on).
	"sidebar_hide":          sidebarRows,
	"sidebar_hide_muted":    trueOrFalse,
	"sidebar_split_private": trueOrFalse,
	"sidebar_online_first":  trueOrFalse,
	"sidebar_dm_photos":     trueOrFalse,
	"home_dot":              trueOrFalse,
	// The temporary channels' section: how it sorts and what it shows (""
	// A–Z, active only), as the sidebar's other sections keep theirs
	// (sections.go).
	"temporary_section_sort":   func(value string) bool { return value == "" || sectionSorts[value] },
	"temporary_section_filter": func(value string) bool { return value == "" || sectionFilters[value] },
	// The agents' code channels' section: the same, "" the latest first and
	// active only, whether it is folded, and how many of its rows show before
	// the rest are asked for ("" five).
	"code_section_sort":   func(value string) bool { return value == "" || sectionSorts[value] },
	"code_section_filter": func(value string) bool { return value == "" || sectionFilters[value] },
	"code_section_folded": trueOrFalse,
	"code_section_rows":   func(value string) bool { return value == "" || value == "10" || value == "all" },
	// 오디오 및 비디오: the microphone's gain and noise kept ("" on), and
	// joining a huddle muted ("" off).
	"huddle_auto_gain":  trueOrFalse,
	"huddle_noise":      trueOrFalse,
	"huddle_join_muted": trueOrFalse,
	// 오디오 및 비디오: playing media pinned to the corner when scrolled away,
	// a warning before a huddle where 150 or more are, the preview before
	// joining, huddles' motion, and the question after 20 minutes alone
	// ("" as by default, on).
	"media_corner":      trueOrFalse,
	"huddle_large_warn": trueOrFalse,
	"huddle_preview":    trueOrFalse,
	"huddle_motion":     trueOrFalse,
	"huddle_leave_ask":  trueOrFalse,
	// The Huddles view's band about huddles, closed ("" shown).
	"huddles_page_band_closed": trueOrFalse,
	// 오디오 및 비디오 › 허들에 혼자 있을 때: music played ("" on), how soon
	// ("" after a minute, "now", "30s"), and which tune ("" smooth jazz).
	"huddle_music":       trueOrFalse,
	"huddle_music_after": func(value string) bool { return value == "" || value == "now" || value == "30s" },
	"huddle_music_tune": func(value string) bool {
		return value == "" || value == "subway_music" || value == "whistle_tune" || value == "nature_meditation"
	},
	// 읽음으로 표시: where a conversation opens ("" where one last read,
	// "newest", "newest_keep" keeping the unseen unread), and asking before
	// ⇧Esc marks everything read ("" on).
	"read_start": func(value string) bool { return value == "" || value == "newest" || value == "newest_keep" },
	// 메시지 및 미디어: names shown as full or display names, over the
	// workspace's ("" as it says); the compact theme; colour swatches and
	// typed emoticons turned into emoji ("" on).
	"names_author":      nameShown,
	"names_mention":     nameShown,
	"message_theme":     func(value string) bool { return value == "" || value == "compact" },
	"color_swatches":    trueOrFalse,
	"emoticons_convert": trueOrFalse,
	// 고급 › 검색 옵션: channels left out of searches (IDs, comma
	// separated), and the order searches start in ("" most relevant,
	// "newest", "oldest", "last" the one used last).
	"search_exclude": listIn(channelIDRule),
	// The channels the reader said are just for them (the bot's word to one alone).
	"alone_channels": listIn(channelIDRule),
	// The channels the reader wants no word in of people mentioned who aren't there.
	"unsuggested_channels": listIn(channelIDRule),
	"starred_files":        listIn(fileIDRule),
	// The lists one opens on a view of one's own ("기본 보기로 설정 › 본인용").
	"list_default_views": listIn(listViewRule),
	"list_pinned_views":  listIn(listViewRule),
	// The sections they made of files in the Files tab (file_sections.go).
	"file_sections": fileSectionsOK,
	"search_sort": func(value string) bool {
		return value == "" || value == "newest" || value == "oldest" || value == "last"
	},
	"search_sort_last": func(value string) bool {
		return value == "" || value == "newest" || value == "oldest" || value == "score"
	},
	// What every search leaves out or keeps to, as its results' filters say.
	"search_no_bots":   trueOrFalse,
	"search_mine":      trueOrFalse,
	"confirm_all_read": trueOrFalse,
	"notify_default": func(value string) bool {
		return value == "" || value == "all" || value == "mentions" || value == "nothing"
	},
	// 모양: the theme one chose (themes.go), "" as the workspace's.
	"theme": ownTheme,
	// A new workspace's maker (teams.go): the list of what is left to set up
	// ("setup"), "" once that is done — "welcome", where a maker stood while
	// two welcome questions were still asked first, is read as "setup" and no
	// longer written; and the steps of the list done that nothing else keeps
	// (comma separated). The answers those questions kept (welcome_experience,
	// welcome_uses) are taken no more.
	onboardingPref: func(value string) bool { return value == "" || value == "setup" },
	"setup_done":   oneOfEach("channel"),
}

// onboardingPref is where a new workspace's maker is in its first steps.
const onboardingPref = "onboarding"

// oneOfEach takes some of words, comma separated, each once.
func oneOfEach(words ...string) func(string) bool {
	return func(value string) bool {
		seen := map[string]bool{}
		for _, one := range strings.Split(value, ",") {
			if value != "" && (!slices.Contains(words, one) || seen[one]) {
				return false
			}
			seen[one] = true
		}
		return true
	}
}

func clockOrNone(value string) bool {
	_, ok := clockMinutes(value)
	return value == "" || ok
}

func trueOrFalse(value string) bool { return value == "" || value == "true" || value == "false" }

// railTabNames are the rail's tabs a person may show or order.
var railTabNames = []string{"home", "dms", "activity", "files", "todos", "tools"}

func railTabs(value string) bool {
	if value == "" {
		return true
	}
	seen := map[string]bool{}
	for _, one := range strings.Split(value, ",") {
		if !slices.Contains(railTabNames, one) || seen[one] {
			return false
		}
		seen[one] = true
	}
	return seen["home"]
}

// sidebarRows are the sidebar's top rows a person may hide.
func sidebarRows(value string) bool {
	if value == "" {
		return true
	}
	for _, one := range strings.Split(value, ",") {
		if !slices.Contains([]string{"threads", "huddles", "drafts", "saved", "directory", "sessions"}, one) {
			return false
		}
	}
	return true
}

func nameShown(value string) bool { return value == "" || value == "real" || value == "display" }

// hiddenBy says the person hides the sender (환경설정 › 비공개 및 가시성 › 숨긴 사람).
func hiddenBy(prefs map[string]string, sender string) bool {
	return sender != "" && slices.Contains(strings.Split(prefs["hidden_users"], ","), sender)
}

// vipHeard says whether someone (by ID) is among a person's VIPs heard of
// while their notifications are paused.
func vipHeard(prefs map[string]string, sender string) bool {
	return prefs["vip_always"] == "true" && slices.Contains(strings.Split(prefs["vip_users"], ","), sender)
}

func onOff(value string) bool { return value == "" || value == "0" || value == "1" }

// usersPrefsGet answers a person's kept preferences.
func (w *web) usersPrefsGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	kept, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	notifications, err := w.notificationPrefs(ctx, me)
	if err != nil {
		return nil, err
	}
	prefs := map[string]string{"all_notifications_prefs": notifications}
	maps.Copy(prefs, kept)
	// Whether they are a frontline member, for their screens to offer what
	// they may do (frontline_limits.go).
	if frontline, err := w.isFrontline(ctx, me); err != nil {
		return nil, err
	} else if frontline {
		prefs[frontlinePref] = "true"
	}
	return slackapi.Answer(prefsAnswer{Prefs: prefs}), nil
}

// prefChanged tells someone's windows one of their preferences changed.
func prefChanged(name, value string) realtime.Event {
	return realtime.Event(slackapi.Fields(prefChangeEventWire{Type: prefChangeEvent, Name: name, Value: value}))
}

// usersPrefsSet keeps one preference (name, value), and tells the person's
// other windows (pref_change). One that is a list is changed by what is put in
// it or taken out (add, remove: the messenger's own arguments), so two of the
// person's devices changing it lose nothing.
func (w *web) usersPrefsSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	name, value := arg(call, "name"), arg(call, "value")
	valid, known := prefRules[name]
	added, taken := arg(call, "add"), arg(call, "remove")
	_, list := listPrefs[name]
	switch {
	case !known:
		return nil, slackapi.Refuse("invalid_name")
	case !valid(value) || !valid(added) || !valid(taken) || !list && added+taken != "":
		return nil, slackapi.Refuse("invalid_value")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if added+taken != "" {
			kept, err := writer.Pref(me.user.PK, name)
			if err != nil {
				return err
			}
			ids := strings.Split(kept+","+added, ",")
			gone := strings.Split(taken, ",")
			seen := map[string]bool{"": true}
			value = strings.Join(slices.DeleteFunc(ids, func(id string) bool {
				again := seen[id] || slices.Contains(gone, id)
				seen[id] = true
				return again
			}), ",")
		}
		if list && len(value) > mostListed {
			return slackapi.Refuse("list_full")
		}
		return writer.SetPref(me.user.PK, name, value)
	}); err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, prefChanged(name, value))
	if name == "tz" {
		// Everyone reads the person's local time.
		if _, err := w.announceUser(ctx, me); err != nil {
			return nil, err
		}
	}
	if strings.HasPrefix(name, "dnd_") || name == "tz" {
		if _, err := w.announceDND(ctx, me); err != nil {
			return nil, err
		}
	}
	if strings.HasPrefix(name, "dnd_") || name == "tz" || name == prefOffHours {
		w.offHoursChanged(ctx, me)
	}
	return slackapi.Result{}, nil
}
