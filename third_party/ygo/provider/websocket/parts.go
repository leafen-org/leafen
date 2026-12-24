package websocket

import gws "github.com/gorilla/websocket"

// A message in several frames (Leafen fork). MaxMessageBytes bounds what one
// frame makes the server hold before anything looks at it, and a frame is read
// whole before anything after it is answered: a document of megabytes sent as
// one took a slow line so long that the client, hearing nothing, gave the
// connection up and began again. So with Server.MaxPartsBytes a peer may cut a
// message into frames of their own tag, each a byte that says whether more
// follow and the bytes themselves, and other frames go between them; the last
// one has the whole message handled as if it had come at once.
const msgPart = uint64(99)

// partsHeldMost is how many messages of the largest size a server holds
// unfinished at a time, for all its peers together.
const partsHeldMost = 8

// wsReasonPartsTooLarge closes a peer whose parts come to more than a message may.
const wsReasonPartsTooLarge = "message too large"

func (p *peer) takePart(frame []byte) {
	most := p.server.MaxPartsBytes
	if most <= 0 || len(frame) == 0 || frame[0] > 1 {
		return
	}
	more, piece := frame[0] == 1, frame[1:]
	if int64(len(p.parts)+len(piece)) > most {
		p.dropParts()
		p.enqueueClose(gws.CloseMessageTooBig, wsReasonPartsTooLarge)
		return
	}
	if more && p.server.partsHeld.Add(int64(len(piece))) > most*partsHeldMost {
		p.server.partsHeld.Add(-int64(len(piece)))
		p.dropParts()
		p.enqueueClose(wsCodeResetConnection, wsReasonResetConnection)
		return
	}
	if more {
		p.parts = append(p.parts, piece...)
		return
	}
	whole := piece
	if len(p.parts) > 0 {
		whole = append(p.parts, piece...)
		p.dropParts()
	}
	if len(whole) == 0 || uint64(whole[0]) == msgPart {
		return // a message is never parts of parts
	}
	p.handleMessage(whole)
}

// dropParts lets go of a message that didn't come to its end, or that did.
func (p *peer) dropParts() {
	p.server.partsHeld.Add(-int64(len(p.parts)))
	p.parts = nil
}

// onlyDeletes says a V1 update adds nothing: no client's structs, whose count
// it begins with. What it deletes comes after.
func onlyDeletes(update []byte) bool { return len(update) > 1 && update[0] == 0 }
