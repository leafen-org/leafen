package approoms

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	ygowebsocket "github.com/reearth/ygo/provider/websocket"
)

// Who someone is, as a room's guests are shown it. The server puts who each
// screen's person is on the state it sends of itself (presence), and everyone
// there reads the states: the people of the server by their names, and guests,
// who may be anyone, with no name of a person's and no ID the server knows them
// by elsewhere — one of this room's, the same for each of their screens there,
// so a guest's screen draws them as one. Every connection of a guest's is shown
// the states so, whoever came first (ygo's AwarenessView).

// guestsView is how the rooms' guests are shown who is there.
func guestsView() *ygowebsocket.AwarenessView {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &ygowebsocket.AwarenessView{State: func(room string, state []byte) []byte {
		said := map[string]json.RawMessage{}
		from := Sender{}
		if json.Unmarshal(state, &said) != nil || said == nil || json.Unmarshal(said["from"], &from) != nil {
			return []byte{}
		}
		if from.Person == "" {
			return state
		}
		sum := hmac.New(sha256.New, key)
		_, _ = sum.Write([]byte(room + "\x00" + from.Person))
		shown, err := json.Marshal(struct {
			Person string `json:"person"`
		}{hex.EncodeToString(sum.Sum(nil)[:8])})
		if err != nil {
			return []byte{}
		}
		said["from"] = shown
		kept, err := json.Marshal(said)
		if err != nil {
			return []byte{}
		}
		return kept
	}}
}
