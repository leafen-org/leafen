package approoms

import (
	"container/list"
	"sync"
	"time"
)

// Tickets are the tickets a server gave for its apps' rooms and what each
// admits, until each ends: TicketLife after it was given, so the first given
// are the first to go, with no look through them all. One holder — a person
// or a guest in an app — has only so many at a time: a new one past that
// ends their oldest, so asking again and again keeps nothing more.

const (
	// GuestOpensPerMinute is how many guest sessions open a minute from one
	// address, as many requests as it makes to an endpoint open to anyone: a
	// class or an office opens one link together from the address it shares,
	// hundreds at once, and no one of them is told to wait. A session costs a
	// small row and a lookup by an index, the server keeps only so many, and
	// they end by themselves, so this stops only a program opening them
	// without end.
	GuestOpensPerMinute = 600
	// PersonTickets and GuestTickets are the most tickets a person holds in
	// an app, over all its rooms, and a guest, whose link is to one room.
	PersonTickets = 200
	GuestTickets  = 20
)

// Tickets holds tickets to grants of one kind.
type Tickets[Grant any] struct {
	mu sync.Mutex
	// held is each ticket's place in order, whose values are *heldTicket,
	// the first given first; holders are each holder's, oldest first.
	held    map[string]*list.Element
	order   *list.List
	holders map[string][]string
}

type heldTicket[Grant any] struct {
	ticket, holder string
	grant          Grant
	until          time.Time
}

// NewTickets makes an empty set of tickets.
func NewTickets[Grant any]() *Tickets[Grant] {
	return &Tickets[Grant]{held: map[string]*list.Element{}, order: list.New(), holders: map[string][]string{}}
}

// Keep keeps a ticket given now to holder, one of the most they may hold.
func (tickets *Tickets[Grant]) Keep(ticket, holder string, most int, grant Grant, now time.Time) {
	tickets.mu.Lock()
	defer tickets.mu.Unlock()
	for first := tickets.order.Front(); first != nil && !first.Value.(*heldTicket[Grant]).until.After(now); first = tickets.order.Front() {
		tickets.drop(first)
	}
	if theirs := tickets.holders[holder]; len(theirs) >= most {
		tickets.drop(tickets.held[theirs[0]])
	}
	tickets.held[ticket] = tickets.order.PushBack(&heldTicket[Grant]{ticket: ticket, holder: holder, grant: grant, until: now.Add(TicketLife)})
	tickets.holders[holder] = append(tickets.holders[holder], ticket)
}

// Grant is what a ticket admits, false for one that isn't held.
func (tickets *Tickets[Grant]) Grant(ticket string) (Grant, bool) {
	tickets.mu.Lock()
	defer tickets.mu.Unlock()
	if at, held := tickets.held[ticket]; held {
		return at.Value.(*heldTicket[Grant]).grant, true
	}
	var none Grant
	return none, false
}

// Take is Grant for one used up as it is asked now: it admits no more.
func (tickets *Tickets[Grant]) Take(ticket string, now time.Time) (Grant, bool) {
	tickets.mu.Lock()
	defer tickets.mu.Unlock()
	if at, held := tickets.held[ticket]; held {
		grant := at.Value.(*heldTicket[Grant])
		tickets.drop(at)
		return grant.grant, grant.until.After(now)
	}
	var none Grant
	return none, false
}

// Grants are what the tickets held now admit, the oldest first.
func (tickets *Tickets[Grant]) Grants() []Grant {
	tickets.mu.Lock()
	defer tickets.mu.Unlock()
	grants := make([]Grant, 0, tickets.order.Len())
	for at := tickets.order.Front(); at != nil; at = at.Next() {
		grants = append(grants, at.Value.(*heldTicket[Grant]).grant)
	}
	return grants
}

// Drop lets go of the tickets whose grant ends says end.
func (tickets *Tickets[Grant]) Drop(ends func(Grant) bool) {
	tickets.mu.Lock()
	defer tickets.mu.Unlock()
	for at := tickets.order.Front(); at != nil; {
		next := at.Next()
		if ends(at.Value.(*heldTicket[Grant]).grant) {
			tickets.drop(at)
		}
		at = next
	}
}

// drop lets go of one ticket. The caller holds the lock.
func (tickets *Tickets[Grant]) drop(at *list.Element) {
	gone := tickets.order.Remove(at).(*heldTicket[Grant])
	delete(tickets.held, gone.ticket)
	theirs := tickets.holders[gone.holder]
	for index, ticket := range theirs {
		if ticket == gone.ticket {
			theirs = append(theirs[:index:index], theirs[index+1:]...)
			break
		}
	}
	if len(theirs) == 0 {
		delete(tickets.holders, gone.holder)
	} else {
		tickets.holders[gone.holder] = theirs
	}
}
