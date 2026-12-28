// The sign-ins the Leafen app's tabs have at a server's address. A tab shows
// the server's own pages there, signed in by a code the app makes, so that
// sign-in is another one on the server than the app's, kept where a browser
// keeps one (authSessionStore.ts, signInsOnDisk.ts): the app signing an
// account out ends its own alone, and can't see who is signed in there.
//
// The app runs this script in a page of that address's with nothing else in
// it (desktop/window_tab_signs_out.go signInsAt), whatever version the server
// is, and says which accounts' sign-ins end: some (`ends`), or all but some
// (`keeps`). It ends each on the server, then takes it out of the storage and
// off the disk, the others' staying — those the storage holds first, before
// the disk is read, which it waits for a while only, as for the caches: one
// that doesn't answer has the app ask again later, the server's end done already —
// and answers who is signed in there still,
// the one used now first — by their ids alone, never with a token. What an
// account wrote that the server doesn't have yet stays for it, as after a
// sign-in the server ended (keptByServices.ts): it is counted before the
// person logs out (`counts`), and goes only as they let go of it (`forgets`).
// What the installed apps' screens left for an account goes with its sign-in.
// With nobody named to end or to keep it ends nobody's: an empty list is one
// that couldn't be read.
import { APP_DATA } from "./appDataKept";
import { OTHER_SESSIONS_KEY, SESSION_KEY } from "./authSessionStore";
import { keptFirstNames } from "./keptFirst";
import { kept as keptByServices, OWNER } from "./keptByServices";
import { SIGN_INS_ENDED, SIGN_INS_ENDED_KEPT } from "./signInsOnDisk";
import { DATABASE, STORE, writtenNames } from "./writtenHere";
import { TAB_REST_MARK } from "./tabRest";

const HELD = `(is) => async (asked) => {
  if (window.top !== window || location.origin !== asked.origin) return;
  const read = (text) => { try { return JSON.parse(text ?? "null"); } catch { return null; } };
  const list = (text) => [read(text)].flat().filter((one) => typeof one?.user?.id === "string");
  const goes = ({ user }) => asked.ends ? asked.ends.includes(user.id) : Boolean(asked.keeps?.length) && !asked.keeps.includes(user.id);
  const idOf = ({ sessionId, token }) => {
    if (sessionId) return sessionId;
    try { return JSON.parse(atob(token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/"))).sessionId ?? ""; } catch { return ""; }
  };
  const answer = (said) => {
    const root = document.documentElement;
    if (root) root.setAttribute(is.mark, JSON.stringify({ ask: asked.ask, ...said })); else setTimeout(answer, 10, said);
  };
  try {
    // Asked at once, the disk is waited for a while only: one that answers no opening keeps neither the server's end
    // of a sign-in nor the answer waiting, and what it keeps is gone to on the app's next try.
    const opening = new Promise((done) => {
      const opened = indexedDB.open(is.database, 1);
      opened.onupgradeneeded = () => opened.result.createObjectStore(is.store);
      opened.onsuccess = () => done(opened.result);
      opened.onerror = () => done(null);
    });
    const unanswered = {}, until = Date.now() + is.waits;
    const soon = (work) => Promise.race([work, new Promise((done) => setTimeout(done, Math.max(0, until - Date.now()), unanswered))]);
    const answered = () => soon(opening);
    const onDisk = (disk, change) => new Promise((done, failed) => {
      if (!disk) return done({});
      const work = disk.transaction(is.store, change ? "readwrite" : "readonly"), kept = work.objectStore(is.store), reading = kept.get(is.kept);
      reading.onsuccess = () => {
        if (!change) return;
        const next = change(reading.result ?? {});
        if (Object.keys(next).length) kept.put(next, is.kept); else kept.delete(is.kept);
      };
      work.oncomplete = () => done(reading.result ?? {});
      work.onerror = work.onabort = () => failed(work.error);
    });
    // What an account wrote or changed here that the server doesn't have: by its entries, and by the files changed offline.
    const written = (disk, whose, gone) => new Promise((done, failed) => {
      if (!disk) return done(0);
      let found = 0;
      const work = disk.transaction(is.store, gone ? "readwrite" : "readonly"), all = work.objectStore(is.store);
      for (const name of is.written) {
        const reading = all.get(name + ":" + whose);
        reading.onsuccess = () => { found += Object.keys(reading.result ?? {}).length; if (gone) all.delete(name + ":" + whose); };
        // Some are kept a key for each entry (writtenHere.ts byEntry).
        const each = IDBKeyRange.bound(name + ":" + whose + ":", name + ":" + whose + ";", false, true), keys = all.getAllKeys(each);
        keys.onsuccess = () => { found += keys.result.length; if (gone) all.delete(each); };
      }
      work.oncomplete = () => done(found);
      work.onerror = work.onabort = () => failed(work.error);
    });
    const changed = async (whose, gone) => {
      let found = 0;
      for (const { holds, list, changes, answers, tools, workers } of typeof caches === "undefined" ? [] : is.services) {
        if (!await caches.has(holds)) continue;
        const cache = await caches.open(holds);
        for (const key of await cache.keys()) {
          if (!new URL(key.url).pathname.startsWith(changes) || (await cache.match(key))?.headers.get(is.owner) !== whose) continue;
          found += 1;
          if (gone) await cache.delete(key);
        }
        if (!gone) continue;
        // The files are whose list it is; another account's changes beside them stay (keptByServices.ts forgetKeptByServices).
        if ((await (await cache.match(list))?.json().catch(() => null))?.owner === whose) {
          await cache.delete(list);
          for (const worker of await navigator.serviceWorker?.getRegistrations() ?? []) {
            if (workers.includes(new URL(worker.scope).pathname)) await worker.unregister();
          }
          await Promise.all([...answers, ...tools].map((name) => caches.delete(name)));
          for (const key of await cache.keys()) if (!new URL(key.url).pathname.startsWith(changes)) await cache.delete(key);
        }
        if (!(await cache.keys()).length) await caches.delete(holds);
      }
      return found;
    };
    const before = (whose) => Object.keys(localStorage).filter((key) => key === "leafen-messenger-offline-drafts:" + whose || key.startsWith("leafen:office:entered:" + whose + ":"));
    if (asked.counts) {
      const disk = await answered();
      // What the disk or the caches keep unread is unknown, never none.
      const offline = disk === unanswered ? unanswered : await soon(changed(asked.counts));
      if (offline === unanswered) return answer({ may: false, held: [] });
      return answer({ may: true, held: [], unsent: await written(disk, asked.counts) + offline + before(asked.counts).length });
    }
    // Each sign-in of those that go ends on the server, the storage's first, then the disk's the storage lost; each
    // ended is named where the next page reads it (signInsOnDisk.ts), so that a copy the disk keeps isn't taken back
    // — till the disk let go of them, as the names were before.
    const ended = new Set(), namedBefore = localStorage.getItem(is.ended);
    const end = async (texts) => {
      const held = new Map();
      for (const text of texts) for (const one of list(text)) if (goes(one) && one.token && idOf(one) && !ended.has(one.token)) held.set(one.token, idOf(one));
      const done = await Promise.all([...held].map(([token, id]) => fetch("/api/leafen/v1/account/sessions/" + encodeURIComponent(id), {
        method: "DELETE", headers: { Authorization: "Bearer " + token },
      }).then(({ ok, status }) => ok || status === 401 || status === 404)));
      if (!done.every(Boolean)) return false;
      const names = [...held.values()], were = [read(localStorage.getItem(is.ended))].flat().filter((one) => typeof one === "string");
      if (names.length) localStorage.setItem(is.ended, JSON.stringify([...were.filter((one) => !names.includes(one)), ...names].slice(-is.endedKept)));
      for (const token of held.keys()) ended.add(token);
      return true;
    };
    if (!await end([localStorage.getItem(is.session), localStorage.getItem(is.others)])) return answer({ may: false, held: [] });
    const without = (session, others) => {
      const beside = list(others).filter((one) => !goes(one)), first = list(session)[0];
      const active = first && !goes(first) ? session : beside.length ? JSON.stringify(beside.pop()) : null;
      return { ...(active ? { session: active } : {}), ...(beside.length ? { others: JSON.stringify(beside) } : {}) };
    };
    const now = without(localStorage.getItem(is.session), localStorage.getItem(is.others));
    for (const [name, value] of [[is.session, now.session], [is.others, now.others]]) {
      if (value) localStorage.setItem(name, value); else localStorage.removeItem(name);
    }
    let unread = false;
    if (asked.forgets) {
      unread = await soon(changed(asked.forgets, true)) === unanswered;
      for (const key of [...before(asked.forgets), ...is.first.map((name) => name.replace("{user}", encodeURIComponent(asked.forgets)))]) localStorage.removeItem(key);
    }
    const disk = await answered();
    if (disk === unanswered) return answer({ may: false, held: [] });
    const was = await onDisk(disk);
    if (!await end([was.session, was.others])) return answer({ may: false, held: [] });
    if (asked.forgets) await written(disk, asked.forgets, true);
    const left = without(was.session, was.others);
    await onDisk(disk, ({ session, others, ...rest }) => ({ ...rest, ...without(session, others) }));
    if (namedBefore === null) localStorage.removeItem(is.ended); else localStorage.setItem(is.ended, namedBefore);
    const stay = [now.session, now.others, left.session, left.others].flatMap(list).map(({ user }) => user.id);
    // What the screens of the installed apps left here goes with its person's sign-in (appDataKept.ts); none was, no database.
    await Promise.race([new Promise((done) => setTimeout(done, is.waits)), new Promise((done) => {
      const opened = indexedDB.open(is.apps.database, 1);
      opened.onupgradeneeded = () => opened.transaction.abort();
      opened.onerror = done;
      opened.onsuccess = () => {
        const work = opened.result.transaction([is.apps.places, is.apps.values], "readwrite"), places = work.objectStore(is.apps.places), keys = places.getAllKeys();
        keys.onsuccess = () => {
          for (const key of keys.result) if (!stay.includes(key[0])) { places.delete(key); work.objectStore(is.apps.values).delete(IDBKeyRange.bound(key, [...key, []])); }
        };
        work.oncomplete = work.onabort = () => { opened.result.close(); done(); };
      };
    })]);
    answer(unread ? { may: false, held: [] } : { may: true, held: [...new Set(stay)] });
  } catch {
    answer({ may: false, held: [] });
  }
}`;

// How long the script waits for the disk, as a page does (writtenHere.ts).
const DISK_WAITS_MS = 5_000;

/** The script, a function of what is asked, as the app runs it. */
export function signInsHeldScript(): string {
  const is = { session: SESSION_KEY, others: OTHER_SESSIONS_KEY, database: DATABASE, store: STORE, kept: `leafen-sign-ins:${SESSION_KEY}`, mark: TAB_REST_MARK,
    written: writtenNames, services: keptByServices, owner: OWNER, first: Object.values(keptFirstNames), apps: APP_DATA,
    ended: SIGN_INS_ENDED, endedKept: SIGN_INS_ENDED_KEPT, waits: DISK_WAITS_MS };
  return `(${HELD})(${JSON.stringify(is)})`;
}
