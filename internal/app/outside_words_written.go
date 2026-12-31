package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"
)

// The words an editor writes come as bytes, with a change of the page or in
// its room, and a web page named among them has its icon and picture asked by
// whoever opens the page, as one a request puts in a block does. So what an
// agent that read what came from outside writes so is held the same way: a
// change's is asked about, and a room, which has no one to ask, takes none.

// ygoOutsideRefusedReason is the reason a room closed for it gives, with the
// address after it (dlpHeldText.ts).
const ygoOutsideRefusedReason = "outside"

// wordsReach are the addresses the words have a screen ask by itself.
func wordsReach(update []byte) ([]string, error) {
	reached := []string{}
	err := crdt.FormatsV1(update, func(key string, value any) {
		reached = append(reached, addressesReached(map[string]any{key: value}, "")...)
	})
	return reached, err
}

// refuseWordsGoingOutside is refuseGraphGoingOutside for the words that come
// with a change.
func refuseWordsGoingOutside(app core.App, pageID string, words []byte) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	reached, err := wordsReach(words)
	if err != nil {
		// Words that don't read are refused where they are stored.
		return nil
	}
	goings, err := goesToReached(app, pageID, reached)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}

// refusesRoomWords closes the room to an agent's words that go to an address
// its person wasn't asked about; nil for any other write.
func (a *ygoRoomAuthorization) refusesRoomWords(info ygowebsocket.PeerUpdateInfo) error {
	writer, known := info.Identity.(ygoPersistenceActor)
	if !known || writer.Connection.agent == "" {
		return nil
	}
	reached, err := wordsReach(info.Update)
	if err != nil || len(reached) == 0 {
		// A write that doesn't read is the room's to refuse.
		return nil
	}
	goings, err := goesToReached(a.app, info.Room, reached)
	if err == nil && len(goings) > 0 {
		err = heldOutside(a.app, writer.Connection.agent, nil, goings)
	}
	if err == nil {
		return nil
	}
	// Unread, it is refused, the narrower side.
	line := ""
	if errors.Is(err, errGoesOutside) {
		line = goings[0].Places[0]
	}
	return &ygowebsocket.PeerClose{Code: ygoDLPRefusedCloseCode, Reason: ygoRefusedCloseReason(ygoOutsideRefusedReason, line)}
}
