// The page around a page of an app's endpoint that keeps things
// (endpoint_keeps.go): the app's own page is in the frame below, with no
// origin and no storage, and asks this one for what it may keep
// (sdk/platform/ui/leafen.js remember, recall, forget, keepFiles, keptFile):
//
//   page → here: { leafen: "hello" }                        (answered { leafen: "context", place: "endpoint", open, language, theme, can })
//              | { leafen: "remember", id, key, text, unsent? }  (answered { leafen: "result", id, ok, kept })
//              | { leafen: "recall", id, key }              (answered { …, text?, version? })
//              | { leafen: "recall", id, unsent: true }     (answered { …, left? }, a list of { key, text, version })
//              | { leafen: "forget", id, key? }
//              | { leafen: "keep-files", id, addresses }    (answered { …, kept, fresh })
//              | { leafen: "kept-file", id, address }       (answered { …, blob? })
//
// Which endpoint's it is this page says by its own address, never the frame.
// The files are what the endpoint answers anyone at its own addresses.
(() => {
  const told = JSON.parse(document.documentElement.dataset.keeps);
  const folder = (/^\/a\/_platform\/endpoints\/[^/]+\/[^/]+\//.exec(location.pathname) || [])[0];
  if (!folder || window.top !== window) return;
  const MOST = { texts: 1000, characters: 5e6, name: 200, files: 200, address: 2000, bytes: 2 ** 30, allBytes: 2 ** 31, answerMs: 20000, quietMs: 30000 };
  const frame = () => document.getElementById("page");
  const say = (message) => { const at = frame(); if (at && at.contentWindow) at.contentWindow.postMessage(message, "*"); };
  // With no names but its own: an app may call a text "toString", or "__proto__".
  const own = (names) => Object.assign(Object.create(null), names);
  const total = (sizes) => Object.keys(sizes).reduce((sum, name) => sum + sizes[name], 0);
  const bytesOf = (place) => Object.keys(place.files).reduce((sum, address) => sum + place.files[address].size, 0);

  // Whether the endpoint was shut for good, or opened anew, while this page stands: nothing more is kept for it.
  let over = false;
  // Whether it is shut for now: what is here waits, and none of it is handed out till it opens again.
  let aside = false;
  const ends = async () => {
    await letGo(folder);
    if (!navigator.serviceWorker) return;
    for (const one of await navigator.serviceWorker.getRegistrations()) {
      const scope = new URL(one.scope).pathname;
      if (scope === folder || told.short && scope === `/${told.short}`) await one.unregister();
    }
  };
  /** Asks how the endpoint stands, and answers whether it is open as it was; false where nothing was heard, too. */
  const look = async () => {
    const stands = over ? "" : await standing(folder, told.opening);
    if (!stands) return false;
    aside = stands === "aside";
    await putsAside(folder, aside).catch(() => undefined);
    if (aside || stands === told.opening) return !aside;
    over = true;
    // Opened anew, and another page here is of that opening already: what is kept is that one's.
    const now = await within("readonly", (store) => answered(store("places").get(folder))).catch(() => undefined);
    if (!now || now.opening !== stands) await ends();
    return false;
  };

  // The place, emptied of what another opening of the endpoint left, and of the texts another version of the app did, but for those that say no server has them yet.
  const place = within("readwrite", async (store) => {
    const found = await answered(store("places").get(folder));
    const same = found && found.opening === told.opening, now = same ? found : { opening: told.opening, texts: {}, files: {} };
    now.unsent = own(now.unsent);
    if (!same) store("files").delete(allOf(folder));
    if (!same || found.digest !== told.digest) {
      const all = Object.keys(own(now.texts));
      if (!same) store("texts").delete(allOf(folder));
      now.texts = own({});
      for (const name of all) {
        if (name in now.unsent) now.texts[name] = found.texts[name];
        else store("texts").delete([folder, name]);
      }
    }
    store("places").put({ ...now, digest: told.digest, version: told.version, opened: Date.now() }, folder);
    return true;
  }).catch(() => false);
  /** Does something with the place as it is written now, where it still is this opening's; `otherwise` where nothing is kept here. */
  const at = async (mode, otherwise, work) => {
    if (over || aside || !await place) return otherwise;
    return within(mode, async (store) => {
      const now = await answered(store("places").get(folder));
      if (!now || now.opening !== told.opening || now.digest !== told.digest && mode === "readwrite") return otherwise;
      return work(now, store);
    }).catch(() => otherwise);
  };

  const isKey = (key) => typeof key === "string" && key.length > 0 && key.length <= MOST.name;
  const remember = ({ key, text, unsent }) => {
    if (!isKey(key) || typeof text !== "string") return false;
    return at("readwrite", false, (now, store) => {
      const texts = own(now.texts), marked = own(now.unsent);
      texts[key] = key.length + text.length;
      delete marked[key];
      if (unsent === true) marked[key] = told.version;
      if (total(texts) > MOST.characters || Object.keys(texts).length > MOST.texts) return false;
      store("texts").put(text, [folder, key]);
      store("places").put({ ...now, texts, unsent: marked }, folder);
      return true;
    });
  };
  const left = async (now, store, key) => ({ text: await answered(store("texts").get([folder, key])), version: own(now.unsent)[key] || now.version });
  const recall = ({ key, unsent }) => {
    if (unsent === true) return at("readonly", {}, async (now, store) => ({ left: await Promise.all(Object.keys(now.unsent || {}).map(async (name) => ({ key: name, ...await left(now, store, name) }))) }));
    return isKey(key) ? at("readonly", {}, (now, store) => (key in own(now.texts) ? left(now, store, key) : {})) : {};
  };
  const forget = ({ key }) => at("readwrite", undefined, (now, store) => {
    const texts = own(key === undefined ? {} : now.texts), marked = own(key === undefined ? {} : now.unsent);
    delete texts[key];
    delete marked[key];
    store("texts").delete(key === undefined ? allOf(folder) : [folder, String(key)]);
    store("places").put({ ...now, texts, unsent: marked }, folder);
  });

  /** An address of the endpoint's, as the page would ask for it; "" for one that isn't. */
  const ownAddress = (address) => {
    if (typeof address !== "string" || address.length > MOST.address) return "";
    try {
      const { origin, pathname, search } = new URL(address, location.href);
      return origin === location.origin && pathname.startsWith(folder) ? pathname + search : "";
    } catch (unreadable) {
      return "";
    }
  };
  // Never past half of what the browser would still take: Leafen's own pages keep what they write here too.
  const hasRoom = async (size) => {
    if (!navigator.storage || !navigator.storage.estimate) return true;
    const { quota = 0, usage = 0 } = await navigator.storage.estimate();
    return size <= (quota - usage) / 2;
  };
  const drop = (address) => at("readwrite", undefined, (now, store) => {
    const files = { ...now.files };
    delete files[address];
    store("files").delete([folder, address]);
    store("places").put({ ...now, files }, folder);
  });
  /** Keeps a file, letting go of those of the endpoints opened longest ago where all of them hold too much. */
  const put = (address, blob, tag) => at("readwrite", false, async (now, store) => {
    const files = { ...now.files, [address]: { size: blob.size, tag } };
    if (bytesOf({ files }) > MOST.bytes) return false;
    const names = await answered(store("places").getAllKeys()), places = await answered(store("places").getAll());
    const others = names.map((name, index) => ({ name, held: places[index] })).filter(({ name }) => name !== folder).sort((one, other) => other.held.opened - one.held.opened);
    let held = bytesOf({ files }) + others.reduce((sum, { held: other }) => sum + bytesOf(other), 0);
    while (held > MOST.allBytes && others.length) {
      const oldest = others.pop();
      held -= bytesOf(oldest.held);
      store("files").delete(allOf(oldest.name));
      store("places").put({ ...oldest.held, files: {} }, oldest.name);
    }
    store("files").put(blob, [folder, address]);
    store("places").put({ ...now, files }, folder);
    return true;
  });
  /** Reads what the endpoint answers at an address, given up where nothing of it comes for a while: { answer, blob }, or null. */
  const hears = async (address, tag) => {
    const stop = new AbortController();
    let quiet;
    const waits = (ms) => { clearTimeout(quiet); quiet = setTimeout(() => stop.abort(), ms); };
    try {
      waits(MOST.answerMs);
      const answer = await fetch(address, { headers: tag ? { "If-None-Match": tag } : {}, credentials: "omit", cache: "no-store", redirect: "error", signal: stop.signal });
      if (!answer.ok) return { answer };
      const size = Number(answer.headers.get("Content-Length") || 0);
      if (size > MOST.bytes || !await hasRoom(size)) { stop.abort(); return { answer }; }
      const parts = [], reading = answer.body.getReader();
      let pieces = [], held = 0;
      // Large files are gathered in blobs as they come, which a browser holds on its disk.
      const gather = () => { parts.push(new Blob(pieces)); pieces = []; held = 0; };
      for (;;) {
        waits(MOST.quietMs);
        const { done, value } = await reading.read();
        if (done) break;
        pieces.push(value);
        held += value.byteLength;
        if (held > 2 ** 24) gather();
      }
      gather();
      return { answer, blob: new Blob(parts, { type: answer.headers.get("Content-Type") || "" }) };
    } catch (unheard) {
      return null;
    } finally {
      clearTimeout(quiet);
    }
  };
  /** Has a file of the list here as the endpoint answers it now: "fresh" where it came anew, "" where it is as it was, "failed" where the endpoint can't say, "unheard" where nothing does. */
  const read = async (address, held) => {
    for (let tries = 0; !over; tries += 1) {
      const heard = await hears(address, held && held.tag);
      if (!heard) return "unheard";
      const { answer, blob } = heard;
      if (blob) return await hasRoom(blob.size) && await put(address, blob, answer.headers.get("ETag") || "") ? "fresh" : "";
      if (answer.status === 304 || answer.ok) return "";
      // Too many at once, or the server in front of Leafen has none behind it.
      if (answer.status !== 429 && answer.status < 500) {
        // An endpoint that is shut answers so for each of them: they aren't gone.
        if (answer.status === 401 && !await look() || over || aside) return "unheard";
        await drop(address);
        return "";
      }
      if (tries >= 2) return "failed";
      await new Promise((later) => setTimeout(later, 1000 * Math.min(60, Number(answer.headers.get("Retry-After")) || 3)));
    }
    return "unheard";
  };
  const keepFiles = async ({ addresses }) => {
    const asked = Array.isArray(addresses) ? addresses.slice(0, MOST.files) : [], named = asked.map(ownAddress);
    const held = await at("readonly", {}, (now) => now.files), fresh = [];
    let failed = 0;
    // What is no longer asked for goes first: its room is the others'.
    for (const address of Object.keys(held)) if (!named.includes(address)) await drop(address);
    for (const address of new Set(named.filter(Boolean))) {
      const came = await read(address, held[address]);
      if (came === "fresh") fresh.push(address);
      failed = came === "failed" ? failed + 1 : 0;
      // The rest can't be asked about either, and what is here stays.
      if (came === "unheard" || failed >= 3) break;
    }
    const now = await at("readonly", {}, (left) => left.files);
    const those = (which) => asked.filter((_, index) => named[index] && which(named[index]));
    return { kept: those((address) => address in now), fresh: those((address) => fresh.includes(address)) };
  };
  const keptFile = ({ address }) => {
    const own = ownAddress(address);
    return own ? at("readonly", undefined, (now, store) => (own in now.files ? answered(store("files").get([folder, own])) : undefined)) : undefined;
  };

  const does = {
    remember: async (asked) => ({ kept: await remember(asked) }),
    recall: async (asked) => recall(asked),
    forget: async (asked) => { await forget(asked); return {}; },
    "keep-files": keepFiles,
    "kept-file": async (asked) => { const blob = await keptFile(asked); return blob ? { blob } : {}; },
  };
  const open = () => location.pathname.slice(folder.length) + location.search + location.hash;
  const dark = window.matchMedia("(prefers-color-scheme: dark)");
  const context = () => say({ leafen: "context", place: "endpoint", open: open(), language: navigator.language || "en", theme: dark.matches ? "dark" : "light", can: {} });
  // Texts are done in the order they are asked, and files in theirs: a film on its way holds up no text.
  const lines = { texts: Promise.resolve(), files: Promise.resolve() };
  // Where the app's page may hold other websites, so may this one by its policy, which that page has from it. Once the
  // app's is here the policy is made narrower for this page alone: its frame goes to no website, which would be answered
  // here as the app's page is.
  const stays = () => {
    if (document.querySelector("meta[http-equiv]")) return;
    const rule = document.createElement("meta");
    rule.httpEquiv = "Content-Security-Policy";
    rule.content = "frame-src 'none'";
    document.head.append(rule);
  };
  addEventListener("message", (event) => {
    const at = frame(), asked = event.data;
    if (!at || event.source !== at.contentWindow || typeof asked !== "object" || asked === null) return;
    stays();
    if (asked.leafen === "hello") { context(); return; }
    if (typeof asked.id !== "number") return;
    const answer = (what) => say({ leafen: "result", id: asked.id, ok: true, ...what });
    if (!Object.prototype.hasOwnProperty.call(does, asked.leafen)) {
      say({ leafen: "result", id: asked.id, ok: false, error: "not_here", message: "An endpoint's page can't do that." });
      return;
    }
    const line = asked.leafen === "keep-files" ? "files" : "texts";
    lines[line] = lines[line].then(() => does[asked.leafen](asked)).then(answer, () => answer({}));
  });
  dark.addListener(context);
  addEventListener("hashchange", () => say({ leafen: "open", open: open() }));

  // The app's page is there: one that draws no ground of its own has the browser's white, as in a tab.
  document.addEventListener("load", (event) => { if (event.target === frame()) event.target.style.backgroundColor = "#fff"; }, true);

  // A television's keys, and a keyboard's, go to the app's page.
  const focus = () => { const at = frame(); if (at && document.activeElement !== at) at.focus(); };
  addEventListener("focus", focus);
  addEventListener("load", focus);

  // The worker that opens this page with the line down, where the browser has one: at an https address, or the computer's own.
  const minds = async () => {
    if (!navigator.serviceWorker) return;
    const says = { keeps: location.href.split("#")[0], stamp: told.opening + told.digest, short: told.short || "" };
    for (const scope of [folder, told.short && `/${told.short}`]) {
      if (!scope) continue;
      const one = await navigator.serviceWorker.register("/a/_platform/keeps/worker.js", { scope, updateViaCache: "none" });
      const worker = one.active || one.waiting || one.installing;
      if (worker) worker.postMessage(says);
    }
  };
  addEventListener("load", () => {
    stays();
    // The worker first, which opens the pages to come: a look takes its while where the line swallows what is asked.
    minds().catch(() => undefined).then(look);
    setInterval(look, 10 * 60 * 1000);
    // Opened again, it goes on by itself.
    setInterval(() => { if (aside) look(); }, 60 * 1000);
  });
  addEventListener("online", look);
})();
