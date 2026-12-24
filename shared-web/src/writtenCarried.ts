// What an account wrote in a tab of the Leafen app's that no server has yet
// (writtenHere.ts), and the files it changed offline (keptByServices.ts), taken
// from a server's earlier address to the one it moved to: a page's storage is
// its address's alone, so words written in a messenger's box as the app was
// closed away from its server were in no tab again once the server had moved.
// The app runs this script in a page of each address with nothing in it, one
// it makes itself and asks nobody for (desktop/window_tab_carries.go): at the
// earlier one it gives what the account keeps there, at the new one it keeps
// that (`keeps`) — an entry there already stands —, and at the earlier one it
// then lets go of the entries kept (`drops`) and gives what is next, till there
// is none: it says how much stays there then, which the new address's pages
// say to the person (`left`, leftAtEarlier.ts). It answers what it did, and
// never whose or what in words: the app hands on what it is given unread.
//
// A value goes as JSON, the bytes in it as base64: an entry of a kind this
// doesn't know stays where it is. A few entries are given at once, or one
// however large, handed over in pieces (`more`) in letters of ASCII alone, so
// that a piece may end anywhere.
import { kept, OWNER, SAVED } from "./keptByServices";
import { LEFT_NOTE } from "./sendsFirstHere";
import { DATABASE, STORE, writtenNames } from "./writtenHere";
import { TAB_REST_MARK } from "./tabRest";

const CARRIED = `(is) => async (asked) => {
  if (window.top !== window || location.origin !== asked.origin) return;
  const answer = (said) => {
    const root = document.documentElement;
    if (root) root.setAttribute(is.mark, JSON.stringify({ ask: asked.ask, ...said })); else setTimeout(answer, 10, said);
  };
  const BYTES = "leafen:bytes";
  const base64 = (bytes) => { let text = ""; for (let at = 0; at < bytes.length; at += 32768) text += String.fromCharCode(...bytes.subarray(at, at + 32768)); return btoa(text); };
  const pack = async (value) => {
    if (value === null || ["string", "boolean"].includes(typeof value) || Number.isFinite(value)) return value;
    if (value instanceof Blob) return { [BYTES]: base64(new Uint8Array(await value.arrayBuffer())), kind: value instanceof File ? "File" : "Blob", type: value.type, name: value.name };
    if (value instanceof ArrayBuffer) return { [BYTES]: base64(new Uint8Array(value)), kind: "ArrayBuffer" };
    if (value instanceof Uint8Array) return { [BYTES]: base64(value), kind: "Uint8Array" };
    if (Array.isArray(value)) return Promise.all(value.map(pack));
    if (typeof value !== "object" || Object.getPrototypeOf(value) !== Object.prototype || BYTES in value) throw new TypeError("a value of another kind");
    const packed = {};
    for (const [name, one] of Object.entries(value)) if (one !== undefined) packed[name] = await pack(one);
    return packed;
  };
  const unpack = (value) => {
    if (value === null || typeof value !== "object") return value;
    if (Array.isArray(value)) return value.map(unpack);
    if (!(BYTES in value)) return Object.fromEntries(Object.entries(value).map(([name, one]) => [name, unpack(one)]));
    const bytes = Uint8Array.from(atob(value[BYTES]), (one) => one.charCodeAt(0));
    if (value.kind === "File") return new File([bytes], value.name ?? "", { type: value.type });
    return value.kind === "Blob" ? new Blob([bytes], { type: value.type }) : value.kind === "ArrayBuffer" ? bytes.buffer : bytes;
  };
  // What the pages here hold between two asks: what was given already, and what is on its way in pieces.
  const held = (window.leafenCarries ??= { given: new Set(), gives: "", keeps: "" });
  const piece = () => {
    const text = held.gives.slice(0, is.piece);
    held.gives = held.gives.slice(is.piece);
    answer({ may: true, kept: text, more: held.gives !== "" });
  };
  try {
    if (asked.more) return piece();
    if (asked.keeps && asked.on) { held.keeps += asked.keeps; return answer({ may: true }); }
    const disk = await new Promise((done, failed) => {
      const opened = indexedDB.open(is.database, 1);
      opened.onupgradeneeded = () => opened.result.createObjectStore(is.store);
      opened.onsuccess = () => done(opened.result);
      opened.onerror = () => failed(opened.error);
    });
    const work = (how, does) => new Promise((done, failed) => {
      const going = disk.transaction(is.store, how, how === "readwrite" ? { durability: "strict" } : {}), said = does(going.objectStore(is.store));
      going.oncomplete = () => done(said);
      going.onerror = going.onabort = () => failed(going.error);
    });
    // An account's writing of a service is one value, an entry in it for each thing, or a key for each (writtenHere.ts).
    const ofWhom = (key) => is.names.some((name) => key === name + ":" + asked.user || key.startsWith(name + ":" + asked.user + ":"));
    const entriesOf = (value) => (value && typeof value === "object" && !Array.isArray(value) ? value : {});
    // A file changed offline is an answer in a cache, at a place of its own under a service's changes, with whose it is and when it was saved (keptByServices.ts).
    const cachesHere = typeof caches !== "undefined";
    const isChange = (cache, place) => is.changes.some((one) => one.holds === cache && place.startsWith(one.under));
    const ownChange = (answer) => answer?.headers.get(is.owner) === asked.user;
    if (asked.keeps) {
      const given = JSON.parse(held.keeps + asked.keeps), names = [];
      held.keeps = "";
      const entries = given.filter((one) => one.cache === undefined).map(({ key, entry, value }) => ({ key, entry, value: unpack(value) })).filter(({ key }) => ofWhom(key));
      names.push(...await work("readwrite", (store) => {
        const kept = [];
        for (const { key, entry, value } of entries) {
          const reading = store.get(key);
          reading.onsuccess = () => {
            const there = reading.result;
            if (entry === null ? there !== undefined : entry in entriesOf(there)) return;
            store.put(entry === null ? value : { ...entriesOf(there), [entry]: value }, key);
            kept.push(JSON.stringify([key, entry]));
          };
        }
        return kept;
      }));
      for (const { cache, place, headers, value, saved } of given) {
        if (cache === undefined || !cachesHere || !isChange(cache, place)) continue;
        const files = await caches.open(cache), change = new Response(unpack(value), { headers });
        // Another's change of the same file stands at its place: this one goes beside it, as it would there.
        const there = await files.match(place), at = there && !ownChange(there) ? place.split("?")[0] + "?of=" + encodeURIComponent(asked.user) : place;
        if (!ownChange(change) || await files.match(at)) continue;
        await files.put(at, change);
        names.push(JSON.stringify([cache, place, saved]));
      }
      return answer({ may: true, names });
    }
    if (asked.left !== undefined) {
      const note = JSON.parse(localStorage.getItem(is.left) || "null");
      if (asked.left) localStorage.setItem(is.left, JSON.stringify({ from: asked.from, users: [asked.user], app: true }));
      else if (note?.app && note.from === asked.from) localStorage.removeItem(is.left);
      return answer({ may: true });
    }
    if (asked.drops) {
      const named = asked.drops.map((name) => JSON.parse(name));
      await work("readwrite", (store) => {
        for (const [key, entry] of named.filter((name) => name.length === 2 && ofWhom(name[0]))) {
          if (entry === null) { store.delete(key); continue; }
          const reading = store.get(key);
          reading.onsuccess = () => {
            const { [entry]: gone, ...rest } = entriesOf(reading.result);
            if (Object.keys(rest).length) store.put(rest, key); else store.delete(key);
          };
        }
      });
      for (const [cache, place, saved] of named.filter((name) => name.length === 3 && cachesHere && isChange(name[0], name[1]))) {
        const files = await caches.open(cache), there = await files.match(place);
        if (ownChange(there) && there.headers.get(is.saved) === saved) await files.delete(place);
      }
    }
    const found = await work("readonly", (store) => {
      const all = [], keys = store.getAllKeys();
      keys.onsuccess = () => {
        for (const key of keys.result.map(String).filter(ofWhom)) {
          const reading = store.get(key), whole = is.names.some((name) => key === name + ":" + asked.user);
          reading.onsuccess = () => {
            if (whole) for (const [entry, value] of Object.entries(entriesOf(reading.result))) all.push({ name: JSON.stringify([key, entry]), key, entry, value });
            else all.push({ name: JSON.stringify([key, null]), key, entry: null, value: reading.result });
          };
        }
      };
      return all;
    });
    for (const { holds, under } of cachesHere ? is.changes : []) {
      if (!await caches.has(holds)) continue;
      const files = await caches.open(holds);
      for (const key of await files.keys()) {
        const { pathname, search } = new URL(key.url), place = pathname + search;
        const change = pathname.startsWith(under) ? await files.match(key) : null;
        if (!ownChange(change)) continue;
        const saved = change.headers.get(is.saved);
        found.push({ name: JSON.stringify([holds, place, saved]), cache: holds, place, saved, headers: [...change.headers], change });
      }
    }
    const gives = [];
    let room = is.most;
    for (const { name, change, ...one } of found) {
      if (held.given.has(name)) continue;
      const value = await pack(change ? await change.blob() : one.value).catch(() => undefined);
      const size = value === undefined ? 0 : JSON.stringify(value).length;
      if (gives.length && size > room) break;
      held.given.add(name);
      if (value === undefined) continue;
      room -= size;
      gives.push({ ...one, value });
    }
    if (!gives.length) return answer({ may: true, kept: "", left: found.length });
    held.gives = JSON.stringify(gives).replace(/[\\u007f-\\uffff]/g, (letter) => "\\\\u" + letter.charCodeAt(0).toString(16).padStart(4, "0"));
    piece();
  } catch {
    answer({ may: false });
  }
}`;

// About how much is given at once, and how much of it in one answer, in characters: the app takes no longer an answer (window_tab_carries.go maxCarried).
const MOST = 12 * 1024 * 1024;
const PIECE = 6 * 1024 * 1024;

/** The script, a function of what is asked, as the app runs it. */
export function writtenCarriedScript(): string {
  return `(${CARRIED})(${JSON.stringify({
    database: DATABASE, store: STORE, names: writtenNames, changes: kept.map(({ holds, changes }) => ({ holds, under: changes })), owner: OWNER, saved: SAVED,
    left: LEFT_NOTE, mark: TAB_REST_MARK, most: MOST, piece: PIECE,
  })})`;
}
