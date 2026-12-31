package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/benbjohnson/litestream"
)

// What a standby hasn't got yet of what its primary's replica is to hold
// (replica_contents.go). A primary that has just begun its replica sends a
// large database for minutes, and a standby that has just joined receives it
// for as long: lost meanwhile, the primary was taken over with the drive or the
// messenger empty, and no word of it. So a standby takes over once every
// database is here. What isn't there to come, the primary still, is lacking as
// changes past a gap are: the standby doesn't take over by itself then, says
// what it is without, and goes on without it once told to
// (replica_standby_lacks.go).

// standbyExpectedAgain is how often a standby with every database here looks
// whether there are more.
const standbyExpectedAgain = time.Minute

type standbyExpected struct {
	asked time.Time
	// coming are the databases on their way here, or still on theirs to the
	// replica, and absent those the replica has nothing of.
	coming []string
	absent []replicaReach
	// own are those this server holds something in that never came to its
	// primary (replica_standby_own.go).
	own []replicaReach
	// behind are those that end before a change their server had waiting.
	behind map[string]uint64
	// files is that every file was in the replica once; so for a replica that
	// doesn't say, whose primary's beat tells how many aren't.
	files bool
}

// lookForExpected looks what of the databases isn't here.
func (session *standbySession) lookForExpected(ctx context.Context, now time.Time) error {
	expected := &session.expected
	if len(expected.coming) == 0 && !expected.asked.IsZero() && now.Sub(expected.asked) < standbyExpectedAgain {
		return nil
	}
	contents, err := readReplicaContents(session.store)
	if err != nil {
		return err
	}
	found := standbyExpected{asked: now, files: contents == nil || contents.Files}
	if contents != nil {
		found.behind = contents.Behind
	}
	if !session.copyHere(dataDatabaseFile) {
		// Nothing tells yet what else there is.
		found.coming = []string{dataDatabaseFile}
		session.expected = found
		return nil
	}
	names, unsaid, err := replicaExpects(ctx, contents, session.folder, session.primary.Version)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, name := range append(session.followedServices(), names...) {
		if seen[name] || session.copyHere(name) {
			continue
		}
		seen[name] = true
		found.coming = append(found.coming, name)
		if !session.followsService(name) {
			found.absent = append(found.absent, replicaReach{name: name, unsaid: unsaid})
		}
	}
	if len(found.coming) == 0 {
		if found.own, err = session.ownNotCome(ctx); err != nil {
			return err
		}
	}
	session.expected = found
	return nil
}

// copyHere is whether a database is here whole.
func (session *standbySession) copyHere(name string) bool {
	_, err := os.Stat(filepath.Join(session.folder, name+"-txid"))
	return err == nil
}

// databasesHere is whether every database is, with what its primary says is on
// its way, but those lacking that a takeover may go without.
func (session *standbySession) databasesHere() bool {
	if session.expected.asked.IsZero() || len(session.databasesBehind()) > 0 {
		return false
	}
	lacking := map[string]bool{}
	for _, reach := range session.lackedDatabases() {
		lacking[reach.name] = reach.at.IsZero()
	}
	return !slices.ContainsFunc(session.expected.coming, func(name string) bool { return !lacking[name] })
}

// neverHere is that what the replica holds of a database not here yet doesn't
// make one, nil where it does and the database is on its way. It is asked once
// the primary is still. Of one the replica holds nothing of, nothing more comes
// then but from a primary that runs and doesn't reach the place: one that
// answers this server itself.
func (session *standbySession) neverHere(ctx context.Context, client *replicaStoreClient, name string) (*replicaReach, error) {
	if session.copyHere(name) {
		return nil, nil
	}
	last, err := replicaLastFile(ctx, client, 0)
	if err != nil {
		return nil, err
	}
	if last == nil {
		if session.direct == replicaDirectReached {
			return nil, nil
		}
		return &replicaReach{name: name}, nil
	}
	if _, err = replicaRestorePlan(ctx, client, last.MaxTXID); errors.Is(err, litestream.ErrTxNotAvailable) {
		return &replicaReach{name: name}, nil
	}
	return nil, err
}

// filesKnown is whether the files here are all there is to know of: a primary
// lost before every file was in its replica once leaves some its databases name
// and its list doesn't, which are looked for first.
func (session *standbySession) filesKnown() bool {
	return session.expected.files || session.namedLooked || session.watch.still(time.Now()) < replicaTakeOverAfter/2
}

// behindHere is where a database ends that its primary had a change waiting
// for when it was lost, nil for one that has it.
func (session *standbySession) behindHere(name string) *replicaReach {
	path := filepath.Join(session.folder, name)
	txid, err := litestream.ReadTXIDFile(path)
	// dropped read: unread, it is one not here yet, which is waited for
	if err != nil || txid == 0 || uint64(txid) >= session.expected.behind[name] {
		return nil
	}
	return &replicaReach{name: name, at: followedChangedAt(path), last: txid, unsent: true}
}

// asOfHere is as of when each database here is, no time for a copy that doesn't
// say, as one an earlier version followed.
func (session *standbySession) asOfHere() []replicaReach {
	asOf := []replicaReach{}
	for _, name := range session.copiesHere() {
		reach := replicaReach{name: name}
		if at := readFollowedChanged(filepath.Join(session.folder, name)); at > 0 {
			reach.at = time.UnixMilli(at)
		}
		asOf = append(asOf, reach)
	}
	return asOf
}

const standbyHeldActivityPrefix = "standby-held:"

// tellHeldBack tells the administrators, once, of a takeover that was due and
// doesn't begin for what isn't here: nobody is asked where a server takes over
// by itself, so it waits for them. What still comes goes on coming, and the
// takeover begins by itself once all of it is here.
func (runner *replicationRunner) tellHeldBack(session *standbySession, due bool) {
	if !due || session.heldTold {
		return
	}
	session.heldTold = true
	origin := firstNonEmpty(session.primary.Origin, session.primaryOrigin)
	runner.app.Logger().Warn("standby: its primary is gone; not taking over by itself, as not everything is here",
		"primary", origin, "databases", session.expected.coming, "lacks", session.lacks.String())
	serverBackgroundOf(runner.app).run("standby held notice", func(context.Context) {
		notifyAdministratorsOfServer(runner.app, standbyHeldActivityPrefix, strconv.FormatInt(time.Now().UnixMilli(), 10), origin, "", "/server/standby", false)
		settings, err := loadAdministratorSettings(runner.app)
		if err != nil || !notificationEmailConfigured(settings) { // dropped read: a mail only; its inbox and the screen say it
			return
		}
		_ = mailServerAdministrators(runner.app, settings, "standby-held-alert-failed", func(recipient, language string) []byte {
			subject, body := "Leafen’s standby server is waiting for you", "The primary"+takeoverMailOrigin(" ", origin)+" stopped answering, and the standby hasn’t taken over by itself, as not everything is here.\r\n"+
				"See what is missing in Server admin → Standby server, and choose whether to take over with what is there.\r\n"
			if language == accountLanguageKo {
				subject, body = "리펜 예비 서버가 결정을 기다립니다", "주 서버"+takeoverMailOrigin("", origin)+"가 응답하지 않지만, 아직 다 받지 못한 것이 있어 예비 서버가 자동으로 전환하지 않았습니다.\r\n"+
					"서버 관리 → 예비 서버에서 무엇이 없는지 보고, 있는 것만으로 전환할지 선택하세요.\r\n"
			}
			if at := configuredPublicOrigin(); at != "" {
				body += "\r\n" + at + "\r\n"
			}
			return serverAdministratorMail(settings, recipient, subject, body)
		})
	})
}
