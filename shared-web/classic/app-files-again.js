/* global addEventListener, clearTimeout, Date, document, fetch, location, Map, Math, Number, Promise, sessionStorage, Set, setTimeout, String, URL, window */

// A service's screens run this first, before any of their code (its build
// puts it in the page itself, shared-web/build/appFiles.mjs): what it does
// can't wait for that code to come, and nothing of the page is drawn until it
// has run. It keeps the start's own build files
// whole by the rule every app on the server keeps (shared-web/src/appFiles.ts,
// and the documents' first script, web/public/theme-init.js).
//
// A browser that ends while it writes a file into its cache can keep the
// part it had and answer with it as the whole file ever after: Chrome, killed
// a few seconds into a first visit, started again with the app's main module
// ending partway, which failed as it was read, on every load after, reloads
// included (2026-12-14). Such a module's error names its file. A file of the
// start that didn't come names itself as its element — a page a browser kept
// from an older build names modules the server no longer has too. Each such
// file, and each of which next to nothing came (emptyModules), is fetched
// anew past the browser's cache, and once the server has answered for one
// the page loads again, which then reads it whole; a server that doesn't
// answer is asked again a little later, and when the device is back online. A style sheet of the start that didn't come is asked for so
// after the app drew too: the app draws without it, and the person may be at
// work in the page, so once it comes it is drawn again in its place rather
// than with a load again (2026-12-16: a sheet a proxy answered 502 for left a
// drive unstyled for the whole visit).
(() => {
  // The build files' folder (<base>assets/), and what the page holds once its
  // app drew: the build's to say (shared-web/build/appFiles.mjs).
  const assets = /*__LEAFEN_ASSETS__*/ "/assets/";
  const drawing = /*__LEAFEN_DRAWN__*/ "#root:not(:empty)";
  /*__LEAFEN_EMPTY_MODULES__*/ const emptyModules = () => Promise.resolve([]);
  // How long the files that failed are waited for before the page loads again all the same.
  const FETCH_AGAIN_MS = 5000;
  // How soon the server is asked again, growing to the most.
  const FIRST_LOOK_MS = 2000;
  const MOST_LOOK_MS = 10000;
  // A load again by itself goes once in this time, for each frame of a tab by
  // its place among them: a page's two blocks of one app, both begun with the
  // cut file, each load again. appFiles.ts makes the same key.
  let frame = "";
  for (let at = window; at.parent !== at; at = at.parent) {
    let among = 0;
    while (among < at.parent.length && at.parent[among] !== at) among += 1;
    frame = `:${among}${frame}`;
  }
  const RELOAD_KEY = `leafen:app-files-reload${frame}`;
  const RELOAD_ONCE_MS = 30000;

  // The start's files that failed and haven't come whole since, by address.
  const failedFiles = new Set();
  // The style sheets among them, by address, with their element.
  const failedSheets = new Map();
  let failing = false;
  let lookTimer = 0;
  let lookWait = FIRST_LOOK_MS;
  let looking = false;

  // The app drew: what fails later is the app's own to hear (appFiles.ts),
  // but for a style sheet, which is drawn again here (drawSheetsAgain).
  const drawn = () => document.querySelector(drawing) !== null;

  // Each failed file asked for past every cache, those that fail meanwhile
  // too; resolves whether the server answered — for any of them, or for all
  // of them already — once all have come or failed or the wait is out. The
  // page loads again only then: with the server away it would leave for the
  // browser's error page, or a proxy's.
  const fetchAgain = () => new Promise((done) => {
    let answered = failedFiles.size === 0;
    const asked = new Set();
    const ask = () => {
      const fresh = [...failedFiles].filter((address) => !asked.has(address));
      for (const address of fresh) asked.add(address);
      return fresh.length === 0 ? Promise.resolve() : Promise.all(fresh.map((address) => fetch(address, { cache: "reload", credentials: "same-origin" })
        .then((answer) => {
          // A proxy in front saying the server is away is no answer of the server's.
          if (answer.status < 502 || answer.status > 504) answered = true;
          if (answer.ok) failedFiles.delete(address);
        }, () => {}))).then(ask);
    };
    setTimeout(() => done(answered), FETCH_AGAIN_MS);
    void ask().then(() => done(answered));
  });

  // A module that came empty says nothing itself, and what takes from it fails in its own name.
  const hearEmpty = async () => {
    if (drawn()) return;
    for (const address of await emptyModules()) {
      failedFiles.add(address);
      failing = true;
    }
  };

  // Loads the page again by itself, once in RELOAD_ONCE_MS, while nothing is drawn.
  const reloadOnce = () => {
    try {
      if (Date.now() - Number(sessionStorage.getItem(RELOAD_KEY) || 0) < RELOAD_ONCE_MS) return false;
      sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
    } catch {
      return false;
    }
    location.reload();
    return true;
  };

  // Each failed style sheet that has come since is drawn again in its place:
  // its element made anew reads the copy the fetch past the cache mended.
  const drawSheetsAgain = () => {
    for (const [address, sheet] of failedSheets) {
      if (failedFiles.has(address)) continue;
      failedSheets.delete(address);
      if (sheet.isConnected) sheet.replaceWith(sheet.cloneNode());
    }
  };

  // Until the app draws, the page loads again once the server answered; after
  // it, only its failed style sheets are waited for, each drawn again as it comes.
  const look = async () => {
    clearTimeout(lookTimer);
    if (looking || !failing || drawn() && failedSheets.size === 0) return;
    looking = true;
    await hearEmpty();
    const answered = await fetchAgain();
    looking = false;
    if (drawn()) {
      drawSheetsAgain();
      if (failedSheets.size === 0) return;
    } else if (answered && reloadOnce()) return;
    lookTimer = setTimeout(look, lookWait);
    lookWait = Math.min(MOST_LOOK_MS, lookWait * 1.5);
  };

  addEventListener("error", (event) => {
    const element = event.target;
    const cut = element === window && event.error && event.error.name === "SyntaxError";
    const source = cut ? event.filename : element && (element.src || element.href);
    const sheet = !cut && element && element.localName === "link" && /(^|\s)stylesheet(\s|$)/i.test(element.rel);
    if (!source || drawn() && !sheet) return;
    let address;
    try {
      address = new URL(source, location.href);
    } catch {
      return;
    }
    if (address.origin !== location.origin || !address.pathname.startsWith(assets)) return;
    failedFiles.add(address.href);
    if (sheet) failedSheets.set(address.href, element);
    failing = true;
    void look();
  }, true);
  addEventListener("load", () => void hearEmpty().then(look));
  addEventListener("online", () => {
    if (looking) return;
    lookWait = FIRST_LOOK_MS;
    void look();
  });
})();
