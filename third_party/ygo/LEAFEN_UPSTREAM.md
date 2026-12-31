# Leafen Ygo fork

This directory is a source-preserving local fork of
`github.com/reearth/ygo@v1.63.0` (merged by hand from v1.57.1 on
2026-12-19, and to that from v1.54.0 on 2026-11-26). Leafen carries it because the upstream
WebSocket persistence API drops the authenticated connection origin before
coalesced persistence, while Leafen must commit Ygo text and its server-trusted
actor provenance atomically.

The intentional delta is limited to `provider/websocket`: connection metadata,
ordered attributed persistence batches, finite batch item/byte collection
(`PersistCoalesceMaxUpdates`, `PersistCoalesceMaxBytes`), a batch that
reaches either stored at once rather than when its window ends,
`Server.ApplyStored`, which brings a change Leafen's server already stored into
an open room and its peers without the room storing it again, and
`Server.TextRoots`, with its `crdt.WithTextRoots` document option, which
creates a room's block text roots as text so its persistence updates carry
their text changes, and `ConnectionConfig.WriteGate`, which the server asks
before applying each document write of a writable peer, so a write that
arrives after the peer's access changed is answered like a read-only peer's
(in `applySyncUpdate`, before `Server.OnPeerUpdate` and the room's own apply).
A write the gate drops that the room doesn't hold leaves the client's later
edits building on it, which the room couldn't integrate — the reason upstream
closes a peer whose update `OnPeerUpdate` refused — so that peer is closed
with 4205 once the gate lets its writes through again, and it reconnects and
sends them all, told at once where `ConnectionConfig.WriteGateTag` names a
frame for it; and `StatelessInfo.Identity`: upstream's
`ConnectionConfig.Identity` (v1.56.0), which upstream hands to `OnPeerUpdate`
with each update, comes with each stateless message of that connection too,
so the application knows who sent it, and
`ConnectionConfig.ReadOnlyPresence`, which lets a read-only peer's awareness
through while its document writes stay dropped, so a reader shows among the
people on the page, and `ConnectionConfig.AwarenessState`, which rewrites each
awareness state such a peer sends before the room applies it, so a reader is
counted on the page without being named — only an entry newer than the room's
clock for its client, so what the peer sends on of what it heard (the room's
own state among it) is never rewritten into that client removed; and
`ConnectionConfig.Name`, which names the connection in the server's warnings,
a peer the inbound limits disconnect named with how many messages it sent of
each kind (`provider/websocket/inbound_kinds.go`); and each room's awareness takes a
client ID of its own in place of upstream's 0, so what a room that started
over tells its peers isn't taken for old changes of a client they knew at a
later clock. And
`ConnectionConfig.OutboundUpdate`, which is given each document update a
peer is sent (its step-2 and every update after, `outbound.go`) and answers
the update to send instead, so Leafen sends each reader a page's mentions as
that reader may read them, with `crdt.RewriteTextRunsV1` (`crdt/text_runs.go`),
which rewrites the strings an update carries into a text, told their root
and formatting as the document has them where they stand — also of a string
the room deleted before the update went out, or doesn't hold yet —, every
length kept; `crdt.TextRunsV1` tells the same of an update only read, and
`crdt.UpdateStandsAloneV1` (`crdt/update_alone.go`) whether an update builds
on nothing outside it, as a whole document's does, so its own bytes tell all
of it. And `Server.SendServerFrame`, which sends
a room's peers a frame of the application's own tag (`ServerFrameTagMin` and
above) in turn with the room's other frames: only the server sends those, as
a peer's frames of such tags are never carried on, where any peer may
broadcast a Stateless message to the others. And `Server.SendStatelessTo`,
which sends a Stateless message to some of a room's peers alone, by the
identity `Authorize` gave each. And `crdt.UpdateRootsV1`
(`crdt/update_roots.go`), which names the root types an update writes into,
read from its own structs or the document's items they follow, so a page's
history names the blocks of an update stored ahead of the text it builds on,
which the document can't integrate yet. And `crdt.UpdateTypesV1`
(`crdt/update_types.go`), which counts the shared types an update makes and
how many of them are XML elements, its structs stepped over as
`UpdateStandsAloneV1` steps over them, so a canvas's room bounds how deep and
large an update can make its document by what the update makes, and words
typed into it are never tried on a copy of the whole document. And `Server.FlushRoom`
(`provider/websocket/flush_room.go`), which has a room's persistence worker
store what the room took and hasn't stored yet through the worker's own
on-demand flush, the room and the worker kept, and returns once it is
stored: Leafen stores a page's typing ahead of a block change its editor
sends after it, one more write per change while the room holds typing.
And `Transaction.ChangedKeys` (`crdt/transaction.go`), which names the keys
of a map a transaction wrote or deleted — Yjs's public
`transaction.changed` — so a page's history, replaying a version's updates
from an `OnAfterTransaction` callback, reads only the blocks each update
changed; upstream's map observer tells the keys too but walks the map's items
for each one's old value. And `Transaction.ChangedRoots`
(`crdt/transaction_changed_roots.go`), which names the root types a
transaction changed, deletions included — the roots of the same
`transaction.changed` — so a page's history, planning a revert, reads again
only the blocks whose text or order each replayed version changed. And
`Sink.Inject`'s awareness frame naming the room's own client
(`provider/websocket/own_awareness.go`): a room's own state set
(`Awareness.SetLocalState`) and injected as the room's encoding of it, which
the room already holds and doesn't apply, is sent to the peers as the room
holds it, where since v1.55.0 upstream sends a room's peers only what the
room applied (Leafen announced the room's own state so before `SetOwnState`).
And `Server.SetOwnState` (`provider/websocket/own_state_resident.go`), which
sets a room's own awareness state and sends it to the room's peers only in a
room resident and loaded at the call, never creating, loading or waiting for
one: Leafen announces a write to the page's open room once the write commits,
while it still holds the page's write order, which a room's load takes too,
and `Inject` creates and loads a room that isn't resident — a room its last
peer left between Leafen's look and the inject was loaded again under that
order and waited for good.
And `Server.Subprotocols`, the WebSocket subprotocols the server agrees to,
since Leafen's screens carry their sign-in in one, out of the address that
logs keep. And `ConnectionConfig.Ended`, which is told as a connection's read
loop ends whether the peer closed it or it dropped, so an app's room keeps the
seat of someone whose connection dropped and not of someone who left.

And what the rooms an app lets people into by a pass need
(`internal/approoms/passed.go`): `ConnectionConfig.ReadOnlySilent`, with which a
read-only peer's Stateless and BroadcastStateless messages are dropped as its
updates are, where upstream carries them on;
`ConnectionConfig.OwnAwareness`, which keeps a peer to the awareness client it
brought itself, where the room takes any peer's word for any client — to move
another's cursor, or to take it away — and to those of an earlier connection of
the same `WriteQueueKey`, as a screen whose connection broke comes back with
the client it had before the server knows the last one is gone
(`provider/websocket/awareness_holders.go`); the pages' rooms
(`internal/app/ygo_authorization.go`) and the messenger's canvases
(`leafen-messenger/messenger/canvas_rooms.go`) are held to it too; an empty answer of
`ConnectionConfig.AwarenessState`, which leaves an entry out with the client's
state as it was; `ConnectionConfig.AwarenessView`
(`provider/websocket/awareness_view.go`), which shows some of a room's peers its
awareness otherwise than the rest, on every way a state goes out, where
`AwarenessState` changes a state for the whole room as it comes in: who a person
is stands by name for the others who use the app and not for a guest beside them,
and the peers of one view are sent one frame, made once for each change; `ConnectionConfig.WriteGateDeletes`, which lets a write that
only deletes through a closed `WriteGate`, so a document that takes no more can
be made smaller; and `Server.MaxPartsBytes` (`provider/websocket/parts.go`), with
which a peer sends one large message in several frames (tag 99), other frames
between them, so that a document of megabytes on a slow line is no silence that
ends the connection. Each is off unless it is set.

How these keep upstream's rules for a room:

- `ApplyStored` (`provider/websocket/apply_stored.go`) is in the room as
  `Apply` is: counted in `inflight`, so the room isn't evicted under the
  change and `CloseRoom` answers `ErrRoomInUse`, which Leafen's server tries
  again (`internal/roomclosing`). A room still loading, which may have read
  the store before the change was in it, takes the change once it has loaded.
  The room doesn't store a commit that holds only what `ApplyStored` brought
  (`onlyStored`, as upstream's `onlyRelayed` for `PersistLocalOnly`); one that
  also let in a peer's write the room had parked, which no store holds, is
  stored.
- `SetOwnState` is in the room as `Inject` is: counted in `inflight`, its
  idle stamp cleared and set again, so the room isn't evicted while its state
  goes out; a room not resident, or still loading, is left alone.
- `FlushRoom` also waits for what `CloseRoom` left a removed room's worker to
  store (upstream's `retiring`, v1.62.1), which a load of the room waits for.
- What a room's persistence refused (`provider/websocket/unsaved.go`,
  2026-12-29) stays with its worker, which tries it again until it is stored, in
  waits that double up to `PersistCoalesceMaxWait`, after an on-demand flush
  that failed and with nobody in the room too; an idle room is swept only once
  it is stored, one of a server that evicts at once goes then. Meanwhile the room takes
  edits: a full batch has each writer's updates made one, and only one still
  too large holds the next back. The first failure is logged, and the store
  that ends them. `UnsavedTag` names a server's frame that tells the peers, and
  who comes meanwhile, that something isn't stored, and that all of it is.
- `SendServerFrame`, `BroadcastStateless` and `SendStatelessTo`
  (`provider/websocket/server_frames.go`) go through the peer's queue, in
  turn and within `PeerWriteQueueBytes`, as upstream's own frames do.
- `OutboundUpdate` rewrites a frame as it is written, after it left the
  queue, so the bytes counted in and out of the queue are the same.
- A peer's step-1 with an empty state vector, a page opening, is answered from
  the encoding every such peer shares (`answerSyncStep1`,
  `EncodeStateAsUpdateV1Shared`); since v1.62.0 that answer is the only copy of
  the state a joining peer is sent.
- Upstream sends a peer its own awareness back since v1.61.0, and a read-only
  one an empty answer. A peer with `AwarenessState` is sent the empty answer
  too (`provider/websocket/rewritten_awareness.go`): a state rewritten to
  nothing would come back to its client as another peer removing it, which the
  client answers with its state at the next clock, without end.
- A peer the write gate dropped a write of is closed from outside its read
  loop, so that close is queued under the peer's write lock
  (`provider/websocket/write_gate.go`).

Leafen uses upstream's own API where it serves (checked against v1.54.0's
public API on 2026-10-23, against v1.57.1's on 2026-11-26 and against
v1.63.0's on 2026-12-19):

- The organization's DLP check of editor writes is upstream's
  `Server.OnPeerUpdate`, refusing with `PeerClose{4451, "dlp"}`; the fork's
  per-connection write check is gone.
- Where a socket may come from is checked by Leafen as it comes in (the
  server's own page, the packaged client's, an app frame's "null"), and the
  servers take upstream's `AllowedOrigins = ["*"]`, which upstream documents
  for sockets that carry their sign-in as an explicit token, as Leafen's do;
  the fork's origin list beside the same-origin check is gone.
- A room its last peer leaves stays for a join, an `Apply` or an `Inject` on
  its way in (v1.62.0); the fork's `room_join.go` is gone. A join whose room
  `CloseRoom` removed meanwhile is closed, where the fork let it into the next
  room: Leafen closes a room to have each person's access asked again, and
  that join was let in before the change.
- Squashed items are dropped, and structs merged at a transaction's end, by
  upstream (v1.57.2, v1.59.0); the fork's `StructStore.indexOf` is gone.
- Whether a transaction changed the store is upstream's count of appended
  structs (v1.60.0), which the kept state encoding asks.
- A peer that reads nothing is bounded by `Server.PeerWriteQueueBytes`
  (v1.62.0), beside the fork's bounds on what a peer sends.

What stays has no upstream counterpart:

- `WriteGate`: `OnPeerUpdate` is one hook for the server whose origin is the
  unexported peer, so it can't tell which connection wrote, and a refusal
  always closes the peer; the gate answers by the connection's own access and
  keeps the peer while a fence holds.
- `ApplyStored`: upstream's `Apply` and `BroadcastUpdate` either store the
  change again through the room's persistence or leave the room's document
  without it.
- Connection metadata and attributed persistence batches: upstream drops the
  connection before coalesced persistence, and the time each update came in.
- `Server.BroadcastStateless`: upstream only receives stateless messages.
- `FlushRoom`: upstream flushes a room's batch on demand only as it evicts
  the room (`CloseRoom`, an idle sweep, the last peer leaving).
- Trying again what was refused, and `UnsavedTag`: upstream tries a batch again
  as the next update comes or the next peer leaves, so what the last peer out
  wrote was in memory alone for as long as nobody came, and a room whose store
  failed held its updates back from every peer once its batch and queue were
  full. No upstream hook tells of a store that failed.
- `OutboundUpdate`: upstream sends every peer of a room the same bytes.
- `StatelessInfo.Identity`: upstream hands the connection's identity to
  `OnPeerUpdate` only.
- The room's own announced state (`withOwnState`): upstream's `Inject`
  sends on only the awareness entries the room applied.
- `SetOwnState`: upstream's `Inject` creates and loads a room that isn't
  resident, and upstream has no call that reaches only a resident one.
- `Name` and the inbound message kinds in the limits' warnings: upstream's
  warning names the room alone.
- `ReadOnlyPresence`, `AwarenessState`, `TextRoots`, `Subprotocols`, and the
  per-peer byte rate and persistence batch count and size bounds: upstream has
  the message rate and the coalescing window and wait only.
- `KeyWriteQueueBytes` and `WriteQueueKey`: upstream's
  `PeerWriteQueueBytes` bounds each connection alone, so one person's many
  connections that read nothing could each pin a full-state frame. The
  frame answering a step-1 for the whole document is one frame a state,
  shared by every peer that asks while one holds it (`wholeStateFrame`),
  where upstream frames each answer anew.
- `OnUpdateDetails`: upstream's `OnCommit` (v1.60.0) numbers a commit but
  doesn't name the roots it changed. `Transaction.ChangedTypes` (v1.61.0)
  gives the changed types without their root's name, which `ChangedRoots`
  names.

Outside `provider/websocket`, `crdt` carries the document options the
server's persistence uses — `WithTextRoots` and `Doc.OnUpdateDetails`
(`crdt/doc.go`), which name the named text roots a transaction changed,
without computing their deltas (walking a text for one cost each update the
text's whole length, and the server reads the text from the update), called
as `OnUpdate` is — only for a transaction that adds or deletes something,
with the same update, right after the `OnUpdate` observers — and
`EncodeStateAsUpdateV1Shared` (`crdt/update.go`), the whole state encoded
once until the document next changes, which the server sends each peer that
joins or resyncs; a transaction that leaves the store as it was (a peer's
sync reply with nothing new) keeps it. The rest are changes of speed, not of
result. Applying updates out of order, the pending queues and inferring
parents in a merge are upstream's own since v1.51.12. A deletion, which
upstream walks through parent links since v1.51.13, notes each deleted item
in the store's kept delete set (`StructStore.noteDeleted`, below).

Encoding an update no longer walks the whole store (Leafen, 2026-10-19: on
a block five people typed in for hours, most of each keystroke): a client's
items newer than a state vector are found by binary search, as upstream does
too since v1.57.0, and the store keeps its delete set, sorted and compact, as
items are deleted or stored deleted, instead of rebuilding it from every item
for each state update, as upstream still does in one pass
(`StructStore.deleteSet`, which `EncodeStateAsUpdateV1`, its shared form,
`EncodeChangesSinceV1` and the V2 state encode read). One keystroke into a block of 100,000 pieces took
2 ms and now 2 µs, as on a block of 100; the encoded updates and states are
the same bytes.

A text's and an array's change delta (`computeDelta`, `YArray`'s walk) look
up the clock each item's writer had before the transaction in a short list
of the writers asked last (`crdt/before_clocks.go`) before the state
vector's map, with the same results: on a block several people typed in for
hours the map lookups were most of each update's delta (Leafen, 2026-10-18).

A committed transaction's update (`OnUpdate`, `OnUpdateDetails`) carries
the items it added and only what it deleted, as Yjs's update event writes the
transaction's own delete set: Leafen's change of 2026-10-20 (on a block with
10,000 deleted pieces one keystroke's update was 29,709 bytes instead of 14)
is upstream's own since v1.57.0. A state update (`EncodeStateAsUpdateV1`)
still carries the whole delete set, as in Yjs. The kept state encoding is
dropped as a transaction commits (`Doc.commitAndUnlock`) unless the
transaction left the store as it was, and as `SetParkedOutOfState` changes
what a state holds. `MarkChanges` and `EncodeChangesSinceV1`
(`crdt/change_mark.go`) encode what a document changed since a moment — the
items after its state vector then and the deletions made since — which is
the merge of its transactions' updates, for a server that edits a loaded
document and stores the change. `Doc.SetClientID` (`crdt/doc.go`), Yjs's
assignable `doc.clientID`, lets such a server write under a page's one client
ID in a document it had loaded only to read (2026-12-21: what search read of a
long page was read a second time by the page's next change).

`RewriteUpdateV1` (`crdt/rewrite.go`, Leafen, 2026-10-21) passes the
string values and map keys of an update's structs through a function, each
struct decoded without integrating and encoded again as `MergeUpdatesV1`
does, so the IDs, clocks and lengths stay: a workspace moved to another
server renames, inside its pages' history, the people paired with accounts
there. It reads and writes a struct at a time, in the update's order, and
`RewriteUpdateV1To` writes the result on as it goes (2026-12-21: a page's
state of 60 MB, its structs decoded together, took a 512 MiB server past its
memory). Since v1.57.2 a
merge no longer works out the type of a struct that follows another in the
same update; `RewriteTextRunsV1`, which tells a string's root, does
(`updateStructs`, `crdt/text_runs.go`).

`RewriteValuesV1` (`crdt/rewrite.go`, Leafen, 2026-12-19) does the same with
each whole value of an update — what a map's entry or an array's place holds
— and gives the update itself back when none changed: a page's blocks, kept as
a map's values, go to each reader as they may read them.

`FormatsV1` (`crdt/rewrite.go`, Leafen, 2026-12-30) tells each format an
update puts in a text, decoded without integrating, one the update deletes
again left out: a server asks before it takes an address a reader's screen
would ask by itself.

What the fork adds is tested through its public API in
`crdt/leafen_fork_api_test.go` and `provider/websocket/leafen_fork_api_test.go`,
beside the fork's own earlier tests (`provider/websocket/persistence_metadata_test.go`,
`provider/websocket/leafen_room_rules_test.go`,
`provider/websocket/leafen_join_gap_test.go`,
`provider/websocket/leafen_unsaved_test.go`, `crdt/leafen_kept_state_test.go`,
`crdt/update_details_test.go` and the others upstream doesn't have). The public CI
runs the module's tests with Node and the Yjs packages of
`testutil/package-lock.json`, so the tests that hold this copy to Yjs run there
instead of skipping (`YGO_REQUIRE_NODE=1`).

Checking an insert's formatting attributes no longer writes a name for each of
them for an error that seldom comes (`checkAttrsUTF8`, `checkTextAttrs`, Leafen,
2026-12-22): of the text of a page's content replaced, that took more than the
insert itself.

`crdt/root_kinds.go` adds `Doc.RootKinds` (Leafen, 2026-12-23): the names of a
document's root types with the kind of each, told from what is in it, for a
document written as JSON by someone who doesn't know what it holds.

`Server.QuietPing` (`provider/websocket/quiet_ping.go`, Leafen, 2026-12-30)
pings a peer sent nothing for 25 seconds, so a proxy that closes connections
quiet for a minute leaves a room's open.

`go.mod` names Leafen's Go release and newer releases of
`github.com/gorilla/websocket`, `golang.org/x/net` and `golang.org/x/sys` than
upstream's, the ones Leafen's own modules build with. Upstream's `mobile/`, a
module of its own that binds Ygo for phones, is left out.

All other copied files remain upstream verification input.

To reconstruct the pinned upstream tree in a temporary directory without
touching this fork, run from `product/`:

```sh
tmp_root="$(mktemp -d)"
trap 'rm -rf "$tmp_root"' EXIT
GOMODCACHE="$tmp_root/mod" go mod download github.com/reearth/ygo@v1.63.0
diff -ru \
  --exclude LEAFEN_UPSTREAM.md --exclude mobile \
  "$tmp_root/mod/github.com/reearth/ygo@v1.63.0" \
  third_party/ygo
```

Review every reported difference. Do not overwrite the fork with that command;
apply a new upstream version and the Leafen delta through the ordinary guarded
issue loop. The shell trap removes only the newly created temporary root when
the comparison shell exits.

The upstream MIT license is retained as `LICENSE`.
