// Part of Leafen's app platform SDK (Apache-2.0, sdk/platform/LICENSE in
// Leafen's source): `leafen app init` writes this file into a new app's ui/,
// beside leafen.js, whose joinDoc reads it the first time it is called.
// How a screen and its room keep one document: what the screen changes goes
// to the room together a few times a second, what the others change comes in
// as it is made, and after a connection that dropped each side is given what
// it lacks. The room's server is spoken to as any Yjs server is: sync (0),
// awareness (1) and pings (9, 10), with frames of its own for how the document
// stands (100), for something this screen sent that a full room left out (101)
// and for a message in parts (99).
import { connection, reopen } from "./leafen.js";

// How often what is done here goes to the room, and who points at what, in milliseconds.
const goesEvery = 60, pointsEvery = 80;
// A message larger than this goes in parts of it, so many bytes on their way at a time.
const partOf = 96 * 1024, goingMost = 256 * 1024;
// How long a document may take to come before its silence means the connection dropped.
const comesWithin = 120_000;

const bytesOf = (...pieces) => {
  const whole = new Uint8Array(pieces.reduce((size, piece) => size + piece.length, 0));
  let at = 0;
  for (const piece of pieces) { whole.set(piece, at); at += piece.length; }
  return whole;
};
const number = (value) => { const bytes = []; while (value > 127) { bytes.push(value % 128 + 128); value = Math.floor(value / 128); } bytes.push(value); return Uint8Array.from(bytes); };
const sized = (bytes) => bytesOf(number(bytes.length), bytes);
// Reads a message from its start: numbers, and bytes after their length.
const reader = (bytes) => {
  let at = 0;
  const number = () => { let value = 0, by = 1; for (;;) { const byte = bytes[at++]; if (byte === undefined) throw new RangeError("cut short"); value += (byte % 128) * by; if (byte < 128) return value; by *= 128; } };
  const piece = () => { const size = number(), from = at; if (from + size > bytes.length) throw new RangeError("cut short"); at += size; return bytes.subarray(from, at); };
  return { number, piece };
};
const encoder = new TextEncoder(), decoder = new TextDecoder();

export async function joinDoc(where, { Y, doc, awareness, renewed } = {}) {
  // What the room brings in is marked so, and isn't sent back.
  const room = { closed: false };
  let live, life, may = "write", says = {};
  // stands is how the room says its document does; done counts what was done
  // here, taken how much of it the room has answered for, and again says some
  // of that isn't in the room: it said so itself, or it took no more by then.
  let stands = { saved: true, takes: true }, done = 0, taken = 0, again = false;
  let waiting = [], going = Promise.resolve(), made = 0, due = 0, synced = false, told = "", joined;
  let failed;
  const first = new Promise((resolve, reject) => { joined = resolve; failed = reject; });
  const listeners = new Set();

  const saved = () => done === taken && stands.saved && !again;
  const how = () => {
    const why = saved() && stands.takes ? "" : stands.why ?? "";
    return { saved: saved(), takes: stands.takes && may === "write", why, message: says[why] ?? "", ...(stands.bytes ? { bytes: stands.bytes, most: stands.most } : {}) };
  };
  const tell = () => {
    const now = how(), text = JSON.stringify(now);
    if (text === told) return;
    told = text;
    for (const listener of listeners) listener(now);
  };

  // send gives the socket a message, a large one in parts and no faster than they go.
  const send = (bytes) => {
    const to = made;
    going = going.then(async () => {
      if (bytes.length <= partOf) { if (to === made) live?.send(bytes); return; }
      for (let at = 0; at < bytes.length; at += partOf) {
        while (to === made && live && live.going() > goingMost) await new Promise((go) => { setTimeout(go, 20); });
        // The connection this one began on is gone: the next gives the room what it lacks.
        if (to !== made || !live) return;
        const piece = bytes.subarray(at, at + partOf);
        live.send(bytesOf([99, at + partOf < bytes.length ? 1 : 0], piece));
      }
    });
    return going;
  };
  const update = (kind, bytes) => send(bytesOf([0, kind], sized(bytes)));
  // took asks whether the room took everything sent up to now.
  const took = () => { const upTo = done, to = made; void going.then(() => { if (to === made) live?.ping(() => { if (to === made) { taken = Math.max(taken, upTo); tell(); } }); }); };

  const flush = () => {
    clearTimeout(due);
    due = 0;
    if (!waiting.length || !synced) return;
    const all = waiting.length > 1 ? Y.mergeUpdates(waiting) : waiting[0];
    waiting = [];
    lastWent = Date.now();
    void update(2, all);
    took();
  };
  let lastWent = 0;
  const changed = (bytes, origin) => {
    if (origin === room || may !== "write") return;
    done++;
    // What only deletes goes in even where the room takes no more.
    if (!stands.takes && bytes[0] !== 0) again = true;
    // While away it waits in the document itself: the room is given what it lacks as it is back.
    if (synced) {
      waiting.push(bytes);
      due ||= setTimeout(flush, Math.max(0, lastWent + goesEvery - Date.now()));
    }
    tell();
  };

  // Who points at what: a number, a turn and a state for each screen (y-protocols' awareness).
  let pointing = 0, lastPointed = 0;
  const point = () => {
    clearTimeout(pointing);
    pointing = 0;
    const id = awareness.clientID, turn = awareness.meta.get(id)?.clock;
    if (turn === undefined || !live) return;
    lastPointed = Date.now();
    live.send(bytesOf([1], sized(bytesOf([1], number(id), number(turn), sized(encoder.encode(JSON.stringify(awareness.getLocalState())))))));
  };
  const pointed = (_, origin) => { if (origin === "local") pointing ||= setTimeout(point, Math.max(0, lastPointed + pointsEvery - Date.now())); };
  const others = (changes) => {
    const added = [], updated = [], removed = [];
    for (const [id, turn, state] of changes) {
      const was = awareness.meta.get(id)?.clock ?? -1, here = awareness.states.has(id);
      if (id === awareness.clientID) {
        // Said to be gone while it is here: it says so again.
        if (state === null && awareness.getLocalState() !== null && turn >= was) { awareness.meta.set(id, { clock: turn, lastUpdated: Date.now() }); awareness.setLocalState(awareness.getLocalState()); }
        continue;
      }
      if (turn < was || turn === was && !(state === null && here)) continue;
      awareness.meta.set(id, { clock: turn, lastUpdated: Date.now() });
      if (state === null) { if (here) { awareness.states.delete(id); removed.push(id); } } else { awareness.states.set(id, state); (here ? updated : added).push(id); }
    }
    if (!added.length && !updated.length && !removed.length) return;
    const change = { added, updated, removed };
    awareness.emit("change", [change, room]);
    awareness.emit("update", [change, room]);
  };
  // Away, no one else is seen, and the turns they were at are forgotten: one who hasn't moved meanwhile is told at the same turn as it is back.
  const alone = () => {
    if (!awareness) return;
    const gone = [...awareness.states.keys()].filter((id) => id !== awareness.clientID);
    others(gone.map((id) => [id, awareness.meta.get(id)?.clock ?? 0, null]));
    for (const id of gone) awareness.meta.delete(id);
  };

  // What the room lacks of the document, all of it that was done here in it.
  const give = (has) => {
    waiting = [];
    if (may !== "write") { void update(1, new Uint8Array([0, 0])); return; }
    const all = Y.encodeStateAsUpdate(doc, has);
    // Told by what the room says it has now, not by what was thought before.
    again = all[0] !== 0 && !stands.takes;
    if (all[0] !== 0) done++;
    void update(1, all);
    // What was deleted goes by itself too: a room that takes no more takes that.
    if (!stands.takes && all[0] !== 0) void update(2, Y.encodeStateAsUpdate(doc, Y.encodeStateVector(doc)));
    synced = true;
    took();
  };

  const speaks = {
    life: () => life,
    given: (answer) => { life = answer.life || undefined; may = answer.may ?? "write"; says = answer.says ?? {}; },
    waits: (since) => !synced && since < comesWithin,
    opened: (to) => {
      made++;
      going = Promise.resolve();
      synced = false;
      to(bytesOf([0, 0], sized(Y.encodeStateVector(doc))));
    },
    away: () => { made++; synced = false; clearTimeout(due); due = 0; waiting = []; alone(); tell(); },
    back: () => { if (awareness && awareness.getLocalState() !== null) awareness.setLocalState(awareness.getLocalState()); },
    heard: (bytes) => {
      try {
        const from = reader(bytes), kind = from.number();
        if (kind === 0) {
          const step = from.number(), piece = from.piece();
          if (step === 0) give(piece);
          else {
            Y.applyUpdate(doc, piece, room);
            if (step === 1) joined();
          }
        } else if (kind === 1 && awareness) {
          const each = reader(from.piece()), changes = [];
          for (let left = each.number(); left > 0; left--) changes.push([each.number(), each.number(), JSON.parse(decoder.decode(each.piece()))]);
          others(changes);
        } else if (kind === 100) {
          const was = stands;
          stands = JSON.parse(decoder.decode(from.piece()));
          // Some of what was done here was left out while the room was full: it is given it all anew.
          if (stands.takes && !was.takes && again) { again = false; taken = Math.min(taken, done - 1); setTimeout(() => live.again(), 0); }
          tell();
        } else if (kind === 101) {
          again = true;
          tell();
        }
      } catch (why) {
        if (!(why instanceof RangeError || why instanceof SyntaxError)) throw why;
      }
    },
  };

  const leave = () => {
    if (room.closed) return;
    room.closed = true;
    doc.off("update", changed);
    awareness?.off("update", pointed);
    removeEventListener("pagehide", flush);
    clearTimeout(due);
    clearTimeout(pointing);
    alone();
  };
  doc.on("update", changed);
  addEventListener("pagehide", flush);
  try {
    live = await connection(where, speaks);
  } catch (why) {
    leave();
    throw why;
  }
  live.onClose((said) => {
    leave();
    failed(Object.assign(new Error(said.message), { code: said.code }));
    if (said.code === "room_renewed") (renewed ?? reopen)();
  });
  if (awareness) {
    awareness.on("update", pointed);
    if (awareness.getLocalState() !== null) awareness.setLocalState(awareness.getLocalState());
  }
  await first;
  return {
    name: live.name,
    may,
    onSaved: (listener) => { listeners.add(listener); listener(how()); return () => listeners.delete(listener); },
    onAway: live.onAway,
    onBack: live.onBack,
    onClose: live.onClose,
    close: () => { flush(); leave(); void going.then(() => live.close()); },
  };
}
