package approoms

import "slices"

// What the app says in a room to some of those there alone — a word only its
// drawer sees —, by who they are as the server knows them.

// Tell sends a message to those in a room who are among who, by their person's
// ID or their guest's, and says how many connections it went to: none where
// who names no one.
func (hub *Hub) Tell(name, text string, who []Sender) int {
	if len(who) == 0 {
		return 0
	}
	return hub.tell(name, text, func(sender Sender) bool { return among(sender, who) })
}

// TellAll is Tell to everyone in the room.
func (hub *Hub) TellAll(name, text string) int {
	return hub.tell(name, text, func(Sender) bool { return true })
}

// There is how many connections in a room a message is for: everyone's, or those of who.
func (hub *Hub) There(name string, everyone bool, who []Sender) int {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	count := 0
	for held, grant := range hub.sockets {
		if held.name == name && !held.gone && (everyone || among(grant.Sender, who)) {
			count++
		}
	}
	return count
}

// among says a sender is one of those named, by their person's ID or their guest's.
func among(sender Sender, who []Sender) bool {
	return slices.ContainsFunc(who, func(each Sender) bool {
		return each.Person != "" && each.Person == sender.Person || each.Guest != "" && each.Guest == sender.Guest
	})
}

func (hub *Hub) tell(name, text string, to func(Sender) bool) int {
	// dropped error: a room no one is in, or a server stopping, is told to no one
	reached, _ := hub.serverOf(name).SendStatelessTo(name, text, func(identity any) bool {
		sender, known := identity.(Sender)
		return known && to(sender)
	})
	return reached
}
