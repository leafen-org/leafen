// What an account's apps left in this browser as not sent yet (appDataKept.ts),
// taken from a server's earlier address to its new one: given at the one, put
// in at the other, and let go of at the first once it is there. Both ways a
// browser's storage follows its server do it by this one script: the pages that
// bring its sign-ins (internal/app/address_handoff_apps.go), and the one the
// Leafen app runs in its window's store (writtenCarried.ts).
//
// It is put beside the app's place, not in it: whether the app may still have
// it (it is the same app, its person took nothing back) is known as they open
// it, and it is taken in then (openAppPlace). Only what is marked goes, and
// nobody is asked anything. A name that waits here already stands, and the
// other stays where it was.
//
// What is put in is noted by its mark, a sum that says nothing of it, till it is
// let go of here in turn: a tab closed before the earlier address let go of it,
// or another tab that had read it there too, brings the same thing again, which
// the app may have sent by then. It came, then, and is put in no more. All that
// one tab brought for an account is noted by a mark too, for another tab whose
// sign-in had ended by then to know that nothing stayed.
//
// Plain ASCII; lines that are only a comment are left out as the server gives it.
(is) => {
  const did = (request) => new Promise((done, failed) => {
    request.onsuccess = () => done(request.result);
    request.onerror = () => failed(request.error);
  });
  // The database, made only to put something in; null where there is none.
  const opened = (make) => new Promise((done, failed) => {
    const request = indexedDB.open(is.database, 1);
    let none = false;
    request.onupgradeneeded = () => {
      none = !make;
      if (none) return request.transaction.abort();
      for (const store of [is.places, is.values]) request.result.createObjectStore(store);
    };
    request.onsuccess = () => done(request.result);
    request.onerror = () => (none ? done(null) : failed(request.error));
  });
  const within = async (mode, make, otherwise, work) => {
    const disk = await opened(make);
    if (!disk) return otherwise;
    try {
      const going = disk.transaction([is.places, is.values], mode, mode === "readwrite" ? { durability: "strict" } : {});
      const over = new Promise((done, failed) => {
        going.oncomplete = done;
        going.onabort = () => failed(going.error);
      });
      return (await Promise.all([work(going.objectStore(is.places), going.objectStore(is.values)), over]))[0];
    } finally {
      disk.close();
    }
  };
  // What a text is told from another by.
  const sumOf = (text) => {
    let sum = text.length;
    for (let at = 0; at < text.length; at += 1) sum = Math.imul(sum, 31) + text.charCodeAt(at) | 0;
    return sum;
  };
  const besideOf = (user, { slug, workspace }) => [user, slug, workspace + is.beside];
  // One thing, left once: the same words left again are another.
  const markOf = ([user, slug, workspace], name, text, { since }) => [sumOf(JSON.stringify([user, slug, workspace.split(is.beside)[0], name])), sumOf(text), since || 0].map((one) => one.toString(36)).join(".");
  const all = (given) => "all." + sumOf(given.map(({ mark }) => mark).sort().join(" ")).toString(36);
  const noted = () => {
    try { return JSON.parse(localStorage.getItem(is.came) || "[]"); } catch { return []; }
  };
  const notes = (gone, added) => {
    try {
      // What went on from here is not all here any more.
      const goes = (mark) => gone.includes(mark) || added.includes(mark) || gone.length && mark.startsWith("all.");
      const kept = [...noted().filter((mark) => !goes(mark)), ...added].slice(-2000);
      if (kept.length) localStorage.setItem(is.came, JSON.stringify(kept)); else localStorage.removeItem(is.came);
    } catch { /* Not noted, it is known only while it waits here. */ }
  };
  // Puts them in, but those that came before; which of them are here, by their places in what was given.
  const puts = (user, given) => within("readwrite", true, [], async (places, values) => {
    const taken = [];
    let known = null;
    for (const [at, { slug, workspace, app, version, lets, name, text, since, mark }] of given.entries()) {
      const key = besideOf(user, { slug, workspace }), held = await did(places.get(key)), waits = held && held.unsent.has(name);
      // Read once this has its turn at the disk: another tab's may have come in the meantime.
      known ??= new Set(noted());
      const came = known.has(mark);
      if (!came && (held && held.app !== app || waits && await did(values.get([...key, name])) !== text)) continue;
      taken.push(at);
      if (came || waits) continue;
      const characters = name.length + text.length, before = held || { characters: 0, values: 0, unsent: new Map() };
      values.put(text, [...key, name]);
      places.put({ of: is.beside, app, version, opened: Date.now(), lets: { ...before.lets, ...lets }, characters: before.characters + characters, values: before.values + 1,
        unsent: new Map(before.unsent).set(name, { version, characters, since }) }, key);
    }
    return taken;
  });
  return {
    // Whose there is any of, by their IDs; a guest is no one.
    whose: () => within("readonly", false, [], async (places) => {
      const [keys, all] = await Promise.all([did(places.getAllKeys()), did(places.getAll())]);
      return [...new Set(keys.filter((key, at) => key[0] && all[at].unsent && all[at].unsent.size).map((key) => key[0]))];
    }),
    // All an account's apps left here so, one after another.
    gives: (user) => within("readonly", false, [], async (places, values) => {
      const theirs = IDBKeyRange.bound([user], [user, []]), [keys, held] = await Promise.all([did(places.getAllKeys(theirs)), did(places.getAll(theirs))]);
      const found = held.flatMap(({ app, version, lets, unsent }, at) => [...(unsent || [])].map(([name, left]) => ({ key: keys[at], app, version: left.version || version, lets, name, since: left.since })));
      return Promise.all(found.map(async ({ key, ...one }) => {
        const text = await did(values.get([...key, one.name]));
        return { slug: key[1], workspace: key[2].split(is.beside)[0], ...one, text, mark: markOf(key, one.name, text, one) };
      }));
    }),
    // The mark of all that is given, and whether what a mark is of came here.
    all,
    came: (mark) => noted().includes(mark),
    // Puts them in for the account; which of them are here now, by their places in what was given.
    takes: async (user, given) => {
      const which = await puts(user, given);
      notes([], [...which.map((at) => given[at].mark), ...(which.length === given.length ? [all(given)] : [])]);
      return which;
    },
    // Lets go of those given, each by its mark: one changed since stays.
    drops: async (user, given) => {
      const gone = [];
      await within("readwrite", false, undefined, async (places, values) => {
        for (const { slug, workspace, name, mark } of given) {
          for (const key of [[user, slug, workspace], besideOf(user, { slug, workspace })]) {
            const held = await did(places.get(key));
            if (!held || !held.unsent || !held.unsent.has(name) || markOf(key, name, await did(values.get([...key, name])), held.unsent.get(name)) !== mark) continue;
            const { characters } = held.unsent.get(name);
            held.unsent.delete(name);
            values.delete([...key, name]);
            places.put({ ...held, characters: held.characters - characters, values: held.values - 1 }, key);
            gone.push(mark);
          }
        }
      });
      notes(gone, []);
    },
  };
}
