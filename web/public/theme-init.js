/* global AbortController, addEventListener, Boolean, clearTimeout, Date, document, encodeURIComponent, fetch, Intl, JSON, localStorage, location, Map, Math, matchMedia, navigator, Number, Object, performance, Promise, sessionStorage, Set, setTimeout, String, URL, window */

// Every page of the app runs this first, an older build's page too, before
// any of the app's code: what it does can't wait for that code to come.

// A provider sign-in's return (Google, OIDC, a company's SAML) puts back the
// tab's storage its sign-in left with, before anything reads it: Chrome may
// open the page coming back from the provider's site with the tab's session
// storage as another of the tab's pages last saw it, and what the sign-in
// screen kept for after the sign-in was gone. The page kept it as it left,
// under the trip's state its place carries there and back
// (lib/providerTabStorage.ts), in lib/tripRecord.ts's record: taken once,
// read only within its hour.
(() => {
  try {
    const entry = performance.getEntriesByType("navigation")[0];
    const loaded = new URL(entry && entry.name ? entry.name : location.href);
    if (loaded.pathname !== "/auth/callback" && loaded.pathname !== "/auth/saml/callback") return;
    const trip = /[?&]trip=([0-9a-f]{36})$/u.exec((loaded.searchParams.get("place") || "").split("#")[0]);
    if (!trip) return;
    const name = `leafen:v2:trip:provider-sign-in:${trip[1]}`;
    const kept = JSON.parse(localStorage.getItem(name) || "null");
    localStorage.removeItem(name);
    if (!kept || typeof kept.at !== "number" || Date.now() - kept.at > 60 * 60 * 1000 || !kept.value || typeof kept.value !== "object") return;
    sessionStorage.clear();
    for (const [key, value] of Object.entries(kept.value)) if (typeof value === "string") sessionStorage.setItem(key, value);
  } catch {
    // The tab's storage reads as it came.
  }
})();

// The person's light or dark look, before anything is drawn. What the head
// names by the look follows it, here and as it changes (lib/theme.ts): each
// element there with data-light and data-dark takes the look's. The manifest
// (index.html), so an app installed now opens on a launch screen of its look
// — Android's Chrome keeps the colors it was installed with, one of each;
// and, opened as an installed app, the color of the status and navigation
// bars, Leafen's soft ground of the look (index.html's bar strips), at once
// as the look changes. A browser tab names none, keeping its own toolbar.
(() => {
  let theme = "light";
  try {
    const pref = localStorage.getItem("leafen:theme") || "system";
    const dark =
      pref === "dark" ||
      (pref === "system" && matchMedia("(prefers-color-scheme: dark)").matches);
    theme = dark ? "dark" : "light";
    document.documentElement.dataset.theme = theme;
    document.documentElement.style.colorScheme = theme;
  } catch {
    document.documentElement.dataset.theme = "light";
  }
  // Leafen's Android app tells its system bars the colours at the screen's
  // edges itself (screenEdgeColours.ts), so its page keeps its own ground
  // under the loading screen — not the soft ground and edge strips a phone's
  // browser colours its bars from (globals.css, index.html) — and the bars
  // go from the launch screen to the first screen at once, with no flash
  // between (on a Galaxy A90 they had gone white, then #f9f8f7 for
  // about 0.2 s, then white).
  try {
    if (/Android/i.test(navigator.userAgent) && /^https?:\/\/wails\.localhost$/.test(location.origin)) {
      document.documentElement.dataset.appBars = "";
    }
  } catch {
    // The soft ground stays.
  }
  try {
    if (matchMedia("(display-mode: standalone)").matches) {
      const bars = document.createElement("meta");
      bars.name = "theme-color";
      bars.dataset.light = "#f9f8f7";
      bars.dataset.dark = "#202020";
      document.head.append(bars);
    }
    for (const named of document.head.querySelectorAll("[data-light][data-dark]")) {
      named.setAttribute(named.localName === "link" ? "href" : "content", named.dataset[theme]);
    }
  } catch {
    // The manifest stays the light one, and the bars the manifest's.
  }
})();

// The page's own loading screen (index.html's boot-screen) says so when the
// app doesn't come: a request for its code or styles that failed or stalled
// left the screen with the mark alone and no word (2026-11-25, a NAS page in
// an app's browser). Past NOTICE_AFTER_MS with nothing
// drawn, or at once when one of the app's files fails, it says "연결 중…",
// or "연결할 수 없음" where the server said it is away, with "다시 시도" — in
// the language the app would start in, as far as the page knows it before
// the app's words come (bootLanguage).
//
// What this page asks the server finds one of three (askServer): an answer;
// the server away — a failure of the question before its wait is out (no
// network, nothing at the address) or a proxy saying so; or nothing at all.
// Nothing says nothing of the server: this page's own requests may be what
// is stuck — a page link opened in a new tab of an app's own browser kept
// saying "연결할 수 없음" with the server up, "다시 시도" asking again from
// the same page and never getting through, while a reload opened the page
// (2026-12-03). So the page loads again by itself, as a reload asks anew,
// once the server answers after a failure (an app's file failed, or the
// server was away), or once nothing has drawn by STUCK_AFTER_MS without the
// server saying it is away; "다시 시도" loads it again at once.
//
// A slow computer looks the same from here: nothing drawn, and a question
// heard late because the page was busy. A load again only begins its start
// anew, and one that takes over half a minute to draw never got there, each
// load cut off by the next (2026-12-19). So each load again that a page took
// for nothing drawn, and that didn't get it drawn, gives the next four times
// as long (reloadStuck).
//
// A page a browser kept (a tab Chrome put away and opens again) can be an
// older build's, naming modules this server no longer has: the app never
// starts and the tab stayed blank (2026-11-05). A file of the app's that
// fails while the server answers loads the page again from it.
//
// A file of the app's can also come cut short: a browser that ends while it
// writes a file into its cache can keep the part it had and answer with it as
// the whole file ever after — Chrome, killed a few seconds into a first
// visit, started again with the app's main module ending partway, which
// failed as it was read, on every load after, reloads included (2026-12-14).
// Such a module's error names its file. Each file that failed is fetched
// anew past the browser's cache before the page loads again (fetchAgain),
// as the app does for the files that fail in it (src/lib/failedAppFiles.ts).
//
// The app draws without a style sheet that didn't come, and once it has, the
// person may be at work in the page: such a sheet is asked for again past the
// cache, on the same growing waits, and drawn again in its place as it comes,
// not with a load again (mendSheets — a service's first script keeps its
// own so, shared-web/classic/app-files-again.js).
(() => {
  // A normal start draws well inside it: a returning person's page in under
  // a second, a first visit to a NAS-class server in 2.9–3.3 s, 4.9 s at
  // most (2026-11-18) — and it is past the 4 s the app gives a silent server
  // before taking it as away (lib/serverAnswers.ts, the offline worker's).
  const NOTICE_AFTER_MS = 6000;
  const ASK_WAIT_MS = 4000;
  // How soon the server is asked again, growing to the most (SignInWaiting.tsx).
  const FIRST_LOOK_MS = 2000;
  const MOST_LOOK_MS = 10000;
  // Nothing drawn this long after the page began, three times a slow first
  // visit's start, with the server answering or saying nothing: the page's
  // own files are stuck, and a load again asks for them anew (the files that
  // came are the browser's to keep).
  const STUCK_AFTER_MS = 15000;
  // How many loads again this tab took for that in a row with nothing drawn.
  const STUCK_KEY = "leafen:stuck-reloads";
  // How long a press waits to hear that the server is away before it loads
  // the page again all the same, and how long it shows it is trying, at least.
  const PRESS_WAIT_MS = 1500;
  const PRESS_SHOWN_MS = 600;
  // A press's load again that hasn't taken the page this long after (its
  // address not answering yet) leaves "다시 시도" to be pressed again.
  const PRESS_STAYS_MS = 10000;
  // A load again by itself goes once in this time (a press goes at once).
  const RELOAD_KEY = "leafen:older-build-reload";
  const RELOAD_ONCE_MS = 30000;
  // How long the files that failed are waited for before the page loads again all the same.
  const FETCH_AGAIN_MS = 5000;
  // A page asked to go stays once it is pressed or typed in, or is still here this long after (src/lib/pageLeaving.ts).
  const STAYS_AFTER_MS = 10000;
  // Each language the app speaks with its words for this screen, in
  // WORD_ORDER, which the build puts in from the translations
  // (src/locales/<language>/bootScreen.json, scripts/page-own-parts.mjs);
  // a language listed with none, or without one of them, says English's.
  const BOOT_WORDS = /*__LEAFEN_BOOT_WORDS__*/ {};
  const WORD_ORDER = ["connecting", "away", "retry"];
  const RTL_BASES = /^(ar|dv|fa|he|ku|ps|ur|yi)(-|$)/u;

  // A language the app speaks for a browser's or a kept tag, matched as
  // the app matches it (i18n/index.ts, supportedLanguageForCandidate), or "".
  const byLower = new Map(Object.keys(BOOT_WORDS).map((language) => [language.toLowerCase(), language]));
  const spoken = (candidate) => {
    if (typeof candidate !== "string" || !candidate.trim()) return "";
    let tag = candidate.trim().replace(/_/gu, "-");
    try {
      tag = Intl.getCanonicalLocales(tag)[0] || tag;
    } catch {
      // Matched as written.
    }
    const lower = tag.toLowerCase();
    if (byLower.has(lower)) return byLower.get(lower);
    const [base, ...rest] = lower.split("-");
    if (base === "zh") {
      const traditional = rest.some((part) => part === "hant" || part === "tw" || part === "hk" || part === "mo");
      return byLower.get(traditional ? "zh-hant" : "zh-hans") || "";
    }
    if (base === "pt" && rest.length === 0) return byLower.get("pt-br") || byLower.get("pt") || "";
    return byLower.get(base) || "";
  };

  // The language the app would start in (i18n/index.ts initI18n): the
  // signed-in account's, kept in this browser by the app — a share's page
  // follows the browser; in the app's window, whose sign-in the app keeps,
  // the account it showed last (lib/appWindowAccount.ts) — else the one
  // chosen here before any account, or carried by someone adding one in this
  // tab, else the browser's, else English.
  const bootLanguage = () => {
    const asked = [];
    try {
      let user = "";
      try {
        const session = JSON.parse(localStorage.getItem("leafen:v2:session") || "null");
        if (typeof session?.token === "string" && typeof session.user?.id === "string") user = session.user.id;
      } catch {
        user = "";
      }
      if (!user) user = localStorage.getItem("leafen:app-window-account") || "";
      // A share's address at the root or under the pages' own (/pages/share/…).
      if (user && !/^(?:\/pages)?\/share\/[^/?#]+\/?$/u.test(location.pathname)) {
        asked.push(localStorage.getItem(`leafen:language:${encodeURIComponent(String(user).trim())}`));
      }
      asked.push(localStorage.getItem("leafen:first-run-language"), sessionStorage.getItem("leafen:added-account-language"));
    } catch {
      // The browser's own, where nothing is kept.
    }
    asked.push(...(navigator.languages || []), navigator.language);
    for (const candidate of asked) {
      const language = spoken(candidate);
      if (language) return language;
    }
    return "en";
  };
  const chosen = bootLanguage();
  // The page names that language before anything is drawn, in place of the
  // English it is written with (index.html), and the app keeps it as it
  // changes (i18n/index.ts, syncDocumentLanguage). A browser judges the
  // page's language as it loads, from its <html lang> alone while nothing is
  // written on it, and offers to translate a page it finds in a language not
  // its own: an English Edge and Chrome offered to translate the first screen
  // "from Korean", the language the page was written with then (2026-12-07,
  // Chrome's language log: "No page content", the page's lang taken).
  try {
    document.documentElement.lang = chosen;
    document.documentElement.dir = RTL_BASES.test(chosen.toLowerCase()) ? "rtl" : "ltr";
  } catch {
    // English, as the page is written.
  }
  // The language the words are in, which the screen names for reading out.
  const language = BOOT_WORDS[chosen]?.length ? chosen : "en";
  const WORDS = Object.fromEntries(WORD_ORDER.map((what, at) => [what, BOOT_WORDS[chosen]?.[at] || BOOT_WORDS.en?.[at] || ""]));

  let said = "";
  let lookTimer = 0;
  let lookWait = FIRST_LOOK_MS;
  let asking = false;
  let pressed = false;
  // What the last question to the server found (askServer), "" before one.
  let heard = "";
  // The page loads again by itself as soon as the server answers: a file of
  // the app's failed, or a question found the server away.
  let loadOnAnswer = false;
  // The browser asked the page to go: it cuts off the files the page has out,
  // and refuses what it asks, till the next address shows. Neither says
  // anything of the server: the page looks again only if it proves to stay.
  let going = false;

  const boot = () => document.getElementById("boot-screen");
  // The app drew in its root (main.tsx hides the loading screen as it does).
  const drawn = () => {
    const screen = boot();
    return Boolean(document.getElementById("root")?.hasChildNodes() || screen?.hidden);
  };

  // "answers": any answer of the server's but a proxy's saying it is away,
  // as the app reads its health (lib/serverAnswers.ts) — an updating
  // server's too, whose page then says so; "away": a proxy saying so, or the
  // question failing before its wait is out; "silent": nothing within it.
  const askServer = () => {
    const stop = new AbortController();
    let silent = false;
    const timer = setTimeout(() => {
      silent = true;
      stop.abort();
    }, ASK_WAIT_MS);
    return fetch("/api/leafen/v1/health", { cache: "no-store", redirect: "manual", signal: stop.signal })
      .then(async (answer) => {
        if (answer.status < 502 || answer.status > 504) return "answers";
        if (answer.status !== 503) return "away";
        const health = await answer.json().catch(() => null);
        if (health?.status === "migrating" || health?.status === "failed") return "answers";
        return silent ? "silent" : "away";
      }, () => (silent ? "silent" : "away"))
      .finally(() => clearTimeout(timer));
  };

  /*__LEAFEN_EMPTY_MODULES__*/ const emptyModules = () => Promise.resolve([]);
  // The app's own files that failed in this page, by address.
  const failedFiles = new Set();
  // Whether one of the start's modules came empty, which says nothing itself: what takes from it fails in its own name.
  const hearEmpty = async () => {
    const empty = drawn() ? [] : await emptyModules();
    for (const address of empty) failedFiles.add(address);
    return empty.length > 0;
  };
  // Each asked for past every cache, through the offline worker where it is
  // in charge, which keeps the answer in place of its copy (public/sw.js).
  const fetchAgain = () => new Promise((done) => {
    setTimeout(done, FETCH_AGAIN_MS);
    void hearEmpty().then(() => Promise.all([...failedFiles].map((address) => fetch(address, { cache: "reload", credentials: "same-origin" })
      .then((answer) => { if (answer.ok) failedFiles.delete(address); }, () => {})))).then(done);
  });
  const loadAgain = () => {
    void fetchAgain().then(() => location.reload());
  };

  // The style sheets among the failed files, by address, with their element.
  const failedSheets = new Map();
  let sheetTimer = 0;
  let sheetWait = FIRST_LOOK_MS;
  // Until the app draws, the page loads again for its failed sheets (look);
  // once it drew, each that has come since is drawn again in its place: its
  // element made anew reads the copy the fetch past the cache mended.
  const mendSheets = async () => {
    clearTimeout(sheetTimer);
    if (failedSheets.size === 0) return;
    if (drawn()) {
      await fetchAgain();
      for (const [address, sheet] of failedSheets) {
        if (failedFiles.has(address)) continue;
        failedSheets.delete(address);
        if (sheet.isConnected) sheet.replaceWith(sheet.cloneNode());
      }
      if (failedSheets.size === 0) return;
    }
    sheetTimer = setTimeout(mendSheets, sheetWait);
    sheetWait = Math.min(MOST_LOOK_MS, sheetWait * 1.5);
  };

  // A page an offline worker is in charge of opens from what it keeps when
  // the server is away (public/sw.js), so loading it again can always go.
  const kept = () => {
    try {
      return Boolean(navigator.serviceWorker?.controller);
    } catch {
      return false;
    }
  };

  // Loads the page again by itself, once in RELOAD_ONCE_MS, while nothing is drawn.
  const reloadOnce = () => {
    if (drawn()) return false;
    try {
      if (Date.now() - Number(sessionStorage.getItem(RELOAD_KEY) || 0) < RELOAD_ONCE_MS) return false;
      sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
    } catch {
      return false;
    }
    loadAgain();
    return true;
  };
  // Loads it again for nothing drawn: first at STUCK_AFTER_MS, then each time
  // four times as long into the page, so a slow start has the time it needs.
  const reloadStuck = () => {
    try {
      const times = Number(sessionStorage.getItem(STUCK_KEY) || 0);
      if (performance.now() < STUCK_AFTER_MS * 4 ** times || !reloadOnce()) return false;
      sessionStorage.setItem(STUCK_KEY, String(times + 1));
      return true;
    } catch {
      return false;
    }
  };
  // Drawn in time, the tab's count begins anew; drawn late, it stands: this
  // computer's next start takes as long.
  const cameUp = () => {
    if (!drawn()) return false;
    try {
      if (performance.now() < STUCK_AFTER_MS) sessionStorage.removeItem(STUCK_KEY);
    } catch {
      // Nothing is kept.
    }
    return true;
  };

  const say = (what) => {
    const screen = boot();
    const line = screen?.querySelector("p");
    if (!screen || !line || drawn()) return;
    if (!line.firstChild) {
      const status = document.createElement("span");
      const retry = document.createElement("button");
      retry.type = "button";
      retry.textContent = WORDS.retry;
      retry.addEventListener("click", press);
      line.append(status, retry);
      // Read out and reached once it says something, in its language.
      screen.lang = language;
      screen.dir = RTL_BASES.test(language.toLowerCase()) ? "rtl" : "ltr";
      screen.removeAttribute("aria-hidden");
      line.setAttribute("role", "status");
    }
    said = what;
    line.firstChild.textContent = WORDS[what];
    line.lastChild.disabled = pressed;
  };
  // "연결할 수 없음" only where the server said it is away.
  const sayHeard = () => say(heard === "away" ? "away" : "connecting");

  const look = async () => {
    clearTimeout(lookTimer);
    if (asking || going || cameUp()) return;
    asking = true;
    const found = await askServer();
    asking = false;
    if (cameUp() || pressed || going) return;
    heard = found;
    if (found === "away") loadOnAnswer = true;
    else if (found === "answers" && loadOnAnswer ? reloadOnce() : reloadStuck()) return;
    sayHeard();
    lookTimer = setTimeout(look, lookWait);
    lookWait = Math.min(MOST_LOOK_MS, lookWait * 1.5);
  };

  // "다시 시도" does what a reload does: the page loads again at once, as
  // soon as the server answers or PRESS_WAIT_MS have gone by without it
  // saying it is away. Where it does say so, and nothing keeps the page to
  // open without it, the page stays — a reload would only leave for the
  // browser's error page — and says so again, having shown it tried for a
  // moment, loading again by itself once the server answers.
  async function press() {
    if (pressed) return;
    pressed = true;
    clearTimeout(lookTimer);
    say("connecting");
    const pressedAt = performance.now();
    const found = await Promise.race([
      askServer(),
      new Promise((resolve) => { setTimeout(() => resolve("silent"), PRESS_WAIT_MS); }),
    ]);
    if (found !== "away" || kept()) {
      loadAgain();
      setTimeout(() => {
        pressed = false;
        lookWait = FIRST_LOOK_MS;
        sayHeard();
        lookTimer = setTimeout(look, lookWait);
      }, PRESS_STAYS_MS);
      return;
    }
    setTimeout(() => {
      pressed = false;
      heard = "away";
      loadOnAnswer = true;
      lookWait = FIRST_LOOK_MS;
      sayHeard();
      clearTimeout(lookTimer);
      lookTimer = setTimeout(look, lookWait);
    }, Math.max(0, PRESS_SHOWN_MS - (performance.now() - pressedAt)));
  }

  // A file that didn't come names itself as its element; a module that came
  // cut short, in the error it failed with as it was read.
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
    if (address.origin !== location.origin || !address.pathname.startsWith("/assets/")) return;
    failedFiles.add(address.href);
    if (sheet) {
      failedSheets.set(address.href, element);
      sheetWait = FIRST_LOOK_MS;
      void mendSheets();
    }
    if (drawn()) return;
    loadOnAnswer = true;
    void look();
  }, true);
  setTimeout(() => {
    if (said || cameUp()) return;
    say("connecting");
    void look();
  }, NOTICE_AFTER_MS);
  addEventListener("online", () => { if (said) void look(); });
  addEventListener("load", () => void hearEmpty().then((empty) => {
    if (!empty || drawn()) return;
    loadOnAnswer = true;
    void look();
  }));
  const stays = () => {
    if (!going) return;
    going = false;
    if (said || loadOnAnswer) void look();
  };
  addEventListener("beforeunload", () => {
    going = true;
    setTimeout(stays, STAYS_AFTER_MS);
  });
  for (const type of ["pageshow", "pointerdown", "keydown"]) addEventListener(type, stays, true);
})();
