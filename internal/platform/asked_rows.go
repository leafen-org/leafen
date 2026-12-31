package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

// askedRows are the kinds of things a package asks, in the order they are
// read: under each head of the review what reaches furthest first.
var askedRows = []askedRow{
	{askedDetails, nil, inDetail, putIn, says(worded{"The list is the same, but details of it changed", "목록은 같지만 세부 설정이 바뀜"})},
	// What of Leafen it reads.
	{askedNoData, nil, headData, putIn, says(worded{"Leafen’s data: it reads none, and knows only the names of the people who use it", "리펜에 있는 자료: 읽지 않음 — 쓰는 사람의 이름만 앎"})},
	{askedUses, []string{"uses"}, headData, askedFrom.services, usesSaid},
	{askedLinks, []string{"uses"}, headData, askedFrom.others, func(from askedFrom, items []askedItem) []string { return from.linksSaid(items, true) }},
	{askedUnits, []string{"units"}, headData, func(from askedFrom) []askedItem { return only(from.Units != "", askedItem{}) },
		says(worded{"It reads the departments set up in the drive and the names of the people in them, and can show them to the people who use it",
			"드라이브에서 나눈 부서와 거기 속한 직원 이름을 읽고, 이 앱을 쓰는 사람에게 보여 줄 수 있음"})},
	{askedPeopleByEmail, []string{"people.byEmail"}, headData, func(from askedFrom) []askedItem { return only(partOf(from.People).ByEmail, askedItem{}) },
		says(worded{"It finds who here has an email address it already has, of those the person using it can find, and never learns anyone’s address",
			"앱이 이미 가진 이메일 주소가 누구의 것인지 찾음 — 쓰는 사람이 찾을 수 있는 사람만 찾고, 앱은 다른 이메일을 알 수 없음"})},
	{askedTables, []string{"tables"}, headData, func(from askedFrom) []askedItem {
		return itemsOf(from.Tables, func(each tablePart) askedItem {
			// The setup file is what the table is: another one changes what people have there (changesTables).
			sum := sha256.Sum256(from.file(each.File))
			note := map[bool]string{true: askedPerPerson}[each.PerPerson]
			switch {
			case each.Hidden:
				note = askedHidden
			case each.Locked:
				note = askedLocked
			}
			return askedItem{Key: each.Key, Name: each.Key, Note: note, of: []any{each, hex.EncodeToString(sum[:])}}
		})
	}, named(worded{"Keeps tables of its own in each organization’s pages, and lets the people who use it in as members: %s",
		"조직마다 페이지에 자기 표를 두고, 쓰는 사람을 멤버로 들임: %s"})},
	{askedEvents, []string{"events"}, headData, func(from askedFrom) []askedItem { return from.heard(false) },
		named(worded{"Hears changes there: %s", "거기서 바뀐 것을 들음: %s"})},
	{askedFollows, []string{"events"}, headData, func(from askedFrom) []askedItem { return from.heard(true) },
		named(worded{"Runs as the person using it when a database they chose changes: %s", "쓰는 사람이 선택한 데이터베이스가 바뀌면 그 사람을 대신해 실행됨: %s"})},
	{askedDriveFiles, []string{"drive"}, headData, askedFrom.files, func(from askedFrom, items []askedItem) []string {
		words := worded{"Opens these files in the drive: %s", "드라이브에서 여는 파일: %s"}
		if items[0].Does == doesChange {
			words = worded{"Opens and saves these files in the drive: %s", "드라이브에서 열고 저장하는 파일: %s"}
		}
		return named(words)(from, items)
	}},
	{askedDriveMakes, []string{"drive"}, headData, func(from askedFrom) []askedItem {
		return itemsOf(partOf(from.Drive).Makes, func(each driveMake) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Makes new files in the drive: %s", "드라이브에서 새로 만드는 파일: %s"})},
	{askedSharedDrives, []string{"drive"}, headData, func(from askedFrom) []askedItem {
		return only(partOf(from.Drive).SharedDrives, askedItem{})
	}, says(worded{"It opens files in shared drives too", "공유 드라이브의 파일도 엶"})},
	// What goes out of the server, and what outside reaches in by.
	{askedNoOutside, nil, headOut, putIn, says(worded{"It sends nothing out of this server itself", "스스로 외부로 보내는 것: 없음"})},
	{askedWebRTC, []string{"realtime.webrtc"}, headOut, func(from askedFrom) []askedItem { return only(from.keepsWebRTC(), askedItem{}) },
		says(worded{"Its screen keeps peer connections (WebRTC), which reach past this server", "화면이 이 서버를 거치지 않는 피어 연결(WebRTC)을 씀"})},
	{askedWeb, []string{"network.web"}, headOut, func(from askedFrom) []askedItem { return only(from.network().Web, askedItem{}) },
		says(worded{"It opens any public address on the internet: what is written in the app may go there with it, and what has gone can’t be recalled",
			"인터넷의 아무 공개 주소나 읽음 — 이 앱에 적은 내용도 그 주소로 나갈 수 있고, 나간 내용은 되찾을 수 없음"})},
	{askedWebHTTP, []string{"network.webHttp"}, headOut, func(from askedFrom) []askedItem { return only(from.network().readsHTTP(), askedItem{}) },
		says(worded{"It opens unprotected addresses (http) too: what goes back and forth could be seen or changed on its way",
			"보호되지 않은 주소(http)도 읽음 — 오가는 내용이 중간에서 보이거나 바뀔 수 있음"})},
	{askedHooks, []string{"network.hooks"}, headOut, func(from askedFrom) []askedItem {
		return itemsOf(from.network().Hooks, func(each hookList) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Sends to web addresses its people enter themselves (webhooks) — the app can neither see nor change them, and what has gone can’t be recalled: %s",
		"사람들이 직접 입력한 웹 주소로 내용을 보냄(웹훅) — 앱은 그 주소를 보거나 바꿀 수 없고, 나간 내용은 되찾을 수 없음: %s"})},
	{askedMail, []string{"network.mail"}, headOut, func(from askedFrom) []askedItem {
		lets := from.network().Mail
		return only(lets != nil, askedItem{Address: partOf(lets).To == mailAnyone, of: partOf(lets).To})
	}, func(from askedFrom, items []askedItem) []string {
		if items[0].Address {
			return says(worded{"It sends mail to addresses it chooses: what is written in the app may go with it, and what has gone can’t be recalled",
				"앱이 선택한 메일 주소로 메일을 보냄 — 이 앱에 적은 내용도 나갈 수 있고, 나간 내용은 되찾을 수 없음"})(from, items)
		}
		return says(worded{"It sends mail to the people who use it, and never learns their addresses", "쓰는 사람에게 메일을 보냄 — 앱은 메일 주소를 알 수 없음"})(from, items)
	}},
	{askedOutsidePages, []string{"network.outside"}, headOut, func(from askedFrom) []askedItem {
		pages := from.network().Outside
		if pages.Anywhere {
			return []askedItem{{Key: "*", of: pages}}
		}
		return itemsOf(pages.Under, func(each string) askedItem { return askedItem{Key: each, Name: each, of: each} })
	}, func(from askedFrom, items []askedItem) []string {
		if items[0].Key == "*" {
			return says(worded{"As its person presses, it opens any internet address in a new tab: what is written in the app may go there with it",
				"쓰는 사람이 누르면 아무 인터넷 주소나 새 탭으로 엶 — 이 앱에 적은 내용도 그 주소로 나갈 수 있음"})(from, items)
		}
		return named(worded{"As its person presses, it opens in a new tab: %s", "쓰는 사람이 누르면 새 탭으로 엶: %s"})(from, items)
	}},
	{askedPrivateNetwork, []string{"network.relay", "network.sockets"}, headOut, func(from askedFrom) []askedItem { return only(from.privately(), askedItem{}) },
		says(worded{"It reaches this server’s private network — machines in your office or home that the internet doesn’t: install it only if you trust its maker with them",
			"이 서버의 사설망 — 인터넷에서는 닿지 않는 사무실이나 집 안의 기기 — 에 닿음: 그 기기들을 맡길 만큼 만든 이를 믿을 때만 설치하세요"})},
	{askedRelay, []string{"network.relay"}, headOut, askedFrom.relays, addressed(worded{"Reaches outside through Leafen: %s", "리펜을 거쳐 외부에 닿는 곳: %s"})},
	{askedEmails, []string{"network.emails"}, headOut, func(from askedFrom) []askedItem {
		// They go by the relay, so each is told as its line there is, and stands as that does: one the relay is
		// installed without goes nowhere.
		sent := []askedItem{}
		for _, relay := range from.relays() {
			if slices.Contains(from.network().Emails, relay.Key) {
				sent = append(sent, askedItem{Key: relay.Key, Name: relay.Key, Over: relay.Over, Setting: relay.Setting, Private: relay.Private, of: relay.Key})
			}
		}
		return sent
	}, addressed(worded{"Can send people’s email addresses there, which the app itself never sees: %s", "사람들의 이메일을 보낼 수 있는 곳 — 앱은 그 이메일을 볼 수 없음: %s"})},
	{askedAddresses, []string{"network.relay", "settings"}, headOut, askedFrom.lists,
		named(worded{"Connects to the addresses you add after you install it, which may be on the private network: %s",
			"설치한 뒤 관리자가 추가하는 주소로 연결함 — 사설망의 주소도 추가할 수 있음: %s"})},
	{askedSockets, []string{"network.sockets", "settings"}, headOut, askedFrom.sockets,
		addressed(worded{"Keeps connections open to: %s", "계속 연결해 두는 외부 서버: %s"})},
	{askedDirect, []string{"network.direct"}, headOut, func(from askedFrom) []askedItem {
		return itemsOf(from.network().Direct, func(each directEntry) askedItem {
			return askedItem{Key: each.URL, Name: each.URL, Kinds: each.Kinds, of: each}
		})
	}, addressed(worded{"Its screen loads straight from these, unless apps connect only through this server: %s",
		"앱 연결을 이 서버를 거쳐서만 하게 하지 않았다면 화면이 바로 불러오는 곳: %s"})},
	{askedLogins, []string{"network.oauth"}, headOut, askedFrom.logins, addressed(worded{"Logs in to external accounts: %s", "외부 계정에 로그인: %s"})},
	{askedCarriedLogins, []string{"network.oauth.client"}, headOut, askedFrom.carriedLogins,
		addressed(worded{"Those logins use a client its developer registered and put in the app, so you have nothing to register: %s", "이 로그인에는 개발자가 등록해 앱에 넣어 둔 클라이언트를 씀 — 관리자가 등록할 것은 없음: %s"})},
	{askedAccounts, []string{"credentials"}, headOut, func(from askedFrom) []askedItem { return from.givenBy(ownerApp) },
		named(worded{"Logs in with an account you give it once, which Leafen keeps encrypted and the app never sees: %s",
			"관리자가 한 번 적어 주는 계정으로 로그인함(리펜이 암호화해 두고 앱은 볼 수 없음): %s"})},
	{askedCredentials, []string{"credentials"}, headOut, func(from askedFrom) []askedItem {
		return from.givenBy(ownerPerson)
	}, named(worded{"Asks each person for their account, which Leafen keeps encrypted and the app never sees: %s",
		"사람마다 받는 계정 정보(리펜이 암호화해 두고 앱은 볼 수 없음): %s"})},
	{askedWebhooks, []string{"webhooks"}, headOut, func(from askedFrom) []askedItem {
		return itemsOf(from.Webhooks, func(each hookPart) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Takes calls from external services: %s", "외부 서비스의 호출을 받음: %s"})},
	{askedEndpoints, []string{"endpoints"}, headOut, func(from askedFrom) []askedItem { return from.endpoints(false) },
		named(worded{"Programs outside Leafen reach it with their person’s app password: %s", "리펜 밖의 프로그램이 그 사람의 앱 비밀번호로 닿음: %s"})},
	{askedThrough, nil, headOut, askedFrom.through, named(worded{"An app it works with can send anywhere outside: %s", "함께 일하는 앱이 외부 어디로든 보낼 수 있음: %s"})},
	{askedCarries, nil, headOut, askedFrom.carried, named(worded{"What it reads in Leafen may go out too: %s", "리펜에서 읽은 자료도 외부로 나갈 수 있음: %s"})},
	{askedStandsOpen, []string{"uses"}, headOut, askedFrom.standsOpen, named(worded{"What it writes where you have opened a place to people outside can be seen there, and a link it writes opens as someone presses it: %s",
		"이미 외부에 열어 둔 곳에 쓰면 외부 사람도 볼 수 있고, 쓴 글 속 링크는 누르면 열림: %s"})},
	// Who comes in with no account.
	{askedNoGuests, nil, headGuests, putIn, says(worded{"No one without an account comes in", "계정 없는 사람: 들어오지 않음"})},
	{askedGuestActions, []string{"guests"}, headGuests, func(from askedFrom) []askedItem {
		byAddress := partOf(from.Guests).ByAddress
		return itemsOf(partOf(from.Guests).Actions, func(each guestAction) askedItem {
			each.Reaches = nil // told by a line of its own (askedGuestReaches)
			item := from.named(each.Action, each.Name, []any{each, byAddress})
			item.Address = each.ByAddress && !from.guestsByLink
			return item
		})
	}, func(from askedFrom, items []askedItem) []string {
		said, anyone := []string{}, func(item askedItem) bool { return item.Address }
		if open := slices.DeleteFunc(slices.Clone(items), func(item askedItem) bool { return !anyone(item) }); len(open) > 0 {
			said = append(said, named(worded{"Once you let them in, anyone with the app’s address may, without an account: %s", "허용하면 앱 주소를 아는 누구나 계정 없이 할 수 있음: %s"})(from, open)...)
		}
		if linked := slices.DeleteFunc(slices.Clone(items), anyone); len(linked) > 0 {
			said = append(said, named(worded{"Once you let them in, someone without an account may, by a link they were sent: %s", "허용하면 계정 없는 사람이 받은 링크로 할 수 있음: %s"})(from, linked)...)
		}
		return said
	}},
	{askedGuestFiles, []string{"guests"}, headGuests, func(from askedFrom) []askedItem {
		files := partOf(partOf(from.Guests).Files)
		return only(files.Megabytes > 0, askedItem{Count: files.Megabytes, Given: int(totalBytes(files.Total) >> 20), of: files})
	}, func(from askedFrom, items []askedItem) []string {
		words := worded{"Once you let them in, people without an account may put in files, up to %s each and %s in all", "허용하면 계정 없는 사람이 파일을 올릴 수 있음 — 하나에 %s, 모두 합쳐 %s까지"}
		return []string{items[0].marked(from.language, words.with(from.language, sizeSaid(items[0].Count<<20, from.language), sizeSaid(items[0].Given<<20, from.language)))}
	}},
	{askedGuestMail, []string{"network.mail.guestsSay"}, headGuests, func(from askedFrom) []askedItem {
		says := partOf(from.network().Mail).GuestsSay
		return only(len(says) > 0, askedItem{of: says})
	}, says(worded{"Once you let them in, what people without an account do may send mail too, in words the app has set alone",
		"허용하면 계정 없는 사람이 한 일로도 메일을 보낼 수 있음 — 앱에 정해 둔 글로만"})},
	{askedGuestReaches, []string{"guests.actions.reaches", "realtime.reaches", "endpoints.reaches"}, headGuests, askedFrom.guestReaches,
		addressed(worded{"Once you let them in, what people without an account do may reach outside too: %s", "허용하면 계정 없는 사람이 한 일로도 외부에 닿을 수 있음: %s"})},
	{askedGuests, []string{"guests"}, headGuests, func(from askedFrom) []askedItem {
		guests := partOf(from.Guests)
		guests.Actions, guests.Files, guests.Places, guests.Embed = nil, nil, nil, false
		return only(guests.MaxPerRoom > 0, askedItem{Count: guests.MaxPerRoom, Address: guests.ByAddress && !from.guestsByLink, of: guests})
	}, func(from askedFrom, items []askedItem) []string {
		words := worded{"Lets people without an account into its rooms by an invite link, up to %d a room, once you allow its invite links",
			"계정 없는 사람을 초대 링크로 방에 들임 — 방마다 %d명까지, 관리자가 초대 링크를 허용할 때만"}
		if items[0].Address {
			words = worded{"Lets people without an account into its rooms, by an invite link or by the app’s own address, up to %d a room, once you allow it",
				"계정 없는 사람을 초대 링크나 앱 주소로 방에 들임 — 방마다 %d명까지, 관리자가 허용할 때만"}
		}
		return counted(words)(from, items)
	}},
	{askedPublicEndpoints, []string{"endpoints"}, headGuests, func(from askedFrom) []askedItem { return from.endpoints(true) },
		named(worded{"Answers anyone, with no login, once you open it in the app’s window: %s", "앱 창에서 열면 로그인 없이 누구에게나 답함: %s"})},
	{askedImagesAnywhere, []string{"endpoints.images"}, headGuests, askedFrom.imagesAnywhere,
		named(worded{"Images at these paths may show on other websites too: %s", "이 경로의 이미지는 다른 웹사이트에도 나올 수 있음: %s"})},
	{askedFrames, []string{"endpoints.frames"}, headGuests, askedFrom.frames,
		named(worded{"Pages at these paths show other websites inside them: %s", "이 경로의 화면은 다른 웹사이트를 안에 보여 줌: %s"})},
	// Its files, and what else a person would want to hear of first.
	{askedFiles, []string{"files"}, headFiles, func(from askedFrom) []askedItem {
		return only(from.Files != nil, askedItem{Does: from.service.filesSeenBy(from.ID)})
	}, func(from askedFrom, items []askedItem) []string {
		if items[0].Does == seenByManagers {
			return says(worded{"Its files are kept together under “App files” in the drive, where only the people who manage the app can see them all",
				"이 앱의 파일: 드라이브의 ‘앱 파일’에 모임 — 이 앱을 관리하는 사람만 모두 볼 수 있음"})(from, items)
		}
		return says(worded{"Its files are kept together under “App files” in the drive, where the server’s administrators can see them all",
			"이 앱의 파일: 드라이브의 ‘앱 파일’에 모임 — 서버 관리자는 모두 볼 수 있음"})(from, items)
	}},
	{askedPlugins, []string{"plugins"}, headMore, func(from askedFrom) []askedItem { return only(from.Plugins, askedItem{}) },
		says(worded{"It runs code others wrote, which Leafen doesn’t review, in a place shut in on this server: from that place the code sees only what the app hands in, and reaches neither the app’s data nor the internet",
			"리펜이 심사하지 않은 남의 코드를 이 서버의 가둔 자리에서 돌림 — 그 자리에서는 앱이 넣어 준 것만 보이고, 앱의 자료와 인터넷에 닿지 못함"})},
	{askedDevice, []string{"device"}, headMore, func(from askedFrom) []askedItem {
		return itemsOf(from.Device, func(each string) askedItem { return askedItem{Key: each, Name: each, of: true} })
	}, func(from askedFrom, items []askedItem) []string {
		items = slices.Clone(items)
		for index, each := range items {
			if words, known := deviceWords[each.Name]; known {
				items[index].Name = words.in(from.language)
			}
		}
		return named(worded{"Its screen may ask the browser for: %s", "화면이 브라우저에 요청할 수 있음: %s"})(from, items)
	}},
	// The rest, in the details.
	{askedAgentDoes, []string{"agent"}, inDetail, func(from askedFrom) []askedItem {
		return from.agents(func(each agentAction) bool { return each.Asks == "" && !from.actionReads(each.Action) })
	}, actionsSaid(worded{"What a person’s agent may do without asking: %s", "에이전트가 묻지 않고 하는 일: %s"})},
	{askedAgentAsks, []string{"agent"}, inDetail, func(from askedFrom) []askedItem {
		return from.agents(func(each agentAction) bool { return each.Asks != "" })
	}, actionsSaid(worded{"What a person’s agent may do once they say yes: %s", "에이전트가 그 사람에게 물어보고 하는 일: %s"})},
	{askedAgentReads, []string{"agent"}, inDetail, func(from askedFrom) []askedItem {
		return from.agents(func(each agentAction) bool { return each.Asks == "" && from.actionReads(each.Action) })
	}, named(worded{"What a person’s agent may read: %s", "에이전트가 읽을 수 있는 것: %s"})},
	{askedNotices, []string{"notices"}, inDetail, func(from askedFrom) []askedItem { return only(from.Notices, askedItem{}) },
		says(worded{"It sends notices to the people who use it", "쓰는 사람에게 알림을 보냄"})},
	{askedOpens, []string{"forApps"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.ForApps, func(each openedAction) askedItem {
			item := from.named(each.Action, each.Name, each.Does)
			item.Does = each.Does
			return item
		})
	}, actionsSaid(worded{"It lets other apps do this, once you allow each of them: %s", "허용한 앱에 열어 주는 기능: %s"})},
	{askedCalled, nil, inDetail, askedFrom.callers, func(from askedFrom, items []askedItem) []string { return from.linksSaid(items, false) }},
	{askedBlocks, []string{"pages.blocks"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.pages().Blocks, func(each pagesBlock) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Blocks it adds to pages: %s", "페이지에 넣는 블록: %s"})},
	{askedSidePanel, []string{"pages.sidePanel"}, inDetail, func(from askedFrom) []askedItem {
		return only(from.pages().SidePanel != nil, askedItem{})
	}, says(worded{"It opens a panel of its own beside pages", "페이지 옆에 자기 패널을 엶"})},
	{askedSlashItems, []string{"pages.slashItems"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.pages().SlashItems, func(each pagesSlashItem) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Adds to the “/” menu: %s", "“/” 메뉴에 넣는 항목: %s"})},
	{askedMenuActions, []string{"pages.menuActions"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.pages().MenuActions, func(each pagesMenuAction) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Adds to “…” menus: %s", "“…” 메뉴에 넣는 항목: %s"})},
	{askedPropertyEditors, []string{"pages.propertyEditors"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.pages().PropertyEditors, func(each pagesPropertyEditor) askedItem { return from.named(each.Key, each.Name, each) })
	}, named(worded{"Displays and edits database cells: %s", "데이터베이스 칸 표시·입력: %s"})},
	{askedSchedules, []string{"schedules"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.Schedules, func(each schedule) askedItem {
			item := from.named(each.Key, each.Name, each)
			item.Note = map[bool]string{true: askedPerPerson}[each.PerPerson]
			return item
		})
	}, named(worded{"At set times: %s", "정한 시각에 하는 일: %s"})},
	{askedJobs, []string{"jobs"}, inDetail, func(from askedFrom) []askedItem {
		return itemsOf(from.Jobs, func(each jobPart) askedItem { return from.named(each.Action, each.Name, each) })
	}, named(worded{"Later, by itself: %s", "나중에 스스로 하는 일: %s"})},
	{askedLongRunning, []string{"longRunning"}, inDetail, func(from askedFrom) []askedItem {
		return only(from.LongRunning != nil, askedItem{of: from.LongRunning})
	}, says(worded{"It keeps running on this server, whether or not anyone uses it", "쓰는 사람이 없을 때도 이 서버에서 계속 실행됨"})},
	{askedRoomLoop, []string{"realtime.loop", "realtime.action"}, inDetail, func(from askedFrom) []askedItem {
		return only(from.realtime().Loop, askedItem{of: from.realtime().Action})
	}, says(worded{"It keeps running on this server for each room with people in it", "사람이 있는 방마다 이 서버에서 계속 실행됨"})},
	{askedRooms, []string{"realtime.maxParticipants", "realtime.maxRooms", "realtime.action"}, inDetail, func(from askedFrom) []askedItem {
		rooms := from.realtime()
		rooms.WebRTC, rooms.Loop, rooms.Keep, rooms.Reaches = false, false, "", nil
		return only(from.Realtime != nil, askedItem{Count: rooms.MaxParticipants, of: rooms})
	}, counted(worded{"Live rooms its people are in together, up to %d in each", "최대 %d명이 함께 쓰는 실시간 방"})},
	{askedKept, []string{"realtime.keep"}, inDetail, func(from askedFrom) []askedItem {
		keep := from.realtime().Keep
		days, _ := strconv.Atoi(strings.TrimSuffix(keep, "d"))
		return only(keep != "", askedItem{Count: days, of: keep})
	}, func(from askedFrom, items []askedItem) []string {
		if items[0].Count == 0 {
			return says(worded{"Keeps what people make together in a room for as long as the app is here", "방에서 함께 만든 것을 앱이 있는 동안 계속 둠"})(from, items)
		}
		return counted(worded{"Keeps what people make together in a room for %d days after the last of them left", "방에서 함께 만든 것을 마지막 사람이 나간 뒤 %d일 동안 둠"})(from, items)
	}},
	{askedMemory, []string{"memoryMb"}, inDetail, func(from askedFrom) []askedItem {
		return only(from.memoryMB() > runMB, askedItem{Count: from.memoryMB(), Given: from.service.runMemory(from.Manifest, false), of: from.memoryMB()})
	}, func(from askedFrom, items []askedItem) []string {
		words, given := worded{"Each run may use up to %d MB of memory", "한 번 실행에 메모리를 %dMB까지 씀"}, items[0].Given
		if given >= items[0].Count {
			return []string{items[0].marked(from.language, words.with(from.language, items[0].Count))}
		}
		words = worded{"Each run asks for up to %d MB of memory; this server can give one %d MB, so work that needs more stops with an error",
			"한 번 실행에 메모리를 %dMB까지 쓰려고 함 — 이 서버는 %dMB까지 줄 수 있어, 더 필요한 작업은 오류로 멈춤"}
		return []string{items[0].marked(from.language, words.with(from.language, items[0].Count, given))}
	}},
	{askedTimeout, []string{"timeoutSeconds"}, inDetail, func(from askedFrom) []askedItem {
		return only(from.TimeoutSeconds > runSeconds, askedItem{Count: from.TimeoutSeconds, of: from.TimeoutSeconds})
	}, counted(worded{"Each run may take up to %d seconds", "한 번 실행이 %d초까지 걸릴 수 있음"})},
	{askedStorage, []string{"kv"}, inDetail, func(from askedFrom) []askedItem {
		return only(from.KV != nil, askedItem{Count: int(partOf(from.KV).MaxBytes), of: from.KV})
	}, func(from askedFrom, items []askedItem) []string {
		words := worded{"It keeps up to %s of short-lived data in this server’s memory", "잠시 쓰는 데이터를 이 서버의 메모리에 %s까지 둠"}
		return []string{items[0].marked(from.language, words.with(from.language, sizeSaid(items[0].Count, from.language)))}
	}},
}
