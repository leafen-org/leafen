package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Telling a person that going back to a time ended (rewind_back.go): a long
// one goes on though they left the page, so its end is on their Activity page,
// in a push, and in mail where the server sends any, as their settings have
// the drive's notices. It says how many files went back, and how many stayed
// as they were and why. It is about no one file: the person's My Drive stands
// for them.

// restoreStopped is the role of a notice of a restore that ended before its
// last file: what went back stays back.
const restoreStopped = "stopped"

// tellRestored writes the notice, none where no file was there to go back.
func (api *API) tellRestored(ctx context.Context, person member, at string, done versionRestoredWire, stopped bool) error {
	if !stopped && done.Restored+done.Locked+done.Refused == 0 {
		return nil
	}
	came, err := json.Marshal(done)
	if err != nil {
		return err
	}
	ended := notice{user: person.UserID, kind: "restore", file: person.rootFolderID, subject: at, message: string(came)}
	if stopped {
		ended.role = restoreStopped
	}
	return tell(ctx, api.store.DB(), ended)
}

// restoredOf reads what a notice of a restore's end says came of it.
func restoredOf(message string) *versionRestoredWire {
	done := &versionRestoredWire{}
	if err := json.Unmarshal([]byte(message), done); err != nil {
		return nil
	}
	return done
}

// restoreNotice is how the notice reads in mail and in a push. It leads to
// the page that lists the changes, where the restore can be taken back.
func (api *API) restoreNotice(user, role, message string) (told, bool, error) {
	done := restoredOf(message)
	if done == nil {
		return told{}, false, nil
	}
	words := noticeWords[api.languageOf(context.Background(), user)]
	var came []string
	for _, part := range []struct {
		word  string
		count int
	}{{"restoredBack", done.Restored}, {"restoredLocked", done.Locked}, {"restoredFull", done.Full}, {"restoredRefused", done.Refused - done.Full}} {
		if part.count > 0 || part.word == "restoredBack" {
			came = append(came, fmt.Sprintf(words[part.word], part.count))
		}
	}
	return told{words["restore"+role], strings.Join(came, " · "), "/drive/restore", words}, true, nil
}
