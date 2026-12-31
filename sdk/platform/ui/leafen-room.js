// Part of Leafen's app platform SDK (Apache-2.0, sdk/platform/LICENSE in
// Leafen's source): `leafen app init` writes this file into a new app's ui/,
// beside leafen.js, which reads it as the screen of an app with rooms opens, or
// as it first joins one. How a screen keeps a connection to a room. It asks the page around
// the screen for a room's ticket by leafen.js's ticketTo, which it is given:
// an app goes by leafen.js's joinRoom, which says what a room does.

// What a room's server speaks: y-websocket's stateless messages (type 5), a
// length and a text; and its ping (9), which it answers (10).
const encoder = new TextEncoder(), decoder = new TextDecoder();
const refusedWith = ({ error, message }) => Object.assign(new Error(message), { code: error });
const varUint = (value) => { const bytes = []; while (value > 127) { bytes.push((value & 127) | 128); value >>>= 7; } bytes.push(value); return bytes; };
const frame = (text) => { const bytes = encoder.encode(text); return new Uint8Array([...varUint(5), ...varUint(bytes.length), ...bytes]); };
function textOf(data) {
  const bytes = new Uint8Array(data);
  if (bytes[0] !== 5) return undefined;
  let index = 1, length = 0, shift = 0;
  for (;;) {
    // A frame cut short, or a length past 4 bytes, is no message.
    if (index >= bytes.length || shift > 21) return undefined;
    const byte = bytes[index++];
    length |= (byte & 127) << shift;
    if (byte < 128) break;
    shift += 7;
  }
  return decoder.decode(bytes.slice(index, index + length));
}

// What a try at coming back meets that may pass; anything else is over: the
// room closed, the guest's visit ended, the app stopped or taken back. A
// room's own, and what the action that asks for a pass may meet as its server
// starts again: the app or the whole server busy, near its memory's limit or
// asked too often, and a run that was cut off.
const passes = new Set(["room_failed", "room_full", "room_limited", "unreachable", "failed",
  "app_busy", "app_failed", "app_too_slow", "app_unread", "busy", "too_many",
  "server_busy", "memory_pressure", "memory_sensor_unavailable", "rate_limited"]);
// How long a screen that is seen goes on trying to come back, and the most
// between two tries: seen, and not. All in milliseconds, as the rest are.
const triesFor = 120_000, restMost = 10_000, restUnseen = 60_000;
// How often a connection is looked at, how long a silent one is left before it
// is asked for an answer, and how long that is waited for.
const lookEvery = 5000, silentFor = 20_000, answersIn = 10_000;
// How many of the messages sent while away wait to be sent.
const sentAwayMost = 50;

/** joinRoom as leafen.js says it. */
export async function joinRoom(ticketTo, where) {
  let waiting = [];
  const messages = new Set();
  const room = await connection(ticketTo, where, {
    // The room's server opens by asking each socket what it holds of the
    // room's shared document, and closes a socket that has sent nothing
    // within thirty seconds; so this one, which only listens until it
    // sends, answers at once, as every y-websocket client does: a sync
    // step 2 (types 0 and 1) whose update is empty.
    opened: (send) => send(new Uint8Array([0, 1, 2, 0, 0])),
    heard: (bytes) => {
      const text = textOf(bytes);
      if (text !== undefined) for (const listener of messages) listener(text);
    },
    back: (send) => { for (const text of waiting.splice(0)) send(frame(text)); },
  });
  return {
    name: room.name,
    send: (text) => {
      if (room.send(frame(text))) return true;
      if (!room.over()) waiting = [...waiting, text].slice(-sentAwayMost);
      return false;
    },
    onMessage: (listener) => { messages.add(listener); return () => messages.delete(listener); },
    onAway: room.onAway,
    onBack: room.onBack,
    onClose: room.onClose,
    close: room.close,
  };
}

/**
 * A connection to a room that comes back by itself: what joinRoom, and
 * joinDoc in leafen-doc.js, speak over. ticketTo answers a room's ticket. speaks says what it does as it is
 * made (opened) and is back (back), each given what sends bytes; what it hears
 * (heard); what a ticket is asked with besides (life) and what came with it
 * (given); and whether something large is on its way to it (waits), which is
 * no silence. An app goes by joinRoom and joinDoc.
 */
export async function connection(ticketTo, where, speaks) {
  const heard = { away: new Set(), back: new Set(), close: new Set() };
  const listen = (what) => (listener) => { heard[what].add(listener); return () => heard[what].delete(listener); };
  const tell = (what, said) => { for (const listener of heard[what]) listener(said); };
  // since is when the connection was made, lastHeard when it last said
  // anything, asked when it was asked whether it stands (0 for not), looked
  // when it was last looked at; rest is how long the next try waits, and hurry
  // ends that wait.
  let socket, ticket, since = 0, lastHeard = 0, asked = 0, looked = 0;
  let over = false, away = false, rest = 0, hurry = () => {}, watch = 0, entered;
  // answers are what waits for each ping's answer, in turn, and left what the socket last had still to send.
  let answers = [], left = 0;
  const ping = (answered) => { answers.push(answered); socket.send(new Uint8Array([9])); };

  const enter = async () => {
    const { room: given, unjoined } = await ticketTo(typeof where === "function" ? (entered = await where()) : { room: where }, ticket, speaks.life?.());
    speaks.given?.(given);
    // A socket the room's server doesn't let in — the room filled, or the
    // server runs as many rooms' loops as it may — is refused with the words
    // the page gave with the ticket; a Leafen from before it gave them, which
    // says all its refusals in English, by its English line.
    const unopened = () => refusedWith(unjoined ?? { error: "room_failed", message: "The room couldn't be opened." });
    const next = new WebSocket(given.url), pinged = [];
    next.binaryType = "arraybuffer";
    next.onmessage = (event) => {
      lastHeard = Date.now();
      asked = 0;
      if (!(event.data instanceof ArrayBuffer)) return;
      const bytes = new Uint8Array(event.data);
      if (bytes[0] === 10) pinged.shift()?.();
      else speaks.heard(bytes);
    };
    await new Promise((opened, failed) => {
      const late = setTimeout(() => { next.onclose = next.onmessage = null; next.close(); failed(unopened()); }, 15_000);
      next.onopen = () => { clearTimeout(late); opened(); };
      next.onclose = () => { clearTimeout(late); failed(unopened()); };
    });
    const before = socket;
    socket = next;
    answers = pinged;
    ticket = given.ticket;
    left = 0;
    speaks.opened((bytes) => next.send(bytes));
    since = lastHeard = looked = Date.now();
    asked = 0;
    next.onclose = () => { if (socket === next) dropped(); };
    // One that went silent is let go only now: closed before, it would say its person leaves the room.
    if (before) { before.onclose = before.onmessage = null; before.close(); }
  };

  const stops = () => {
    over = true;
    clearInterval(watch);
    for (const [target, event] of wakes) target.removeEventListener(event, woke);
  };
  const end = (said) => {
    stops();
    socket.onclose = null;
    socket.close();
    tell("close", said);
  };

  // dropped comes back once the connection is gone, unless its screen left.
  const dropped = () => {
    if (over) { tell("close", { code: "closed", message: "" }); return; }
    if (away) return;
    away = true;
    speaks.away?.();
    // One that drops as soon as it is back is tried less and less often, as one that can't come back.
    if (Date.now() - since > 10_000) rest = 0;
    tell("away");
    void comeBack();
  };
  const comeBack = async () => {
    for (let seen = 0; ;) {
      const began = Date.now(), unseen = document.hidden || navigator.onLine === false;
      // The first try goes at once, a moment apart from the others' whose server restarted.
      await new Promise((go) => { hurry = go; setTimeout(go, rest ? rest * (0.5 + Math.random() / 2) : Math.random() * 250); });
      if (over) return;
      try {
        await enter();
        break;
      } catch (why) {
        if (over) return;
        if (!unseen) seen += Date.now() - began;
        if (!passes.has(why.code) || seen > triesFor) { end({ code: why.code ?? "room_failed", message: why.message }); return; }
        rest = Math.min(rest ? rest * 2 : 500, unseen ? restUnseen : restMost);
      }
    }
    // Its screen left as it came back.
    if (over) { socket.onclose = null; socket.close(); return; }
    away = false;
    speaks.back?.((bytes) => socket.send(bytes));
    tell("back");
  };

  // look asks a connection that has been silent whether it still stands: one
  // that dropped as the computer slept, or the network went, often doesn't say.
  const look = () => {
    const now = Date.now(), slept = now - looked > 3 * lookEvery;
    looked = now;
    if (away || over) return;
    // Something large on its way, there or back, is no silence.
    const going = socket.bufferedAmount;
    if (going > 0 && going < left || speaks.waits?.(now - since)) { asked &&= now; lastHeard = now; }
    left = going;
    if (socket.readyState !== WebSocket.OPEN) dropped();
    else if (slept || !asked && now - lastHeard >= silentFor) { asked = now; ping(() => {}); }
    else if (asked && now - asked > answersIn) dropped();
  };
  // Seen again, or the network back: it waits no more, and whether the connection stood is asked now.
  const woke = () => {
    if (document.hidden) return;
    if (away) { rest = 0; hurry(); } else { looked = 0; look(); }
  };
  const wakes = [[document, "visibilitychange"], [window, "pageshow"], [window, "online"]];

  await enter();
  watch = setInterval(look, lookEvery);
  for (const [target, event] of wakes) target.addEventListener(event, woke);
  const stands = () => !away && !over && socket.readyState === WebSocket.OPEN;
  return {
    name: entered?.room ?? where,
    send: (bytes) => { if (!stands()) return false; socket.send(bytes); return true; },
    // What the socket was given and hasn't sent yet, in bytes.
    going: () => socket.bufferedAmount,
    // ping calls answered once the room's server took everything sent before it.
    ping: (answered) => { if (stands()) ping(answered); },
    // again drops the connection to make another, as one that dropped comes back.
    again: () => { if (stands()) { socket.onclose = null; socket.close(); dropped(); } },
    over: () => over,
    onAway: listen("away"),
    onBack: listen("back"),
    onClose: listen("close"),
    close: () => {
      if (over) return;
      if (away) end({ code: "closed", message: "" });
      else { stops(); socket.close(); }
    },
  };
}
