/* global AbortController, atob, clearTimeout, document, encodeURIComponent, fetch, Intl, JSON, localStorage, location, Map, matchMedia, navigator, RegExp, setTimeout, URLSearchParams */

// A service's page says what it looks like before anything of it is drawn:
// light or dark, its colors' set, and the language it reads in. The build
// puts this in the page itself (shared-web/build/servicePage.mjs), ahead of
// its styles, with what the service goes by. Left to the service's code, a
// person who reads in the dark met a white screen at every opening: the
// styles draw light until that code has come and read the person's choice,
// on a NAS half a second later.
(() => {
  /** What the service goes by (shared-web/build/servicePage.mjs ServiceLook). */
  const LOOK = /*__LEAFEN_LOOK__*/ {};
  /** The languages Leafen speaks (contracts/auth-wire.json). */
  const LANGUAGES = /*__LEAFEN_LANGUAGES__*/ [];
  const RTL_BASES = /^(ar|dv|fa|he|ku|ps|ur|yi)(-|$)/u;
  // How long a page with nothing kept waits for the server to say how the person reads.
  const ASK_MS = 1500;

  const root = document.documentElement;
  const kept = (name) => {
    try {
      return name ? localStorage.getItem(name) : null;
    } catch {
      return null;
    }
  };
  let token = "";
  let user = "";
  try {
    const session = JSON.parse(kept("leafen:v2:session") || "null");
    if (typeof session?.token === "string" && typeof session.user?.id === "string") {
      token = session.token;
      user = session.user.id;
    }
  } catch {
    // No one signed in here that the page can tell of.
  }
  // Another server at this address than the one that gave the sign-in (shared-web/src/serverHere.ts) isn't asked with it.
  const here = kept(`leafen:v2:server-here:${location.origin}`);
  if (token && here !== null) {
    try {
      if (JSON.parse(atob(token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/"))).server !== here) token = "";
    } catch {
      token = "";
    }
  }
  // A name something is kept under here: one kept for each account is the signed-in one's, and no one's without one.
  const named = (name) => (!name.includes("{user}") ? name : user ? name.replace("{user}", encodeURIComponent(user)) : "");
  const isLook = (look) => look === "light" || look === "dark" || look === "system";
  const draw = (look) => {
    const dark = look === "dark" || (look !== "light" && matchMedia("(prefers-color-scheme: dark)").matches);
    return (root.dataset[LOOK.mark || "theme"] = dark ? "dark" : "light");
  };
  // The person's first page of the service in this browser: what the server keeps of their choice is asked for at
  // once, beside the page's own files, and the page stays blank (build/servicePage.mjs) rather than shown in a look
  // it may not stay in. What the server says is kept for the next page; unsaid, it is what was kept meanwhile, if any.
  let waiting = 0;
  // What the answer brings beside (also) is kept for the service's own code to draw by.
  const keep = (name, value) => {
    try {
      if (name && typeof value === "string" && value) localStorage.setItem(name, value);
    } catch {
      // Drawn by the service once it reads it.
    }
  };
  const askFor = ({ ask, answer, also }, name, keeps, then) => {
    waiting += 1;
    const stop = new AbortController();
    const late = setTimeout(() => stop.abort(), ASK_MS);
    fetch(ask, { headers: { authorization: `Bearer ${token}` }, signal: stop.signal })
      .then((answered) => (answered.ok ? answered.json() : null))
      .then((told) => {
        if (also) keep(named(also.kept), told?.[also.answer]);
        return keeps(told?.[answer]);
      }, () => null)
      .then((told) => {
        clearTimeout(late);
        if (told) {
          try {
            localStorage.setItem(name, told);
          } catch {
            // Asked again by the next page.
          }
        }
        then(told || kept(name));
        waiting -= 1;
        if (!waiting) delete root.dataset.look;
      });
  };

  const asked = new URLSearchParams(location.search);
  // A page framed in another of the server's is in that page's look, and see-through but for what it shows.
  const framed = asked.get("framed") === "1";
  if (framed) root.dataset.framed = "1";
  const set = LOOK.palette;
  if (set) {
    const at = named(set.kept);
    const paint = (chosen) => {
      root.dataset.palette = chosen && (!set.among || set.among.includes(chosen)) ? chosen : set.other;
    };
    const chosen = kept(at);
    paint(chosen);
    // One chosen whose companion isn't kept here (a theme of one's own colors without them) is asked for as well.
    const wants = set.also && chosen === set.also.when && !kept(named(set.also.kept));
    // None chosen is told as "", and kept as the one drawn then: it isn't asked again at every opening.
    if ((!chosen || wants) && set.ask && token) askFor(set, at, (told) => (typeof told === "string" ? told || set.other : null), paint);
  }
  const name = named(LOOK.kept);
  const look = framed && isLook(asked.get("theme")) ? asked.get("theme")
    : LOOK.lightAt && new RegExp(LOOK.lightAt, "u").test(location.pathname) ? "light"
    : !user && LOOK.signedOut ? LOOK.signedOut
    : kept(name);
  if (isLook(look) || !LOOK.ask || !token) {
    const drawn = draw(look);
    if (waiting) root.dataset.look = `asked-${drawn}`;
  } else {
    askFor(LOOK, name, (told) => (isLook(told) ? told : null), draw);
    root.dataset.look = "asked";
  }

  // The language the page will be in, as the service's own code finds it (shared-web/src/languages.ts): the account's
  // as this browser keeps it, else the browser's own, else English. A browser judges a page's language as it loads
  // and offers to translate one it takes for another: pages all written as English had it offer that to people whose
  // screens were in their own language.
  const spoken = new Map(LANGUAGES.map((language) => [language.toLowerCase(), language]));
  const languageOf = (candidate) => {
    if (typeof candidate !== "string" || !candidate.trim()) return "";
    let tag = candidate.trim().replace(/_/gu, "-");
    try {
      tag = Intl.getCanonicalLocales(tag)[0] || tag;
    } catch {
      // Matched as written.
    }
    tag = tag.toLowerCase();
    if (spoken.has(tag)) return spoken.get(tag);
    const [base, ...rest] = tag.split("-");
    if (base === "zh") return spoken.get(rest.some((part) => ["hant", "tw", "hk", "mo"].includes(part)) ? "zh-hant" : "zh-hans") || "";
    if (base === "pt" && rest.length === 0) return spoken.get("pt-br") || spoken.get("pt") || "";
    return spoken.get(base) || "";
  };
  let language = "";
  for (const candidate of [kept(user && `leafen:language:${encodeURIComponent(user.trim())}`), ...(navigator.languages || []), navigator.language]) {
    language = language || languageOf(candidate);
  }
  root.lang = language || "en";
  root.dir = RTL_BASES.test(root.lang.toLowerCase()) ? "rtl" : "ltr";
})();
