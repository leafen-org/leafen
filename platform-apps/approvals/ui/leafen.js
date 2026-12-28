// Part of Leafen's app platform SDK (Apache-2.0, sdk/platform/LICENSE in
// Leafen's source): `leafen app init` writes this file into a new app's ui/.
// How a screen talks to the page around it (platform-web/src/screen.ts,
// seat.ts): it runs the app's actions, hears where it is drawn and how its
// person reads, and asks for what only the page does. A refusal is an error
// with its code and the sentence the page gave, in the person's language:
// the module has no words of its own.

let next = 1;
const waiting = new Map();
let toldCan = false; // Whether the page around the screen told what its person can do, as Leafen does from 0.10.3 on: it lists the app's open rooms, and keeps what the screen leaves.
const listeners = { context: [], props: [], value: [], answered: [], open: [] };
// A place in the app its person went to is kept till something listens for it (on "open"): the screen may still be reading what it starts from.
let placed = false, unheardPlace;
const heardPlace = (open) => {
  if (listeners.open.length === 0) unheardPlace = open;
  for (const listener of listeners.open) listener({ open });
};
const send = (message) => parent.postMessage(message, "*");
const ask = (message) => new Promise((done) => { const id = next++; waiting.set(id, done); send({ ...message, id }); });

addEventListener("message", (event) => {
  if (event.source !== parent || typeof event.data !== "object" || event.data === null) return;
  const { leafen, id } = event.data;
  // A Leafen from before `can` tells a person's screen from a guest's alone: a person joins any room and makes links.
  if (leafen === "context") {
    toldCan = event.data.can !== undefined;
    event.data.can ??= { rooms: event.data.guest !== true, invite: event.data.guest !== true };
    // The place its page was opened at is the first its person went to.
    if (!placed && typeof event.data.open === "string" && event.data.open) heardPlace(event.data.open);
    placed = true;
  }
  if (leafen === "open") { heardPlace(event.data.open); return; }
  if (leafen === "result") { waiting.get(id)?.(event.data); waiting.delete(id); return; }
  for (const listener of listeners[leafen] ?? []) listener(event.data);
});

/**
 * Where the screen is drawn and how its person reads: { place, language,
 * dateFormat, theme, … }. theme is "light" or "dark", as Leafen is for them, and
 * is told again as they change it (on "context"). can says what they may do with the app's rooms, for the
 * screen to go by: { rooms } — join and open rooms by their names, and list
 * the open ones — and { invite } — make invite links (guestLink). A guest, a
 * person with no account, is told { guest: true }, with the room their invite
 * link is to, or no room where they came by the app's own address. From
 * Leafen 0.10.3 on can has the manifest's parts by their names too —
 * can["network.mail"], can.files … —, each true where this Leafen has it, the
 * administrator opened it and it works now: draw what needs one dimmed where it
 * isn't, and have a press of it call explain. From 1.0.0 on each endpoint has
 * its own, by its key: can["endpoints.tv"], for a public one true while it is
 * open to anyone.
 */
export const context = new Promise((known) => {
  listeners.context.push(known);
  send({ leafen: "hello" });
});

/**
 * The screen's words in its person's language, from the app's ui/locales/: a
 * JSON file a language, named by Leafen's language codes (en.json, ko.json,
 * ja.json, zh-Hans.json, pt-BR.json …), English's the original that stands
 * in for a word, or a whole language, the app lacks. The page around the
 * screen reads them, as the frame reaches nothing itself. Answers
 * say(key, values): the word at key ("title", or "status.waiting" within a
 * table), its {{name}} places filled from values; with a number count among
 * them, the form the language takes for it (key_one, key_few, key_other …,
 * as Intl.PluralRules names them). A key no file has reads as itself.
 * say.language and say.dir are the language the words are in and its
 * direction, which the screen's page takes on (<html lang dir>). Given a
 * language, its words are read rather than the person's.
 */
export function words(language) {
  const key = typeof language === "string" ? language : "";
  if (!wordsRead.has(key)) {
    wordsRead.set(key, ask({ leafen: "words", ...(key ? { language: key } : {}) }).then((result) => {
      const say = sayer(result.ok ? result : {});
      if (typeof document !== "undefined") Object.assign(document.documentElement, { lang: say.language, dir: say.dir });
      return say;
    }));
  }
  return wordsRead.get(key);
}
const wordsRead = new Map();

function sayer({ language = "en", dir = "ltr", words: own = {}, english = {} }) {
  const rules = (code) => { try { return new Intl.PluralRules(code); } catch { return new Intl.PluralRules("en"); } };
  const ownRules = rules(language), englishRules = rules("en");
  const at = (table, key) => key.split(".").reduce((node, part) => (node !== null && typeof node === "object" ? node[part] : undefined), table);
  const find = (table, plural, key, values) => {
    const names = typeof values.count === "number" ? [`${key}_${plural.select(values.count)}`, `${key}_other`, key] : [key];
    for (const name of names) {
      const word = at(table, name);
      if (word !== undefined) return word;
    }
    return undefined;
  };
  const say = (key, values = {}) => {
    const word = find(own, ownRules, key, values) ?? find(english, englishRules, key, values) ?? key;
    return typeof word === "string" ? word.replace(/\{\{\s*([\w.]+)\s*\}\}/gu, (whole, name) => (name in values ? String(values[name]) : whole)) : word;
  };
  return Object.assign(say, { language, dir });
}

/** Runs an action of the app's; a refusal is an error with the app's own words. */
export async function run(action, input = null) {
  const result = await ask({ leafen: "action", action, input });
  if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error });
  return result.output;
}

/** Opens a page of Leafen's the person pressed; without a press nothing happens, and the browser's console says why. */
export const openPage = (id) => send({ leafen: "open", path: `/p/${encodeURIComponent(id)}` });

/** Makes the block as tall as this. */
export const resize = (height) => send({ leafen: "resize", height });

/** Opens the app's own page, from a block or a panel, as the person pressed for it: without a press, as openPage. */
export const openApp = () => send({ leafen: "navigate" });

/**
 * An address the screen shows one of its person's files by (an <img>'s or
 * <video>'s src): the file's bytes, read as the app acting as them — a file
 * in the pages they can read and may download, where they let the app use
 * the pages. { width } reads a JPEG's or PNG's smaller copy, 512, 1024 or
 * 2048 pixels wide, the least that is as wide; { poster: true } a film's
 * still. The same file at the same width is read once while the screen is
 * open; a refusal is an error with Leafen's words and its code. One of the
 * app's own files is given as an action answered it, with its pass ({ file,
 * pass, name }), or by its ID where its person may see it in the drive: its
 * address is one the browser reads as it goes, a long film too, for up to
 * twelve hours. { blob: true } answers the bytes themselves, a Blob.
 */
export function fileURL(of, { width, poster, blob } = {}) {
  const { file: fileId, pass, name } = typeof of === "object" && of !== null ? of : { file: of };
  const wide = typeof width === "number" && width > 0 ? [512, 1024, 2048].find((each) => each >= width) ?? 2048 : undefined;
  const key = `${fileId}@${wide ?? ""}${poster ? "@poster" : ""}${blob ? "@blob" : ""}${pass ? `@${pass}` : ""}`;
  if (!files.has(key)) {
    const read = ask({ leafen: "file", file: fileId, ...(pass ? { pass, name } : {}), width: wide, poster: poster === true, ...(blob ? {} : { address: true }) }).then((result) => {
      if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error, status: result.status });
      if (blob) return result.blob;
      if (!result.url) return URL.createObjectURL(result.blob);
      // Asked for anew before the server stops opening it.
      setTimeout(() => files.delete(key), addressLasts);
      return result.url;
    });
    // A refused read is asked again next time: what the person may read changes.
    read.catch(() => files.delete(key));
    files.set(key, read);
  }
  return files.get(key);
}
const files = new Map();
const addressLasts = 11 * 60 * 60 * 1000;

/**
 * Leaves a value (anything JSON holds) in the person's browser under a name of
 * up to 200 characters, for the screen's next opening: to draw from at once
 * while an action reads how things stand now. Answers whether it is kept.
 * The app's data stays the original: what is left may be gone at any opening,
 * and is with a new version, a log-out and an app stopped, removed or taken
 * back. It is this person's, this app's and the place's — the app's own page
 * has its own, and each workspace's pages theirs —, up to 1,000 values and
 * 5 million characters in all; a guest, or a browser that keeps nothing, has none.
 */
export async function remember(key, value) {
  const text = JSON.stringify(value);
  if (text === undefined) { await forget(key); return false; }
  return (await askKept({ leafen: "remember", key, text }))?.kept === true;
}

/** What the screen left under a name (remember), undefined for nothing. */
export async function recall(key) {
  const text = (await askKept({ leafen: "recall", key }))?.text;
  return text === undefined ? undefined : JSON.parse(text);
}

/** Lets go of what the screen left under a name, or with none of all it left. */
export const forget = async (key) => void (await askKept({ leafen: "forget", key }));

/**
 * On an endpoint's page that keeps things (answered with keeps: true): has the
 * browser keep what the endpoint answers at these addresses of its own — the
 * films a shop's screen shows, a list it plays —, up to 200 and 1 GB in all, for
 * the page to have with the line down. The list is the whole of it: what isn't on
 * it goes, what is here is only asked whether it changed (its ETag). Answers
 * those of the list that are kept, which may take as long as they are large.
 */
export async function keepFiles(addresses) {
  const { kept = [], fresh = [] } = (await askKept({ leafen: "keep-files", addresses })) ?? {};
  for (const [address, url] of keptURLs) {
    if (kept.includes(address) && !fresh.includes(address)) continue;
    keptURLs.delete(address);
    // What shows the one before may still be reading it.
    setTimeout(() => URL.revokeObjectURL(url), 60 * 60 * 1000);
  }
  return kept;
}

/** An address to show one of the kept files by (an <img>'s or <video>'s src), undefined for one that isn't kept. */
export async function keptFile(address) {
  if (keptURLs.has(address)) return keptURLs.get(address);
  const blob = (await askKept({ leafen: "kept-file", address }))?.blob;
  if (blob && !keptURLs.has(address)) keptURLs.set(address, URL.createObjectURL(blob));
  return keptURLs.get(address);
}
const keptURLs = new Map();

// A Leafen from before 0.10.3 keeps nothing, and answers no such ask; nor does
// anything where no page is around: an endpoint's page that isn't kept, or on a Leafen before 1.0.0.
const askKept = async (message) => {
  if (parent === window) return undefined;
  await context;
  return toldCan ? ask(message) : undefined;
};

/**
 * Has the person's browser keep a file, right after they pressed for it: a
 * text (.csv, .tsv, .txt, .md, .json, .ics); or, from Leafen 0.10.3 on, a Blob
 * the screen made, of one of those kinds or a pdf, png, jpg, webp, zip, xlsx,
 * docx or pptx; or one of the app's own files, as an action answered it with
 * its pass ({ file, pass }) or by its ID ({ file }) where its person sees it in
 * the drive. Answers once saving has begun: true for a text, and for the others
 * the name they are saved under — receipt.png is receipt.jpeg where that is what
 * the file is. A browser that asks where to save tells no page what came of it,
 * so the same is answered where they cancel there. { to: "drive" } has them
 * choose a folder of their drive for it instead, and answers once it is there,
 * or false where they closed that window. What isn't kept is refused with its code:
 * save_kind for a kind that runs as it is opened, save_name where the name would
 * have to say what it is, save_not_pressed where they pressed nothing. A Leafen
 * before 0.10.3 says nothing of a text, and true is answered.
 */
export function save(name, content, { to } = {}) {
  const text = typeof content === "string";
  const given = text ? { text: content } : content instanceof Blob ? { blob: content }
    : { file: content?.file, ...(content?.pass ? { pass: content.pass } : {}) };
  const kept = context.then(async () => {
    if (text && !to && !toldCan) { send({ leafen: "save", name, ...given }); return true; }
    const result = await askNew({ leafen: "save", name, ...given, ...(to ? { to } : {}) });
    return result.closed ? false : text ? true : result.name ?? name;
  });
  // Screens from before save answered call it for a text and go on: a no they don't wait for is no error of theirs.
  if (text) kept.catch(() => undefined);
  return kept;
}

/**
 * Asks the person for one of the credentials the manifest declares, in a
 * window Leafen draws outside the screen; the app never sees what they type.
 * Answers whether they gave it. For one more account of theirs, name it after
 * the key: askCredential("mail:work").
 */
export async function askCredential(key) {
  const result = await ask({ leafen: "credential", key });
  return result.ok === true && result.given === true;
}

/**
 * Has the server's administrator write an address into one of the lists the
 * manifest asks for (settings, type "addresses"), in a window Leafen draws
 * outside the screen: its name, where it is, and what the app may do there.
 * Answers the number the app calls it by, null where the window closed without
 * one — anyone else is told there that an administrator writes it. Needs a
 * press of theirs just now, and is an error without (not_pressed); and
 * "minLeafen": "1.0.0".
 */
export async function askAddress(list) {
  return (await askNew({ leafen: "address", key: list })).number ?? null;
}

/**
 * Asks the person for a webhook of another service to send to, for one of the
 * lists the manifest asks for (network.hooks), in a window of Leafen's over
 * the app's screen: a name they give it and its address. Answers { id, name,
 * host } once it is added — the address itself is never told —, null where the
 * window closed without one. The worker sends there by the id (leafen_hook). With
 * { hook: id } the person changes one they added before, whose id stays. It
 * takes a press of theirs just now, and is an error without (not_pressed); and
 * "minLeafen": "1.0.0".
 */
export async function askHook(list, { hook } = {}) {
  return (await askNew({ leafen: "hook", key: list, ...(hook === undefined ? {} : { hook }) })).hook ?? null;
}

/**
 * Connects the person's account at an outside service — one of the logins
 * the manifest declares in network.oauth — on the provider's own page, which
 * opens in place of the app (in a new tab from a page's block); the
 * provider sends them back to the app. A login by the client the app carries
 * may go on in a window of Leafen's instead: then this answers once it is
 * connected, and throws oauth_closed where they closed it. Leafen keeps the
 * token; the app never sees it. For one more account of theirs at the same
 * place, name it after the key: connectAccount("example:work").
 */
export async function connectAccount(key) {
  const result = await ask({ leafen: "oauth", key });
  if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error });
}

/**
 * The app's outside logins and which are connected: [{ key, forApp, connected,
 * since }], and after each login the accounts named in it (key
 * "example:work"). same is the key an account is connected by already, where
 * its person connected one twice.
 */
export async function accounts() {
  const result = await ask({ leafen: "logins" });
  return result.ok ? result.logins : [];
}

/**
 * Disconnects one of the person's accounts by its key ("example" or
 * "example:work"); any others stay. The app's own login goes only as the
 * administrator presses for it.
 */
export async function disconnectAccount(key) {
  const result = await ask({ leafen: "disconnect", key });
  if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error });
}

/**
 * A ticket to one of the app's rooms (the manifest's realtime), as a page
 * plugin's: { serverUrl, roomName, ticket, url } — join with y-websocket at
 * serverUrl, room roomName, params { ticket }.
 */
export async function room(name) {
  return (await ticketTo({ room: name })).room;
}

// A room's ticket as the page answers it, with what the screen says if the
// room's server then doesn't let its socket in, which the page can't see:
// unjoined, { error, message }. again is the ticket a screen came in by
// before its connection dropped.
async function ticketTo({ room: name, pass }, again, life) {
  const result = await ask({ leafen: "room", room: name, ...(pass ? { pass } : {}), ...(again ? { again } : {}), ...(life ? { life } : {}) });
  if (!result.ok) throw refusedWith(result);
  return result;
}
const refusedWith = ({ error, message }) => Object.assign(new Error(message), { code: error });
// Asks for what a Leafen before 0.10.3 hasn't, whose page leaves it unanswered: there it is refused here, as not_here.
async function askNew(message) {
  await context;
  if (!toldCan) throw refusedWith({ error: "not_here", message: "This version of Leafen doesn't have this." });
  const result = await ask(message);
  if (!result.ok) throw refusedWith(result);
  return result;
}

/**
 * The app's open rooms that take one more person, or one more guest, the
 * latest opened first: [{ room, left, about }] — a name to join by, how many
 * places are left, and what the app's worker says of it (roomListing in
 * worker/host.go, which lists a room). A Leafen from before 0.10.3 has no
 * list: an error, not_here.
 */
export async function listRooms() {
  return (await askNew({ leafen: "rooms" })).rooms;
}

// What a room's server speaks: y-websocket's stateless messages (type 5), a
// length and a text; and its ping (9), which it answers (10).
const encoder = new TextEncoder(), decoder = new TextDecoder();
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

/**
 * Joins a room, or opens it, for its messages alone — y-websocket's stateless
 * messages. A message sent goes to the app's realtime action, or its room's
 * loop. Answers the room:
 *
 *   send(text)          true once sent; false while away: it waits, the latest 50 of them
 *   onMessage(listener) the texts that come
 *   onAway(listener)    the connection dropped, and it is coming back by itself
 *   onBack(listener)    it is back, as the same person in the same place
 *   onClose(listener)   it is over, for good: { code, message }
 *   close()             leaves
 *
 * A connection drops as a phone goes to another app and back, a computer
 * sleeps, a network changes or the server restarts. The server keeps the
 * place for a minute, and the room comes back by itself: at once, then less
 * and less often, for two minutes while the screen is seen. What was said in
 * the room meanwhile isn't said again: ask for how things stand in onBack.
 *
 * A room only a pass opens ("board:42") is given as a function that runs an
 * action and answers its passRoom: joinRoom(() => run("enter", { board })). It
 * is asked again each time the room comes back.
 */
export async function joinRoom(where) {
  let waiting = [];
  const messages = new Set();
  const room = await connection(where, {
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
 * joinDoc in leafen-doc.js, speak over. speaks says what it does as it is
 * made (opened) and is back (back), each given what sends bytes; what it hears
 * (heard); what a ticket is asked with besides (life) and what came with it
 * (given); and whether something large is on its way to it (waits), which is
 * no silence. An app goes by joinRoom and joinDoc.
 */
export async function connection(where, speaks) {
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

/**
 * A link that lets someone with no account into one of the app's rooms for a
 * while (the manifest's guests; 5–1440 minutes, 60 if not given), once the
 * administrator lets the app take guests: { id, url, room, expires }. A guest
 * opens the app's screen told { guest: true, room } and reaches that room
 * alone — or, in an app open to anyone with its address, its other rooms too
 * (context's can). There a guest makes links as well, to a room they are in,
 * which end with their visit. Refused with not_set as link is.
 */
export async function guestLink(room, minutes) {
  const result = await ask({ leafen: "guestLink", room, minutes });
  if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error });
  return result.link;
}

/**
 * Takes a guest to Leafen's login screen, right after they pressed for it, and
 * back to the app once they are logged in. An app open to anyone with its
 * address shows its guests a button for this: someone with an account who is
 * logged out comes as a guest too, and finds nothing of theirs there until
 * they log in. What was done as a guest isn't moved to their account.
 * Refused with not_pressed where they pressed nothing.
 */
export const logIn = () => askNew({ leafen: "logIn" }).then(() => undefined);

/**
 * A property editor's new value for its cell (the context's place is
 * "propertyEditor"), which the page writes as its person; a value the page
 * refuses is an error with its words.
 */
export async function setValue(value) {
  const result = await ask({ leafen: "setValue", value });
  if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error });
}

/**
 * Keeps a block's settings in the page (a JSON object of at most 8 KB), for
 * everyone who sees it; a refusal is an error with the page's words.
 */
export async function setProps(props) {
  const result = await ask({ leafen: "blockProps", props });
  if (!result.ok) throw Object.assign(new Error(result.message), { code: result.error });
}

/** Says a property editor is done: the page closes its box. */
export const closeEditor = () => send({ leafen: "closeEditor" });

/**
 * Asks its person to choose people of this server, up to most (one where it
 * isn't given), right after they pressed for it: [{ id, name }], or null where
 * they closed it. Whom they find is Leafen's to say, as in the drive; who may
 * not use the app can't be chosen. Refused with not_pressed where they pressed nothing.
 */
export async function pickPeople({ most } = {}) {
  return (await askNew({ leafen: "pickPeople", ...(most ? { most } : {}) })).people ?? null;
}

/**
 * Goes to a place in the app, in the app's own words (up to 200 bytes, "" for
 * its first screen): its address then says it, for the back button and to hand
 * on, and on("open") hears it — as it does where someone opens the app by such
 * an address, or presses one of its notices. Draw the place there, and there
 * alone. A step taken as the person presses is one the back button comes back
 * from; one taken without takes the place of the last. In one of Leafen's pages
 * it opens the app's own page at the place, and is refused with not_pressed where
 * nobody pressed.
 */
export async function go(open) {
  if (typeof open !== "string" || encoder.encode(open).length > 200) throw refusedWith({ error: "size", message: "A place in the app is a text of up to 200 bytes." });
  await context;
  // A Leafen from before 0.10.3 has no address for it: the screen goes there all the same.
  if (toldCan) await askNew({ leafen: "go", open });
  else heardPlace(open);
}

/**
 * The address that opens the app at a place in it, to copy or hand on: only
 * people who may use the app come in by it. Refused with not_set where the
 * server opens on its own computer alone, and a link would open nothing for
 * anyone else; the error's words say so.
 */
export const link = async (open) => (await askNew({ leafen: "link", open })).url;

/**
 * Has Leafen say why a part of the manifest ("network.mail") doesn't work
 * here now, in a window of its own with what its person can do of it. The
 * app hears only that it was closed. Refused with not_pressed where they pressed nothing.
 */
export const explain = async (part) => void (await askNew({ leafen: "explain", part }));

/**
 * What reads something again, for many calls at once: calls that come close
 * together, as a room tells of one change after another, become one read, a
 * moment apart from the other screens' that heard the same, and a screen no one
 * sees reads once it is seen again. Send what changed itself where you can, and
 * read again only for the rest.
 */
export function refresh(read, { within = 1000 } = {}) {
  let waits = false, reads = false, again = false;
  const begin = () => {
    waits = true;
    setTimeout(async () => {
      if (document.hidden) await new Promise((seen) => { document.addEventListener("visibilitychange", seen, { once: true }); });
      waits = false;
      reads = true;
      try { await read(); } finally {
        reads = false;
        if (again) { again = false; begin(); }
      }
    }, Math.random() * within);
  };
  return () => { if (reads) again = true; else if (!waits) begin(); };
}

/**
 * Joins the shared document of a room that is kept (the manifest's
 * realtime.keep), by a function that runs an action and answers its passRoom:
 * joinDoc(() => run("enter", { board }), { Y, doc, awareness }). Y is the Yjs
 * module the screen has, doc a Y.Doc and awareness, where the screen shows who
 * points at what, y-protocols' Awareness of it. It answers once doc has what
 * the room has: what joinRoom does but send and onMessage, and
 *
 *   may                "write", or "read" for one whose changes the room doesn't take
 *   onSaved(listener)  { saved, takes, why, message }: whether everything done
 *                      here is saved on the server, now and as it changes; and
 *                      where the room takes no more, why, with a sentence to
 *                      show. Near the most a document holds, 10 MB, bytes and
 *                      most say how much it has of how much
 *
 * What is done while away goes in as it comes back. Where the document was
 * taken back to an earlier copy meanwhile, or let go of, the screen opens
 * anew: what it had isn't brought back. renewed, a function, is called instead.
 * It is in ui/leafen-doc.js, beside this file.
 */
export const joinDoc = async (where, given) => { await context; if (!toldCan) throw refusedWith({ error: "not_here", message: "This version of Leafen doesn't have this." }); return (await import("./leafen-doc.js")).joinDoc(where, given); };

/** Opens the screen anew, as the browser's reload does its page. */
export const reopen = () => send({ leafen: "reopen" });

/**
 * Takes files into the app's own (the manifest's files): with nothing given,
 * its person chooses them in a window of Leafen's, right after they pressed for
 * it — from their device or their drive, up to most of them, one where it isn't
 * given —, or the one file the screen has already, dropped on it or just taken:
 * [{ file, pass, name, type, size }], null where they closed the window, and
 * one for one given. Refused with not_pressed where they pressed nothing. file
 * is its ID in the app's place in the drive, where it waits for an action of the
 * same person's to put it in a folder (addParents); one no action took goes in a
 * day.
 */
export async function upload(what = {}) {
  if (what instanceof Blob) return (await askNew({ leafen: "upload", blob: what, name: what.name ?? "" })).files[0];
  return (await askNew({ leafen: "upload", ...(what.most ? { most: what.most } : {}) })).files ?? null;
}

/** Opens an outside address in a new tab, right after its person pressed for it: one the manifest's network.outside lets it. */
export const openOutside = (url) => askNew({ leafen: "openOutside", url }).then(() => undefined);

/**
 * Prints a page of the app's making, right after its person pressed for it:
 * HTML with its styles, and pictures and fonts at data: addresses. It runs no
 * script and loads nothing. title names the PDF where they save it as one.
 */
export const printOut = (html, { title } = {}) => askNew({ leafen: "printOut", html, ...(title ? { title } : {}) }).then(() => undefined);

/**
 * Puts a text on the clipboard as the person pressed for it, for an app with "device": ["clipboard-write"], on a page
 * opened over plain http too, where a browser gives an app's screen no clipboard. Answers true once it is there, and
 * false where the browser let nothing be put there and Leafen showed the text in a window of its own, to copy by hand:
 * say "Copied" on true alone. Refused with its code: not_pressed, not_declared, not_approved. A Leafen before
 * 1.0.0 copies only where the browser lets the screen do it, and else refuses with not_here.
 */
export async function copyText(text) {
  const { can } = await context, may = Boolean(navigator.clipboard) && (!toldCan || can["device.clipboard-write"] === true);
  const own = () => navigator.clipboard.writeText(text).then(() => true);
  // In the press itself where the browser can: Safari lets nothing be copied a moment after it. What the page refuses goes to it.
  const taken = typeof text === "string" && text !== "" && text.length <= 1048576;
  if (may && taken && navigator.userActivation?.isActive) {
    const there = await own().catch(() => false);
    if (there) return true;
  }
  const typedIn = document.activeElement;
  return askNew({ leafen: "copy", text }).then((result) => {
    // The page copied from a field of its own: whoever types here goes on where they were.
    if (document.activeElement === document.body) typedIn?.focus({ preventScroll: true });
    return result.copied;
  }, (refused) => {
    if (refused.code === "not_here" && may && !navigator.userActivation) return own().catch(() => { throw refused; });
    throw refused;
  });
}

/** A new random ID (a version 4 UUID), on a page opened over plain http too, where a browser has no crypto.randomUUID. */
export function newId() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64;
  bytes[8] = (bytes[8] & 63) | 128;
  return Array.from(bytes, (byte, at) => ([4, 6, 8, 10].includes(at) ? "-" : "") + byte.toString(16).padStart(2, "0")).join("");
}

/**
 * Whether a key is the input method's, as Korean, Japanese or Chinese is typed: the Enter that ends a syllable or
 * chooses a word is, and sends nothing yet. Ask it first of each keydown that sends, closes or moves by a key.
 */
export function composing(event) {
  const { isComposing, keyCode } = event.nativeEvent ?? event;
  // 229 is a key the input method took: Safari ends what is composed before the key that ended it comes.
  return isComposing === true || keyCode === 229;
}

/**
 * The bytes of a file in the app's ui/ by its name there ("compute/engine.wasm"),
 * an ArrayBuffer, for what the screen computes itself (the manifest's device "compute").
 */
export const asset = async (name) => (await askNew({ leafen: "asset", name })).bytes;

/**
 * Hears the place change: { context }, the block's settings { props }, a
 * property editor's cell { value }, or where in the app its person went
 * { open } ("open"), with the place its page was opened at first.
 */
export const on = (what, listener) => {
  listeners[what].push(listener);
  if (what !== "open" || unheardPlace === undefined) return;
  const open = unheardPlace;
  unheardPlace = undefined;
  queueMicrotask(() => listener({ open }));
};
