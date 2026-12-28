// Package agenttools is what a service beside Leafen's documents offers a
// person's agent: tools on the agent's one connection to the server, beside
// the documents' own, which the server lists and calls for the service. A
// tool is a request to one of the service's own routes, made from the call's
// arguments: the server runs it through the service's routes as the
// connection's person, with the same checks a request of theirs meets there,
// and hands the agent the route's answer — the tool holds no rule of its own
// about who may do what, which stays the service's to decide on its routes.
//
// The server decides the rest as it does for its own tools: a tool is listed
// only while its service answers and to a connection that may call it; one
// that only reads needs a connection that reads, any other one that may
// change content; and one whose change is of a kind the server asks a person
// about first (deleting for good, sharing, members) waits for the person's
// yes, asked by the agent in their conversation, unless the connection was
// handed everything without asking. A tool most of whose calls open nothing to
// anyone — moving a file between one's own folders — waits only for a call
// that does (Opens).
//
// The package keeps to the standard library, so a service built on it
// carries nothing of the documents' code.
package agenttools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// Ask is a kind of change the server asks a person about before an agent
// makes it, as it asks before the same kind of change in the documents.
type Ask string

const (
	// AskDelete is deleting something for good: it can't be undone.
	AskDelete Ask = "delete"
	// AskSharing is changing who something is shared with, or what they may do with it.
	AskSharing Ask = "sharing"
	// AskMembers is adding, removing or changing the people of a place.
	AskMembers Ask = "members"
)

// Tool is one of a service's tools.
type Tool struct {
	// Name is the tool's name on the connection's list: the service's name
	// ("drive", "messenger"), a dash, and lowercase words joined by dashes,
	// such as "drive-list-files".
	Name string
	// Title and Description are what an agent reads of it, in English.
	Title, Description string
	// Input is the JSON Schema of its arguments, an object's; nil takes
	// none. A tool that asks (Asks, Opens, RouteAsks) may not name an argument
	// "approval": the server adds that one, for the person's yes.
	Input json.RawMessage
	// Reads marks a tool that only reads.
	Reads bool
	// Top puts it on the connection's first list, beside Leafen's own
	// tools: the service's common work, fifteen of its tools at most. The
	// rest wait in their group of leafen_operations, found there by the
	// English words of their names and run with leafen_call, as Leafen's
	// own tools past its first list are.
	Top bool
	// Asks is the kind of change its person is asked about before it is
	// made; "" for one the server doesn't ask about.
	Asks Ask
	// RouteAsks says the route the tool's request goes to asks the person
	// itself (the service's AgentAsks), in the service's own words for what
	// this call does: the server gives the tool the argument for their yes as
	// it does one that asks, and passes it on with the request. A tool that
	// says so says nothing of its own about asking (Asks, Opens).
	RouteAsks bool
	// Check, for a tool that asks (Asks), says before anyone is asked
	// whether the call could be made at all, so the person isn't asked for
	// a yes that leads nowhere. It makes a request that only reads, to one
	// of the service's own routes, for what the call names — for adding
	// someone to a shared drive, the drive itself; for changing what
	// someone may do with a file, the file's own list of who has it — and
	// the server runs it as the connection's person: a 404 or a 403 is the
	// call's answer, with no question; any other answer goes on to the
	// question, and so does a nil request, for arguments that name nothing
	// to look at. The call's own route still decides after the yes. nil
	// checks nothing: the question comes first.
	Check func(ctx context.Context, arguments json.RawMessage) (*http.Request, error)
	// Opens, for a tool that asks about none of its calls by its kind (Asks
	// is ""), says which of them would open something to more people, as
	// sharing it would: a file moved into a shared folder. It makes a
	// request that only reads, to one of the service's own routes, which
	// answers whom this call would open what it names to (Openings), and the
	// server runs it as the connection's person before the call: where it
	// names anyone, the person is asked first, told whom; where it names no
	// one the call goes on with no question; and a refusal or a failure — an
	// item not there, not theirs to move — is the call's answer, with no
	// question and nothing done. A nil request is a call that can open nothing, such as
	// a rename, and goes on. It is looked at again with the person's yes,
	// which holds for those the question named and no one else. A connection
	// handed everything without asking is never asked, nor one its person
	// allowed the tool for an hour, and then nothing is looked at.
	Opens func(ctx context.Context, arguments json.RawMessage) (*http.Request, error)
	// Request makes the request the call is, to one of the service's own
	// routes, from the call's arguments (a JSON object); an error is
	// arguments it can't make one of, told the agent as the tool's
	// refusal, before the person is asked. It only makes the request: the
	// server runs it, and not at all where the person says no.
	Request func(ctx context.Context, arguments json.RawMessage) (*http.Request, error)
	// Refused, for a route whose API says in its answer's body, under a
	// status of success, that it did nothing of what was asked ("ok": false
	// under 200), says whether an answer (its JSON, decoded) is such: the call
	// is then told the agent as refused, as one its status refuses is, with
	// the answer as it came. nil for a route whose status says it.
	Refused func(answer any) bool
}

// Openings is what the request a tool's Opens makes is answered, in JSON,
// under 200: whom the call would open something to that they can't open now,
// or let do more with it; none for a call that opens nothing.
type Openings struct {
	OpensTo []Opening `json:"opensTo"`
}

// Opening is one of those a call would open something to, with a Google
// Drive permission's fields.
type Opening struct {
	// Type is "user", "group", "domain" — everyone of an organization — or
	// "anyone", whoever has the link.
	Type string `json:"type"`
	// DisplayName and EmailAddress name a person or a group.
	DisplayName  string `json:"displayName,omitempty"`
	EmailAddress string `json:"emailAddress,omitempty"`
	// Domain names an organization.
	Domain string `json:"domain,omitempty"`
	// Role is what they could do with it: "reader", "commenter" or "writer"
	// and the roles above it; any other says only that it opens to them.
	Role string `json:"role,omitempty"`
	// AllowFileDiscovery is whether whoever Type names finds it by searching,
	// with no link.
	AllowFileDiscovery bool `json:"allowFileDiscovery,omitempty"`
}

// GroupMost is how many tools a group holds at most, as many as a group of
// leafen_operations' own holds operations: a group's answer is read whole
// when an agent opens it.
const GroupMost = 40

// NameMost is how many characters a tool's name has at most, Leafen's own and
// a service's alike: what the longest leaves of an agent's 64 names Leafen's
// entry in its settings. The server doesn't start with a longer one.
const NameMost = 34

// Group is a group of a service's tools on the server's map of what it does
// (leafen_operations), which an agent reads to choose from: a service gives
// as many as its tools need, each holding GroupMost at most.
type Group struct {
	// Name names the group on the map: the service's name ("drive"), or it,
	// a dash and lowercase words joined by dashes ("drive-sharing"); each
	// group's its own.
	Name string
	// About is the line it is listed with, in English: what a person sets
	// out to do with its tools, 240 characters at most.
	About string
	// Tools are its tools, GroupMost at most.
	Tools []Tool
	// Offers, when set, are what its tools work in for a connection's
	// person (their account's id) now: the apps installed for them, say. A
	// group that offers them nothing stays off the connection's list and
	// leafen_operations' map — a call of one of its tools by its name is
	// answered all the same, so an agent that met them before finds them
	// where it left them —, and one that does names what it offers in the
	// connection's instructions, beside its first tool on the first list
	// (Top), as their room allows. nil is always on the list, named nowhere.
	Offers func(ctx context.Context, person string) []Offer
}

// Offer is something a group's tools work in, as an agent is told of it:
// its name as the person calls it, in their language, and a line on what it
// is for, in English.
type Offer struct {
	Name, About string
}

// Link is an address of a service's own that names one thing it keeps, as a
// person copies one to hand on — a file's, a message's —, with the call of
// the service's tool that reads that thing: an agent handed it where a
// page's address goes is told that call, rather than that there is no such
// page.
type Link struct {
	// Path is the address's path, as a pattern of Go's http.ServeMux writes
	// one with no method or host, its wildcards in braces:
	// "/drive/file/d/{fileId}/{rest...}". It is under one of the paths the
	// server keeps for services, and no two links have the same.
	Path string
	// Tool is the one of the service's tools, one that only reads, that
	// reads what the address names.
	Tool string
	// Arguments are the call's, from the path's wildcards (by their names)
	// and the address's query; nil for an address of the path that names
	// nothing the tool reads. Without it each wildcard is the argument of
	// its own name.
	Arguments func(wildcard func(name string) string, query url.Values) map[string]any
}
