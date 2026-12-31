package app

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// A take link's file is made by a durable job, one turn of it: a server that
// stops meanwhile makes it from the start once it is back, and what it had
// written goes (sweepTakeLinkFiles). Each part is written on its own first,
// as the file says at its head how large each is and what it hashes to, and
// joined into it one at a time, each gone once it is in.
//
// The same things give the same file: a service writes a part alike each
// time (bringin.Packing), and what the server adds to them — when the file
// was made, the link's own name — stands at its head, outside what a part's
// fingerprint is of.

const (
	takeLinkJobKind = "take-link-pack"
	// takeLinkDirectory holds the files, in the data folder: they go into a
	// backup, as a link gives what its maker saw and no later writing, which
	// a file made again would hold.
	takeLinkDirectory = "take-links"
	// takeLinkDiskStep is how much is written between looks at the room left.
	takeLinkDiskStep = 32 << 20
	// takeLinkWorkPrefix leads the folder a file is made in.
	takeLinkWorkPrefix = ".leafen-take-"
)

var takeLinkFilePattern = regexp.MustCompile(`^[A-Za-z0-9]{15}-[0-9a-f]{64}\.leafenshare$`)

type takeLinkJobPayload struct {
	jobConnection
	LinkID string `json:"linkId"`
}

// queueTakeLinkPack writes the job that makes a link's file, beside what asks for it.
func queueTakeLinkPack(txApp core.App, link storedTakeLink) error {
	payload, err := json.Marshal(takeLinkJobPayload{jobConnection: jobConnectionFrom(pageHistoryConnectionOf(txApp)), LinkID: link.ID})
	if err != nil {
		return err
	}
	now, id := time.Now().UnixMilli(), security.RandomString(15)
	if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_jobs}} ([[id]],[[owner]],[[workspace_id]],[[request_id]],[[request_hash]],[[kind]],[[page_id]],
			[[status]],[[error_code]],[[not_before]],[[payload_json]],[[cursor]],[[processed_items]],[[total_items]],[[attempt]],[[max_attempts]],[[chunk_count]],
			[[created]],[[updated]])
		VALUES ({:id},{:owner},'',{:id},{:hash},{:kind},'','queued','',{:now},{:payload},'',0,1,0,{:attempts},0,{:now},{:now})`).
		Bind(dbx.Params{"id": id, "owner": link.Owner, "hash": takeLinkTokenHash(string(payload)), "kind": takeLinkJobKind,
			"payload": string(payload), "attempts": defaultDurableJobMaxAttempts, "now": now}).Execute(); err != nil {
		return err
	}
	runner, ok := txApp.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner)
	if transaction := txApp.TxInfo(); ok && transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				runner.notify()
			}
			return nil
		})
	}
	return nil
}

// packTakeLink is the job's turn: the file made, or why it can't be said on
// the link. What a read or the disk refused for now is the job's to try again.
func (r *durableJobRunner) packTakeLink(ctx context.Context, job storedJob) error {
	payload := takeLinkJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return err
	}
	return takeLinkPacks.now(ctx, payload.LinkID, func(packing context.Context, began time.Time) error {
		link, err := loadTakeLink(r.app, job.Owner, payload.LinkID)
		if errors.Is(err, errTakeLinkNotFound) || err == nil && link.State != takeLinkPacking {
			return endTakeLinkJob(r.app, job.ID)
		}
		if err != nil {
			return err
		}
		made, err := makeTakeLinkStanding(packing, r.app, link, began)
		if err != nil {
			if packing.Err() != nil && ctx.Err() == nil {
				// Turned off meanwhile.
				return endTakeLinkJob(r.app, job.ID)
			}
			// The server stops, or its database is busy: the job goes on later.
			if ctx.Err() != nil || sqliteOperationalErrorClass(err) != sqliteOperationalNone {
				return err
			}
			return failTakeLink(r.app, job.ID, link, made.standing, err)
		}
		return keepTakeLinkFile(r.app, job.ID, link, made)
	})
}

// packFollowingTakeLink makes the file of a link that follows its things anew,
// as someone asks for it after they changed. What may not leave, or a
// service's no to making it, stops the link until they change again, and its
// maker is told; anything else is the next asking's to try again.
func packFollowingTakeLink(ctx context.Context, app core.App, id string, began time.Time) error {
	link, err := loadStandingTakeLink(app, id)
	if err != nil || link.State == takeLinkPacking || link.Follows == takeLinkAsMade {
		return err
	}
	// It may be of what is there by now: made while this one waited its turn.
	if standing, err := takeLinkStandingOf(ctx, app, link); err != nil {
		return err
	} else if link.FileKey != "" && standing.Mark != "" && link.Mark == standing.Mark && takeLinkFileStands(app, link.FileKey, link.FileBytes) {
		return nil
	}
	made, err := makeTakeLinkStanding(ctx, app, link, began)
	var refusal *bringin.Refusal
	if errors.As(err, &refusal) && ctx.Err() == nil {
		return failTakeLink(app, "", link, made.standing, err)
	}
	if err != nil {
		return err
	}
	return keepTakeLinkFile(app, "", link, made)
}

// errTakeLinkMoving is a link whose things were closed to someone each time
// its file was made: another may still hold what was.
var errTakeLinkMoving = errors.New("what the link shares was closed to someone while its file was made")

// makeTakeLinkStanding makes a link's file, with how its things stood just
// before. One made while less of them came to be had is made once more.
func makeTakeLinkStanding(ctx context.Context, app core.App, link storedTakeLink, began time.Time) (madeTakeLink, error) {
	for range 2 {
		before, err := takeLinkStandingOf(ctx, app, link)
		if err != nil {
			return madeTakeLink{}, err
		}
		if before.Stopped != nil {
			return madeTakeLink{standing: before}, takeLinkStoppedError{*before.Stopped}
		}
		made, err := makeTakeLinkFile(ctx, app, link, began)
		made.standing, made.began = before, began
		if err != nil {
			return made, err
		}
		after, err := takeLinkStandingOf(ctx, app, link)
		if err == nil && after.Stopped == nil && after.Reach == before.Reach {
			return made, nil
		}
		removeTakeLinkFiles(app, made.key)
		if err != nil {
			return madeTakeLink{}, err
		}
		began = time.Now()
	}
	return madeTakeLink{}, errTakeLinkMoving
}

// takeLinkStoppedError is why a link stopped as its file was to be made.
type takeLinkStoppedError struct{ takeLinkSaid }

func (stopped takeLinkStoppedError) Error() string { return "the link stopped: " + stopped.Code }

func endTakeLinkJob(app core.App, id string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[status]]='completed',[[updated]]={:now} WHERE [[id]]={:id} AND [[status]]='queued'`).
		Bind(dbx.Params{"id": id, "now": time.Now().UnixMilli()}).Execute()
	return err
}

// keepTakeLinkFile has the link give the file made, unless it was turned off
// or its maker asked for another while it was. One that says and holds the same
// as the one it has is that one still, for a window that showed it. The one a
// link that follows its things gave until now is kept a while (take_links_kept.go).
func keepTakeLinkFile(app core.App, jobID string, link storedTakeLink, made madeTakeLink) error {
	roles, err := json.Marshal(made.named)
	if err != nil {
		return err
	}
	whose, err := json.Marshal(made.roleOf)
	if err != nil {
		return err
	}
	about, err := json.Marshal(made.about)
	if err != nil {
		return err
	}
	same := link.FileKey != "" && sameTakeAbout(link.AboutJSON, made.about) && takeLinkFileStands(app, link.FileKey, link.FileBytes)
	kept, gone := false, []string{}
	now := time.Now()
	room := requireDataDiskRoom(app, takeLinkDiskStep) == nil
	err = app.RunInTransaction(func(txApp core.App) error {
		given := dbx.Params{"about": string(about), "key": made.key, "bytes": made.about.Bytes, "sha": made.sha256}
		if same {
			given = dbx.Params{"about": link.AboutJSON, "key": link.FileKey, "bytes": link.FileBytes, "sha": link.FileSHA256}
		}
		state := `[[state]]='packing'`
		if jobID == "" {
			state = `[[state]] IN ('on','failed')`
		}
		for name, value := range map[string]any{"roles": string(roles), "roleOf": string(whose), "reach": made.standing.Reach, "mark": made.standing.Mark,
			"made": made.began.UnixMilli(), "now": now.UnixMilli(), "id": link.ID, "follows": link.Follows} {
			given[name] = value
		}
		result, err := txApp.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[state]]='on',[[error_code]]='',[[told_at]]=0,[[about_json]]={:about},[[roles_json]]={:roles},
				[[role_of_json]]={:roleOf},[[file_key]]={:key},[[file_bytes]]={:bytes},[[file_sha256]]={:sha},[[reach]]={:reach},[[mark]]={:mark},
				[[made_at]]={:made},[[updated]]={:now}
			WHERE [[id]]={:id} AND [[follows]]={:follows} AND ` + state).Bind(given).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if kept = changed == 1; kept && !same {
			if jobID == "" && room && link.Reach == made.standing.Reach {
				if gone, err = keepTakeLinkBefore(txApp, link, now); err != nil {
					return err
				}
			} else {
				gone = append(gone, link.FileKey)
			}
		}
		if jobID == "" {
			return nil
		}
		return endTakeLinkJob(txApp, jobID)
	})
	if err != nil || !kept || same {
		removeTakeLinkFiles(app, made.key)
	}
	if err == nil {
		// One being read on its way reads on where the system lets a file go
		// while it is open, and elsewhere the sweep has it.
		removeTakeLinkFiles(app, gone...)
	}
	return err
}

// sameTakeAbout says whether a file says and holds what the one said of it
// did, whenever each was made and by whichever version.
func sameTakeAbout(before string, now bringin.About) bool {
	was := bringin.About{}
	if json.Unmarshal([]byte(before), &was) != nil {
		return false
	}
	was.Made, was.Leafen, was.Bytes, now.Made, now.Leafen, now.Bytes = time.Time{}, "", 0, time.Time{}, "", 0
	said, err := json.Marshal(was)
	says, sayErr := json.Marshal(now)
	return err == nil && sayErr == nil && string(said) == string(says)
}

// failTakeLink says on the link why its file wasn't made. One that gives what
// it was made of gives the file it has still; one that follows its things
// gives none until they change, or — where it was for now alone, the disk full
// — until it is asked for again, and its maker is told once where no one was
// at its window.
func failTakeLink(app core.App, jobID string, link storedTakeLink, standing takeStanding, cause error) error {
	var stopped takeLinkStoppedError
	why, mark := takeLinkFailure(cause), standing.Mark
	if errors.As(cause, &stopped) {
		why, mark = stopped.takeLinkSaid, ""
	} else if refusal := (*bringin.Refusal)(nil); !errors.As(cause, &refusal) {
		mark = ""
	}
	app.Logger().Warn("a take link's file wasn't made", "linkId", link.ID, "code", why.Code, "error", cause)
	said, err := json.Marshal(why)
	if err != nil {
		return err
	}
	state, keeps := takeLinkFailed, link.Follows == takeLinkAsMade && link.FileKey != ""
	if keeps {
		state = takeLinkOn
	}
	told, files := false, []string{}
	err = app.RunInTransaction(func(txApp core.App) error {
		given := dbx.Params{"state": state, "why": string(said), "mark": mark, "now": time.Now().UnixMilli(), "id": link.ID, "follows": link.Follows, "told": jobID == "" && link.ToldAt == 0}
		file, during := `,[[file_key]]='',[[file_bytes]]=0,[[file_sha256]]=''`, `[[state]]='packing'`
		if keeps {
			file = ""
		}
		if jobID == "" {
			during = `[[state]] IN ('on','failed')`
		}
		result, err := txApp.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[state]]={:state},[[error_code]]={:why},[[mark]]={:mark},[[updated]]={:now},
				[[told_at]]=CASE WHEN {:told} THEN {:now} ELSE [[told_at]] END` + file + `
			WHERE [[id]]={:id} AND [[follows]]={:follows} AND ` + during).Bind(given).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 1 && !keeps {
			if files, err = forgetTakeLinkKept(txApp, link.ID); err != nil {
				return err
			}
			files = append(files, link.FileKey)
			told = jobID == "" && link.ToldAt == 0
		}
		if jobID == "" {
			return nil
		}
		return endTakeLinkJob(txApp, jobID)
	})
	if err != nil {
		return err
	}
	removeTakeLinkFiles(app, files...)
	if told {
		tellTakeLinkStopped(app, link, why)
	}
	return nil
}

// takeLinkSaid is a reason kept on a link: a service's with its words, both
// languages of the server's own beside their name for a line no screen knows,
// or one of the server's by its code alone.
type takeLinkSaid struct {
	Code string     `json:"code"`
	Why  meant.Line `json:"why,omitzero"`
	Ko   string     `json:"ko,omitempty"`
	En   string     `json:"en,omitempty"`
}

// takeLinkFailure is why a file couldn't be made.
func takeLinkFailure(err error) takeLinkSaid {
	var refusal *bringin.Refusal
	switch {
	case errors.As(err, &refusal):
		return takeLinkSaid{Code: refusal.Code, Why: refusal.Why, Ko: refusal.Why.In(accountLanguageKo), En: refusal.Why.In(accountLanguageEn)}
	case errors.Is(err, errServerDiskLow), errors.Is(err, errServerDiskSmall), diskFull(err):
		return takeLinkSaid{Code: errorCodeServerDiskLow}
	}
	return takeLinkSaid{Code: errorCodeTakeLinkFailed}
}

// takeLinkFailureWords are the server's own reasons, in Korean and English.
var takeLinkFailureWords = map[string][2]string{
	errorCodeServerDiskLow:    {"서버의 디스크에 자리가 없어 파일을 만들지 못했습니다.", "The server’s disk has no room for the file."},
	errorCodeTakeLinkFileLost: {"파일이 서버에 없습니다. 지금 것으로 다시 만들어 주세요.", "The file isn’t on the server any more. Make it again of what is there now."},
	errorCodeTakeLinkFailed:   {"파일을 만들지 못했습니다.", "The file couldn’t be made."},
}

// said is the reason as a screen reads it.
func (said takeLinkSaid) said(language string) *bringInSaid {
	words := [2]string{said.Ko, said.En}
	if own, known := takeLinkFailureWords[said.Code]; known && words == [2]string{} {
		words = own
	}
	text := words[1]
	if language == accountLanguageKo {
		text = words[0]
	}
	return &bringInSaid{Code: said.Code, Means: said.Why.Means, Of: said.Why.Of, Text: text}
}
