package app

import (
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A primary of an earlier version doesn't know itself of a change still being
// put together for its replica (replica_behind.go): its beat doesn't say, and
// asked, it answers that all has gone. Its standby, which is updated first as a
// pair is, takes over by itself all the same where that primary is lost: mostly
// nothing was waiting, and nobody may be there to ask. What can't be told is
// said instead: while the pair is one of two versions, on the standby's screen;
// and once after such a takeover, in the administrators' inbox and in its mail,
// with the last change of each database that came. What didn't come is in that
// primary's data folder, and goes aside with the rest of it where that server
// takes over again one day (restore_kept_aside.go).

const (
	takeoverUntoldActivityPrefix = "takeover-untold:"
	// takeoverMomentLayout writes a change's moment to the second: what is asked
	// is whether something of the last seconds came.
	takeoverMomentLayout = "2006-01-02 15:04:05"
)

// takeoverUntold is a takeover from a primary that didn't say whether it had
// changes to send: its version, and as of when each database came.
type takeoverUntold struct {
	Version string                      `json:"version"`
	AsOf    []administratorReplicaReach `json:"asOf"`
}

// primaryUntold is whether the primary's beat doesn't say what of its databases
// waits, as one of an earlier version doesn't.
func (session *standbySession) primaryUntold() bool {
	return session.primary.untold()
}

func (lease replicaLease) untold() bool {
	return lease.Holder != "" && !lease.Tells
}

// takenFrom is the last beat of the primary taken over, read again where this
// server named itself the replica's owner and started again before it was done.
func (session *standbySession) takenFrom() replicaLease {
	lease := replicaLease{}
	if !session.owned || session.primary.Holder != "" {
		return session.primary
	}
	// dropped read: words only; unread, the takeover is told as any
	if present, err := readReplicaJSON(session.store, replicaLeaseName, &lease); err != nil || !present || lease.Holder == session.holder {
		return session.primary
	}
	return lease
}

// takeoverUntoldOf is what a takeover's note says of it, nil for none.
func takeoverUntoldOf(takeover map[string]any) *takeoverUntold {
	said, ok := takeover["untold"].(map[string]any)
	if !ok {
		return nil
	}
	untold := &takeoverUntold{}
	raw, err := json.Marshal(said)
	if err == nil {
		err = json.Unmarshal(raw, untold)
	}
	if err != nil { // dropped read: words only; unread, the takeover is told as any
		return nil
	}
	return untold
}

// takeoverUntoldMail is what the takeover's mail says of it, the times on its
// reader's clock.
func takeoverUntoldMail(app core.App, untold *takeoverUntold, recipient string, korean bool) string {
	clock := time.Local
	// dropped read: the server's clock then
	if user, err := app.FindAuthRecordByEmail("users", recipient); err == nil {
		clock = personLocation(app, user.Id)
	}
	list := strings.Builder{}
	for _, database := range untold.AsOf {
		moment := map[bool]string{true: "알 수 없음", false: "not known"}[korean]
		if at, err := time.Parse(time.RFC3339, database.Until); err == nil {
			moment = at.In(clock).Format(takeoverMomentLayout)
		}
		list.WriteString("- " + takeoverServiceName(database.Service, korean) + ": " + moment + "\r\n")
	}
	zone := time.Now().In(clock).Format("UTC-07:00")
	if korean {
		return "옛 주 서버가 이전 버전(" + untold.Version + ")이라 마지막 변경을 다 보냈는지는 알 수 없습니다. 많은 것을 한꺼번에 가져오거나 바꾼 직후였다면 확인하세요.\r\n" +
			"이 서버에 온 마지막 변경(" + zone + "):\r\n" + list.String() +
			"그 뒤에 빠진 것이 있다면 옛 주 서버의 데이터 폴더에 남아 있습니다. 그 폴더를 지우지 마세요.\r\n"
	}
	return "The old primary is an earlier version (" + untold.Version + ") that doesn’t say whether it had sent its last changes. If a lot had just been imported or changed, check it.\r\n" +
		"The last change that came to this server (" + zone + "):\r\n" + list.String() +
		"Anything missing after that is still in the old primary’s data folder. Don’t delete that folder.\r\n"
}

// takeoverServiceName is what a mail calls the service a database is of, as the
// screens do.
func takeoverServiceName(service string, korean bool) string {
	names := map[string][2]string{
		"documents": {"Pages, accounts and server settings", "페이지·계정·서버 설정"},
		"directory": {"Drive and Office’s organization", "드라이브·오피스의 조직"},
		"messenger": {"Messenger", "메신저"},
		"drive":     {"Drive", "드라이브"},
		"platform":  {"Installed apps", "설치한 앱"},
	}
	name, known := names[service]
	if app, one := strings.CutPrefix(service, "platform-app-"); one {
		name, known = [2]string{app + " app", app + " 앱"}, true
	}
	switch {
	case !known:
		return service
	case korean:
		return name[1]
	}
	return name[0]
}
